# Every tool from the flake's dev shell

Every tool the repository uses comes from `flake.nix`'s dev shell, entered with `nix develop` or `direnv`; there is
no Docker wrapper. Replaces: a tools container, then Nix inside a Docker wrapper (both upstream's).

## Context

The repository needs dozens of tools at versions that work together: OpenTofu, Terragrunt, Helm, kubectl, Go, the
linters, mkdocs. Installed by hand they drift between machines; a container wrapper had permission problems that depended
on how Docker was installed, and was slower than Nix on the host.

## Decision

- `flake.nix` pins nixpkgs (a stable release, with `nixos-unstable` for what must be newer); tools nixpkgs lacks or
  ships too old come from `nix/*.nix` at an exact release.
- `.envrc` (`use flake`) loads the shell with direnv; CI runs the same shell (`nix develop`).
- Unused tools are dropped rather than kept "just in case".

## Alternatives considered

- **A tools container:** not reproducible from a Dockerfile, and slow to rebuild.
- **Nix behind a Docker wrapper,** for machines without Nix: still depends on each Docker setup.
- **Tools installed on the host:** versions drift.

## Consequences

- Installing Nix is a one-time step for a new machine.
- A nixpkgs bump moves many tools at once; the basic checks catch what breaks.
- The same Nix that builds the nodes builds the workstation's tools.

## What would change it

A tool that cannot be packaged for Nix and must run in a container.

## Sources

- `CLAUDE.md`, roadmap step 14c
- Upstream's decision records (khuedoan/homelab)
