# Every NixOS machine: what needs root or belongs to the machine. The user's tools are in home-config
{
  nix.settings.experimental-features = [ "nix-command" "flakes" ];

  users.users.me = {
    isNormalUser = true;
    extraGroups = [ "wheel" "docker" ];
  };

  virtualisation.docker.enable = true;
}
