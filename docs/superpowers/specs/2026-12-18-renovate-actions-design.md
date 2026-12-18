# Renovate on GitHub Actions

Status: designed in chat 2026-12-18 with the user. Replaces step 10d's way of running Renovate (a CronJob in production,
`docs/superpowers/specs/2026-10-20-renovate-design.md`); `renovate.json5` and its rules stay. Decisions marked *(user)*.

## Why

Renovate works on GitHub: its pull requests, its Dependency Dashboard and the checks they run are all there. Today it
runs as a CronJob in production, which has three costs:

- **It waits for its schedule.** A ticked box in the Dependency Dashboard (a major to work on, the nodes' lock early)
  is read only at the next run, up to a night later. Upgrading a major is: tick, read the changelog in its pull
  request, fix it on its branch, `just dev`, label `sandbox`; the first step should take minutes *(user)*.
- **It depends on production.** The bot that bumps the platform stops when the platform does, against the reason this
  repository's CI is on GitHub ([CI on GitHub Actions](../../reference/decisions/ci-on-github-actions.md): what deploys
  the cluster does not run on it).
- **It costs the cluster:** an egress rule, a Falco exception for the tools it installs, the App's key in OpenTofu's
  state and OpenBao, an initContainer minting the token, a deploy group and their tests.

Step 10d weighed Mend's hosted app, Dependabot and bumps by hand, never GitHub Actions: it moved the in-cluster
Renovate it inherited (upstream `master`, aimed at Gitea) to GitHub. `renovatebot/github-action` already existed.

## Approaches

- **In the cluster (today).** The key stays in OpenBao, but runs wait for the schedule and stop with production.
- **GitHub Actions (chosen).** The same Renovate, run by a workflow on GitHub's runners with our App's key in an
  Actions secret: a run starts when a box is ticked, on demand or on the schedule, whatever production's state.
- **Mend's hosted app.** No setup and webhooks for everything, Merge Confidence included, but a third party holds
  write access to the repository, workflows included: rejected again, as in 10d.
- **Forgejo Actions, as upstream.** Its pull requests would open on Forgejo, where nobody works here.

## Design

1. **The workflow** `.github/workflows/renovate.yaml` runs `renovatebot/github-action` (v48.0.3, pinned by SHA as
   every action) with a Renovate version pinned in it, after `actions/create-github-app-token` (v3.4.0) mints an
   installation token from App `duongle-lab-renovate` with today's permissions (contents, pull requests, workflows,
   issues write; checks, statuses read). Renovate's global settings, now in `platform/renovate`'s ConfigMap
   (`platform: github`, the repository from the seed, `onboarding: false`, `requireConfig: required`, the time zone,
   `binarySource: install`, `gitAuthor`), become `RENOVATE_*` variables of the step. Its repository cache is kept with
   `actions/cache`, the way the action's README shows.
2. **Triggers.**
   - `schedule`: `17 16,19,22 * * *` (UTC: 23:17, 02:17 and 05:17 in `Asia/Ho_Chi_Minh`, today's times). The nodes'
     lock rule keeps its Monday window in `renovate.json5`, which reads the time zone.
   - `workflow_dispatch`, for a run by hand (`gh workflow run renovate.yaml`).
   - `issues: [edited]`, only when the issue is the Dependency Dashboard (its title, set in `renovate.json5`), the
     sender is not a bot (Renovate rewrites the dashboard with the App's token, and such an edit triggers workflows:
     without the filter it would trigger itself), the sender has write access, and the edit ticked a box (the body
     gained a `- [x]`).
   - `concurrency`: one group, a new run queued behind the running one, never cancelling it.
3. **The key** *(Claude's call)*: an Actions secret of an environment `renovate` that only `master` may use, so
   neither a pull request's workflow nor another branch reads it. Its catalog entry `renovate.github-app-key` stays
   manual, now set with `gh secret set --env renovate`; the OpenTofu kept value `HOMELAB_GITHUB_APP_KEY`, the
   `infra-secrets` entry and OpenBao's `renovate/github-app` go.
4. **Knowing it stopped** *(user: a read-only watch in the cluster)*: GitHub disables a fork's or an idle repository's
   scheduled workflows silently, and a failed run only mails whoever edited the cron. `platform/renovate` becomes a
   watch: a CronJob every 4 hours *(user)* (`curlimages/curl` with jq, or another pinned image the repository already uses) asks
   GitHub's public API, with no token, whether the workflow is `active` and when its last successful run started, and
   exits non-zero when it is not active or that run is older than 26 hours (a whole night missed). Alert
   `RenovateStale` from kube-state-metrics' `kube_cronjob_status_last_successful_time` older than 9 hours (two of its
runs missed), or absent,
   the way `SecretRotationOverdue` reads its CronJob; it reaches ntfy and Telegram like every alert. Its egress stays
   443 to GitHub; it needs no Falco exception.
5. **Its pull requests come complete** *(user)*: `postUpgradeTasks` (allowed by the global `allowedCommands`) run, on
   the update's branch, what the basic checks would otherwise fail on: `scripts/vendor-crds <component>` after a chart
   bump (the check `crds`), and the recomputed `homelab/trivy-config` hash after a Trivy Operator bump
   (`TestTrivyOperatorRender`). Their output is committed by Renovate itself, so it keeps rebasing the branch. The tools
   they need (bash, `helm`, `yq`) are installed in Renovate's container by containerbase. On GitHub's runners this needs
   no Falco exception or egress, which in the cluster it would.
6. **The changeover**, so Renovate never runs twice or not at all: one pull request adds the workflow, the watch and
   the removal of the in-cluster run; the CronJob goes when production deploys that release. Until then the workflow's
   scheduled and dashboard runs skip unless the repository variable `RENOVATE_ON_ACTIONS` is `true`, set by hand after
   that deploy; its first runs are `workflow_dispatch` runs by hand, never beside the CronJob's. The Dependency
   Dashboard stays the same issue: Renovate finds it by its title among the issues its own App opened, and the App does
   not change. The key's old copies (OpenTofu's state, OpenBao) are
   deleted at that deploy, and the App's key is rotated once afterwards, so the copy that sat in the cluster is no
   longer valid.
7. **The records.** `docs/reference/decisions/renovate-in-cluster.md` is replaced by a record of this decision (the
   four approaches above); `docs/how-to/operate/renovate.md` gives the major's upgrade path (tick, the run, the
   changelog, the fix, `just dev`, the label); CLAUDE.md's roadmap line for 10d points here.

## Tests

- Offline: the workflow's triggers, its `issues` filter (a bot's edit, an edit with no ticked box and another issue
  do not run it), its pinned versions, the environment, and the cron equal to today's times in the time zone;
  `TestRenovateRunsSpaced` and `TestRenovateLockMaintenanceInRun` read the workflow's cron instead of the CronJob's;
  the watch's render, its alert's expression (promtool), its egress.
- `zizmor` (the check `workflows`) passes on the workflow, its `issues` trigger included.
- The sandbox runs the watch (group of `platform/renovate`): against this repository's real workflow it succeeds.
- Once merged: a `workflow_dispatch` run ends with no repository problem in the dashboard, and ticking a box opens its
  pull request within minutes.

## Not in scope

- Merge Confidence (Mend's token), automerge, and Renovate's own pull requests on Forgejo.
- ghcr.io's 429s: measured on the runners first; the host rule stays as it is.
