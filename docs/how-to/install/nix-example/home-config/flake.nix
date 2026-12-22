{
  description = "My packages and dotfiles, on every machine";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    home-manager = {
      url = "github:nix-community/home-manager/release-26.11";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    # Intel Macs only: 26.05 is the last release that supports them
    nixpkgs-intel-mac.url = "github:NixOS/nixpkgs/nixpkgs-26.05-darwin";
    home-manager-intel-mac = {
      url = "github:nix-community/home-manager/release-26.05";
      inputs.nixpkgs.follows = "nixpkgs-intel-mac";
    };
  };

  outputs = inputs:
    let
      home = { system, modules, nixpkgs ? inputs.nixpkgs, home-manager ? inputs.home-manager, config ? { } }:
        home-manager.lib.homeManagerConfiguration {
          pkgs = import nixpkgs { inherit system config; };
          modules = [ ./home.nix ] ++ modules;
        };
    in
    {
      # For a NixOS machine's own flake to import
      homeModules.default = ./home.nix;

      # For machines whose system Nix does not manage: home-manager switch --flake .#<name>
      homeConfigurations = {
        linux = home {
          system = "x86_64-linux";
          modules = [{ home = { username = "me"; homeDirectory = "/home/me"; }; }];
        };
        mac = home {
          system = "aarch64-darwin";
          modules = [{ home = { username = "me"; homeDirectory = "/Users/me"; }; }];
        };
        mac-intel = home {
          system = "x86_64-darwin";
          nixpkgs = inputs.nixpkgs-intel-mac;
          home-manager = inputs.home-manager-intel-mac;
          config.allowDeprecatedx86_64Darwin = true; # silences the warning
          modules = [{ home = { username = "me"; homeDirectory = "/Users/me"; }; }];
        };
      };
    };
}
