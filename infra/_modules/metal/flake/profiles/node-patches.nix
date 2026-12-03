# G11 (docs/superpowers/specs/2026-11-27-node-patches-design.md): the nodes must not age silently. Each node publishes
# when the nixpkgs it was built from last changed, for node-exporter's textfile collector; NodePackagesStale
# (system/monitoring-system) fires past 14 days
{
  config,
  lib,
  pkgs,
  nixpkgsLastModified,
  nodeIndex,
  ...
}:

let
  nix-store-verify = pkgs.writeShellApplication {
    name = "nix-store-verify";
    runtimeInputs = [
      config.nix.package
      pkgs.coreutils
      pkgs.gnugrep
    ];
    text = builtins.readFile ./nix-store-verify.sh;
  };
in
{
  environment.etc."node-exporter/nixpkgs.prom".text = ''
    # HELP node_nixpkgs_last_modified_seconds When the nixpkgs this node was built from last changed (its lock's lastModified).
    # TYPE node_nixpkgs_last_modified_seconds gauge
  ''
  + lib.concatStrings (
    lib.mapAttrsToList (input: modified: ''
      node_nixpkgs_last_modified_seconds{input="${input}"} ${toString modified}
    '') nixpkgsLastModified
  );

  # A copy, not /etc's link into /nix/store: node-exporter reads the host's root under /host/root, where that link would
  # resolve inside its own container. Every switch and boot writes it again
  system.activationScripts.node-exporter-nixpkgs = {
    deps = [ "etc" ];
    text = "install -D -m 0644 /etc/node-exporter/nixpkgs.prom /var/lib/node-exporter/nixpkgs.prom";
  };

  # The store checked weekly against its recorded hashes (nix-store-verify.sh), its result for node-exporter. It reads the
  # whole store on etcd's disk, so its reads are capped (cgroup io.max, which works under the NVMe disks' scheduler none,
  # where the idle class does nothing). Each node on its own hour (03:30, 05:30, 07:30, by its place in hosts.json; past the
# eleventh node the hours wrap around the day and share), with
  # no catch-up: after a power cut the nodes would check at once while Ceph and etcd recover. A missed Sunday waits a
  # week, which NodeStoreVerifyMissing's 15 days allows
  systemd.services.nix-store-verify = {
    description = "Check the Nix store against its recorded hashes";
    serviceConfig = {
      Type = "oneshot";
      ExecStart = "${nix-store-verify}/bin/nix-store-verify";
      IOSchedulingClass = "idle";
      IOReadBandwidthMax = "/nix/store 40M";
      Nice = 19;
    };
  };
  systemd.timers.nix-store-verify = {
    wantedBy = [ "timers.target" ];
    timerConfig = {
      OnCalendar = "Sun *-*-* ${lib.fixedWidthNumber 2 (lib.mod (3 + 2 * nodeIndex) 24)}:30:00";
    };
  };
}
