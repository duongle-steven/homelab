{
  hostConfig,
  network,
  registry,
  ...
}:

let
  # config.json's network.dns_over_tls (docs/superpowers/specs/2026-12-17-portability-design.md, required by its
  # schema): strict unless a network that blocks TCP 853 says otherwise; opportunistic is downgraded to plain DNS by
  # anyone who drops 853. Absent (a fixture), strict
  mode = network.dns_over_tls or "strict";
  dnsOverTLS =
    {
      strict = true;
      opportunistic = "opportunistic";
      off = false;
    }
    .${mode};
in
{
  networking = {
    useDHCP = false;
    useNetworkd = true;
    # containerd pulls our images from zot by name (docs/how-to/operate/app-delivery.md): the LAN apps' names are in no
    # public DNS until the LAN DNS step, so the node resolves the registry to the LAN Gateway's VIP itself
    hosts.${registry.address} = [ registry.name ];
  };

  # Strict: a DoT server out of reach fails instead of falling back to plain UDP/53. resolved also answers on the node's
  # own address, where pods reach it (CoreDNS forwards there through k3s's --resolv-conf, profiles/k3s-server.nix;
  # the firewall admits port 53 from the pods only): the stub on 127.0.0.53 is not reachable from a pod's network
  services.resolved.settings.Resolve = {
    DNSOverTLS = dnsOverTLS;
    DNSStubListenerExtra = hostConfig.ip;
  };
  environment.etc."k3s-resolv.conf".text = "nameserver ${hostConfig.ip}\n";

  systemd.network.networks."10-uplink" = {
    matchConfig.MACAddress = hostConfig.mac_address;
    address = [ "${hostConfig.ip}/${toString network.prefix_length}" ];
    gateway = [ network.gateway ];
    # DNS over TLS to filtering resolvers (Quad9; Cloudflare's malware-blocking 1.1.1.2), the same in every environment
    # (docs/superpowers/specs/2026-11-28-lan-dns-design.md): the ISP modem intercepts every UDP/53 query leaving the LAN,
    # TCP 853 passes it (measured 2026-11-28). Never the cluster's Blocky: a node needing the cluster's DNS to start the
    # cluster would never boot
    # network.dns_servers replaces them only without strict DoT (the schema refuses it with strict)
    dns = network.dns_servers or [
      "9.9.9.9#dns.quad9.net"
      "149.112.112.112#dns.quad9.net"
      "1.1.1.2#security.cloudflare-dns.com"
      "1.0.0.2#security.cloudflare-dns.com"
    ];
    # IPv4 only (G2, docs/superpowers/specs/2026-11-24-node-ports-design.md): nothing in the cluster uses IPv6, and a
    # global address from DHCPv6 or router advertisements would stand behind the router's firewall alone. With no IPv6
    # configured, networkd sets disable_ipv6 on the link; the loopback keeps ::1
    networkConfig = {
      DHCP = "no";
      IPv6AcceptRA = false;
      LinkLocalAddressing = "no";
      KeepConfiguration = "static";
    };
  };
}
