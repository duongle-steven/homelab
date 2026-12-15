# A faster sandbox suite (14i) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The sandbox's main e2e run drops from 97 min to about 40–45 min on GitHub.

**Architecture:** Two levers:
- **B:** the slowest specs wait less. Sandbox-only values shorten the canary's pauses, the analysis timings, Kargo's
  Warehouse interval and the `Consistently` windows, each still proving what it proves today. PublicScan scans
  `ntfy` only.
- **C:** Ginkgo runs the main run in N processes against the one sandbox. Specs that interfere are `Serial`, and the
  setup runs once in `SynchronizedBeforeSuite`.

**Tech Stack:** Ginkgo v2 (`go tool ginkgo`, `test/go.mod`), Helm charts (`system/argo-rollouts`,
`system/istio-system`, `system/public-scan`), app-template fixture `test/fixtures/apps/delivery-test.yaml`, `just`,
the composite action `.github/actions/sandbox/action.yml`.

**Spec:** `docs/superpowers/specs/2026-12-14-faster-sandbox-suite-design.md`

## Global Constraints

- Production's rendered output does not change. Every sandbox value lives in a `values-dev.yaml` (or a
  sandbox-only fixture). Check with `scripts/render-chart <dir>` before and after (no `dev` argument), diffed.
- **A wait shrinks only as far as the thing it waits for still happens inside it,** with a margin of at least 2×
  the longest time measured. Each new value carries a comment naming what it waits for and the measurement.
- **The analysis:** at least two scrapes inside the rate window, and `initialDelay` ≥ the rate window. `count` and
  `failureLimit` stay.
- **`Consistently` windows:**
  - an event-driven watch counts as the cycle;
  - a periodic cycle may shorten in `values-dev.yaml`, except Kyverno's background scan, which stays 6 h;
  - a window is never lengthened; one shorter than its cycle stays, with the gap written in its comment.
- **PublicScan in the sandbox:** `targets: [ntfy]`, full template set, `minTemplates` unchanged.
- **Processes:** `just test e2e --procs N` (default 1). `HOMELAB_E2E_PROCS` passes through `just dev`, and GitHub
  sets 3. The `alone` runs and every non-sandbox environment use 1.
- **`test/scopes.yaml`:** labels and `alone` are unchanged. `Serial` is a property of the spec, not a label.
- **Suite timeout:** `--timeout 2h` stays.
- **Workflow rules:**
  - run `just dev` only from `/home/nixos/homelab` (never a worktree);
  - stop the sandbox with `just dev-stop` after each sandbox task;
  - stage named paths only;
  - commits end with the session's `Co-Authored-By` and `Claude-Session` lines.
- **Sandbox tasks run in the main checkout.** Tasks that need the sandbox (1, 4, 5, 6, 10) check out
  `feat/faster-suite` in `/home/nixos/homelab`, run there, and commit there. The worktree
  `/tmp/claude-1000/s/fast` is only for offline work; keep one checkout of the branch active at a time.

## Review Focus

1. **A shortened analysis that reads nothing passes.**
   - Condition: `rate()` is empty when fewer than two scrapes fall in the window, and `isNaN` passes.
   - Expected: a canary serving only 5xx is still aborted.
   - Pinned by: AppDelivery's "aborts a version that serves errors" passing three times (Task 4), and
     `TestAnalysisTimingsSampleTwice` (Task 3).
2. **Two processes enrolling the same Kanidm account at once.**
   - Condition: `ensureCredentials` races on the shared Secret `credentialsSecret` (a create-if-missing and a merge
     patch).
   - Expected: both processes get usable credentials, and neither overwrites the other's enrolment with a stale one.
   - Pinned by: Task 7 enrolling every account in the synchronized setup.
3. **A spec that restarts a shared component while another process runs through it.**
   - Expected: the restarting spec is `Serial`, so no parallel spec sees the outage.
   - Pinned by: Task 8's audit table, and the three green GitHub runs (Task 11) with no spec failing that passes at
     one process.
4. **Production's renders change by accident through a moved default.**
   - Pinned by: Task 3's render diff of `system/argo-rollouts` and `system/istio-system` without `dev`, which must
     be empty.
