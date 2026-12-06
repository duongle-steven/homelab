# Workstation secrets from 1Password

Production's workstation secrets move from plain files that `.envrc` exports into every shell, to 1Password, read
only by the commands that deploy production. Moved forward from 12b-3c's preflight on 2026-12-05, before the first
production deploy *(user)*.

## Why

`.envrc` sourced `~/.config/homelab/state.env`, `tailscale.env` and `b2.env`. Every command run in the repository
therefore carried production's state passphrase, the tailnet's OAuth client and the B2 management key in its
environment: the dev shell's tools (a supply-chain compromise reads environment variables) and the AI assistant's
commands included. The passphrase decrypts the state that holds most of the homelab's keys (OpenBao's unseal key,
Cloudflare's tokens, R2's and B2's credentials, Kopia's password). Opening the public path does not change this
exposure: the Tunnel reaches the cluster, not the workstation. The exposure is the workstation's, and early use must
not start with it *(user, 2026-12-05)*.

## Decisions *(user, 2026-12-05)*

- **1Password.** It is read in WSL through the Windows CLI `op.exe` with the desktop app's integration, so Windows
  Hello unlocks it and no token sits on disk. The repository names only a reader command
  (`HOMELAB_SECRET_READER`, default `op.exe read`), so `pass` or another manager can replace it.
- **One mechanism for every value a person provides.** `~/.config/homelab/secrets.env` holds **references only**
  (`VAR=op://Homelab/<item>/<field>`): the state passphrase, Tailscale's OAuth client, B2's management key, Renovate's
  GitHub App key, the weather's city and Telegram's bot token and chat id.
  - Telegram moves onto this path too: OpenTofu's `infra/production/secrets` gives it to `platform/infra-secrets`,
    which pushes it to `monitoring-system/telegram`. Until now a person wrote it to OpenBao by hand, and a reinstall
    needed that again.
- **Passphrases split by environment.** The sandbox and the testbed get their own passphrase in
  `~/.config/homelab/local-state.env`. `.envrc` still loads that one: unattended sandbox runs must not wait on Windows
  Hello, and their state holds nothing of production's. Production's passphrase comes only from 1Password. Existing
  local states move to the new passphrase once, through `scripts/rotate-state-passphrase` or a fresh build.

## Design

- **`scripts/with-secrets <command>…`** reads `secrets.env`, skipping comments and blank lines. It resolves each
  reference with `$HOMELAB_SECRET_READER` and runs the command with those variables plus
  `HOMELAB_SECRETS=production`. A reference that does not resolve fails before the command runs. No value is ever
  printed.
- **Production units refuse to run without it.** `infra/root.hcl`'s passphrase hook fails for production unless
  `HOMELAB_SECRETS=production`. Without the guard, running Terragrunt by hand in a production unit would use the
  local passphrase: an existing state would fail to decrypt, and a new unit's state would be encrypted with the
  wrong key.
- **`infra/justfile`'s production paths run under `scripts/with-secrets`**: `deploy production` and the recipes
  that touch production's state. `just dev` and `just testbed` do not.
- **Renovate's key.** `HOMELAB_GITHUB_APP_KEY` now holds the PEM itself, read from a 1Password document. A path is
  still accepted for the key's first giving.
- **`.envrc` sources only `local-state.env`.** `state.env`, `tailscale.env` and `b2.env` are deleted once a
  production plan has run through the new path.
- **Docs:**
  - `docs/installation/production/external-resources.md`: the items to create, `secrets.env`, and `op.exe`'s
    integration;
  - the Glance, Renovate and alerts guides;
  - the rotation catalog's steps for the moved values.

## Proof

- Offline tests:
  - `scripts/with-secrets` against a stub reader: values pass to the command, comments are skipped, an unresolved
    reference fails, nothing is printed;
  - the production guard in `infra/root.hcl` (Terragrunt in a production unit without `HOMELAB_SECRETS` fails);
  - `.envrc` sources no production file.
- A production `plan` through `just` with the user's real 1Password items, before the first apply.
