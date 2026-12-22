# Only the WSL machine
{
  wsl.enable = true;
  wsl.defaultUser = "me";
  networking.hostName = "wsl";
  programs.nix-ld.enable = true; # VS Code Server's prebuilt binaries

  # The release this machine was installed with: never raise it (man configuration.nix)
  system.stateVersion = "26.05";
}
