{
  config,
  lib,
  pkgs,
  hostConfig,
  k3s,
  network,
  ...
}:

let
  gatewayAPI = "v1.7.0";
  # The family network (config.json's network.blocked_egress, G5): docs/superpowers/specs/2026-12-02-family-egress-design.md
  # Each entry an IPv4 CIDR, or the evaluation fails: iptables refusing one under the firewall's sh -e would stop it
  # before it hooks INPUT, leaving every port open
  blockedEgress = map (
    cidr:
    lib.throwIfNot (
      builtins.match "(25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])(\\.(25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])){3}/(3[0-2]|[12]?[0-9])" cidr != null
    ) "config.json's network.blocked_egress: ${cidr} is not an IPv4 CIDR" cidr
  ) (network.blocked_egress or [ ]);
in
{
  assertions = [
    {
      assertion =
        config.services.k3s.clusterInit
        || (config.services.k3s.serverAddr != "" && config.services.k3s.tokenFile != null);
      message = "Non-initializer k3s servers require serverAddr and tokenFile.";
    }
  ];

  # etcdctl: TestTestbedSecretsEncrypted reads a Secret raw, and k3s ships none; wg: NodeWireGuard reads flannel's
  # peers (G12)
  environment.systemPackages = [
    pkgs.etcd
    pkgs.wireguard-tools
  ];

  # TODO revisit THP after HA testing
  boot.kernelParams = [ "transparent_hugepage=never" ];

  # k3s requires these to route traffic between pods and services.
  boot.kernelModules = [ "br_netfilter" ];
  boot.kernel.sysctl = {
    "net.ipv4.ip_forward" = 1;
    "net.bridge.bridge-nf-call-iptables" = 1;
  };

  networking.firewall = {
    # NixOS 26.11 made "loose" the default: a packet must still come in where its answer would go out
    checkReversePath = "strict";
    # https://docs.k3s.io/installation/requirements#inbound-rules-for-k3s-nodes
    # Open to the whole LAN: the API (the workstation's kubectl; limited to it with G6) and the Gateway's VIP
    allowedTCPPorts = [
      6443 # Kubernetes API server
      80 # HTTP (kube-vip's Gateway address)
      443 # HTTPS
    ];
    # The cluster's own ports, from the nodes only (G2, docs/superpowers/specs/2026-11-24-node-ports-design.md): etcd
    # (2379, 2380) and the kubelet (10250) ask for client certificates, and flannel's WireGuard (UDP 51820, G12,
    # docs/superpowers/specs/2026-11-26-lan-encryption-design.md) drops any packet not sealed by a node's key, which a
    # source address alone could not stop. Pods reach the kubelet (Prometheus scrapes it) and the metrics: node exporter,
    # etcd, kube-proxy, controller manager, scheduler. A node added later is accepted once the others are rebuilt with
    # its address (lab cluster upgrade)
    extraCommands = lib.concatStringsSep "\n" (
      [
        "iptables -A nixos-fw -s 10.42.0.0/16 -p tcp -m multiport --dports 9100,2381,10249,10257,10259,10250 -j nixos-fw-accept"
        # The node's resolver for the pods (CoreDNS forwards there: profiles/network.nix, LAN DNS)
        "iptables -A nixos-fw -s 10.42.0.0/16 -p udp --dport 53 -j nixos-fw-accept"
        "iptables -A nixos-fw -s 10.42.0.0/16 -p tcp --dport 53 -j nixos-fw-accept"
      ]
      ++ lib.concatMap (node: [
        "iptables -A nixos-fw -s ${node} -p tcp -m multiport --dports 9100,2381,10249,10257,10259,2379,2380,10250 -j nixos-fw-accept"
        "iptables -A nixos-fw -s ${node} -p udp --dport 51820 -j nixos-fw-accept"
      ]) k3s.nodeIPs
      # The nodes reach nothing on the family network, neither their own processes (OUTPUT, hostNetwork pods too) nor
      # the pods they forward (PREROUTING): the raw table runs before every chain kube-proxy, flannel and the network
      # policy controller add, so none of their accepts passes such a packet first. DROP, since raw cannot reject; the
      # chain is refilled at each reload and each jump added once. Root on a node, or another device on the router,
      # still reaches it: segmentation (G5) closes that. An emptied list removes the jumps and the chain at the next
      # reload, not only at a reboot
      ++ (
        if blockedEgress != [ ] then
          [
            "iptables -t raw -N homelab-egress 2>/dev/null || true"
            "iptables -t raw -F homelab-egress"
            "iptables -t raw -C OUTPUT -j homelab-egress 2>/dev/null || iptables -t raw -I OUTPUT 1 -j homelab-egress"
            "iptables -t raw -C PREROUTING -j homelab-egress 2>/dev/null || iptables -t raw -I PREROUTING 1 -j homelab-egress"
          ]
          ++ map (cidr: "iptables -t raw -A homelab-egress -d ${cidr} -j DROP") blockedEgress
        else
          [
            "iptables -t raw -D OUTPUT -j homelab-egress 2>/dev/null || true"
            "iptables -t raw -D PREROUTING -j homelab-egress 2>/dev/null || true"
            "iptables -t raw -F homelab-egress 2>/dev/null || true"
            "iptables -t raw -X homelab-egress 2>/dev/null || true"
          ]
      )
    );
  };

  # A stopgap until Istio matches k3s-server (docs/superpowers/specs/2026-11-25-istio-cni-k3s-name-design.md): in native
  # nftables mode istio-cni finds the kubelet by the comm of the process hosting it and accepts exactly "k3s", while k3s
  # installed on a host runs as "k3s-server" (its launcher executes <data-dir>/bin/k3s-server), so istio-cni crash-loops
  # on every node. It only reads that process's UID, so a process named k3s owned by root, like k3s, gives it the right
  # one; this holds only because k3s runs rootful. Remove it once an Istio release matches k3s-server (tracked in
  # docs/superpowers/deferred-minors.md until the upstream issue's number replaces it here). bash stays the
  # parent, waiting on a background sleep: a lone command would be exec'd and renamed, and a loop around a failing sleep
  # would spin; if sleep ends, so does the unit, and systemd starts it again after a pause
  systemd.services.k3s-name-for-istio =
    let
      named = pkgs.runCommand "k3s-name-for-istio" { } "mkdir -p $out/bin && ln -s ${pkgs.bash}/bin/bash $out/bin/k3s";
    in
    {
      description = "A process named k3s, where istio-cni looks for the kubelet's UID";
      before = [ "k3s.service" ];
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        ExecStart = "${named}/bin/k3s -c '${pkgs.coreutils}/bin/sleep infinity & wait'";
        # As k3s itself: istio-cni takes this process's UID for the kubelet's
        User = "root";
        Restart = "always";
        RestartSec = 5;
        CapabilityBoundingSet = "";
        NoNewPrivileges = true;
        PrivateNetwork = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = true;
        MemoryMax = "16M";
      };
    };

  systemd.services.k3s.unitConfig = lib.mkIf (!k3s.clusterInit) {
    ConditionPathExists = config.services.k3s.tokenFile;
    RequiresMountsFor = "/var/lib/rancher/k3s";
  };

  # The API server's audit policy, shared with the k3d sandbox (step 15c): the OpenTelemetry agent sends the log to Loki
  environment.etc."rancher/k3s/audit-policy.yaml".source = ../audit-policy.yaml;
  # The API server reads it only at start: a new policy restarts k3s at the switch (lab cluster upgrade drains first)
  systemd.services.k3s.restartTriggers = [
    config.environment.etc."rancher/k3s/audit-policy.yaml".source
  ]
  ++ lib.optional (k3s.registryMirrors != { }) config.environment.etc."rancher/k3s/registries.yaml".source;

  # The testbed pulls through the sandbox's caches (config.json's registry_mirrors,
  # docs/superpowers/specs/2026-12-03-testbed-registry-cache-design.md): containerd tries the mirror, then the registry
  # itself, so a cache that is not there costs a refused connection, not a pull. Production has none
  environment.etc."rancher/k3s/registries.yaml" = lib.mkIf (k3s.registryMirrors != { }) {
    text = builtins.toJSON {
      mirrors = lib.mapAttrs (_: endpoint: { endpoint = [ endpoint ]; }) k3s.registryMirrors;
    };
  };
  systemd.tmpfiles.rules = [
    "d /var/log/kubernetes/audit 0700 root root -"
    # The in-cluster CI's build pod's Localhost seccomp profile (step 15h, ../seccomp/README.md), shared with the k3d
    # sandbox; the kubelet reads it at each container start
    "d /var/lib/kubelet/seccomp/homelab 0755 root root -"
    "L+ /var/lib/kubelet/seccomp/homelab/buildah.json - - - - ${../seccomp/buildah.json}"
  ];

  services.k3s = {
    enable = true;
    role = "server";
    package = pkgs.k3s_1_37;
    # k3s's packaged Gateway API CRDs are an older release (disabled below): the latest from upstream instead
    manifests.gateway-api.source = pkgs.fetchurl {
      url = "https://github.com/kubernetes-sigs/gateway-api/releases/download/${gatewayAPI}/standard-install.yaml";
      hash = "sha256-TiYCxMvhr7w5TYb0rGUi4aUmOwETO7oeQKbRpUnnU6E=";
    };
    # Joiners remain stopped until lab enrolls them with the secure token.
    clusterInit = k3s.clusterInit;
    serverAddr = if k3s.clusterInit then "" else "https://${k3s.vip}:6443";
    tokenFile = if k3s.clusterInit then null else "/var/lib/rancher/k3s/enrollment/token";
    disable = [
      # kube-vip serves the LoadBalancer Services (profiles/kube-vip.nix). ServiceLB ignores loadBalancerClass when it writes
      # a Service's status: at each change of endpoints it wrote kube-vip's status empty, and with no status kube-proxy has
      # no rule for the VIP. The Gateway's address stayed down when that came after kube-vip's write
      "servicelb"
      "traefik" # Istio serves the Gateways
      "local-storage" # rook-ceph serves the volumes
      "gateway-api-crd"
    ];
    extraFlags = [
      # Pod traffic between the nodes through WireGuard (G12, docs/superpowers/specs/2026-11-26-lan-encryption-design.md):
      # encrypted, and each packet authenticated by the sending node's key, Ceph's included (it runs on the pod network).
      # The same on every server, and a change needs every node switched at once: lab cluster upgrade refuses it
      "--flannel-backend=wireguard-native"
      "--secrets-encryption"
      "--disable-helm-controller"
      # Pods' upstream DNS (CoreDNS's forward, pods with dnsPolicy Default) is the node's resolved on the node's own
      # address (profiles/network.nix): k3s would otherwise hand them resolved's upstream list, which pods would ask in
      # plain UDP/53, for the ISP modem to intercept (LAN DNS)
      "--resolv-conf=/etc/k3s-resolv.conf"
      # Control plane metrics for kube-prometheus-stack
      "--etcd-expose-metrics"
      "--kube-controller-manager-arg=bind-address=0.0.0.0"
      "--kube-scheduler-arg=bind-address=0.0.0.0"
      "--kube-proxy-arg=metrics-bind-address=0.0.0.0"
      # The API server's audit log; an event over 100KiB keeps who and what without its bodies (Loki refuses a line
      # over 256KB)
      "--kube-apiserver-arg=audit-policy-file=/etc/rancher/k3s/audit-policy.yaml"
      "--kube-apiserver-arg=audit-log-path=/var/log/kubernetes/audit/audit.log"
      "--kube-apiserver-arg=audit-log-maxsize=100"
      "--kube-apiserver-arg=audit-log-maxbackup=3"
      "--kube-apiserver-arg=audit-log-maxage=30"
      "--kube-apiserver-arg=audit-log-truncate-enabled=true"
      "--kube-apiserver-arg=audit-log-truncate-max-event-size=102400"
      # kube-bench's 1.2.30, 4.2.13 and 4.2.14 (docs/how-to/operate/cluster-scan.md): the same on k3d. A pod naming no
      # seccomp profile gets RuntimeDefault; the in-cluster CI's build pod gets homelab/buildah.json (tmpfiles above)
      "--kube-apiserver-arg=service-account-extend-token-expiration=false"
      "--kubelet-arg=pod-max-pids=4096"
      "--kubelet-arg=seccomp-default=true"
      # Unused images go from 60% of the disk down to 50%: Ceph's monitors share it and warn at 70% (MON_DISK_LOW), and
      # HEALTH_WARN stops lab cluster upgrade (v0.11.0's deploy); the kubelet's default waits for 85%. Not on k3d: its
      # disk is the workstation's
      "--kubelet-arg=image-gc-high-threshold=60"
      "--kubelet-arg=image-gc-low-threshold=50"
      "--node-ip=${hostConfig.ip}"
      "--tls-san=${k3s.vip}"
      "--cluster-cidr=10.42.0.0/16"
      "--service-cidr=10.43.0.0/16"
    ]
    # Slow machines (config.json's slow_control_plane: testbed's VMs inside WSL's Hyper-V): a starved etcd leader misses
    # the default 100 ms heartbeat, and k3s exits when a controller loses its 15 s lease, so every client lists again and
    # etcd starves more. Production keeps the defaults, and so a fast failover
    ++ lib.optionals k3s.slowControlPlane (
      [
        "--etcd-arg=heartbeat-interval=500"
        "--etcd-arg=election-timeout=5000"
      ]
      ++ lib.concatMap
        (component: [
          "--${component}-arg=leader-elect-lease-duration=60s"
          "--${component}-arg=leader-elect-renew-deadline=40s"
        ])
        [
          "kube-controller-manager"
          "kube-scheduler"
          "kube-cloud-controller-manager"
        ]
    );
  };
}
