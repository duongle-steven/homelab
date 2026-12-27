{
  description = "Homelab";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    nixpkgs-unstable.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
    # The nodes' installer (PXE, then nixos-anywhere): just testbed, just infra deploy
    nixie = {
      url = "github:khuedoan/nixie";
      # Its own pin is an older release, which Renovate took for ours (both are named nixpkgs in the lock file)
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs = { self, nixpkgs, nixpkgs-unstable, flake-utils, nixie }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };
        # Only for tools that must be newer than nixos-26.11 ships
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
            go
            jq
            k9s
            kanidm_1_12
            kubectl
            (callPackage ./nix/k.nix { }) # k: kubectl, with completion
            (callPackage ./nix/helm.nix { }) # Helm 4 at the version Argo CD renders with
            libvirt # virsh: testbed's VMs (infra/testbed)
            nixie.packages.${system}.default
            nixos-anywhere
            nixos-rebuild # lab cluster upgrade
            nodejs_24 # Renovate's own code in the offline tests (test/offline/renovate_test.go), the major in Renovate's image; backstage/
            yarn-berry # backstage/'s package manager (Yarn 4)
            openssh_gssapi
            opentofu # Drop-in replacement for Terraform
            unstable.terragrunt # nixos-26.11 ships 1.2.1
            kyverno # scripts/check-policy
            cosign # TestSupplyChain
            zizmor # scripts/check-workflows
            unstable.trivy # scripts/check-iac and check-images (nixos-26.11 ships 0.76.2)
            gosec # scripts/ci-check code
            unstable.govulncheck # scripts/ci-check code (nixos-26.11 ships 1.10.0)
            git-cliff # lab release plan's changelog
            qrencode
            renovate # renovate-config-validator (scripts/lint)
            shellcheck
            k3d
            just # the justfiles (just --list)
            kubescape # just dev-scan
            (callPackage ./nix/cloudflare-cf.nix { }) # cf: Cloudflare's CLI, its OAuth login gives OpenTofu its token
            wireguard-tools
            yamllint
            yq-go
            prometheus.cli # promtool: test/offline/policy_report_rule_test.go runs the alert rules' unit tests (3.17.0 is not packaged yet)
            grafana-loki # lokitool: test/security_logs_test.go lints the alert rules (3.7.10, as nixos-26.11 ships)

            (python3.withPackages (p: with p; [
              mkdocs-material
              mkdocs-redirects # nixpkgs nixos-26.11 packages 1.2.2 (PyPI has 1.2.3)
              pyyaml # scripts/check-*
              jsonschema # scripts/check-env-config: every config.json against infra/config.schema.json
            ]))
          ];
        };
      }
    );
}
