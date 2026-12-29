# Backup and restore

Git rebuilds every resource of the cluster: Argo CD applies it all from the repository, and OpenTofu's state (with
OpenBao's unseal key) is already on R2, encrypted. What git cannot rebuild is the data in the volumes, and that is
what backups hold, never Kubernetes resources.

The three layers (Ceph's replicas, hourly local snapshots, off-site copies) and which volumes each covers:
[Storage and backups](../../explanation/storage-and-backups.md#three-layers).

## Adding a volume

Every volume claim declares its group (`daily`, `manual` or `none`) with the label `homelab/backup`; what
each group means: [Storage and backups](../../explanation/storage-and-backups.md#which-volumes). To add a volume:

1. Label its claim (in an app file `persistence.<name>.labels`, or the chart's PVC labels).
2. Add it to `EXPECTED` in `scripts/check-backup-groups` (claims it does not name must be `none`).

## lab backup

Every command takes `--env production` (the default) or `--env sandbox`.

```sh
lab backup list                    # the off-site copies, newest first, and whether backups are on
lab backup enable                  # writable location, schedules on (asks first)
lab backup disable                 # read-only, schedules paused
lab backup push paperless          # one app off-site now: prints its size against R2's free tier, asks first
lab backup restore forgejo         # one app from its newest local snapshot (--at <RFC 3339>, --from offsite)
lab backup restore                 # the whole cluster after a fresh install (see below)
```

Without a terminal, `enable`, `push` and `restore` refuse unless given `--yes`.

### Read-only until enabled

Every new cluster starts with the location `ReadOnly` and the schedule paused: git declares both, and Argo CD
ignores the two fields afterwards. Velero then writes and deletes nothing, so a new cluster can never replace or prune
the backups it may need to restore from.

- **A brand-new homelab:** run `lab backup enable` once after the first deploy.
- **After a restore:** run it once the restored data was checked.
- **Retention by count:** the CronJob `velero/prune` keeps the newest 30 completed copies of the schedule and of each
  app. It runs only while the location is writable. Velero's own expiry is ten years, so a cluster that was down for
  months loses nothing.
- **A copy cut short** (a power cut while its data movers copied) ends `Failed`, and prune deletes it once a newer copy
  of its group completed. Velero may leave a `VolumeSnapshot` it made for that copy (labelled
  `velero.io/backup-name`): prune deletes every such snapshot whose backup no longer exists, in either mode, since no
  restore can need it.
- **The alert `VeleroNoRecentBackup`** (through ntfy) fires when no daily copy succeeded for 26 hours. That includes
  a cluster never enabled.

## Check the space on R2

R2's free tier is 10 GB-month, account-wide (the state bucket uses a few MB). `lab backup push` prints the app's
volumes and the bucket's current size against it before it uploads. Kopia deduplicates, so keeping 30 copies costs
little more than one copy plus what changed. Beyond 10 GB, R2 charges about $0.015 per GB-month.

## Restore one app

From the newest local snapshot, back one hour at most (no internet needed):

```sh
lab backup restore forgejo                                   # newest snapshot
lab backup restore forgejo --at 2026-10-22T14:00:00+07:00   # newest at or before that time
lab backup restore forgejo --from offsite                    # the newest off-site copy holding it (--backup <name>)
```

`lab` does the following:

1. Pauses Argo CD's automated sync of the app.
2. Stops its workloads and waits for the pods on its claims and its StatefulSets' pods to go. CloudNativePG clusters are
   hibernated with their reconciliation paused, and kaniop's Kanidm is stopped through its replicas.
3. Replaces the claims, giving back the owner references Velero drops. Of a CloudNativePG cluster with several
   instances it restores only the primary's; the replicas' claims are deleted, and CloudNativePG copies the restored
   primary into new ones. Each volume is backed up at its own moment, so a restored replica could never follow its
   primary again.
4. Starts the app again.
5. Resumes the sync, waits until the primary streams to every replica, restarts the pods of an app Argo Rollouts
   releases (they were never stopped, and no release starts), then waits for Argo CD to report the app Synced and
   Healthy.

If the replicas do not stream (step 5), the app already runs on the restored data: do not restore again, copy the
replica ([below](#a-database-replica-that-does-not-follow-forgejodatabasereplicanotstreaming)). A `WARNING` that a
backup took the database from a replica means the data may be older than the backup: check it before going on.

If an earlier step fails, the app stays paused and stopped, and the error says so. Fix the cause and run the same command again.
What the restore stopped is kept in ConfigMap `argocd/homelab-restore-<app>`, so the next run puts everything back. If you
put the app back by hand instead, delete that ConfigMap, or a later restore reads it.

A volume restored from a local snapshot stays a clone of it in Ceph. Each such restore of the same volume makes the chain
two images longer, and at the sixth ceph-csi flattens part of it at the next hourly snapshot, which can corrupt a
running volume ([ceph-csi #6839](https://github.com/ceph/ceph-csi/issues/6839); the limits and their reason are in
`system/rook-ceph/values.yaml`). `--from offsite` makes a volume that is no clone: use it for a volume already restored
five times.

After restoring Forgejo, run `kubectl -n forgejo exec deploy/forgejo -- forgejo doctor check --all --fix`: its two
volumes' snapshots may be a few seconds apart.

After restoring Kanidm, `lab` deletes the Secrets kaniop writes only once (`kanidm-admin-passwords` and every
`*-kanidm-oauth2-credentials`), so kaniop writes them again from the restored data, and it restarts their readers.

## A database replica that does not follow (`ForgejoDatabaseReplicaNotStreaming`)

Forgejo's PostgreSQL (`forgejo-db`) has one primary and two replicas. CloudNativePG can report all three healthy while a
replica stands still: it then holds old data, and the primary keeps the WAL it still needs (at most 4 GB,
`max_slot_wal_keep_size`). Ask the primary, not the Cluster's status:

```sh
kubectl -n forgejo get cluster forgejo-db   # PRIMARY
kubectl -n forgejo exec <primary> -c postgres -- psql -c 'select application_name, state, replay_lsn from pg_stat_replication'
```

Every replica must be listed as `streaming`. Until then, do not drain or restart the primary's node: a failover could
choose a replica with old data. If one is missing and does not come back by itself, check that a recent snapshot of the
primary exists (`kubectl -n forgejo get volumesnapshots`), then delete the replica's claim and pod, never the
primary's, and wait until it streams before the next one; CloudNativePG copies the primary into a new one (production's took under a minute):

```sh
kubectl -n forgejo delete pvc/<replica> pod/<replica>
```

## A damaged database (`DatabaseCorrupted`)

An app's log says its database reads damaged data (SQLite's, RocksDB's or PostgreSQL's own message). The app may keep
running until its next restart, and the hourly snapshots now copy the damage: the good ones go after 48 hours. The alert
resolves an hour after the last message, which does not mean the data is sound again. A pod of `rook-ceph` is Ceph
itself, not an app: start from `ceph status` there, not from these steps. A database on CloudNativePG (`forgejo-db`):
[the next section](#a-damaged-postgresql-instance).

1. Keep what there is. Stop the hourly job, which takes the snapshots and deletes the old ones, for every app:
   `kubectl -n velero patch cronjob snapshots -p '{"spec":{"suspend":true}}'`. Take a `VolumeSnapshot` of the volume as
   it is (class `ceph-block`). Do not restart the app yet: its memory may still hold what the disk lost.
2. Find out whether the volume or only its reading is wrong: restore that snapshot into a new claim, mount it in a pod
   on another node and check it there (SQLite: `pragma integrity_check`; RocksDB: `sst_dump --command=verify`).
3. If it is sound, the volume has to be mapped anew. The app has gone on writing since that snapshot, so check once
   more: pause its Argo CD Application's auto-sync, scale the app to 0, take another snapshot and check that one. If it
   is sound too, `kubectl cordon` the node the app ran on, turn auto-sync on again (the app starts on another node), then
   `kubectl uncordon`.
4. If the volume is damaged, check older hourly snapshots the same way, newest first, until one is sound: every claim of
   the app, from the same hour. Then `lab backup restore <app> --at <time>`, with a time two minutes after the
   `creationTimestamp` of that hour's snapshots (`kubectl -n <app> get volumesnapshots`; the hour in their names is not
   enough): `lab` takes each claim's newest snapshot at or before it. If none is sound, `--from offsite` with a
   `--backup` made before the damage; one made after it holds it too.
5. Start the hourly job again (`"suspend":false`), and check the app's data.

### A damaged PostgreSQL instance

Do not start with `lab backup restore`: it takes the whole database back in time and copies the replicas anew, while the
other instances may be sound. Suspend the hourly job as above, then see which instance logs the error (the alert names
its pod) and which one is the primary (`kubectl -n forgejo get cluster forgejo-db`).

- **A replica:** delete its claim and pod, as in
  [the section on replicas](#a-database-replica-that-does-not-follow-forgejodatabasereplicanotstreaming); it is copied
  from the primary.
- **The primary:** check that a replica is `streaming` and reads all its data:
  `kubectl -n forgejo exec <replica> -c postgres -- pg_dumpall -f /dev/null`. If it does, make it the primary
  (`nix shell nixpkgs#kubectl-cnpg -c kubectl-cnpg promote forgejo-db <replica> -n forgejo`), then delete the old
  primary's claim and pod.
- **Every instance:** restore, as in step 4 above.

## Restore the whole cluster (new hardware, every node lost)

1. Keep the state passphrase (1Password's `state-passphrase`). Without it, OpenTofu's state on R2 cannot be read, and
   with it OpenBao's unseal key, the Kopia password and the R2 credentials.
2. Build the nodes and run `just infra deploy production`, as for a first install. Argo CD builds everything from git.
   Velero starts read-only and paused, so it syncs the backup list from R2 and touches nothing.
3. Check what is there: `lab backup list`.
4. Run `lab backup restore`. It takes the newest scheduled copy that completed before this cluster was created (or
   `--backup <name>`). It restores OpenBao first, from its raft snapshot, then every app with a daily volume, then each
   manual app from its newest push. Finally it refreshes every ExternalSecret and restarts every reader, the
   monitoring first: a release Argo Rollouts starts for a restarted app is aborted while Prometheus does not answer.
5. Run `just infra deploy production` again. The restored Forgejo holds `ops/homelab` as it was at the backup, so Argo CD
   would otherwise run that older commit; this pushes `master` again. It also brings the restored OpenBao's policies
   and roles, those of the backup's day, back in step with git ([Secrets](secrets.md#in-step-with-git)).
6. Check the data:
   - sign in through Kanidm (passwords and passkeys come back);
   - open Forgejo's repositories and issues; if a repository looks behind, run
     `kubectl -n forgejo exec deploy/forgejo -- forgejo doctor check --all --fix`;
   - check that the other apps have their data; a manual app comes from its own newest push, another moment than
     OpenBao's snapshot, so if one of its secrets was rotated between the two its volume holds the old value: rotate
     it again (`lab secrets rotate <name>`, `lab secrets list` shows the dates);
   - confirm every Argo CD Application is Synced and Healthy;
   - register again in Backstage the repositories its template made (its database is not backed up:
     [Backstage](backstage.md)).
7. Run `lab backup enable`. Daily copies start again, and the prune job keeps the newest 30.

## Off-site mirror to Backblaze B2 (threat model G9)

The R2 token Velero holds is write-only, but whoever holds the Cloudflare account could still delete every backup, and
R2's object lock is not used. `system/backup-mirror` copies the R2 backup bucket, once a day (`rclone sync`), into a
Backblaze B2 bucket under a 14-day compliance Object Lock, written by a key that can list, read, write and hide but
**not delete a version** (no `deleteFiles`). A blob gone from R2 is hidden on B2, and the bucket lifecycle prunes a
hidden version after about 45 days — so the bucket stays bounded while every live blob is kept. Neither a compromised
cluster nor a Cloudflare-account takeover can remove the copy: within the window (about `max(lock 14 days, lifecycle
45 days)`) every version is still there.

The B2 account has **no payment method**, so its caps are hard-locked at the free tier: a runaway cannot incur a
charge, and `403 transaction_cap_exceeded` is a daily cap that resets at 00:00 UTC, never an account ban. The free
10 GB ceiling is the only limit; `BackupMirrorStale` fires if a day's mirror has not succeeded, `BackupMirrorFailed`
if the last run failed. Set the account and its management key up as
[External resources](../install/production/external-resources.md#backblaze-b2) describes.

### Recover from the mirror

Use this when R2's backups were deleted or corrupted (an attack, a mistake). Configure an rclone `b2` remote with a key
that can list and read the mirror bucket, and pick a time `T` just before the loss. The restricted mirror key can: it
is the `[b2]` section of `backup-mirror/rclone` in the output `secrets` of `infra/production/backup`
(`scripts/with-secrets terragrunt output -json secrets` there), beside Kopia's password (`velero/encryption`). The
management key in 1Password's `b2-management` cannot: it lists the buckets, and reading their files is refused (401).
Keep both values in files only you can read, and delete them afterwards.

1. Reconstruct the bucket as it was at `T` into a scratch location (an empty bucket or local disk), reading every
   version present then — the hidden/deleted markers an attacker left are seen through:

    ```sh
    rclone copy "b2,version_at='2026-12-03T08:00:00Z':homelab-production-backup-mirror" ./restored
    ```

2. Put `./restored` where Velero reads (upload it to the R2 backup bucket, or point a read-only Velero
   `BackupStorageLocation` at it), then run `lab backup restore` as in the whole-cluster restore above. The spike proved
   a `version_at` copy verifies 100% (`kopia snapshot verify`) and restores identically.

To check the copy before restoring it, verify each namespace's Kopia repository under `./restored/kopia/<namespace>`
on the workstation (rclone and kopia from nixpkgs). Kopia's `filesystem` backend does not read an object store's flat
layout as is (it reports "repository not initialized"): give it hard links with the `.f` suffix and a `.shards` file
that turns sharding off, then connect read-only:

```sh
mkdir -p fs/forgejo
for f in restored/kopia/forgejo/*; do ln "$f" "fs/forgejo/$(basename "$f").f"; done
echo '{"default":[]}' > fs/forgejo/.shards
kopia repository connect filesystem --path "$PWD/fs/forgejo" --readonly   # asks for Kopia's password
kopia snapshot list --all
kopia snapshot verify --verify-files-percent=100
```

## The sandbox

The sandbox runs the same path:
- csi-driver-host-path gives it CSI snapshots (`system/csi-hostpath`, its default StorageClass);
- an S3 server in namespace `velero` (versitygw) stands in for R2;
- `TestBackupRestore` backs up, loses a repository, its issue and an OpenBao key, and restores them, the whole
  cluster and then Forgejo alone.
