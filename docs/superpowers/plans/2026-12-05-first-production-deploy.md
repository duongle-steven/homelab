# 12b-3b: First Production Deploy Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Production runs the whole homelab at the test level, measured, with every "Before the first production
deploy" item proven or turned into a finding.

**Architecture:** Two releases and three phases. Release 1 brings `dev` to `master`, proven by the sandbox and the
testbed. Phase 1 deploys stage `platform`; we measure, enable backups and cut the power. Phase 2 deploys `all`, which
adds the apps and the public path; then 24 hours settled. Release 2 pins the images that release 1 built and makes
the signature policies enforce. Findings become pull requests into `dev`.

**Tech Stack:** just, Terragrunt/OpenTofu, `lab`, Argo CD, kubectl, Ginkgo (`just test e2e --env production`), the
three HP nodes.

**Spec:** `docs/superpowers/specs/2026-12-05-first-production-deploy-design.md`

## Global Constraints

- Production deploys only through `just infra deploy production` from `origin/master`. No manual change stays out of
  git. The only manual steps are the city, Telegram, Tailscale's login link and the power cut.
- The stage only moves forward: `platform` → `all`.
- `--skip-proof` only with a stated reason that the testbed cannot prove the path; never to save time.
- At most three full reinstalls a week (Let's Encrypt's duplicate limit).
- The user confirms the irreversible external effects (Cloudflare, R2/B2 with the B2 lock, Tailscale, public DNS)
  before the first apply.
- Every finding is written to `docs/installation/production/first-deploy.md` when found.

## Review Focus

1. A deploy that fails midway (after some units applied): the next run must resume cleanly. Rerun the same command
   and record whether it did (Tasks 3 and 5).
