{
  description = "My NixOS machines";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
    nixos-wsl = {
      url = "github:nix-community/NixOS-WSL/2605.7.2";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    # The same release as this flake's nixpkgs
    home-manager = {
      url = "github:nix-community/home-manager/release-26.05";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    home-config = {
      url = "github:me/home-config"; # git+ssh://git@github.com/me/home-config when it is private
      # Only its home.nix is used here, so its own inputs need no lock of their own
      inputs.nixpkgs.follows = "nixpkgs";
      inputs.home-manager.follows = "home-manager";
      inputs.nixpkgs-intel-mac.follows = "nixpkgs";
      inputs.home-manager-intel-mac.follows = "home-manager";
    };
  };

  outputs = { nixpkgs, nixos-wsl, home-manager, home-config, ... }:
    let
      machine = modules: nixpkgs.lib.nixosSystem {
        system = "x86_64-linux";
        modules = [
          ./common.nix
          home-manager.nixosModules.home-manager
          {
            home-manager.useGlobalPkgs = true; # the system's nixpkgs, its allowUnfree included
            home-manager.useUserPackages = true;
            home-manager.backupFileExtension = "before-home-manager"; # keep a file it would replace
            home-manager.users.me = home-config.homeModules.default;
          }
        ] ++ modules;
      };
    in
    {
      nixosConfigurations = {
        wsl = machine [ nixos-wsl.nixosModules.default ./wsl.nix ];
        # A machine of its own: hardware-configuration.nix comes from nixos-generate-config
        # laptop = machine [ ./laptop.nix ./hardware-configuration.nix ];
      };
    };
}
