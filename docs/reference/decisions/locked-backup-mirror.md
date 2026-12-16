# A second, locked copy of the backups at another provider

`system/backup-mirror` copies the R2 backup bucket daily into a Backblaze B2 bucket locked for 14 days, with a key that
cannot delete. Replaces: one off-site copy that a compromised cluster could delete.

## Context

A compromised cluster holds credentials that can write the backup bucket, so it could delete or overwrite every
backup. Locking R2's own bucket breaks Kopia, which rewrites its index.

## Decision

- rclone syncs R2 into B2 daily; the B2 bucket has a 14-day compliance lock and a lifecycle of about 45 days.
- The mirror's B2 key lacks `deleteFiles`: the cluster can hide a version but not delete it; recovery is
  `rclone copy` with `version_at`.
- OpenTofu creates the bucket, the lock, the lifecycle and both restricted keys (`infra/_modules/backup`).
- The B2 account carries no payment method, so it stays at the free tier's caps.

## Alternatives considered

- **R2's own bucket lock:** breaks Kopia's repository.
- **A local NAS copy:** the planned second local copy, not off-site.
- **No second copy:** one credential from losing every backup.

## Consequences

- Two providers to keep: an account with no payment method can hit its daily caps (a cap, not a ban).
- `BackupMirrorStale` and `BackupMirrorFailed` alert.

## What would change it

R2 locking that works with Kopia, or a backup tool whose repository can be locked.

## Sources

- [Backup mirror](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-03-backup-mirror-design.md)