2. Argo CD's switch from the seed to Forgejo while Forgejo is not yet ready: the seed must stay until the token reads
   `master` (Task 3: watch `argocd-repo-forgejo` and the Applications' `repoURL`).
3. A pod refused by Kyverno shows only as its controller's `FailedCreate`: scan the events for every namespace, not
   just unhealthy Applications (Tasks 3 and 5).
4. The B2 lock: a wrong bucket setting cannot be undone for 14 days. Read the plan output of
   `infra/production/backup` before applying (Task 3).
5. The wildcard certificate: a failed DNS01 retries against the rate limit. Watch cert-manager's first `Certificate`
   (Task 3).

---

### Task 1: Renovate's limits, then release 1

**Files:**
- Modify: `renovate.json5` (`prConcurrentLimit: 3`, `prHourlyLimit: 1`)
- Test: `test/offline/renovate_test.go` (a test `TestRenovateLimits` asserting both values)
- Add: this spec and this plan

- [ ] **Step 1:** write `TestRenovateLimits` (reads `renovate.json5` with the repository's JSON5 loader; asserts
  `prConcurrentLimit == 3` and `prHourlyLimit == 1`); run it and see it fail.
- [ ] **Step 2:** add both keys; run it and see it pass; `scripts/ci-check all`.
- [ ] **Step 3:** PR into `dev` (scope: `renovate.json5` is skipped; nothing to run in the sandbox), merge when green.
- [ ] **Step 4:** open the release PR `dev` → `master`. Its `sandbox` check is GitHub Actions' fresh full suite
  (`sandbox-release`).
- [ ] **Step 5:** meanwhile `just dev-stop`, then `just testbed` on the release commit, which writes the `testbed`
  proof (`release_proof`). Record its result.
- [ ] **Step 6:** merge the release when `checks`, `sandbox` and the proof are all green.

### Task 2: The user's prerequisites (a gate)

- [ ] **Step 1:** the user creates `~/.config/homelab/tailscale.env` and runs `cf auth login`; Claude checks with
  `direnv exec . env | grep -c TAILSCALE_OAUTH` → 2 and `cf auth whoami`.
- [ ] **Step 2:** the plan of `infra/production` (`terragrunt run --all plan` from `origin/master`) is shown to the
  user. They confirm the Cloudflare, R2/B2 and Tailscale changes. This is the stop for irreversible effects.

### Task 3: Phase 1, `platform`

- [ ] **Step 1:** `HOMELAB_PRODUCTION_STAGE=platform HOMELAB_GITHUB_APP_KEY=<path> HOMELAB_WEATHER_LOCATION=<city>
  just infra deploy production`, its output kept in the record. A failure becomes a finding: fix it or rerun.
- [ ] **Step 2:** watch to settled: `kubectl get applications -n argocd` is all Synced/Healthy;
  `kubectl get events -A --field-selector reason=FailedCreate` is empty or explained; the Applications'
  `repoURL` is Forgejo's.
- [ ] **Step 3:** the user writes Telegram's bot and chat id (`docs/how-to-guides/alerts.md`); a test alert reaches
  ntfy and Telegram.
- [ ] **Step 4:** `just test e2e --env production` → no failure; failures become findings.
- [ ] **Step 5:** `lab backup enable`; the first daily backup and mirror run, checked with `velero backup get` and
  `BackupMirrorStale` resolved.

### Task 4: The power cut with data (the user at home)

- [ ] **Step 1:** `just test e2e --env production --labels hardware-proof --focus ProductionPowerCut`. It writes the
  data and waits for the cut; the user cuts the nodes and the router together, then restores the power.
- [ ] **Step 2:** record the recovery time, Ceph's health, OpenBao's unseal, istio-cni's per-pod add time from its
  log and the meshed pods per node.

### Task 5: Phase 2, `all`

- [ ] **Step 1:** `HOMELAB_PRODUCTION_STAGE=all just infra deploy production`; watch to settled as in Task 3 Step 2.
- [ ] **Step 2:** the public path:
  - from a phone off Wi-Fi, `www.` ("coming soon"), `draw.` and `ntfy.` answer;
  - `dig +short argocd.<domain> @1.1.1.1` is empty;
  - the first `public-scan` Job's log is read.
- [ ] **Step 3:** Tailscale: the user opens the login link in the router's log and approves the device; a phone on
  the tailnet reaches `home.<domain>`.
- [ ] **Step 4:** restore ntfy with `lab backup restore` (`docs/how-to-guides/backup-and-restore.md`); its data is
  back.
- [ ] **Step 5:** `just test e2e --env production` again.

### Task 6: 24 hours settled, the measurements

- [ ] **Step 1:** after 24 hours, from Prometheus:
  - k3s restarts and etcd leader changes (both 0, or explained);
  - firing alerts;
  - per-node memory and CPU;
  - `etcd_disk_wal_fsync_duration_seconds` p99 per node;
  - `FalcoEventsDropped`.
- [ ] **Step 2:** write them into the record.

### Task 7: Release 2

- [ ] **Step 1:** PR into `dev`:
  - lab's and Backstage's digests from `master`'s first images;
  - Backstage out of production's exclusion in `system/argocd/values.yaml`;
  - the rotation CronJob unsuspended;
  - `verify-lab-image`, `verify-backstage-image` and `verify-ci-images` to `Deny`/`failurePolicy: Fail`. Before this
    change: `cosign verify` and their PolicyReports clean.
- [ ] **Step 2:** sandbox as its scope says, release, then `just infra deploy production`. Backstage is Healthy,
  and the CronJob's next run succeeds.

### Task 8: Close the step

- [ ] **Step 1:** every finding is fixed or has a row in `deferred-minors.md` naming its step.
- [ ] **Step 2:** update CLAUDE.md's "Before the first production deploy": shorten or remove each proven item, and
  add findings that remain. Update the roadmap entry.
- [ ] **Step 3:** ask the user which exit criteria hold, and whether to move to early use. Early use starts with
  `lab backup disable` and clearing R2's test copies, then re-enabling.
