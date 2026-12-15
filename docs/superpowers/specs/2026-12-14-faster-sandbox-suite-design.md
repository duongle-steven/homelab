# A faster sandbox suite (step 14i)

## Why

A full sandbox run takes about 2.5 hours on GitHub's runner and longer on the workstation. Every `dev` → `master`
pull request and, soon, every release candidate (`sandbox-rc`) waits for it. One flaky import cost a whole release
evening on 2026-12-14. Most of that time is the suite waiting, not working.

Measured on release 6's run (2026-12-12, 2 h 32 min):

| Phase | Time |
|---|---|
| Runner, Nix with its cache | ~5 min |
| Image cache, k3d, the bootstrap, lab's and Backstage's images | ~11 min |
| **Main run**: 170 specs, one Ginkgo process (`ParallelTotal: 1`) | **97 min** (specs 5,540 s of 5,809 s) |
| The `alone` runs: backup-restore, power cut, node restart, rotation | 12 + 4 + 4 + 18 min |

The slowest specs in the main run:

| Spec | Time |
|---|---|
| Blog: creates `ci/blog` from the template and releases it | 702 s |
| PublicScan: scans the public apps | 682 s |
| AppDelivery: verifies and promotes it to production by itself | 626 s |
| AppDelivery: aborts a version that serves errors | 355 s |
| AppDelivery: holds production after the rollback | 353 s |
| AppDelivery: creates its repository and builds the first version | 248 s |
| AppDelivery: never promotes an unsigned image | 227 s |
| CI: two pushes in a row / builds, pushes, signs | 158 s / 148 s |
| Policy: pauses one Application / reports controller stays up | 120 s each |

Most of it is waiting:
- fixed pauses: `delivery-test`'s canary pauses twice for `1m`, and the analysis waits 45 s and then counts four times
  at 20 s;
- `Consistently` windows of 90 s to 3 min that prove something does *not* happen;
- a nuclei scan of every template against two hosts.

## Goals

- **B. Shorter waits.** The main run's slowest specs wait less, and each still proves exactly what it proves today.
- **C. A parallel main run.** The main run runs in several Ginkgo processes against the one sandbox. Specs that would
  interfere with each other run `Serial`.
- Target: the main run on GitHub from 97 min to about 40–45 min, and the whole run under about 1.5 h. Local runs
  should gain too, as far as the workstation's sandbox bears it.

## Non-goals

- Several sandboxes per run, sharding the suite over runners: approach A, decided against for now (more runner
  minutes; one `sandbox` check would have to be assembled from several jobs).
- The `alone` runs. They stay as they are: each changes the whole sandbox.
- The basic checks (`checks`).
- Production's behaviour. Production's timings and scans stay as they are.

## Anti-goals

- **A flaky suite.** A parallel run that fails now and then on a pair of specs that interfere is worse than a slow one:
  the `sandbox` check gates `master` and, with releases by tag, every release.
- **A spec that proves less without saying so.** The one accepted reduction is PublicScan's (below). Every other
  shortening must keep the same claim.

## Decided with the user

- **B: only waits get shorter** *(user, 2026-12-14)*. A pause, an interval or a `Consistently` window shrinks only as
  far as the thing it waits for still happens, or would happen, inside it.
- **One exception: PublicScan scans one host in the sandbox, `ntfy`** *(user, 2026-12-14)*:
  - The sandbox scan does not look for real vulnerabilities. Production does, every Sunday, through Cloudflare, on
    `www`, `draw` and `ntfy`.
  - The sandbox scan proves the path: the preflight, the templates loaded (`minTemplates`), findings logged and
    filtered by the accepted list, and the alerts. `ntfy` keeps an accepted finding (`ntfy-web-exposure`), so the
    filter is still proven.
  - The full template set stays. Only `targets` in `system/public-scan/values-dev.yaml` changes, and production's
    list is untouched.
- **C: approach 1, `ginkgo -p` with `Serial`** *(user, 2026-12-14)*. Rejected: fixed groups of labels run as separate
  Ginkgo runs in parallel. The longest group would set the time, its reports would need merging, and the specs on
  shared platform would still have to be found.

## Approaches considered

