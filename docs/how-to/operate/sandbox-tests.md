# Sandbox tests

`just dev` first checks the host ([Requirements](../install/requirements.md): `scripts/sandbox-preflight`), then builds or
updates the sandbox and runs the specs the branch's changes can affect. The cluster tests are
Ginkgo specs in `test/e2e` (one top-level `Describe` each, named after the test it was); each carries labels, on its
top-level container only, from the fixed list in `test/scopes.yaml` (`labels:`): where it may run (`sandbox`, `testbed`,
`production`), what it proves (`logs`, `sso`, `kiali`, …) and `alone` for those that run by themselves.

| Command | Runs |
|---|---|
| `just dev` | The specs `test/scopes.yaml` maps the branch's changes to (`git diff origin/master...HEAD`), plus `smoke`; nothing when every change is skipped (docs and the like); the whole suite when a file is in no entry |
| `just dev --full` | The whole suite on the existing sandbox: after merging into `master` |
| `just dev-fresh` | `just dev-clean`, then the whole suite on a new sandbox: before a release |
| `just dev --tests '<label filter>'` | Exactly those specs (a Ginkgo label filter, examples below); a filter that does not parse, names a label outside `labels:` or selects no sandbox spec is refused |
| `just dev --revision <sha>` | The same selection, syncing that commit without pushing branch `sandbox` (what GitHub Actions runs, [CI](ci.md)); it must be the commit checked out (HEAD), because the specs and their scope come from the checkout |
| `just test e2e --env <sandbox\|testbed\|production> [--labels '<filter>'] [--focus <regex>] [--verbose]` | The suite against an environment's cluster as it is, no build; `--env` is required, and `&& <env>` is added to the filter |

## Groups: the sandbox runs what the specs need

The sandbox is for testing what is being built, so a run deploys only the **core** (Argo CD's config, Istio,
cert-manager, the volumes, External Secrets, OpenBao, Kanidm, Kyverno (every run is under Enforce, as production is),
Excalidraw as the specs' sample workload, and every
CRD from `system/crds`) and the **groups** its
specs need; everything else is removed. One file says which: `test/scopes.yaml`'s `core:` and `deployGroups:`
(`docs/superpowers/specs/2026-11-20-sandbox-groups-design.md`). A group goes in when:

- a selected spec carries one of its `labels` (a spec's every label counts: `BackstageTemplate` carries `ci`, so
  `--tests ci` also deploys `backstage`);
- the branch changes one of its components (compared with `--base`): an upgrade is tested before production;
- `--apps` names it: `just dev --apps paperless,opencloud`, `--apps all` for every group;
- a deployed group `needs` it (`backstage` needs `ci`, which needs `git`).

`just dev` prints them (`groups '...'`; `lab test scope ... --groups` prints the same) and refuses a name that is no
group. A group left out is removed before the new groups deploy, so the two never share the node's memory: the cluster
Secret loses its label `homelab/group-<name>` and Argo CD deletes its Applications (`scripts/sandbox-drop-groups` waits
for them: a namespace deleted while its Application remains is created again), then `just dev` deletes its namespaces,
volumes included, and the bootstrap deploys the new ones (`scripts/sandbox-remove-namespaces`:
Argo CD keeps a dropped component's cluster-wide objects, so it first deletes the webhook configurations and
APIServices calling a service in a namespace that goes or went; a controller that goes with its namespace leaves the
objects it finalizes, so after three minutes it clears the finalizers left in a namespace still Terminating, and fails
the run if one still stays). lab's image is built only with
`backup` (the scheduled rotation) and Backstage's only with `backstage`. `--full`, `just dev-fresh` and GitHub Actions'
release, retarget and on-demand sandboxes (`--apps all`) deploy every group, so `master` is still proven on everything
together.

A spec whose labels need a group that is not deployed skips, naming the group; a group the run asked for but the
cluster lacks fails its specs instead. In the sandbox `lab secrets rotate --all` skips the secrets whose readers'
namespaces are gone ("not deployed here").

