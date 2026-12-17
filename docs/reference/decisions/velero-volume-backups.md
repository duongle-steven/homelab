# Velero backs up volumes; restore is a command; a new cluster starts read-only

A CronJob takes hourly local snapshots, kept 48 hours, of every volume labelled `daily` or `manual`, and Velero copies
those labelled `daily` off-site to R2 every day; resources are not backed up, since git rebuilds them. Replaces: VolSync.

## Context

Apps' data must survive the loss of the whole cluster, and a new app must be covered without its own backup setup.
VolSync's Restic needed replication resources and credentials per volume, and its restore was not declarative. A
freshly rebuilt cluster must not prune the last good backup with an empty one.

## Decision

- Every PersistentVolumeClaim carries `homelab/backup`: `daily`, `manual` (off-site only by `lab backup push`)
  or `none`; `scripts/check-backup-groups` checks each.
- Velero's CSI data mover copies snapshots to R2 with Kopia; copies are kept by count.
- Restores run only by `lab backup restore`; every new cluster is read-only for backups until `lab backup enable`.
- OpenBao is backed up as a raft snapshot; Forgejo's data and its database come from the same run.

## Alternatives considered

- **VolSync:** per-volume resources and credentials, and an imperative restore.
- **Velero backing up resources too** (upstream's way): git and the bootstrap already rebuild them; restored resources
  could fight Argo CD.
- **Each app's own export:** a different tool per app.

## Consequences

- A new app is backed up by its label.
- Velero has broad permissions (its own ClusterRole, narrowed from cluster-admin).
- A volume's snapshot is crash-consistent, not an application dump; Forgejo's data and its database are snapshotted in
  the same run.

## What would change it

A NAS as a second, faster local copy (a second location), or apps whose data is not on volumes.

## Sources

- [Backups](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-22-backups-design.md)
- Upstream's decision records (khuedoan/homelab)