| | Approach | Trade-off | Verdict |
|---|---|---|---|
| A | Shard the suite over 3–4 runners, each with its own sandbox of only its groups | ~1 h wall clock and lighter sandboxes, but 1.5–2× runner minutes, one `sandbox` check assembled from several jobs, and no gain locally | later, if B and C fall short |
| B | Shorten the waits inside the slowest specs | cheap, helps locally and on GitHub; each change must keep its claim | **this step** |
| C1 | `ginkgo -p` (N processes), interfering specs `Serial` | Ginkgo balances the load and merges the reports; every spec must be audited for shared state | **this step** |
| C2 | Several Ginkgo runs in parallel, one per group of labels | easier to reason about within a group; no load balancing, reports to merge, shared platform still audited | rejected |

## Design

### B: the waits

For each wait, the builder records next to it what it waits for, the measured time of that thing, and the new value
with its margin, at least 2× the longest time measured.

- **`delivery-test`'s canary** (`test/fixtures/apps/delivery-test.yaml`, sandbox only):
  - The `pause: {duration: 1m}` steps shrink to what `gateway-success-rate` needs to see traffic at that weight. The
    background analysis must still reach its failure inside the pauses: "aborts a version that serves errors" depends
    on it.
  - The Kargo Warehouse's `interval: 1m` (how often Kargo looks for new images in zot) shrinks too. It is a fixed wait in
    the first build, the promotion and the unsigned-image spec, and it is the cycle AppDelivery's "does not promote"
    windows must cover, so the windows are set from the new interval.
- **The shared AnalysisTemplates** (`system/argo-rollouts/templates/analysis-template.yaml`: `initialDelay` 45 s,
  `interval` 20 s, `count` 4) serve production's blog too.
  - Production keeps its values.
  - The timings become chart values, and the sandbox's `values-dev.yaml` sets shorter ones.
  - `count` and `failureLimit` stay, so the same number of measurements still decides.
  - The sandbox may also shorten the Gateways' scrape interval (`system/istio-system`'s PodMonitor, 30 s) and the
    queries' rate window (`rate(...[1m])`), as chart values with production's unchanged. The claim stays the same:
    the analysis judges the canary by the Gateway's own request metrics.
  - The rule for "reads nothing" is the one the template's comment already states: **at least two scrapes inside the
    rate window** before the first measurement. So `initialDelay` must be at least the rate window, and the window at
    least two scrape intervals. Otherwise `rate()` is empty, `isNaN` passes, and the measurement proves nothing.
- **`Consistently` windows** (AppDelivery 3 min and 2 min, Policy 2 min, PolicyAlerts 90 s, CI, SupplyChain):
  - Each proves that a controller did *not* act.
  - The window must cover one full cycle of that controller plus margin: Kargo's Freight discovery and promotion
    interval, the ApplicationSet controller's requeue, Kyverno's background scan interval in the sandbox, and so on.
  - The builder reads the cycle from the component's configuration or source and sets the window from it.
  - **When the cycle is event-driven,** the window only has to cover that event's handling plus margin. An event-driven
    cycle is a watch on the object the spec changed; for example, the ApplicationSet controller watches its
    Applications.
  - **When the cycle is a fixed period,** it may be shortened in `values-dev.yaml` and the window set from it, unless
    shortening it loads the cluster. Kyverno's background scan stays at 6 h: a full scan during the suite once slowed
    the API server until k3s restarted.
  - **A window is never lengthened,** and one that cannot cover its cycle stays as it is today, with the gap written in
    its comment. That makes it no weaker than today, and now it says so.
- **Blog (702 s) and AppDelivery's first build (248 s):**
  - Measure first where the time goes: the template, the CI's clone and Buildah build, the signature, Kargo's
    discovery, the Rollout.
  - Shorten only fixed intervals found there: a poll, a discovery interval or a `requeueAfter` set in the sandbox.
  - The build itself is real work and stays.
- **PublicScan:** `targets: [ntfy]` in `system/public-scan/values-dev.yaml`. The spec's assertions on `draw` move to
  `ntfy`, or go if they only checked that a second host was scanned.

### C: the parallel main run

- **Processes:** `just test e2e` takes `--procs N` (default 1), passed to Ginkgo as `-p --procs N`.
  - `just dev` and the sandbox action pass `HOMELAB_E2E_PROCS`. GitHub sets 3.
  - The workstation's default is decided by measurement in this step: 3 if a full run keeps the API server's error
    rate and k3s's restarts where they are with one process, otherwise 1. The number goes into
    `docs/how-to-guides/sandbox-tests.md`.
  - The `alone` runs and production stay at one process.
