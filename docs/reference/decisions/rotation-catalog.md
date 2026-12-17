# Every secret in a catalog, rotated by its own official method

`cli/internal/rotate/catalog.yaml` lists every secret the repository makes, and `lab secrets rotate` replaces any of
them by its provider's method; a daily CronJob rotates those with a period. Replaces: secrets that were never rotated.

## Context

Secrets leak (a log, a screenshot, a laptop), and a leak is cheap to fix only if replacing a secret is routine. Each
secret is replaced differently: an API call to Forgejo, a new GitHub App key, a regenerated password, an OpenTofu
`-replace`. Without a list, nobody knows what exists, where it is read, or who must restart.

## Decision

- Each entry names where the secret lives, its readers, its method, its class (1: nobody notices or it retries; 2: a
  person retries), its period and its environments. `lab secrets check` (a basic check) fails on a secret the
  repository makes without an entry.
- `lab secrets rotate <name>|--all` uses an overlap where the other side accepts two values, otherwise restarts the
  readers; it is resumable (each phase recorded in OpenBao) and runs one at a time per secret (a Lease), behind a
  recent off-site backup.
- `platform/secrets-rotation` runs daily at 03:00 on lab's signed image and rotates the entries whose period passed;
  manual and workstation entries (OpenTofu's, Forgejo's deploy tokens) are named by `just infra deploy production`
  when due.
- A few are never rotated, with the reason in the catalog: OpenBao's unseal key, the nodes' WireGuard key, Kopia's
  password.

## Alternatives considered

- **Rotation by hand from a runbook:** skipped under pressure, and nothing checks it was done.
- **Short-lived credentials everywhere:** the best end state, used where the provider offers it (R2's state
  credentials, Renovate's GitHub token); most of the apps here only take static secrets.

## Consequences

- A suspected leak is `lab secrets rotate <name>`; `SecretRotationFailed` and `SecretRotationOverdue` alert.
- A new secret is a catalog entry in the same change, or the basic checks fail.
- Class 2 rotations wait for no running CI step.

## What would change it

Workload identity replacing static secrets (zot's CI tokens are planned to go that way).

## Sources

- [Secrets rotation](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-24-secrets-rotation-design.md)
