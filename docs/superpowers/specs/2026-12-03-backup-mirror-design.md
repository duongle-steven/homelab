# Backup mirror to Backblaze B2 (threat model G9)

## Intent and why

The R2 token Velero holds is write-only, so a compromised cluster cannot read or delete old backups through it
(`infra/_modules/backup`: the token carries only "Workers R2 Storage Bucket Item Write"). Two holes remain, both in
threat model G9 (`docs/superpowers/specs/2026-11-14-threat-model-design.md`):

- Whoever holds the Cloudflare account (G6) can delete every backup — one account, one basket.
- R2's object lock is not used, so even an account-level mistake is unrecoverable.

G9 closes this with a **second copy, on a different provider, that nothing in the cluster and nobody holding the
Cloudflare account can delete**: a daily mirror of the R2 backup bucket into a Backblaze B2 bucket under a compliance
Object Lock, written by a key that cannot remove file versions. An attacker who takes the cluster or the Cloudflare
account can wipe R2; the B2 copy survives, and a point-in-time version from before the wipe is restored.

This is 12b-3a's last step, before 12b-3b's deploys. It is the interim off-Cloudflare copy; the in-house copy (a NAS,
3-2-1) is a real-production idea (CLAUDE.md Ideas), not this step.

## Why B2, and why this shape (the history)

An earlier plan was an **R2 second bucket** with a lifecycle by age. Rejected *(user, 2026-12-03)*: a lifecycle deletes
the old base packs Kopia still references, and `rclone copy` cannot restore them after the source is wiped; the Kopia
"generations" fix costs about 4x the repository, too much. A lock on the Kopia repository *itself* also breaks Kopia —
measured on a throwaway R2 bucket (`[[r2-lock-spike]]`, 2026-11-29): a whole-bucket lock fails every snapshot's session
marker delete, and even a 14-day lock on `p`/`q`/`kopia.repository` fails Velero's maintenance Job daily (short-pack
compaction deletes packs 0–12 days old). So **the Kopia repository on R2 stays unlocked and unchanged**; the lock lives
only on the separate mirror.

Chosen: **Backblaze B2 as a second provider.** Provider `Backblaze/b2` v0.15.0 gained `file_lock_configuration`
(2026-12-02). A real-B2 spike passed (2026-12-03, `scratchpad/b2spike/spike-b2.sh`): with a restricted key an attacker
could hide files but `b2_delete_file_version` was refused; a version lock refused a delete (WORM); an `rclone copy
version_at=<T>` recovery gave a Kopia repository that verified 100% and restored identically.

## The mechanism (decided)

A daily in-cluster CronJob runs **`rclone sync` R2 → B2** (not `rclone copy --immutable`). This is the correction of
the threat model's wording, which said "copy --immutable"; `sync` is strictly better and is what the spike validated:

- `rclone sync` reflects R2's current state onto B2: a new blob is uploaded; a blob that has **left** R2 (Kopia
  maintenance compacted it away) is **hidden** on B2. On B2, hiding (`b2_hide_file`) needs only `writeFiles`, not
  `deleteFiles` — so the restricted key can hide, which just adds a delete marker; the prior versions stay.
- The B2 **lifecycle** (`daysFromHidingToDeleting ≈ 45`) deletes a version only some weeks *after* it was hidden, which
  bounds the bucket's size while keeping every blob that is still live on R2 (a live blob is never hidden). This is why
  `copy --immutable` was rejected: add-only would both grow without bound and, with a `daysFromUploadingToHiding` cap,
  delete cold base blobs that are still referenced.
- The mirror key has **`listBuckets`, `listFiles`, `readFiles`, `writeFiles` and no `deleteFiles`**, so a compromised
  cluster can hide files (they look deleted) but **cannot remove any version**.
