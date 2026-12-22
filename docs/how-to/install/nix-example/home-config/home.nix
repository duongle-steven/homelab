{ lib, pkgs, ... }:

{
  # The release this home was first made with: it keeps old defaults, so do not raise it with nixpkgs
  home.stateVersion = "26.05";

  home.packages = with pkgs; [
    jq
    kubectl
    ripgrep
    tmux
  ] ++ lib.optionals stdenv.hostPlatform.isLinux [
    wl-clipboard # Linux only: macOS has pbcopy
  ];

  # Lets this shell see what home-manager sets. macOS's default shell is zsh, NixOS's is bash
  programs.bash = {
    enable = true;
    # Tab after k, as after kubectl (zsh completes an alias by itself)
    initExtra = ''
      source ${pkgs.kubectl}/share/bash-completion/completions/kubectl.bash
      complete -o default -F __start_kubectl k
    '';
  };
  programs.zsh.enable = pkgs.stdenv.hostPlatform.isDarwin;
  home.shellAliases.k = "kubectl";

  programs.direnv = {
    enable = true;
    nix-direnv.enable = true;
  };

  programs.git = {
    enable = true;
    settings.user = {
      name = "My Name";
      email = "me@example.com";
    };
  };

  # The SSH client's settings, never a private key: whatever Nix writes is readable by everyone on the machine
  programs.ssh = {
    enable = true;
    enableDefaultConfig = false;
    settings."github.com".IdentityFile = "~/.ssh/id_ed25519";
  };

  programs.home-manager.enable = true;
}
