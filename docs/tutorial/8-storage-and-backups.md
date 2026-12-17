# 8. Storage and backups

## What this layer does

Where the volumes live, what protects their data, and what git rebuilds instead.

- **Volumes** are CSI volumes: Rook-Ceph on the nodes' own disks in production (two replicas each), the
  csi-driver-host-path in the sandbox. Both snapshot, so the sandbox's backups run as production's do.
- **Git rebuilds every resource**, so backups hold only the data in the volumes.
- **Three layers protect it:** Ceph's replicas (a disk or node lost), hourly local snapshots kept 48 hours (a deletion,
  a bad upgrade; the CronJob `velero/snapshots`), and a daily off-site copy by Velero (`system/velero`): CSI snapshots
  moved into an encrypted Kopia repository on R2, mirrored to a locked bucket.
- **Every claim says how it is backed up:** its label `homelab/backup` is `daily`, `manual` (off-site only by
  `lab backup push`) or `none`.
- **A restore is always a command** (`lab backup restore`), and a new cluster starts with backups paused and its
  location read-only, so a fresh install never prunes the backups it may need.

It needs chapter 4's secrets (Kopia's password and the bucket's credentials come through OpenBao) and protects what
every other chapter keeps.

## Where it lives

1. `system/csi-hostpath/templates/classes.yaml` (the sandbox) and `system/rook-ceph` (production): the StorageClass
   and the VolumeSnapshotClass.
2. `system/velero/templates/schedule.yaml` and `snapshots.yaml`: the daily backup and the hourly snapshots.
3. `scripts/check-backup-groups`: every claim's label, against the list it keeps.
4. `cli/` (`lab backup`): enable, push, list, restore.

## See it run

```sh
just dev --tests 'storage'
```

This chapter needs more than the core: the group `backup` and the apps whose volumes it backs up, `git` and `ntfy`,
with `metrics`; about 5.6Gi of the sandbox's 8Gi.

What a restore and a power cut look like are the specs `BackupRestore` (`test/e2e/backup_test.go`: it restores the
whole sandbox from a backup) and `NodePowerCut` (`test/e2e/node_restart_test.go`: it kills the node and checks the data
written before the cut). Both run alone, so they are named here rather than copied as commands:
`just dev --tests 'backup-restore'` runs the first.

## Check yourself

??? question "Why does Velero back up volumes only, and never Kubernetes resources?"

    Git already holds every resource, and Argo CD applies it all again; backing them up too would give two sources
    that can disagree. See [Velero backs up volumes](../reference/decisions/velero-volume-backups.md).

??? question "Why is the off-site copy mirrored to a second, locked bucket?"

    A cluster that is taken over could delete its own backups; the mirror's bucket is locked for 14 days and its key
    cannot delete, so a version stays recoverable. See
    [A second, locked copy of the backups](../reference/decisions/locked-backup-mirror.md).

??? question "Why Ceph on the nodes' own disks?"

    Volumes survive a node lost and a pod can move with its data, without a separate storage box. See
    [Rook-Ceph on the nodes' own disks](../reference/decisions/rook-ceph.md).

??? question "What happens when the power goes, with no UPS?"

    Every node stops at once; the BIOS powers each one back on (its last state) and the cluster recovers by itself,
    with nothing restored. See [No UPS: the cluster recovers by itself](../reference/decisions/power-without-ups.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/8-storage-and-backups/sandbox-3.sh"
```

## Next

[9. CI and delivery](9-ci-and-delivery.md): how our own apps are built, signed and released. The whole picture of this chapter is
[Storage and backups](../explanation/storage-and-backups.md); the steps are in
[Backup and restore](../how-to/operate/backup-and-restore.md).
