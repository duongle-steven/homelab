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

## Add or bump a tool

1. Find it at [search.nixos.org](https://search.nixos.org/packages) and add its name to `packages` in `flake.nix`: plain for
   the pinned stable release, `unstable.<name>` when that one is too old, with a comment saying why.
2. When neither has the version, pin the upstream release in `nix/<name>.nix`, as `nix/just.nix` does.
3. Open a new shell and check it (`<tool> --version`), then run `scripts/ci-check all`.

Go never downloads a newer toolchain of its own here (`GOTOOLCHAIN=local`). When a module update raises the `go` line of
`cli/go.mod` or `test/go.mod` past the shell's version, every Go command stops with `go.mod requires go >= <version>`:
update the lock file (`nix flake update nixpkgs-unstable`) in the same pull request, or hold the module back.

`nix flake update nixpkgs-unstable` bumps everything taken from unstable at once, `nix flake update nixpkgs` the rest.
To try a tool without adding it: `nix shell nixpkgs#<name>`. The ideas behind all this: [Nix](../../explanation/nix.md).

To manage your own machines with Nix too: [Your machines with Nix](machines-with-nix.md).
