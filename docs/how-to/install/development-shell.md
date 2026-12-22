# Development shell

The development shell brings every tool the homelab needs (`kubectl`, `k9s`, `just`, OpenTofu, Terragrunt, Go, the
linters and scanners), at the versions `flake.nix` pins, so the workstation and GitHub Actions run the same ones.

## Install Nix

NixOS users can skip this step. Otherwise install Nix with the
[official installer](https://nixos.org/download) or the
[Determinate Nix Installer](https://docs.determinate.systems/getting-started/#installer). With the official one, turn
on flakes in `~/.config/nix/nix.conf`:

```conf
experimental-features = nix-command flakes
```

## Open it

From the repository's root:

```sh
nix develop
```

The tools then come from the Nix store:

```console
$ which kubectl
/nix/store/...-kubectl-<version>/bin/kubectl
```

`k` is `kubectl` (`k get pods -A`), and Tab completes both in bash once
[bash-completion](https://github.com/scop/bash-completion) is installed (NixOS has it by default).

With [direnv](https://direnv.net), run `direnv allow` once: the shell opens by itself in every new terminal in the
repository, and a single command runs in it with `direnv exec . <command>` (`direnv exec . scripts/ci-check all`).
direnv also loads the sandbox's and testbed's state passphrase from `~/.config/homelab/local-state.env`
([State passphrase](production/external-resources.md#state-passphrase)).