- **Setup once:** `BeforeSuite` becomes `SynchronizedBeforeSuite`. Process 1 runs today's body (Forgejo's sync,
  waiting for Argo CD and the mesh), and the other processes wait for it.
  - Helpers that create shared fixtures once (Kanidm users, tokens) must be safe to call from several processes:
    create-if-missing, or moved into the synchronized setup.
- **`Serial`:** a spec container is `Serial` if it does any of the following.
  - It restarts, scales, deletes or changes a component that other specs use: Kanidm, OpenBao, Forgejo, Argo CD, the
    Gateways, istiod, ztunnel, CoreDNS, Kyverno, ESO, Prometheus or Loki, cert-manager.
  - It changes cluster-wide state: policies, PolicyExceptions outside its own namespace, ClusterRoles, the cluster
    Secret, an Application's sync policy.
  - It measures something another spec's load would disturb: timing budgets, rate counts, alert counts across
    namespaces.
- **Not `Serial`:** a spec that only reads, or that writes only inside its own namespace or under its own names.
- **The audit:** every top-level `Describe` in `test/e2e` is listed in the step's plan with its verdict and one line
  of reason. The test-scope check (`lab test scope --check`) keeps `Serial` without `alone` legal, since today
  `Serial` appears only with `alone`.
- **Names:** fixtures a spec creates under fixed names (repositories in org `ci`, Kanidm persons, namespaces) must
  not collide with another spec running at the same time. Where two specs share a name, one renames, or both become
  `Serial`.
- **Reports:** Ginkgo merges the processes' reports into the same `--json-report`/`--junit-report` files. The reports'
  names and `e2e-reports` stay. `--poll-progress-after` stays per process.
- **Suite timeout:** `--timeout 2h` stays for now. It is lowered once three GitHub runs show the new time.

### Proving it

- **B:** each changed spec passes on the sandbox with its new values, three times in a row (`just dev --tests '<its
  label>'`), and fails as before when the thing it guards is broken. One deliberate break per changed
  `Consistently`: for example, auto-sync left on in Policy's pause spec must still fail within the new window.
- **C:**
  - Three full runs on GitHub (`gh workflow run sandbox.yaml --ref <branch>`) with `HOMELAB_E2E_PROCS=3`, all green,
    and no spec failing that passes at one process.
  - One full local run with the chosen local default.
  - The main run's time recorded for each.
- **The before and after** go into `docs/how-to-guides/sandbox-tests.md`: the phase table above, updated.

## Constraints

- **The `sandbox` check gates `master`** (`protect-master-sandbox`), and with releases by tag it gates every release.
  This step changes the suite that check runs, so it lands on its own, not inside a release's other work.
- **Workstation memory:** the sandbox's budget is 8 Gi of 12 GB. Parallel specs add API load, not pods, but the API
  server has timed out under load before (14h, 2026-12-14's group switch).
- **Ginkgo** is the one `test/go.mod` pins. `-p` needs no new dependency.
- **`test/scopes.yaml`:** labels and `alone` stay as they are. `Serial` is a property of the spec, not a label.

## Left to the builder

- Each wait's new value, from measurement, and its comment.
- Each spec's `Serial` verdict and its reason.
- How fixture helpers become safe across processes.
- Whether 3 is the right process count on GitHub (4 vCPU, 16 GB), from the three runs. 2 and 4 are fine if measured
  better.

## Calls made without the user

- Approach A stays out of this step (above).
- The workstation's process count is chosen by measurement, not decided in advance.
- The AnalysisTemplates' timings become chart values with sandbox overrides, rather than a sandbox-only copy of the
  templates.
- **Roadmap number 14i:** the next free letter under step 14, Enhancements.
- **The analysis's scrape interval and rate window** may shorten in the sandbox, under the two-samples rule (builder
  check).
- **Kargo's Warehouse interval** shortens in `delivery-test`, and AppDelivery's windows follow it (builder check).
- **`Consistently` windows:**
  - an event-driven watch counts as the cycle;
  - a periodic cycle may shorten in the sandbox, except Kyverno's background scan;
  - a window is never lengthened, and a gap it already has is written down (builder check).