5. **A label filter at `--procs 3` that selects only `Serial` or `alone` specs.**
   - Expected: it still runs (`alone` runs force 1).
   - Pinned by: `TestE2EProcsOnlyForMain` (Task 9).

---

### Task 1: Measure where the slow specs spend their time

**Files:**
- Create: `docs/superpowers/plans/2026-12-14-faster-sandbox-suite-measurements.md`

**Interfaces:**
- Produces: a measurements file, one table per spec (AppDelivery, Blog, CI, Policy, PolicyAlerts, SupplyChain,
  PublicScan). Each row has: the phase, the seconds, and the controller cycle it waits on, with the source of that
  cycle (file:line or upstream doc). Tasks 4, 5 and 6 take their numbers from this file.

- [ ] **Step 1: Run the specs verbose on the sandbox**
  - Run: `just dev --tests 'delivery || blog || ci || policy || policy-alerts || supply-chain || public-scan'`, then
    `just test e2e --env sandbox --labels '<same>' --verbose`.
  - Check the deploy groups first with `lab test scope --groups` and split the run if they pass about 8 Gi.
  - Expected: specs pass; `test/reports/e2e/*.json` holds `SpecEvents` with timestamps.
- [ ] **Step 2: Fill the tables** from the JSON reports' `SpecEvents` and By-steps, and from the controllers' logs:
  - Kargo's controller for Freight discovery;
  - Argo Rollouts for its steps and analysis runs;
  - Argo Workflows for the build.

  Read each cycle from its source:
  - Kargo's Warehouse interval;
  - the ApplicationSet controller's requeue;
  - Kyverno's `backgroundScanInterval` (`system/kyverno/values-local.yaml`);
  - Prometheus's rule evaluation interval for PolicyAlerts;
  - Argo CD's reconcile timeout.
- [ ] **Step 3: `just dev-stop`; commit** the measurements file.

### Task 2: PublicScan scans `ntfy` only in the sandbox

**Files:**
- Modify: `system/public-scan/values-dev.yaml` (`targets: [draw, ntfy]` → `targets: [ntfy]`, comment updated)
- Modify: `test/e2e/public_scan_test.go` (anything that names `draw`)
- Test: `test/offline/public_scan_test.go`

- [ ] **Step 1: Write the failing test** `TestPublicScanSandboxScansNtfy`:
  - `publicScanValues(t, "dev")` returns targets equal to `[]string{"ntfy"}`;
  - the dev accepted list holds `ntfy-web-exposure` on host `ntfy`.
- [ ] **Step 2: Run it.** Run: `cd test && go test ./offline -run TestPublicScanSandboxScansNtfy`. Expected: FAIL
  (targets `[draw ntfy]`).
- [ ] **Step 3: Change `values-dev.yaml`.**
  - Its comment: the sandbox proves the path (preflight, templates, logging, the accepted filter, alerts) on one
    host. Production finds vulnerabilities on all three, every Sunday, through Cloudflare.
  - In the e2e spec, move any `draw`-specific assertion to `ntfy`, or drop it if it only proved a second host was
    scanned.
