# Nix

The homelab uses Nix in three places: the dev shell's tools, the nodes' operating system and the NixOS-WSL workstation.
This page explains the ideas they share, on this repository's own files. To set up a workstation or a Mac with Nix, see
[Your machines with Nix](../how-to/install/machines-with-nix.md).

| Where | File | Applied with |
|---|---|---|
| The tools (kubectl, Helm, OpenTofu, Go, the linters) | `flake.nix`, `nix/*.nix` | `nix develop`, or direnv through `.envrc` |
| The nodes | `infra/_modules/metal/flake` | `nixie` at the install, `lab cluster upgrade` afterwards |
| The workstation | a repository of its own | `nixos-rebuild switch` |

## One name, several things

- **Nix** is the package manager, and the language its files are written in. It runs on Linux and macOS.
- **nixpkgs** is the collection of packages, a git repository. A release (`nixos-26.11`) gets fixes for about seven
  months; `nixos-unstable` moves all the time.
- **NixOS** is a Linux distribution whose whole system (kernel, services, users, firewall) is one Nix configuration.
- **home-manager** does for a user's home what NixOS does for a machine: packages, dotfiles, the shell. It runs on NixOS,
  on other Linux distributions and on macOS.
- **nix-darwin** does for macOS's settings what NixOS does for a machine.

## The store

Everything Nix builds or downloads goes to `/nix/store/<hash>-<name>`. The hash comes from all of a package's inputs, so
two versions sit side by side and nothing overwrites anything. An "installed" tool is only a link or a `PATH` entry to a
store path, which is why the dev shell can hold another kubectl than the workstation:

```console
$ readlink -f "$(command -v kubectl)"
/nix/store/...-kubectl-<version>/bin/kubectl
```

!!! warning "Never a secret in the store"
    Every user of the machine can read the store, and it keeps old copies. Never write a private key or a token in a Nix
    file, and never point Nix at one (`source = ./id_ed25519`): it is copied there. A flake addressed as `path:.` copies
    its whole directory, files git ignores included; inside a git repository write `.` instead, which copies only what
    git tracks.

## Flakes

A flake is a directory with a `flake.nix`: its `inputs` say what it needs, its `outputs` what it offers. This repository's
offers a dev shell, the nodes' offers NixOS configurations, and the commands name the output they want:

```sh
nix flake show          # what this flake offers
nix develop             # its dev shell
nixos-rebuild switch --flake .#<machine>   # one of its machines (for the nodes, lab cluster upgrade does it)
```

`flake.lock` pins every input to one commit, so a clone next year gets the same tools. An input changes only when the
lock does:

```sh
nix flake update            # every input
nix flake update nixpkgs    # one of them
```

Renovate updates the nodes' lock every week ([Renovate](../how-to/operate/renovate.md)).

A flake in a git repository sees only the files git knows: `git add` a new file before Nix can read it. Otherwise Nix
says the path "is not tracked by Git".

## Generations

Each `nixos-rebuild switch` or `home-manager switch` makes a new generation and keeps the old ones, so going back is a
switch too, not a reinstall:

```sh
sudo nixos-rebuild switch --rollback
home-manager generations        # lists them; run the chosen one's /nix/store/...-generation/activate
```

A rollback returns the software and its configuration, not the data: a database a newer version migrated stays migrated.

Old generations keep their packages on the disk. `sudo nix-collect-garbage --delete-older-than 30d` removes those older
than 30 days and what only they used; they can no longer be rolled back to.

## Reading a Nix file

```nix
{ pkgs, ... }:              # a function: it receives pkgs and ignores the rest

let
  tools = with pkgs; [ jq ripgrep ];   # with: jq instead of pkgs.jq
in
{
  environment.systemPackages = tools ++ [ pkgs.tmux ];   # ++ joins lists
  programs.bash.shellAliases.k = "kubectl";              # a.b.c = nested sets
}
```

A module (`configuration.nix`, `home.nix`) is such a function returning options. NixOS and home-manager merge every
module's options into one configuration, so a file can hold one subject and lists from several files add up.
Look options up at [search.nixos.org](https://search.nixos.org/options) and in
[home-manager's list](https://nix-community.github.io/home-manager/options.xhtml).

Why Nix here: [the dev shell](../reference/decisions/nix-dev-shell.md),
[NixOS on the nodes](../reference/decisions/nixos-base-os.md).
