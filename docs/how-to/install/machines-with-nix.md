# Your machines with Nix

How to manage your own machines the way the homelab manages its nodes: a NixOS workstation (under WSL or on its own
hardware) and Macs, sharing one set of tools and dotfiles. None of it is needed to run the homelab: the
[development shell](development-shell.md) only needs Nix itself. The ideas are explained in
[Nix](../../explanation/nix.md).

## Two repositories

| | `nixos-config` | `home-config` |
|---|---|---|
| Manages | the machine: users, services, Docker, WSL's integration | you: packages, shell, git, the SSH client |
| Tool | NixOS (`nixos-rebuild`) | home-manager |
| Runs on | NixOS, under WSL or not | NixOS, any Linux, macOS |
| Needs root | yes | no |

Something belongs in `nixos-config` when it needs root, runs as a service or makes sense on one machine only. Everything
you would miss on a Mac belongs in `home-config`.

`home-config` is used in two ways, from the same `home.nix`:

- **On NixOS**, `nixos-config` imports it, so one `nixos-rebuild switch` applies the machine and the home together, and one
  rollback returns both.
- **Elsewhere**, `home-manager switch` applies it alone.

One repository for both works too: keep the two directories side by side in it. Two pay off once a machine that is
not NixOS, such as a Mac, uses the home part.

The files below are in `docs/how-to/install/nix-example/`. Replace `me`, the name and the email.

## The home part

```nix title="home-config/home.nix"
--8<-- "docs/how-to/install/nix-example/home-config/home.nix"
```

```nix title="home-config/flake.nix"
--8<-- "docs/how-to/install/nix-example/home-config/flake.nix"
```

What only one system has goes behind `lib.optionals stdenv.hostPlatform.isLinux` (or `isDarwin`), as `wl-clipboard` does.
What only one machine needs goes in that machine's `modules`.

A package with an unfree license is refused until allowed. For a machine home-manager runs on alone, pass
`config.allowUnfree = true` to `home`, next to `system`; on NixOS set `nixpkgs.config.allowUnfree = true` in
`nixos-config`, whose packages the home uses there.

## NixOS, under WSL or on its own machine

```nix title="nixos-config/flake.nix"
--8<-- "docs/how-to/install/nix-example/nixos-config/flake.nix"
```

```nix title="nixos-config/common.nix"
--8<-- "docs/how-to/install/nix-example/nixos-config/common.nix"
```

```nix title="nixos-config/wsl.nix"
--8<-- "docs/how-to/install/nix-example/nixos-config/wsl.nix"
```

Build first, which changes nothing, then switch:

```sh
nixos-rebuild build --flake .#wsl
sudo nixos-rebuild switch --flake .#wsl
```

After a change in `home-config`, push it, then take it into `nixos-config` and switch:

```sh
nix flake update home-config
sudo nixos-rebuild switch --flake .#wsl
```

To try a change before pushing it, add `--override-input home-config path:$HOME/home-config` to the build.

**A machine of its own.** Install it from the [NixOS image](https://nixos.org/download/), then:

1. Copy its `/etc/nixos/hardware-configuration.nix` (its disks and kernel modules) into `nixos-config`.
2. Write `laptop.nix` with what only it needs: the boot loader, `networking.hostName`, a desktop, and
   `system.stateVersion` as the installer wrote it.
3. Uncomment its line in `flake.nix`, `git add` both files and switch to `.#laptop`.

WSL has neither a boot loader nor disks to declare, which is why those stay out of `common.nix`.

## A Mac with Apple silicon

Install Nix with [its installer](https://github.com/NixOS/nix-installer), open a new terminal, then apply the home:

```sh
curl -sSfL https://channels.nixos.org/nix-latest/nix-installer | sh -s -- install --enable-flakes
git clone <your home-config> ~/home-config && cd ~/home-config
nix run home-manager/release-26.11 -- switch --flake .#mac -b before-home-manager
```

`-b` renames a dotfile that is in the way (`~/.zshrc.before-home-manager`); without it home-manager stops. From then
on:

```sh
home-manager switch --flake ~/home-config#mac
```

macOS's own settings (the Dock, the keyboard, Homebrew's apps) need [nix-darwin](https://github.com/nix-darwin/nix-darwin),
which imports `home.nix` as NixOS does. Start without it: packages, the shell and SSH need only home-manager.

## A Mac with an Intel processor

!!! warning "Supported until the end of 2026"
    nixpkgs 26.05 is the last release for Intel Macs (`x86_64-darwin`): it gets fixes and built packages until the end of
    2026, and 26.11 refuses the platform
    ([release notes](https://nixos.org/manual/nixpkgs/stable/release-notes.html)). After that the pinned release keeps
    working, with no security fixes. For a Mac you will keep using, plan to install NixOS on it (it then uses `linux`, or
    `nixos-config`), or move its tools to MacPorts; Homebrew too keeps only limited support for Intel.

This is why the example pins a second nixpkgs and home-manager for `mac-intel`: the other machines move on while it
stays. Keep `home.nix` to options that 26.05 also has, or put newer ones in the other machines' `modules`.

Nix's new installer has no Intel build, so use the older script, and turn flakes on by hand:

```sh
curl --proto '=https' --tlsv1.2 -L https://nixos.org/nix/install | sh -s -- --daemon
mkdir -p ~/.config/nix && echo 'experimental-features = nix-command flakes' >> ~/.config/nix/nix.conf
git clone <your home-config> ~/home-config && cd ~/home-config
nix run home-manager/release-26.05 -- switch --flake .#mac-intel -b before-home-manager
```

## SSH keys

Nix manages the SSH client's settings, never a private key: everyone on the machine can read what Nix writes
([the store](../../explanation/nix.md#the-store)). Two ways to have the keys:

- **A key per machine** (simplest): make it on the machine, and register its public half where it signs in. A lost laptop
  then costs one key to remove.

    ```sh
    ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519 -C "$(hostname)"
    ```

- **The same keys everywhere**: keep them in a password manager with an SSH agent, such as 1Password, which asks before
  each use and leaves no key file on the disk. Point the client at its agent with
  `settings."*".IdentityAgent = "<the agent's socket>"` in that machine's `modules`: the socket's path differs between macOS
  and Linux, and under WSL the agent runs in Windows and needs its own integration.

The homelab's node keys (`~/.ssh/homelab-*`) are neither: each opens an environment's nodes, so they stay on the one
workstation that deploys.

## Moving an existing configuration

1. Make `home-config` with an almost empty `home.nix`, import it from `nixos-config` and switch: nothing visible changes.
2. Move one subject at a time (git, then direnv, then the shell, then the packages): add it to `home.nix`, delete it from
   `configuration.nix`, build, switch, and open a new terminal.
3. Leave `system.stateVersion` as it is, and set `home.stateVersion` to the release you start home-manager with.

The option names differ a little: NixOS's `programs.git.config` is home-manager's `programs.git.settings`, and
`environment.systemPackages` is `home.packages`.

## Checked

On 2026-12-22 the example's `linux` home was built and activated in an empty home directory and its `wsl` system was built.
`mac` and `mac-intel` were only evaluated, from Linux: neither was run on a Mac.