A new label goes in `core.labels` (its specs need nothing more) or in a group's `labels`; a new component in the core
or in one group, with its directory or app file in that group's generator in `system/argocd/values-dev.yaml`
(`just cli check` and `TestArgoCDSandboxGroups` fail otherwise). A spec that names another group's namespace needs
one of that group's labels, or checks it with `appDeployed` (`TestSpecsNamespacesDeployed`).

On a running sandbox `just dev` applies the commit's `system/crds` before it pushes the commit
(`infra/_modules/argocd/apply-crds.sh`): a component that stops rendering a CRD would otherwise have Argo CD prune it,
with every object of its kind.

### What a run deploys, measured

On 2026-11-19 a `just dev --tests delivery` run deployed the whole platform: the k3d node held 10–11.6 GiB of its
12.66 GiB, and with no room left for the page cache it re-read its files without pause, **2.5 TB read and 135 GB
written in 66 minutes** (0.6–1 GB/s): the workstation's disk at 100%, k3s losing its leases, new pods' DNS failing. On
2026-11-20, with groups, from scratch (`just dev-clean`, then `just dev --tests ci`: the in-cluster CI's Buildah builds,
the heaviest load `dev` has; `docker stats` of the node every 15 s):

| | Whole platform (2026-11-19) | Groups `backstage ci git` (2026-11-20) |
|---|---|---|
| Applications | every one | 16 |
| First sync, from the ApplicationSets to every Application synced and healthy | about 20 minutes | 7 min 26 s |
| Node memory | 10–11.6 GiB (79–92%) | at most 8.08 GiB (64%), 7.1 GiB on average |
| Block reads | 0.6–1 GB/s | 2.4 MB/s on average, 22.6 MB/s at most (15 s) |
| Block writes | 34 MB/s | 17 MB/s |
| Specs | | 15 passed in 16.5 minutes |

`just dev --tests logs` (groups `metrics observability`, 15 Applications) passed its 13 specs in 3.6 minutes on a
synced sandbox.

### Runs that fit the node's memory

