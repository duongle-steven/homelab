{ modulesPath, pkgs, timezone, ... }:

{
  imports = [
    (modulesPath + "/profiles/all-hardware.nix")
    ./disks.nix
  ];

  # The latest stable kernel, not NixOS's LTS (6.18): Ceph's AES256K CephX keys (CVE-2025-30156) need 7.0 or later in
  # the CSI clients (system/rook-ceph). A hotfix: back to an LTS once one has AES256K (lab cluster upgrade reboots).
  # The series by name: linuxPackages_latest moves to a new one on its first release, while kernel.org still calls it
  # mainline (7.4 on 2026-12-27). Move to the next once it has point releases; nixpkgs drops a series at its end of
  # life, so the build then fails instead of keeping an unpatched kernel
  boot.kernelPackages = pkgs.linuxPackages_7_3;
  boot.loader.systemd-boot.enable = true;
  # No editing the kernel's command line at the boot menu: init=/bin/sh there is a root shell for anyone at the
  # keyboard, which the BIOS password does not stop (the nodes' passwords are locked, SSH takes keys only)
  boot.loader.systemd-boot.editor = false;
  boot.loader.efi.canTouchEfiVariables = true;

  nix.settings = {
    experimental-features = [
      "nix-command"
      "flakes"
    ];
    trusted-users = [ "admin" ];
  };
  nix.optimise.automatic = true;
  nix.gc = {
    automatic = true;
    dates = "weekly";
    options = "--delete-older-than 30d";
  };

  # The environment's time zone (infra/<env>/cluster/config.json), like every chart's
  time.timeZone = timezone;

  # Ceph's monitors warn past 50 ms of skew (HEALTH_WARN, which holds lab cluster upgrade's health gate). timesyncd
  # stretches its poll to 2048 s by default, and the testbed's VMs drifted past 50 ms between two polls (they follow
  # WSL's clock): poll at least every 256 s, a few packets more
  services.timesyncd.settings.Time.PollIntervalMaxSec = 256;

  # Debugging on the node (the control plane's metrics endpoints, the testbed tests)
  environment.systemPackages = [ pkgs.curl ];

  # lab cluster shutdown powers every node off at once, and a node holding a Ceph volume hangs once the OSDs are gone. systemd's
  # own limits do not help: poweroff-force's final stage took about 8 minutes, and poweroff-immediate leaves PID 1 in sync(), which
  # waits for the volume for good. So cut the power without syncing: a sudden cut for what is left, which the power tests prove
  # survivable. Nothing stops this unit, and systemd-shutdown spares processes whose name starts with @ (coreutils chooses what
  # to run by its name, so it needs --coreutils-prog)
  systemd.services.poweroff-deadline = {
    description = "Cut the power of a poweroff that hangs";
    wantedBy = [ "poweroff.target" ];
    unitConfig.DefaultDependencies = false;
    serviceConfig.ExecStart = ''@${pkgs.bash}/bin/bash @poweroff-deadline -c "(exec -a @poweroff-sleep ${pkgs.coreutils}/bin/coreutils --coreutils-prog=sleep 180) && echo o > /proc/sysrq-trigger"'';
  };

  # A node that freezes resets itself: systemd feeds the chipset's watchdog, which restarts the machine once it is not fed.
  # Without it a node stood frozen for two hours (2027-01-02), its pods' volumes held, until someone pressed the button.
  # Two minutes: past any stall of a busy disk, and before Kubernetes gives the node's pods up (5 minutes). iTCO_wdt only:
  # intel_oc_wdt, the overclocking watchdog, takes /dev/watchdog0 on some nodes, and systemd feeds that one
  systemd.settings.Manager.RuntimeWatchdogSec = "2min";
  boot.blacklistedKernelModules = [ "intel_oc_wdt" ];
  # A CPU stuck with interrupts off panics, which keeps the kernel's trace (pstore, systemd-pstore) and reboots in 10 s
  boot.kernel.sysctl."kernel.hardlockup_panic" = 1;

  services.openssh = {
    enable = true;
    # By key only, said explicitly (G2): today only the absence of passwords stops a password sign-in
    settings = {
      PasswordAuthentication = false;
      KbdInteractiveAuthentication = false;
      PermitRootLogin = "prohibit-password";
    };
  };
  security.sudo.wheelNeedsPassword = false;

  users.users.admin = {
    isNormalUser = true;
    extraGroups = [
      "wheel"
    ];
    openssh.authorizedKeys.keyFiles = [ ./authorized_keys ];
  };
  users.users.root.openssh.authorizedKeys.keyFiles = [ ./authorized_keys ];

  system.stateVersion = "26.05";
}
