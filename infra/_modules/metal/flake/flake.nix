# The nodes' NixOS (upstream nixos's infra/_modules/metal/flake): one configuration per machine of hosts.json, and the
# installer nixie boots them into. The Terragrunt unit infra/<env>/metal writes hosts.json and cluster.json (the
# environment's infra/<env>/cluster/config.json)
{
  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-26.11";
    disko = {
      url = "github:nix-community/disko";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    nixie = {
      url = "github:khuedoan/nixie";
      # Its own pin is an older release, which Renovate took for ours (both are named nixpkgs in the lock file)
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      nixpkgs,
      disko,
      nixie,
      ...
    }:
    {
      nixosConfigurations = import ./. {
        inherit
          nixpkgs
          disko
          nixie
          ;
        hosts =
          if builtins.pathExists ./hosts.json then
            builtins.fromJSON (builtins.readFile ./hosts.json)
          else
            { };
        cluster =
          if builtins.pathExists ./cluster.json then
            builtins.fromJSON (builtins.readFile ./cluster.json)
          else
            null;
      };
    };
}
