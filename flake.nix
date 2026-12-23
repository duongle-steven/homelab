{
  description = "Homelab";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
    nixpkgs-unstable.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
    # The nodes' installer (PXE, then nixos-anywhere): just testbed, just infra deploy
    nixie.url = "github:khuedoan/nixie";
  };

  outputs = { self, nixpkgs, nixpkgs-unstable, flake-utils, nixie }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };
        # Only for tools whose stable release is newer than nixos-26.05 ships
        unstable = import nixpkgs-unstable { inherit system; };
      in
      with pkgs;
      {
        devShells.default = mkShell {
          # A go.mod that asks for a newer Go fails here instead of downloading a toolchain from outside Nix
          GOTOOLCHAIN = "local";
          packages = [
            actionlint
            chromium
            diffutils
            docker
            dyff
            git
            gitleaks # scripts/check-leaks
            glibcLocales
            unstable.go # cli/go.mod asks for 1.27 (nixos-26.05 ships 1.26)
            jq
            k9s
            kanidm_1_12
            kubectl
            (callPackage ./nix/k.nix { }) # k: kubectl, with completion
            (callPackage ./nix/helm.nix { }) # Helm 4, as Argo CD renders (nixpkgs has only Helm 3)
            libvirt # virsh: testbed's VMs (infra/testbed)
            nixie.packages.${system}.default
            nixos-anywhere
            nixos-rebuild # lab cluster upgrade
            nodejs_24 # Renovate's own code in the offline tests (test/offline/renovate_test.go), the major in Renovate's image; backstage/
            yarn-berry # backstage/'s package manager (Yarn 4)
            openssh_gssapi
            unstable.opentofu # Drop-in replacement for Terraform (nixos-26.05 ships 1.11)
            unstable.terragrunt
            unstable.kyverno # scripts/check-policy (nixos-26.05 ships 1.18.2)
            unstable.cosign # TestSupplyChain (3.1.7 is not packaged yet)
            unstable.zizmor # scripts/check-workflows (nixos-26.05 ships 1.25.2)
            unstable.trivy # scripts/check-iac and check-images
            unstable.gosec # scripts/ci-check code (nixos-26.05 ships 2.26.1)
            unstable.govulncheck # scripts/ci-check code (nixos-26.05 ships 1.3.0)
            unstable.git-cliff # lab release plan's changelog (nixos-26.05 ships 2.13.1)
            qrencode
            renovate # renovate-config-validator (scripts/lint)
            shellcheck
            unstable.k3d
            (callPackage ./nix/just.nix { }) # the justfiles (just --list)
            (callPackage ./nix/kubescape.nix { }) # just dev-scan
            (callPackage ./nix/cloudflare-cf.nix { }) # cf: Cloudflare's CLI, its OAuth login gives OpenTofu its token
            wireguard-tools
            yamllint
            yq-go
            unstable.prometheus.cli # promtool: test/offline/policy_report_rule_test.go runs the alert rules' unit tests (3.17.0 is not packaged yet)
            grafana-loki # lokitool: test/security_logs_test.go lints the alert rules (the same version as Loki, 3.7.8)

            (python3.withPackages (p: with p; [
              mkdocs-material
              mkdocs-redirects # nixpkgs nixos-26.05 packages 1.2.2 (PyPI has 1.2.3)
              pyyaml # scripts/check-*
              jsonschema # scripts/check-env-config: every config.json against infra/config.schema.json
            ]))
          ];
        };
      }
    );
}