- A **compliance Object Lock, default retention 14 days**, means that within the window even a version delete — by the
  account, in any mode — is refused. Compliance mode (unlike R2's, which an admin can lift) cannot be shortened or
  removed before a version's retention expires.

**Protection window after an attack ≈ max(lock 14 days, lifecycle ~45 days):** a version hidden or "deleted" by an
attacker is still present, and `rclone copy "b2,version_at='<T before the attack>':<bucket>"` reconstructs the bucket as
it was, from which Kopia (or Velero's data mover) verifies and restores.

The whole bucket is mirrored — both Velero's metadata (`backups/`, `restores/`, …) and the Kopia/data-mover
repository — so a restore from B2 alone has everything it needs.

## B2 account and cost ceiling (decided: free, no payment method)

The mirror runs against a **B2 account with no payment method** *(user, 2026-12-03, option A)*. B2's Caps & Alerts are
per-account, set in USD/day; an account with no card has them **hard-locked at the free tier and cannot raise them**, so
a charge or a runaway is structurally impossible. This directly answers the operator's concern that hammering B2 could
cause a ban: `403 transaction_cap_exceeded` is a **daily cap that resets at 00:00 UTC, never an account ban** — the
worst case is that a day's mirror fails and the next day's succeeds.

The mirror fits the free tier with room to spare: the daily `rclone sync` reads R2 and writes B2, so uploads are B2
Class A (free), listings are a handful of Class C calls per run (far below the free 2,500/day), and there is **no B2
egress on a normal day** (egress happens only during a restore drill, under the free allowance). The free **10 GB
storage ceiling** is the one real limit; an early-use backup set is well under it. Because the mirror is a *secondary*
copy (R2 stays primary; the NAS is the in-house copy later), a day the ceiling is hit — the sync fails — is
low-severity and is caught by the staleness alert; the operator then decides whether to add a card (option B, deferred).

## Goals

- A second, off-Cloudflare copy of the production backups that a compromised cluster or a Cloudflare-account takeover
  **cannot delete**, recoverable to a point in time before an attack.
- The B2 bucket, its lock, its lifecycle and the restricted key created by OpenTofu in `infra/production/backup`, in the
  repository's existing pattern; their credentials reach the cluster through OpenBao, never git.
- A daily in-cluster mirror job, default-deny egress opened only for it, with an alert when it goes stale or fails.
- A recovery runbook, proven by the manual spike (B2 is external; there is no automated cluster test for it).

## Non-goals

- **No lock or change on the R2 Kopia repository** (it breaks Kopia; measured). R2's write-only token and Kopia's
  maintenance are untouched.
- **No sandbox or e2e test against B2** (external, and the free account is a shared human resource): the sandbox keeps
  its in-cluster S3 (versitygw) for Velero, and G9 is verified by the documented manual spike. Offline render/validate
  tests only.
- **No second R2 bucket, no Kopia generations, no R2 object lock** (the rejected approaches above).
- **No payment method on the B2 account** (option B, a carded account with dollar caps, is deferred until the backup set
  approaches 10 GB).
- Not the in-house copy (the NAS) — that is a real-production idea.

## Anti-goals

- The mirror must **never** be able to delete or overwrite the B2 copy, even with the cluster fully compromised: the key
  has no `deleteFiles` and the lock is compliance mode. A design that relied on the job "cleaning up" old versions would
  defeat the purpose.
- The mirror's R2-read capability must **not** weaken Velero's write-only property for the rest of the cluster (see the
  namespace decision).

## Constraints

- Latest stable of each tool/provider, pinned, with a version comment (repository rule): `Backblaze/b2` (v0.15.0 at
  writing; verify newest at implementation), and an `rclone` image pinned by digest or version for the CronJob.
- The B2 management credential is a long-lived **workstation** secret (`~/.config/homelab/b2.env`, loaded by `.envrc`,
  chmod 600), read by the `b2` provider at `just infra deploy production`, like `cloudflare.env` / `tailscale.env`; it
  is **never** in the cluster or git. Only the restricted mirror key reaches the cluster.
- `scripts/ci-check infra` (`tofu validate`) must pass with **no** B2 credentials present, as the `cloudflare` provider
  already validates with no token.
- Every PVC label, every secret's rotation-catalog entry, egress wiring and mesh policy that the repository's rules
  require for a new component (`CLAUDE.md`'s Rules).

## Approach (chosen), and what is decided

### OpenTofu — `infra/_modules/backup` (+ `infra/production/backup`)

Extend the existing module (today: the R2 bucket, its write-only token, Kopia's password). Add:

- A `b2_bucket` (name `${resource_prefix}-backup-mirror`) with `file_lock_configuration` (compliance, default retention
  14 days) and a `lifecycle_rules` entry (`daysFromHidingToDeleting ≈ 45`; the exact numbers and whether a
  `daysFromUploadingToHiding` safety cap is also wanted are the plan's). `prevent_destroy`, like the R2 bucket.
- A `b2_application_key` scoped to that bucket with `listBuckets, listFiles, readFiles, writeFiles` and **no**
  `deleteFiles` (the restricted mirror key).
- A **second Cloudflare R2 token**, read-only on the backup bucket (permission group "Workers R2 Storage Bucket Item
  Read" — the builder confirms it also grants list+get as rclone's source needs).
- The restricted B2 key and the R2 read token added to the module's `output "secrets"` (new OpenBao paths under a
  `backup-mirror/...` prefix), which `infra/production/secrets` already merges into `infra-secrets` → OpenBao.
- The `b2` provider added to `versions.tf` (`provider "b2" {}` reads `B2_APPLICATION_KEY_ID`/`B2_APPLICATION_KEY` from
  the environment).

### Cluster — a dedicated `system/backup-mirror` component (decided; not inside `system/velero`)

A new component, **not** a CronJob added to `system/velero`. Reason (the anti-goal): the mirror pod must hold both the
R2 **read** token and the B2 **write** key at once (it streams R2 → B2). Putting those in the `velero` namespace would
let a `velero`-namespace compromise *read* every backup, undoing the write-only property that is the whole point of the
R2 side. A dedicated namespace **contains** the "can read all backups" capability to one small component; `velero` stays
write-only. The threat model already accepts that the mirror job itself can read R2 ("a foothold in the cluster already
holds its live data") — this keeps that acceptance as narrow as possible.

The component (modelled on `system/public-scan` and `system/velero`):

- A daily `CronJob` running a pinned `rclone` image, the sync command in a `ConfigMap` script, reading its R2 and B2
  credentials from `ExternalSecret`s (OpenBao `SecretStore` `openbao`). Scheduled **after** Velero's daily off-site copy
  so it mirrors the freshest backup (no hard dependency; the staleness alert covers a missed or early run).
- `system/egress/values.yaml`: `backup-mirror: [{port: 443}]` (R2 and B2 over HTTPS). Mesh policy as the rules require
  (the pod is a Job; `scripts/check-mesh-policies`).
- A `PrometheusRule`: `BackupMirrorStale` (no successful mirror Job within ~Nh) and `BackupMirrorFailed` (the last Job
  failed), analogous to Velero's `VeleroNoRecentBackup`; the metric source (kube-state-metrics Job/CronJob completion
  time, or a textfile/Pushgateway success stamp) is the plan's. Alerts reach ntfy and Telegram like the rest.
- Production only: like Velero's real off-site path, the sandbox does not run it (its backups stay on in-cluster S3).
  The component renders in CI but deploys nothing to the sandbox (a `values-dev.yaml`/exclusion, the plan's choice).

### Rotation catalog (`cli/internal/rotate/catalog.yaml`)

- The restricted **B2 mirror key** and the **R2 read token**: OpenTofu-rotated entries (re-created by a provider
  rotation), class by their reader (the mirror CronJob; a restart, class 1 — nobody notices a mirror run deferred).
- The B2 **management key** (`~/.config/homelab/b2.env`): a workstation/manual credential like the Cloudflare API token
  — `just infra deploy production` names it when due; the CronJob never holds it. (The builder confirms whether the
  existing catalog lists the provider credentials or only the repository-created secrets, and matches that.)

### Docs

- A recovery runbook in `docs/how-to-guides/backup-and-restore.md` (or a sibling): the `version_at` restore of the B2
  bucket into a scratch location, then Kopia/Velero verify and restore; and the operator steps for the free B2 account
  (create the account cardless, the management key in `b2.env`).
- `docs/how-to-guides/` reference of the new component where the other `system/*` scheduled jobs are documented.
- CLAUDE.md: mark G9 done in the roadmap and fix the threat model's "copy --immutable" wording to "sync" with the lock +
  lifecycle + no-`deleteFiles` reasoning. Threat model spec G9 updated likewise.

## What is left to the builder

- The exact B2 lifecycle numbers (`daysFromHidingToDeleting`, and whether a `daysFromUploadingToHiding` safety cap is
  wanted) and the pinned `Backblaze/b2` and `rclone` versions.
- The exact Cloudflare R2 read permission group(s) rclone's source needs (list + get), confirmed against the provider.
- The CronJob schedule time (after Velero's off-site copy) and the staleness alert's threshold and metric source.
- Whether the component renders-but-skips in the sandbox via `values-dev.yaml` or an ApplicationSet exclusion.
- The precise OpenBao paths and `ExternalSecret`/rclone-config wiring, and the rotation-catalog class/readers for the
  two cluster secrets.
- That `tofu validate` passes with no B2 credentials, and that `scripts/ci-check` (`infra`, `mesh`, `env-config`,
  `rotation-catalog`, `secret-stores`, `render`, `docs`) all pass.

## Operator prerequisites (outside this repo)

- A B2 account **with no payment method**; a management application key in `~/.config/homelab/b2.env` (chmod 600) with
  the capabilities to create buckets, keys, lifecycle and retention.
- The spike bucket (`homelab-spike-mirror-*`) and its temp key are thrown away after the spike (`tofu destroy` from the
  scratchpad once the 1-day lock lifts, or the B2 console; then delete the temp key).

## Verification (manual, no cluster test)

Re-run the spike's shape against the real production-shaped setup once implemented: a `version_at` recovery after a
simulated wipe, a refused `b2_delete_file_version` with the restricted key, and a Kopia verify + restore of the
recovered bucket. Record it in the runbook, as the detection/supply-chain steps record their manual proofs.
