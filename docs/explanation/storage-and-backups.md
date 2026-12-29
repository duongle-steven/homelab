# Storage and backups

Where the volumes live, what protects their data, and what git rebuilds instead. The steps (listing, enabling,
pushing and restoring backups, recovering from the mirror) are in [Backup and restore](../how-to/operate/backup-and-restore.md).

## Volumes

Rook-Ceph (`system/rook-ceph`) keeps every volume on the nodes' own disks, two replicas each, so one disk or node lost
loses no data, and a pod can start on another node with its volume. A volume claim gets block storage by default
(`standard-rwo`); a shared file system (`standard-rwx`) exists for what needs several writers. Volumes are CSI volumes,
so they can be snapshotted. The sandbox uses csi-driver-host-path instead, which snapshots too, so its backups run as
production's do.
Why: [Rook-Ceph on the nodes' own disks](../reference/decisions/rook-ceph.md).

Forgejo's database runs on CloudNativePG: three PostgreSQL instances in production, so the cluster's forge survives
a node lost.
Why: [Forgejo on CloudNativePG](../reference/decisions/forgejo-on-cloudnative-pg.md).

## What a backup holds

Git rebuilds every resource of the cluster: Argo CD applies it all from the repository, and OpenTofu's state (with
OpenBao's unseal key) is already on R2, encrypted. What git cannot rebuild is the data in the volumes, so backups
hold volumes, never Kubernetes resources.

## Three layers

| Layer | Where | Covers | Does not cover |
|---|---|---|---|
| Ceph's replicas | the nodes' disks | power loss, a sudden shutdown, one disk or node lost | a deletion or corruption (copied to every replica) |
| Hourly local snapshots, kept 48 hours | Ceph, on the nodes | a deletion, corruption, a failed upgrade: back one hour | losing several nodes or Ceph itself, new hardware |
| Off-site copies, the newest 30 kept | R2 bucket `homelab-production-backup` | losing every node, new hardware | losing R2 or the state passphrase |

- **Switching the nodes off or losing power** only restarts the cluster that exists: nothing is restored.
- **Local snapshots** are `VolumeSnapshot`s taken by the CronJob `velero/snapshots`. Taking them and restoring from
  them needs no internet.
- **Off-site copies** are Velero's (`system/velero`): CSI snapshots moved into a Kopia repository (deduplicated,
  compressed, encrypted with a password from OpenTofu) on R2.

A restore is always a command, never automatic. Every new cluster starts with its backup location read-only and its
schedule paused, so a fresh install can never prune the backups it may need to restore from; a person enables backups
once the cluster is right.
Why: [Velero backs up volumes; restore is a command](../reference/decisions/velero-volume-backups.md).

## Which volumes

Every volume claim declares its group with the label `homelab/backup`, and a basic check fails a claim without one:

| Group | Volumes | Off-site |
|---|---|---|
| `daily` | OpenBao (its hourly raft snapshot, `openbao-snapshots`), Kanidm, Forgejo (`forgejo-data` and PostgreSQL `forgejo-db`), ntfy, Matrix (tuwunel's database), the football club's site (`football-club-db`) | every day at 02:00 |
| `manual` | Actual Budget, paperless, OpenCloud | only with `lab backup push <app>` |
| `none` | zot, Loki, everything else | never: rebuilt or downloaded again |

Both `daily` and `manual` get local snapshots. `manual` holds the large personal data, whose size against R2's free
tier a person checks before each push.

A database's volume is copied as it is: PostgreSQL and SQLite recover from a crash-consistent snapshot. Forgejo's two
volumes come from the same run, snapshotted one right after the other, so Forgejo may be a few seconds behind its
repositories after a restore, which its own doctor repairs.

## A copy the cluster cannot delete

The R2 token Velero holds is write-only, but whoever holds the Cloudflare account could still delete every backup.
So a second copy lives at another provider: `system/backup-mirror` copies the R2 bucket daily into a Backblaze B2
bucket under a 14-day compliance lock, with a key that cannot delete a version. A compromised cluster can hide a file
there, never remove it. R2's own lock is not used, because it breaks Kopia's repository.
Why: [A second, locked copy of the backups](../reference/decisions/locked-backup-mirror.md).