`test/scopes.yaml`'s `memory:` estimates what a run needs: the core's and each group's pods' working sets (`memory:`
under each group), summed by namespace on a settled sandbox (`kubectl top pods -A`), and `budget`, what a run may reach.
The budget comes from runs that ran on 2026-12-04: `sso && !(paperless || opencloud) || matrix` (about 8.05 GiB of
estimates) passed, while `sso || matrix` (about 8.9 GiB: paperless and OpenCloud with Backstage, the CI and the app road)
timed the API server out during the bootstrap, the node at 10.8 of its 12.66 GiB and 400% CPU; k3s, containerd and the
page cache hold about 4 GiB beyond the pods. `just dev` prints the estimate after the groups, and past the budget a
warning with smaller runs, each a `just dev --tests` that fits (the specs needing the most first, each into the first
run it fits or adds nothing to; `--apps` and the branch's changed groups in every run):

```text
lab test scope: WARNING: the core and groups need about 8.7Gi, over the sandbox's 8.0Gi (test/scopes.yaml memory): ...
  just dev --tests '(sso && grafana) || ... || matrix || ...'  # actualbudget backstage ci ..., about 8.0Gi
  just dev --tests '(sso && paperless)'  # paperless, about 3.3Gi
```

It only warns: the run goes on, and `--full` (`just dev-fresh`) still deploys every group (about 9.5 GiB), which
GitHub Actions' larger runners hold; locally, run its proposed runs instead. `lab test scope --check` fails a group
without an estimate. Measure a new group, or one whose workload changed, with it deployed and settled (five minutes
after its sync), and move the budget only on a run that passed or failed on memory.

Before closing WSL, `just dev-stop` stops the sandbox so it stays stopped (Docker would start it with WSL); the next
`just dev` rebuilds it from scratch.

For example, the Loki and OpenBao specs only, then Kiali's (`sso && kiali`: a family and an extra label):

```sh
just dev --tests 'logs || secrets'
just dev --tests 'sso && kiali'
```

Specs labelled `alone` (NodeRestart restarts the node) never run with the others: `just dev` runs the main run with
`&& !alone`, then each alone spec the filter reaches in its own Ginkgo run, in `alone:`'s order, so a failure or a
timeout names its own spec (`--tests 'logs || node-restart'` runs `logs`, then `node-restart` alone).

### Parallel processes

The main run spreads its specs over Ginkgo processes: `just test e2e --procs N` (default 1), which `just dev` takes from
`HOMELAB_E2E_PROCS` (default 1); GitHub Actions' sandbox sets 3. The setup (the Forgejo sync, Backstage's token, the
test accounts' passkeys) runs once, on the first process, before any spec. Specs that disturb the others (they cut
Loki, delete OpenBao's or Alertmanager's pods, make Kyverno's admission unreachable, restart Backstage) are `Serial`:
Ginkgo runs them after the parallel ones, one at a time; `TestE2EAloneIsSerial` keeps the list
(`test/offline/e2e_serial_test.go`, each with its reason), and an `alone` spec is always `Serial` too.

Measured on GitHub's runner (the whole suite, `--apps all`):

| Run | Main run | Sandbox job |
|---|---|---|
| Release 6, 1 process (2026-12-13) | 5809 s | |
| Release 7, 1 process (2026-12-15) | 5617 s | 2 h 30 min |
| 14i, 3 processes, shorter windows (2026-12-14; failed: three specs on rate limits and a sign-in) | 2802 s | 63 min |
| 14i, 3 processes (2026-12-15; failed: TrivyOperator timed out after its 30 minutes) | 3596 s | 77 min |

The shorter windows (`delivery-test`'s canary pauses and Warehouse, Policy's pause, the sandbox's analysis timings in
`system/argo-rollouts/values-dev.yaml`) saved a few minutes (AppDelivery's abort spec 727 → 480 s, its unsigned spec 187 → 126 s), the processes the rest. Locally the
default stays 1: three processes on the 12 GB sandbox were not measured over a whole suite (`HOMELAB_E2E_PROCS=3 just
dev --tests '<filter>'` for a smaller one). Images the runner itself copies (`cosign copy` in SupplyChain and
AppDelivery) and the specs' old alpine come from `public.ecr.aws`: Docker Hub's anonymous limit and mirror.gcr.io's quota
refused GitHub's shared addresses once three processes pulled together.

Each spec has its own timeout (`SpecTimeout`, sized from the measured durations), and Ginkgo prints a progress report
for a spec still running after a minute, every 30 seconds; a filter that selects nothing fails (`--fail-on-empty`).
JUnit and JSON reports land in `test/reports/e2e/` (git-ignored; GitHub Actions uploads them as `e2e-reports`).

To see what a branch would run without running it:

```sh
cd cli && go run ./cmd/lab test scope                  # the main run's filter
cd cli && go run ./cmd/lab test scope --alone --each   # the alone runs afterwards, one per line
cd test && go tool ginkgo run --dry-run -v --label-filter '(logs) && sandbox' ./e2e   # the specs a filter selects
```

## Checking a branch's scope

Before a branch's sandbox run, work out from the diff which specs the change can affect, and the specs it needs that
do not exist yet, then compare with what `lab test scope --base origin/master` selects:

- a spec you expect that the scope misses is a gap in `test/scopes.yaml`: fix the entry in the same pull request;
- a scope much wider than the change (a shared path mapped to `full`) is worth narrowing when the narrower entry still
  holds what the path feeds;
- a failure in a release candidate's whole suite (`sandbox-rc`) in a spec a pull request's scoped run did not select is
  the same gap, found late: fix the entry that missed it.

## Adding a component or a spec

Add a component's paths to a group in `test/scopes.yaml` (a label filter of the specs that cover it), or to `skip`.
A new spec is a top-level `var _ = Describe("Name", Label(...), func() { ... })` in `test/e2e` with its environment
labels and its family, each `It` with `SpecTimeout`, every wait on the spec's context (`kube.*`, `Eventually(ctx, …)`,
`exec.CommandContext`). `just cli check` (a basic check) fails while a component is in no entry, a label is outside
`labels:` or labels no spec, or a filter selects no spec.
