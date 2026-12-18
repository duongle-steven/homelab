# Renovate on GitHub Actions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Renovate runs from a GitHub Actions workflow (on a schedule, by hand and when a Dependency Dashboard box is
ticked), its pull requests arrive with their CRDs and Trivy hash regenerated, and the cluster keeps only a read-only
watch that alerts `RenovateStale`.

**Architecture:** `.github/workflows/renovate.yaml` mints an installation token for App `duongle-lab-renovate` and runs
`renovatebot/github-action` with a global config file `.github/renovate-global.json5`; `renovate.json5` keeps the
repository's rules and gains `postUpgradeTasks`. `platform/renovate` stops running Renovate and becomes a CronJob running
`lab renovate watch` (lab's image) every 4 hours, with a PrometheusRule on its last success. The App's key leaves
OpenTofu and OpenBao for an Actions environment secret.

**Tech Stack:** GitHub Actions, Renovate (latest stable), Go (`cli/`, `lab`), Helm wrapper chart, PrometheusRule,
Ginkgo e2e, Go offline tests.

**Spec:** `docs/superpowers/specs/2026-12-18-renovate-actions-design.md`

## Global Constraints

- Actions pinned by commit SHA with the version in a comment, as every workflow here; `renovatebot/github-action`
  v48.0.3, `actions/create-github-app-token` v3.4.0 (check for newer at implementation: latest stable rule).
- Renovate's version: the latest stable release at implementation (`gh api repos/renovatebot/renovate/releases/latest`),
  pinned exactly in the workflow's `renovate-version`, and found by Renovate itself (`TestRenovateManagers`).
- Schedule: `17 16,19,22 * * *` (UTC), which is 23:17, 02:17 and 05:17 in `infra/production/cluster/config.json`'s
  `timezone` (`Asia/Ho_Chi_Minh`).
- App token permissions exactly: contents, pull-requests, workflows, issues `write`; checks, statuses `read`; only this
  repository.
- Environment `renovate`, deployment branches `master` only; secret `RENOVATE_APP_PRIVATE_KEY`; the App's client ID
  `Iv23liR3yFE2sOThOMAd` as a workflow literal (it is no secret: `platform/renovate/values.yaml` holds it today).
- Repository variable `RENOVATE_ON_ACTIONS`: scheduled and dashboard runs do nothing unless it is `true`;
  `workflow_dispatch` always runs.
- `concurrency: {group: renovate, cancel-in-progress: false}`.
- Watch: every 4 hours (`0 */4 * * *` in the cluster's time zone), fails when the workflow is not `active` or its last
  successful run started more than 26 hours ago; `RenovateStale` when the CronJob's last success is older than 9 hours,
  or it has none 9 hours after its creation.
- Nothing names the owner or the domain literally outside `config.json` (`scripts/check-env-config`); the workflow uses
  `github.repository`, the watch `global.seedRepository`.
- Every commit ends with the session's two attribution lines. Not a major *(user, 2026-12-18)*: the manual steps are all
  on GitHub and one person runs the homelab, so no `!` and no `Upgrade:` footer; the how-to's changeover holds the steps.
- Execution: Native (superpowers:executing-plans) *(user)*.

## Review Focus

1. Renovate's own dashboard edit (sender a bot, App token) triggering the workflow again: it must not run (Task 2, `TestRenovateGate`).
2. Someone without write access ticking or editing the dashboard (an issue's body is editable by its author only, but a
   comment or title edit also fires `edited`): no run unless a box went from `[ ]` to `[x]` and the sender has write
   (Task 2, `TestRenovateGate` on recorded payloads).
3. GitHub's API answering 403 (rate limit) or 404 (workflow file renamed) to the watch: it must fail loudly, not report
   healthy (Task 1 tests).
4. `postUpgradeTasks` on a branch that bumps no chart, or a chart with no CRDs: the commands still succeed and commit
   nothing (Task 4 test: `scripts/vendor-crds` and `scripts/trivy-config-hash` leave a clean tree on `master`).
5. The two Renovates (CronJob and workflow) never both scheduled: before `RENOVATE_ON_ACTIONS` is set the scheduled run
   skips (Task 2, `TestRenovateGate`), and the CronJob is gone from the same commit (Task 5, `TestRenovateWatchRender`).

---

### Task 1: `lab renovate watch`

**Files:**
- Modify: `cli/internal/guard/github.go` (two methods)
- Create: `cli/internal/cli/renovate.go`, `cli/internal/cli/renovate_test.go`
- Modify: `cli/internal/cli/root.go` (register the command)

**Interfaces:**
- Produces: `func (g GitHub) WorkflowState(ctx context.Context, repository, file string) (string, error)` (GET
  `/repos/{repository}/actions/workflows/{file}`, field `state`); `func (g GitHub) LastSuccessfulRun(ctx
  context.Context, repository, file string) (time.Time, bool, error)` (GET `.../workflows/{file}/runs?status=success&per_page=1`,
  `run_started_at` of the first, `false` when none); command `lab renovate watch --repository <owner/repo> --workflow
  <file> --max-age <duration>` that prints `workflow <file>: <state>, last success <RFC3339|never>` and exits non-zero
  when the state is not `active` or the success is older than `--max-age` or missing. `GITHUB_API_URL` overrides the
  base URL (tests), default `https://api.github.com`.

- [ ] **Step 1: Write the failing tests** in `cli/internal/cli/renovate_test.go` with an `httptest.Server`:
  `TestRenovateWatchHealthy` (active, success 3h ago, `--max-age 26h` → exit 0, output contains `workflow renovate.yaml: active`),
  `TestRenovateWatchStale` (success 27h ago → error naming the age), `TestRenovateWatchNever` (no runs → error with
  `never`), `TestRenovateWatchDisabled` (state `disabled_inactivity` → error naming the state),
  `TestRenovateWatchAPIErrors` (403 and 404 → error, never exit 0).
- [ ] **Step 2: Run** `go -C cli test ./internal/cli -run TestRenovateWatch` — Expected: FAIL (command not defined).
- [ ] **Step 3: Implement** the two methods (reuse `getOptional`'s error handling) and the command (cobra, like
  `secrets.go`), with the clock injectable for the tests.
- [ ] **Step 4: Run** the same command — Expected: PASS; then `just cli::test cli::check` — Expected: PASS (gosec too).
- [ ] **Step 5: Commit** `feat(lab): renovate watch`.

### Task 2: Renovate's global config and the workflow

**Files:**
- Create: `.github/renovate-global.json5`, `.github/workflows/renovate.yaml`, `.github/scripts/renovate-gate`
- Modify: `scripts/lint` (validate the global file instead of the chart's ConfigMap), `test/offline/renovate_test.go`

**Interfaces:**
- Produces: the global file (`platform: github`, `onboarding: false`, `requireConfig: required`, `forkProcessing:
  enabled`, `binarySource: install`, `repositoryCache: enabled`, `gitAuthor` as in today's chart, `allowedCommands`
  from Task 4 left as an empty list here); the workflow's jobs `gate` (outputs `run: true|false`) and `renovate`
  (`needs: gate`, `if: needs.gate.outputs.run == 'true'`, `environment: renovate`); env `RENOVATE_REPOSITORIES` =
  `${{ github.repository }}`, `RENOVATE_TIMEZONE` read from `config.json` in a step.
- `.github/scripts/renovate-gate <event-name> <event.json>` prints `run=true|false` (for `$GITHUB_OUTPUT`): `true` for
  `workflow_dispatch`; for `schedule` only when `RENOVATE_ON_ACTIONS=true`; for `issues` only when that variable is
  true, the issue's title is the dashboard's (`dependencyDashboardTitle` in `renovate.json5`, default
  `Dependency Dashboard`), `sender.type` is not `Bot`, `RENOVATE_SENDER_PERMISSION` (from the collaborators API, read by
  the step) is `admin|maintain|write`, and the new body has more `- [x]` than `changes.body.from`.

- [ ] **Step 1: Write the failing tests** in `test/offline/renovate_test.go`:
  `TestRenovateWorkflowTriggers` (yq on the workflow: `schedule[0].cron == "17 16,19,22 * * *"`, `workflow_dispatch`
  present, `issues.types == [edited]`, `concurrency` as constrained, job `renovate` has `environment: renovate`, every
  `uses:` pinned to 40 hex chars); `TestRenovateWorkflowRunsAtNight` (the cron's UTC hours converted with `config.json`'s
  `timezone` are exactly 23, 2, 5: replaces the CronJob half of `TestRenovateRunsSpaced`);
  `TestRenovateGate` (table on recorded payloads in `test/offline/testdata/renovate-gate/`: dispatch → true; schedule
  without variable → false, with → true; a bot's edit → false; a box ticked by a writer → true; by a reader → false; an
  edit unticking a box → false; another issue's title → false); `TestRenovateGlobalConfig` (the global file's keys
  above, `platform/renovate` no longer renders a `renovate-config` ConfigMap).
- [ ] **Step 2: Run** `go -C test test ./offline -run 'TestRenovate(Workflow|Gate|GlobalConfig)'` — Expected: FAIL.
- [ ] **Step 3: Write** the gate script (bash, jq), the global file and the workflow: gate job (checkout with
  `persist-credentials: false`, permission lookup with `GITHUB_TOKEN`, `permissions: {contents: read, issues: read}`),
  renovate job (`actions/create-github-app-token` with the constrained permissions and `repositories:` this one, a step
  exporting `RENOVATE_TIMEZONE`, `actions/cache` restore/save of `/tmp/renovate/cache/renovate/repository` with the
  README's ownership fix for user 12021, `renovatebot/github-action` with `configurationFile:
  .github/renovate-global.json5`, `renovate-version`, `token:` the minted one).
- [ ] **Step 4: Run** the tests — Expected: PASS; `scripts/lint` and `scripts/ci-check workflows` (zizmor) — Expected:
  PASS. A zizmor finding on the `issues` trigger is fixed, not ignored, unless it is the trigger itself, which then
  gets an inline `# zizmor: ignore[...]` with the reason (the gate).
- [ ] **Step 5: Commit** `feat(renovate): a workflow on GitHub Actions`.

### Task 3: Renovate's version found by Renovate

**Files:** Modify: `test/offline/renovate_test.go` (`TestRenovateManagers`), `renovate.json5` only if needed.

- [ ] **Step 1:** Change `TestRenovateManagers`'s last block: drop the two `platform/renovate/values.yaml` images,
  assert `deps[".github/workflows/renovate.yaml"]` contains Renovate (the github-actions manager's `renovate-version`
  extraction) and the two actions.
- [ ] **Step 2: Run** it — Expected: FAIL until Task 2's workflow exists, then PASS. If Renovate does not extract
  `renovate-version`, add a `customManagers` regex for it (datasource `docker`, `ghcr.io/renovatebot/renovate`) and
  rerun — Expected: PASS.
- [ ] **Step 3: Commit** `test(renovate): its own version is managed`.

### Task 4: Pull requests come complete

**Files:**
- Create: `scripts/trivy-config-hash`
- Modify: `renovate.json5`, `.github/renovate-global.json5` (`allowedCommands`), `test/offline/renovate_test.go`,
  `test/offline/trivy_operator_test.go`

**Interfaces:**
- Produces: `scripts/trivy-config-hash [--write]`: prints, or writes with `yq -i`, `homelab/trivy-config` into
  `system/trivy-operator/values.yaml`, `values-local.yaml` (render env `testbed`) and `values-dev.yaml` (env `dev`),
  computed exactly as `TestTrivyOperatorRender` does (sha256 of the two ConfigMaps' `sort_keys | to_json(0)` joined by a
  newline, first 16 hex).
- `renovate.json5` packageRules: helmv3 and helm-values updates under `system/**`, `platform/**` get
  `postUpgradeTasks: {commands: ['scripts/vendor-crds'], fileFilters: ['system/crds/**'], executionMode: 'branch',
  installTools: {helm: {}, yq: {}}}`; updates under `system/trivy-operator/**` add `scripts/trivy-config-hash --write`
  with `fileFilters: ['system/trivy-operator/values*.yaml']`. `allowedCommands`: `^scripts/vendor-crds$`,
  `^scripts/trivy-config-hash --write$`.

- [ ] **Step 1: Write the failing tests:** `TestTrivyConfigHashScript` (`scripts/trivy-config-hash` prints the three
  values the files hold on a clean tree; `--write` on a clean tree changes nothing: `git diff --quiet`);
  `TestRenovatePostUpgradeTasks` (with `renovateRules`: a helmv3 minor in `system/cert-manager/Chart.yaml` carries the
  vendor command; one in `system/trivy-operator/Chart.yaml` carries both; an app file's image carries none; every
  command matches a global `allowedCommands` regex).
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement** the script and the rules. Check `installTools` names `helm` and `yq` against containerbase
  by running the pinned Renovate image once: `docker run --rm --entrypoint bash ghcr.io/renovatebot/renovate:<v> -c
  'install-tool helm <v> && install-tool yq <v> && helm version && yq --version'` — Expected: both print versions; if
  `yq` is not a containerbase tool, the script falls back to the one `scripts/vendor-crds` already requires, recorded
  as a ruling.
- [ ] **Step 4: Run** the tests — Expected: PASS; `renovate-config-validator --strict renovate.json5` and the global
  file — Expected: valid.
- [ ] **Step 5: Commit** `feat(renovate): pull requests carry their CRDs and Trivy hash`.

### Task 5: `platform/renovate` becomes the watch

**Files:**
- Modify: `platform/renovate/Chart.yaml` (no Renovate dependency), `platform/renovate/values.yaml`, add
  `values-dev.yaml` (`image: homelab-lab:dev`, like `platform/secrets-rotation`)
- Create: `platform/renovate/templates/cronjob.yaml`, `templates/prometheus-rule.yaml`
- Delete: `platform/renovate/files/github-token.js`, `templates/github-app.yaml`, `test/offline/renovate_token_test.go`
- Modify: `system/falco/values.yaml` (drop `renovate-containerbase-tools`), `.cluster-scan-accepted.yaml`,
  `.trivyignore.yaml` and `system/trivy-operator/values.yaml` (Renovate's image is gone from the cluster),
  `system/argocd/values-dev.yaml` and `test/scopes.yaml` (deploy group `renovate`: components `[platform/renovate]`,
  memory `10Mi`, labels `[renovate]`; remove `platform/renovate/**` from the smoke list), `catalog/platform.yaml`
  (description), `flake.nix` comment, `test/offline/renovate_test.go`
- Create: `test/e2e/renovate_test.go`

**Interfaces:**
- Consumes: Task 1's command.
- Produces: CronJob `renovate-watch` (lab's image from `values.yaml`'s `image`, same digest as
  `platform/secrets-rotation`; restricted securityContext; args `renovate watch --repository <from global.seedRepository>
  --workflow renovate.yaml --max-age 26h`), PrometheusRule `renovate` with `RenovateStale` (warning; the
  `SecretRotationOverdue` shape with 9 hours), egress unchanged (443).

- [ ] **Step 1: Write the failing tests:** offline `TestRenovateWatchRender` (CronJob schedule `0 */4 * * *`, time zone
  from `global.timezone`, args, no Secret or ExternalSecret rendered, image equal to secrets-rotation's in prod and
  `homelab-lab:dev` in dev), `TestRenovateStaleRule` (promtool test: fires 9h after the last success, and when absent 9h
  after creation; silent at 8h); replace `TestRenovateNotInTheSandbox` with `TestRenovateWatchInTheSandbox` (group
  `renovate` deploys `platform/renovate`); delete `TestRenovateGitHubApp`, `TestRenovateTokenEgress`,
  `TestRenovateConfig`'s chart half, `TestRenovateGHCR`'s env half, `TestRenovateScopeFromSeed`'s chart half (their
  intent moves to Task 2's tests); e2e `RenovateWatch` (label `renovate`): creates a Job from the CronJob, waits for it
  to end, asserts its log matches `^workflow renovate.yaml: \w+, last success ` (GitHub reached and parsed, whatever
  the verdict).
- [ ] **Step 2: Run** the offline tests — Expected: FAIL.
- [ ] **Step 3: Implement** the chart, the group, the removals.
- [ ] **Step 4: Run** `go -C test test ./offline -run 'TestRenovate|TestTrivy|TestFalco|TestScopes'`, `scripts/ci-check
  render policy mesh env-config` — Expected: PASS. Then from the main checkout `just dev --tests renovate` — Expected:
  `RenovateWatch` passes.
- [ ] **Step 5: Commit** `feat(renovate): the cluster only watches Renovate's workflow`.

### Task 6: The key leaves OpenTofu and OpenBao

**Files:** `infra/_modules/secrets/main.tf` (drop the `github_app_key` kept value and its map entry),
`infra/production/secrets/terragrunt.hcl`, `docs/how-to/install/staging-example/secrets/terragrunt.hcl`,
`platform/infra-secrets/values.yaml` (drop `renovate/github-app`), `infra/justfile` comment,
`cli/internal/rotate/catalog.yaml` (`renovate.github-app-key`: manual, where = environment secret, steps with `gh secret
set RENOVATE_APP_PRIVATE_KEY --env renovate`, no readers in the cluster; `renovate.token`: minted per run by
`create-github-app-token`, revoked when the job ends), `cli/internal/rotate/opentofu_test.go`, `rotate_test.go`.

- [ ] **Step 1:** Update the rotate tests to the new entry (no `refresh renovate/renovate-github-app`) — Run `go -C cli
  test ./internal/rotate` — Expected: FAIL.
- [ ] **Step 2:** Change the catalog and the OpenTofu module — Expected: the rotate tests, `lab secrets check`
  (`scripts/ci-check rotation-catalog`), `just infra check` and `scripts/ci-check secret-stores` PASS.
- [ ] **Step 3: Commit** `refactor(secrets): the Renovate App key is a GitHub environment secret`.

### Task 7: Docs and records

**Files:** new `docs/reference/decisions/renovate-on-github-actions.md` replacing `renovate-in-cluster.md` (its links:
`grep -rl renovate-in-cluster docs CLAUDE.md mkdocs.yml`), `docs/how-to/operate/renovate.md` (setup: the environment
with its branch policy and secret, the variable; a major's path: tick, run, changelog, fix, `just dev`, label; the
changeover below; `RenovateStale`), `docs/how-to/operate/alerts.md`, `docs/explanation/ci-and-delivery.md`,
`docs/reference/architecture/networking.md`, every other page `grep -rln "platform/renovate\|CronJob.*Renovate\|Renovate.*CronJob" docs`
names, `CLAUDE.md` (roadmap 10d's line points to this spec; Ideas unchanged), regenerated pages (`lab docs generate`,
`lab catalog generate`).

- [ ] **Step 1:** Write the record (Context, Decision, the four Alternatives from the spec, Consequences, What would
  change it, Sources) — Run `go -C test test ./offline -run 'TestDecisionRecordsFormat|TestExplanationAreas|TestDocs'`
  — Expected: PASS.
- [ ] **Step 2:** The rest of the files; `scripts/ci-check docs docs-generated` — Expected: PASS.
- [ ] **Step 3: Commit** `docs(renovate): on GitHub Actions`.

### Task 8: The whole branch

- [ ] `scripts/ci-check all` — Expected: PASS.
- [ ] From the main checkout: `just dev` (its scope), split if over the memory budget — Expected: PASS.
- [ ] Final whole-branch review (fresh reviewer), fixes, pull request labelled `sandbox` (it changes CI).

## The changeover (after the merge, by hand, in the how-to)

1. Create environment `renovate` (branch `master` only) and its secret from the App's current key (1Password).
2. `gh workflow run renovate.yaml`: the run ends with no repository problem; the dashboard is #262 still.
3. lab's image build on `master` (`lab-image.yaml`); a pull request pins its digest in `platform/secrets-rotation`
   and `platform/renovate` (one value each, same digest).
4. Release and deploy: the CronJob `renovate` goes, `renovate-watch` arrives; `RenovateStale` stays quiet.
5. `gh variable set RENOVATE_ON_ACTIONS --body true`; tick a box: its pull request opens within minutes.
6. Rotate the App's key once (the old one sat in OpenTofu's state and OpenBao): `lab secrets rotate
   renovate.github-app-key`'s steps.
