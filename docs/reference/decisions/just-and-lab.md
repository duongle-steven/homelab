# `just` for recipes, `lab` only for commands with state and decisions

Commands are `just` recipes (`just --list`); the Go CLI `lab` (`cli/`) holds only the commands whose decisions,
confirmations or resumable state deserve tests. Replaces: Makefiles.

## Context

Almost every Makefile target was a command to run, not a file to build. Some commands are simple glue; others decide
things that must not go wrong: rotating a secret, deploying, shutting the cluster down, choosing which tests a change
needs.

## Decision

- A `justfile` at the root with modules `infra`, `cli` and `test`, options in `just`'s style
  (`just dev --tests`, `just infra deploy production --version`). `just` runs the system shell and takes recipe
  arguments.
- `lab` keeps rotation, backups, deploy guards, shutdown and upgrade, the test scope and the generators. A shell
  script becomes a `lab` command only once it is hard to test; glue stays a script or a recipe.

## Alternatives considered

- **Make:** `.PHONY` everywhere, `$$` escaping, no named arguments.
- **go-task:** its sources/generates would go unused, and it runs recipes in its own shell interpreter, with shell
  written inside YAML strings.
- **Upstream's `just` with Python scripts and no Go CLI:** right for its few commands, but this homelab's rotation,
  backup and deploy logic needs tests.

## Consequences

- `just` comes from the dev shell, pinned (`nix/just.nix`).
- Two places to look for a command's logic: the recipe, then `lab` if the recipe calls it.

## What would change it

`lab`'s commands shrinking to glue, or a recipe growing decisions that need tests.

## Sources

- [`just`](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-08-just-design.md)
- Upstream's decision records (khuedoan/homelab)
