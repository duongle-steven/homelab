# Backup mirror to Backblaze B2 (threat model G9) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A daily in-cluster job that mirrors the R2 backup bucket into a Backblaze B2 bucket under a compliance Object Lock, written by a key that cannot remove file versions, so neither a compromised cluster nor a Cloudflare-account takeover can delete the backups, and a point-in-time copy from before an attack can be restored.

**Architecture:** OpenTofu (`infra/_modules/backup`) gains the B2 bucket (compliance lock 14d, lifecycle), a restricted B2 key (no `deleteFiles`) and a read-only R2 token, all emitted through the existing `output "secrets"` into OpenBao. A new, production-only component `system/backup-mirror` runs an `rclone sync` CronJob reading R2 / writing B2, with its own egress, mesh policy and staleness/failure alerts, isolated in its own namespace so Velero's namespace stays write-only.

**Tech Stack:** OpenTofu (`Backblaze/b2`, `cloudflare` providers), Helm (a `system/*` wrapper chart), `rclone`, Kubernetes CronJob/ExternalSecret/PrometheusRule, Go offline tests (testify + `test/internal/render`), `tofu test` with mock providers.

**Spec:** `docs/superpowers/specs/2026-12-03-backup-mirror-design.md`

## Global Constraints

- Latest stable of each tool/provider, pinned, with a version comment next to the pin (repository rule): `Backblaze/b2` (v0.15.0 at writing — verify newest at implementation), and the `rclone` container image pinned by exact version or digest.
- The B2 **management** credential is a workstation-only secret (`~/.config/homelab/b2.env`, chmod 600, loaded by `.envrc`), read by the `b2` provider; it is NEVER in the cluster or git. Only the restricted mirror key and the R2 read token reach the cluster, through OpenBao.
- `scripts/ci-check infra` (`HOMELAB_CLOUDFLARE_OFFLINE=1 terragrunt hcl validate`, `tofu fmt -check`) must pass with NO B2 credentials present, exactly as the `cloudflare` provider validates with no token.
- `system/backup-mirror` is production-only: it renders in CI but deploys nothing to the sandbox (excluded in the root ApplicationSet's dev branch, like `system/public-scan`). It has no PVC, no sandbox deployment and no e2e spec; G9 is verified by the manual spike, not a cluster test.
- The repository's component rules apply: an egress entry, mesh policies (`scripts/check-mesh-policies`), SecretStore wiring (`scripts/check-secret-stores`), a rotation-catalog entry per secret (`lab secrets check`), and `scripts/check-env-config` for the egress table.

## Shared interface — OpenBao path and rclone config (used by Tasks 1, 2, 3)

- Tofu writes one OpenBao secret **`backup-mirror/rclone`**, key **`rclone.conf`**, a complete rclone config holding two remotes:
  - `[r2]` — `type = s3`, `provider = Cloudflare`, the **read-only** R2 token (`access_key_id`, `secret_access_key = sha256(token.value)` as `velero/repository` already does), `endpoint = https://<account_id>.r2.cloudflarestorage.com`.
  - `[b2]` — `type = b2`, `account = <restricted key id>`, `key = <restricted key>`.
- The source bucket is the existing R2 `${resource_prefix}-backup`; the destination is the B2 `${resource_prefix}-backup-mirror` (production `resource_prefix = homelab-production`). The sync command is `rclone sync r2:${resource_prefix}-backup b2:${resource_prefix}-backup-mirror --checksum --fast-list`.
- The cluster reads `backup-mirror/rclone` via one `ExternalSecret` into Secret `backup-mirror-rclone` (key `rclone.conf`), mounted read-only into the CronJob.

## Review Focus

- **The restricted key must truly lack `deleteFiles`** — Task 1's `tofu test` asserts `b2_application_key.mirror.capabilities` excludes `deleteFiles` and the R2 token's permission group is read-only only (not write/delete).
- **`tofu validate` must pass with no B2 credentials** — Task 1 runs `scripts/ci-check infra` with `B2_APPLICATION_KEY_ID`/`B2_APPLICATION_KEY` unset and confirms it passes (the `b2` provider must not demand creds at validate).
- **The compliance lock and lifecycle must actually be set** (a bucket with versioning but no lock gives no protection) — Task 1's `tofu test` asserts `file_lock_configuration` is compliance with a 14-day default retention and the `lifecycle_rules` `days_from_hiding_to_deleting` is set.
- **A production-only component must still render in dev CI without deploying** — Task 2/3: `scripts/render-chart system/backup-mirror` and `… dev` both succeed, and the component is `exclude: true` in the root ApplicationSet's dev branch so the sandbox never syncs it.
- **Default-deny egress and the mesh must not silently block the job** — Task 3: `scripts/check-env-config` requires the `backup-mirror` egress entry (443), and `scripts/check-mesh-policies` passes for the new namespace (an egress-only Job still needs its policy); a missing entry fails the check rather than failing silently at runtime.

---

### Task 1: OpenTofu — the B2 bucket, restricted key and R2 read token

**Files:**
- Modify: `infra/_modules/backup/versions.tf` (add the `b2` provider)
- Modify: `infra/_modules/backup/main.tf` (the B2 bucket, the restricted key, the read-only R2 token)
- Modify: `infra/_modules/backup/outputs.tf` (add `backup-mirror/rclone` to `output "secrets"`)
- Create: `infra/_modules/backup/tests/mirror.tftest.hcl`
- Create: `test/offline/backup_mirror_tofu_test.go`

**Interfaces:**
- Produces: OpenBao secret `backup-mirror/rclone` (key `rclone.conf`) per the shared interface above; resources `b2_bucket.mirror`, `b2_application_key.mirror`, `cloudflare_account_token.backup_read`.
- Consumes: the existing `local.account_id`, `cloudflare_r2_bucket.backup`, `var.resource_prefix`.

- [ ] **Step 1: Write the failing `tofu test`**

`infra/_modules/backup/tests/mirror.tftest.hcl`: `mock_provider "b2" {}`, and extend/copy the `mock_provider "cloudflare"` with `override_data` for `data.cloudflare_accounts.this` and `data.cloudflare_account_api_token_permission_groups_list.*` (include a read permission group named `Workers R2 Storage Bucket Item Read` and the existing write one), as `infra/_modules/cloudflare/tests/edge.tftest.hcl` does. One `run "mirror" { command = plan }` with assertions:
```hcl
# restricted key: no deleteFiles
condition = !contains(b2_application_key.mirror.capabilities, "deleteFiles") && contains(b2_application_key.mirror.capabilities, "writeFiles")
# compliance lock, 14-day default retention
condition = b2_bucket.mirror.file_lock_configuration[0].default_retention[0].mode == "compliance" && b2_bucket.mirror.file_lock_configuration[0].default_retention[0].period[0].duration == 14
# lifecycle prunes hidden versions
condition = b2_bucket.mirror.lifecycle_rules[0].days_from_hiding_to_deleting == 45
# the R2 mirror token is read-only (its permission group id is the read one, not write)
condition = <the token's policy references only the "Workers R2 Storage Bucket Item Read" group id>
```

- [ ] **Step 2: Add the Go runner and run it to see it fail**

`test/offline/backup_mirror_tofu_test.go` (package `offline`), reusing the existing `tofuTest` helper:
```go
func TestBackupMirrorTofu(t *testing.T) { tofuTest(t, "infra/_modules/backup") }
```
Run: `cd test && go test ./offline/ -run TestBackupMirrorTofu -count=1`
Expected: FAIL — `tofu test` errors because `b2_bucket.mirror` / `b2_application_key.mirror` / `cloudflare_account_token.backup_read` do not exist yet.

- [ ] **Step 3: Add the `b2` provider**

In `versions.tf`, add to `required_providers`:
```hcl
b2 = { source = "Backblaze/b2", version = "0.15.0" } # verify newest at implementation
```
and `provider "b2" {}` with a comment: `B2_APPLICATION_KEY_ID`/`B2_APPLICATION_KEY` from the environment (`~/.config/homelab/b2.env`, loaded by `.envrc`). Run `tofu init` so the provider resolves.

- [ ] **Step 4: Implement the resources in `main.tf`**

- `b2_bucket.mirror` (`bucket_name = "${var.resource_prefix}-backup-mirror"`, `bucket_type = "allPrivate"`, `file_lock_configuration` compliance 14 days, `lifecycle_rules` with `days_from_hiding_to_deleting = 45` and `days_from_starting_to_canceling_unfinished_large_files = 1`), `prevent_destroy`.
- `b2_application_key.mirror` (`bucket_ids = [b2_bucket.mirror.bucket_id]`, `capabilities = ["listBuckets", "listFiles", "readFiles", "writeFiles"]`).
- `cloudflare_account_token.backup_read` (a second token on the existing backup bucket, the read permission group only; model it on `cloudflare_account_token.backup`, confirm the group name grants list+get). Add a `data` lookup and a `postcondition` for the read permission group as the write one has.

- [ ] **Step 5: Add the output**

In `outputs.tf`, add `"backup-mirror/rclone" = { "rclone.conf" = <<-EOT … EOT }` to the `secrets` map, per the shared interface (two remotes `[r2]` and `[b2]`; the R2 secret is `sha256(cloudflare_account_token.backup_read.value)`).

- [ ] **Step 6: Run the test and the infra check**

Run: `cd test && go test ./offline/ -run TestBackupMirrorTofu -count=1`
Expected: PASS.
Run (with B2 creds unset): `env -u B2_APPLICATION_KEY_ID -u B2_APPLICATION_KEY scripts/ci-check infra`
Expected: PASS (`tofu fmt` clean, `terragrunt hcl validate` offline passes). Run `tofu fmt -recursive infra` if needed.

- [ ] **Step 7: Commit**

```bash
git add infra/_modules/backup/versions.tf infra/_modules/backup/main.tf infra/_modules/backup/outputs.tf infra/_modules/backup/tests/mirror.tftest.hcl test/offline/backup_mirror_tofu_test.go
git commit -m "feat(backup): B2 mirror bucket, restricted key and R2 read token (G9)"
```

---

### Task 2: The `system/backup-mirror` component (chart + render test)

**Files:**
- Create: `system/backup-mirror/Chart.yaml`, `system/backup-mirror/values.yaml`
- Create: `system/backup-mirror/files/sync.sh`
- Create: `system/backup-mirror/templates/configmap.yaml`, `templates/cronjob.yaml`, `templates/external-secret.yaml`, `templates/prometheus-rule.yaml`, and the mesh/egress policy templates the repository requires (follow `system/public-scan` and `system/velero`)
- Create: `test/offline/backup_mirror_test.go`

**Interfaces:**
- Consumes: OpenBao `backup-mirror/rclone` (key `rclone.conf`) from Task 1, via `SecretStore` `openbao` (rendered by `system/secret-store`).
- Produces: a CronJob `backup-mirror`, Secret `backup-mirror-rclone`, PrometheusRule with alerts `BackupMirrorStale` and `BackupMirrorFailed`, in namespace `backup-mirror`.

- [ ] **Step 1: Write the failing render test**

`test/offline/backup_mirror_test.go` (package `offline`), modelled on `velero_test.go`'s `renderVelero`/`render.Yq`. Assertions (prod render):
```go
// the daily sync CronJob exists and runs rclone with a pinned image
assert.Equal(t, "CronJob", get(`select(.kind=="CronJob" and .metadata.name=="backup-mirror") | .kind`))
assert.Contains(t, get(`select(.kind=="CronJob") | .spec.jobTemplate.spec.template.spec.containers[0].image`), "rclone/rclone:")
// the ExternalSecret reads backup-mirror/rclone
assert.Equal(t, "backup-mirror/rclone", get(`select(.kind=="ExternalSecret") | .spec.data[0].remoteRef.key`))
// both alerts are present
assert.Equal(t, "BackupMirrorStale\nBackupMirrorFailed", get(`select(.kind=="PrometheusRule") | .spec.groups[].rules[].alert`))
```
Run: `cd test && go test ./offline/ -run TestBackupMirror$ -count=1`
Expected: FAIL — the chart does not exist, `scripts/render-chart system/backup-mirror` errors.

- [ ] **Step 2: Create the chart skeleton and sync script**

`Chart.yaml` (name `backup-mirror`), `values.yaml` (the pinned `rclone` image tag with a version comment, the schedule, the bucket names defaulting to `homelab-production{-backup,-backup-mirror}`, the alert thresholds). `files/sync.sh`: `set -eu`; `rclone sync r2:<src> b2:<dst> --checksum --fast-list --config "$RCLONE_CONFIG"` with the config path pointing at the mounted Secret.

- [ ] **Step 3: Implement the templates**

- `configmap.yaml`: the sync script from `files/sync.sh`.
- `external-secret.yaml`: reads `backup-mirror/rclone` → Secret `backup-mirror-rclone`.
- `cronjob.yaml`: daily schedule, the pinned rclone image, the script and config mounted, `securityContext` (RuntimeDefault seccomp, non-root, no privilege escalation) or a `PolicyException` with a reason and sync-wave `-1` (follow `system/public-scan`), an `emptyDir` for rclone's temp (no PVC).
- `prometheus-rule.yaml`: `BackupMirrorStale` (no successful mirror Job within N hours) and `BackupMirrorFailed` (the last Job failed), using kube-state-metrics Job/CronJob completion metrics; model the expressions and `keep_firing_for` on `system/velero`'s `prometheus-rule.yaml`.
- the mesh policy template(s) `scripts/check-mesh-policies` needs for the namespace (an `AuthorizationPolicy` `allow` and/or the HBONE NetworkPolicy, as `system/public-scan` has).

- [ ] **Step 4: Run the render test**

Run: `cd test && go test ./offline/ -run TestBackupMirror$ -count=1`
Expected: PASS. Also run `scripts/render-chart system/backup-mirror >/dev/null && scripts/render-chart system/backup-mirror dev >/dev/null` — both exit 0.

- [ ] **Step 5: Commit**

```bash
git add system/backup-mirror test/offline/backup_mirror_test.go
git commit -m "feat(backup-mirror): rclone sync CronJob, ExternalSecret and alerts (G9)"
```

---

### Task 3: Wire the component into Argo CD, egress, mesh, secrets and rotation

**Files:**
- Modify: `system/argocd/values.yaml` (register `system/backup-mirror`, `exclude: true` in the dev branch like `system/public-scan`)
- Modify: `system/egress/values.yaml` (`backup-mirror: [{port: 443}]`)
- Modify: `cli/internal/rotate/catalog.yaml` (the two cluster secrets + the workstation management key)
- Modify: `test/scopes.yaml` and/or the catalog, only if `just cli check` requires an entry for the new component (follow `system/public-scan`)

**Interfaces:**
- Consumes: the namespace `backup-mirror` and Secret/ExternalSecret from Task 2; the OpenBao path and tofu resources from Task 1.

- [ ] **Step 1: Register and wire, then run the whole-repo checks to see them fail first**

Before editing, run `scripts/ci-check env-config secret-stores mesh rotation-catalog` and note which fail for `backup-mirror` (egress entry missing, rotation entry missing, etc.) — that is the RED.

- [ ] **Step 2: Register in the root ApplicationSet**

In `system/argocd/values.yaml`, add `system/backup-mirror` to the component list, `exclude: true` in the dev branch (so the sandbox never syncs it) and present in the prod branch, exactly as `system/public-scan` is placed.

- [ ] **Step 3: Egress and mesh**

Add `backup-mirror: [{port: 443}]` to `system/egress/values.yaml`'s `internet:` map with a `# R2 and B2 over HTTPS` comment. Confirm the mesh policy from Task 2 satisfies `scripts/check-mesh-policies` (add to `EXTRA` only if a call the render cannot show needs it).

- [ ] **Step 4: Rotation catalog**

Add to `cli/internal/rotate/catalog.yaml`:
- `backup-mirror.b2-key` — `kind: opentofu`, `paths: [backup-mirror/rclone]`, reader `{namespace: backup-mirror, externalSecrets: [backup-mirror-rclone], workloads: [{kind: CronJob, name: backup-mirror}]}`, `settings: {unit: infra/production/backup, resource: b2_application_key.mirror}`, class 1 (a deferred mirror run, nobody notices), `envs: [production]`.
- `backup-mirror.r2-read` — same shape, `resource: cloudflare_account_token.backup_read`.
- `b2.management` — the workstation key: `workstation: true`, `envs: [production]`, `kind: manual`, `class: 0`, a `reason` and `steps`, no `paths`/`readers` — modelled exactly on the existing `tailscale.oauth-client` entry (a new key works beside the old; create it, write `~/.config/homelab/b2.env`, `just infra deploy production`, delete the old).

- [ ] **Step 5: Run every affected check**

Run: `scripts/ci-check render mesh env-config secret-stores rotation-catalog crds`
Expected: all PASS. (`crds` should be a no-op — the component adds no new CRD kinds; run it to confirm.)

- [ ] **Step 6: Commit**

```bash
git add system/argocd/values.yaml system/egress/values.yaml cli/internal/rotate/catalog.yaml test/scopes.yaml
git commit -m "feat(backup-mirror): wire egress, Argo CD registration and rotation catalog (G9)"
```

---

### Task 4: Docs, runbook and roadmap

**Files:**
- Modify: `docs/how-to-guides/backup-and-restore.md` (the B2 mirror recovery runbook and the free-account operator steps)
- Modify: a `docs/how-to-guides/` reference where the `system/*` scheduled jobs are documented (add `backup-mirror`)
- Modify: `CLAUDE.md` (mark G9 done in the roadmap; add the component to the sandbox/production notes)
- Modify: `docs/superpowers/specs/2026-11-14-threat-model-design.md` (fix G9's "rclone copy --immutable" wording to `rclone sync` with the hide + lifecycle + no-`deleteFiles` + lock reasoning)

**Interfaces:**
- Consumes: the component and tofu from Tasks 1–3.

- [ ] **Step 1: Write the recovery runbook**

In `docs/how-to-guides/backup-and-restore.md`, a section: creating the free (cardless) B2 account and the management key in `~/.config/homelab/b2.env`; and the recovery — `rclone copy "b2,version_at='<T before the attack>':<bucket>"` into a scratch location, then Kopia/Velero verify and restore. Note the window ≈ max(lock 14d, lifecycle 45d) and that B2 `403 transaction_cap_exceeded` is a daily cap that resets, not a ban.

- [ ] **Step 2: Update the threat model and CLAUDE.md**

Fix G9 in the threat model spec (`rclone sync`, not `copy --immutable`; the mechanism as the design doc states it). In CLAUDE.md, mark G9 done in the 12b-3a list with the spec path, and add the `system/backup-mirror` production-only note alongside the other "ran only in the sandbox / production-only" notes.

- [ ] **Step 3: Verify docs build**

Run: `scripts/ci-check docs`
Expected: PASS (`mkdocs build --strict`).

- [ ] **Step 4: Commit**

```bash
git add docs/how-to-guides/backup-and-restore.md docs/how-to-guides CLAUDE.md docs/superpowers/specs/2026-11-14-threat-model-design.md
git commit -m "docs: B2 backup mirror runbook and roadmap (G9)"
```

---

## Final verification (not a task; run before the PR)

- `scripts/ci-check all` in the dev shell — every check passes, with `B2_APPLICATION_KEY_ID`/`B2_APPLICATION_KEY` unset (proving the infra check needs no B2 creds).
- The manual spike re-run against the production-shaped setup (recorded in the runbook) remains the proof of the lock, the no-`deleteFiles` key and the `version_at` recovery — there is no automated cluster test for B2.
- `go -C cli run ./cmd/lab secrets check --root "$PWD"` passes (the three new catalog entries are well-formed).