- [ ] **Step 4: Run** `cd test && go test ./offline -run 'TestPublicScan'`. Expected: PASS (`TestPublicScanAccepted`
  still holds: dev's accepted hosts are scanned).
- [ ] **Step 5: Commit.**

### Task 3: The analysis timings as chart values

**Files:**
- Modify: `system/argo-rollouts/templates/analysis-template.yaml` (`initialDelay`, `interval`, the rate window
  `[1m]` → values; `canary-responds`' `initialDelay` too)
- Modify: `system/argo-rollouts/values.yaml`, adding with today's numbers:
  ```yaml
  analysis:
    initialDelay: 45s
    interval: 20s
    rateWindow: 1m
    respondsDelay: 30s
  ```
- Create or modify: `system/argo-rollouts/values-dev.yaml` (shorter values, from Task 1)
- Modify: `system/istio-system/templates/pod-monitors.yaml:30` (`interval: 30s` → `.Values.gatewayScrapeInterval`)
- Modify: `system/istio-system/values.yaml` (`gatewayScrapeInterval: 30s`) and `values-dev.yaml` (shorter)
- Test: `test/offline/analysis_timings_test.go` (new)

**Interfaces:**
- Produces: the values `analysis.initialDelay`, `analysis.interval`, `analysis.rateWindow`, `analysis.respondsDelay`
  and `gatewayScrapeInterval`. Task 4 relies on the dev values.

- [ ] **Step 1: Write the failing test** `TestAnalysisTimingsSampleTwice`.
  - For env `""` and `dev`, render both charts with `scripts/render-chart` and parse durations from:
    - the ClusterAnalysisTemplate `gateway-success-rate`: each metric's `initialDelay`, and the `[...]` window in
      its query;
    - the PodMonitor `gateways`: its endpoint `interval`.
  - Assert:
    - `window >= 2*scrape`;
    - `initialDelay >= window`;
    - `count == 4` and `failureLimit == 1`;
    - env `""` gives exactly 45s, 20s, 1m, 30s.
- [ ] **Step 2: Run it.** Run: `cd test && go test ./offline -run TestAnalysisTimingsSampleTwice`. Expected: PASS
  for production and dev, which still share the values. Then set a deliberately bad dev value (scrape 40s against a
  1m window) and see it FAIL. Revert.
- [ ] **Step 3: Render production before the change.** Run
  `scripts/render-chart system/argo-rollouts > $T/before-ar.yaml` and the same for `system/istio-system`.
- [ ] **Step 4: Template the values.**
  - Production values stay today's numbers.
  - Dev values come from Task 1, keeping the rules above.
  - Update the template's header comment so it states the rule rather than the numbers.
- [ ] **Step 5: Verify.**
  - Render production again and `diff` against Step 3. Expected: empty.
  - Run the test again. Expected: PASS for both environments.
- [ ] **Step 6: Commit.**

### Task 4: `delivery-test`'s canary and Warehouse, and AppDelivery's windows

**Files:**
- Modify: `test/fixtures/apps/delivery-test.yaml:126,128` (the pauses), `:147` (Warehouse `interval`)
- Modify: `test/e2e/app_delivery_test.go:170,244` (the `Consistently` windows and their comments)

**Interfaces:**
- Consumes: Task 3's dev analysis values, and Task 1's AppDelivery table.

- [ ] **Step 1: Set the pauses and the Warehouse interval** from Task 1.
  - The pauses together must exceed the dev analysis's `initialDelay + (count-1)*interval` with margin, so the
    background analysis reaches its verdict before the canary reaches 100%.
  - Each `Consistently` window ≥ 2× the new Warehouse interval plus Task 1's measured promotion time, never longer
    than today's.
  - Comments name the rule and the numbers.
- [ ] **Step 2: Prove it on the sandbox (main checkout).** Run `just dev --tests delivery` three times.
  - Expected: three passes. "aborts a version that serves errors" still aborts.
  - Record each AppDelivery time.
- [ ] **Step 3: Prove the windows still catch a break.**
  - Temporarily make the spec's "never promotes an unsigned image" stage auto-promote without `verify`: one local
    edit to the fixture's promotion policy, pushed by `just dev`.
  - Expected: the `Consistently` at :170 FAILS inside its new window.
  - Revert. Note the result in the measurements file.
- [ ] **Step 4: `just dev-stop`; commit.**

### Task 5: The other `Consistently` windows

**Files:**
- Modify: `test/e2e/policy_test.go:185`, `test/e2e/policy_alerts_test.go:114`, `test/e2e/ci_test.go:206`,
  `test/e2e/supply_chain_test.go:160`
- Modify (only if a periodic cycle shortens): the component's `values-dev.yaml`, never Kyverno's
  `backgroundScanInterval`

- [ ] **Step 1: Decide each window from Task 1's table.**
  - Event-driven: the window is the measured handling × 2 plus margin.
  - Periodic and shortenable in the sandbox: shorten the cycle in `values-dev.yaml` and set the window from it.
  - Neither: leave the window and write the gap in its comment.
  - No window grows.
- [ ] **Step 2: Prove each changed one catches its break,** one deliberate break each, reverted after:
  - Policy's pause spec with the ApplicationSet's auto-sync left on;
  - PolicyAlerts with an excepted owner still reported;
  - CI with its guarded step allowed;
  - SupplyChain with an unsigned result.

  Run `just dev --tests '<its label>'`. Expected: FAIL inside the window; after revert, PASS three times.
- [ ] **Step 3: `just dev-stop`; commit.**

### Task 6: Fixed polls behind Blog and AppDelivery's first build

**Files:**
- Modify: only the values or spec polls Task 1 found as fixed periods: for example, a `WithPolling` longer than the
  thing polled, or a sandbox-configurable `requeueAfter`.

- [ ] **Step 1: List from Task 1 every fixed period in Blog's 702 s and the first build's 248 s.**
  - Keep the real work: clone, Buildah, signing, image pull.
  - If none is found, record "none" in the measurements file and skip to Step 3.
- [ ] **Step 2: Shorten each one** under the margin rule. Run `just dev --tests 'blog'` three times. Expected: three
  passes, times recorded.
- [ ] **Step 3: `just dev-stop`; commit.**

### Task 7: Setup once, safe across processes

**Files:**
- Modify: `test/e2e/e2e_suite_test.go` (`BeforeSuite` → `SynchronizedBeforeSuite`)
- Modify: `test/e2e/identity_helpers_test.go` (`ensureCredentials` callers)
- Test: `test/e2e` compiles, plus a sandbox run at `--procs 3` of the identity specs

**Interfaces:**
- Produces:
  - `SynchronizedBeforeSuite(func(ctx SpecContext) []byte, func(ctx SpecContext, data []byte))`. Process 1 runs
    today's body (`syncForgejo`, Argo CD settled, `waitForMesh`) and then enrols every account the suite uses
    (`ensureCredentials` for each account name found in `test/e2e`, listed in one `suiteAccounts` slice). The
    second function is empty.
  - Every `sync.OnceValue(s)` helper (`gatewayProxy`, `lookupGatewayAddress`) stays per process; they are read-only
    lookups.

- [ ] **Step 1: List every account passed to `ensureCredentials`** (`grep -n "ensureCredentials(" test/e2e`) into
  `suiteAccounts`.
- [ ] **Step 2: Convert the setup.** Keep the `local` environment check inside process 1's function.
  - Production still waits for nothing.
  - Production's enrolment is skipped: today it enrols lazily.
- [ ] **Step 3: Verify.** Run: `cd test && go vet ./e2e && go test ./offline -run TestE2EKeepsSelection`. Expected:
  PASS.
- [ ] **Step 4: Run the identity specs on the sandbox in parallel** (main checkout):
  `HOMELAB_E2E_PROCS=3 just dev --tests 'identity || sso'` (after Task 9). Until then, run
  `just test e2e --env sandbox --labels 'identity || sso'` with a temporary `-p --procs 3` in the recipe, reverted.
  Expected: PASS, no "pending" credential entries in `credentialsSecret`.
- [ ] **Step 5: Commit.**

### Task 8: The `Serial` audit

**Files:**
- Modify: `test/e2e/*.go` (add `Serial` where the audit says)
- Create: `docs/superpowers/plans/2026-12-14-faster-sandbox-suite-serial.md` (the audit table)
- Test: `test/offline/e2e_serial_test.go` (new)

**Interfaces:**
- Produces: the table, with one row per top-level `Describe` (122 today): name, file:line, `Serial` yes or no, a
  one-line reason. `Serial` follows the spec's three rules (a shared component changed, cluster-wide state changed,
  a measurement others would disturb). Shared fixture names across specs are renamed or both `Serial`.

- [ ] **Step 1: Write the failing test** `TestE2EAloneIsSerial`.
  - Parse `test/e2e` with go/ast, as `cli/internal/scope` does.
  - Every top-level `Describe` whose `Label(...)` holds `alone` also passes `Serial`.
  - Every name in the audit table's `Serial` rows passes `Serial` in the source.
  - Expected first run: FAIL on the table's rows before Step 3.
- [ ] **Step 2: Write the table** by reading each `Describe`'s body for:
  - `kubectl` `delete`/`patch`/`rollout`/`scale`/`annotate`/`label`/`apply` on another namespace's objects or
    cluster-scoped ones;
  - restarts;
  - fixed fixture names: repositories in org `ci`, Kanidm persons, namespaces.
- [ ] **Step 3: Add `Serial`** to the rows that need it, and rename colliding fixtures.
- [ ] **Step 4: Run.** Run: `cd test && go test ./offline -run 'TestE2EAloneIsSerial|TestE2EKeepsSelection'` and
  `just cli::test`. Expected: PASS.
- [ ] **Step 5: Commit.**

### Task 9: `--procs`

**Files:**
- Modify: `test/justfile` (`e2e` gains `[arg("procs", long)]`, default `1`, passed as `-p --procs N` when N > 1)
- Modify: `justfile`:
  - the main run passes `--procs "${HOMELAB_E2E_PROCS:-1}"`;
  - the `alone` loop passes nothing.
- Modify: `.github/actions/sandbox/action.yml` (env `HOMELAB_E2E_PROCS: "3"` on the `just dev` step)
- Test: `test/offline/e2e_procs_test.go` (new)

**Interfaces:**
- Produces: `just test e2e --procs N` and `HOMELAB_E2E_PROCS`, read only by the root `justfile`'s main run.

- [ ] **Step 1: Write the failing test** `TestE2EProcsOnlyForMain`, which reads the `justfile` and the action:
  - the main run's `just test e2e` line carries `--procs "${HOMELAB_E2E_PROCS:-1}"`;
  - the `alone` loop's line carries no `--procs`;
  - the action sets `HOMELAB_E2E_PROCS` to `"3"`;
  - `test/justfile`'s recipe adds `-p --procs` only when procs > 1.

  Run it. Expected: FAIL.
- [ ] **Step 2: Implement** the recipe argument and the two call sites.
- [ ] **Step 3: Run** `cd test && go test ./offline -run TestE2EProcsOnlyForMain` and `scripts/lint`. Expected:
  PASS.
- [ ] **Step 4: Commit.**

### Task 10: The workstation's default

**Files:**
- Modify: `docs/how-to-guides/sandbox-tests.md` (the chosen local default and why)
- Modify: `justfile` default only if measurement says 3 (then `HOMELAB_E2E_PROCS:-3`)

- [ ] **Step 1: Run the full suite twice on the main checkout,** split as `just dev`'s memory rule says:
  - once with `HOMELAB_E2E_PROCS=1`;
  - once with `HOMELAB_E2E_PROCS=3`.

  For each, record:
  - main run time;
  - API server errors (`kubectl get --raw /metrics | grep apiserver_request_total` with code 5xx, before and
    after);
  - k3s restarts (`docker logs k3d-homelab-dev-server-0 | grep -c "Starting k3s"`).
- [ ] **Step 2: Choose.**
  - 3 if errors and restarts are no worse than at 1, otherwise 1.
  - Write both runs' numbers and the choice into `sandbox-tests.md`.
- [ ] **Step 3: `just dev-stop`; commit.**

### Task 11: Three GitHub runs, docs and Roadmap

**Files:**
- Modify: `docs/how-to-guides/sandbox-tests.md` (phase table before and after)
- Modify: `CLAUDE.md` (Roadmap step 14: 14i with the spec path and the measured result)
- Modify: `docs/superpowers/deferred-minors.md` (any minor this branch leaves)

- [ ] **Step 1: Push the branch and run three times.** Run
  `gh workflow run sandbox.yaml --ref feat/faster-suite -f scope=full`, one at a time.
  - Expected: three green runs.
  - From the `e2e-reports` artifacts, no spec fails that passed at one process.
  - Record the main run's time and the total.
- [ ] **Step 2: Write the tables and the Roadmap line**, then run `scripts/ci-check all`. Expected: exit 0.
- [ ] **Step 3: Commit.**

### Task 12: Review and pull request

- [ ] **Step 1: Fresh reviewer on the whole branch** (`superpowers:requesting-code-review`), with this plan's Review
  Focus.
- [ ] **Step 2: Fix Critical and Important findings,** each with a test that failed first. Run `scripts/ci-check all`.
- [ ] **Step 3: Open the PR into `dev`.**
  - Label it `sandbox`, since it changes the action.
  - Merge on its own, after release 7's PR (#217) and #220.
