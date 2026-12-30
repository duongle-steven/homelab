# Renovate for our own apps Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** a weekly Renovate in the cluster opens pull requests on the repositories of Forgejo's org `ci` that ask for it, and can never write their default branch.

**Architecture:** `lab infra forgejo sync` keeps user `renovate`, protects each repository holding a `renovate.json5` and only then gives it to team `updates`. `platform/renovate` gains CronJob `renovate-apps` beside `renovate-watch`. The golden path and the app road stay as they are.

**Tech Stack:** Go (forgejo-sdk v4), Helm, Renovate 45.60.0, OpenBao through ESO, Ginkgo.

**Spec:** `docs/superpowers/specs/2026-12-30-renovate-apps-design.md`

## Global Constraints

- Executed natively, one fresh reviewer at the end; the pull request after `fix/ci-push-step` merged.
- Image `ghcr.io/renovatebot/renovate`, version equal to `.github/workflows/renovate.yaml`'s `renovate-version`.
- Schedule `0 22 * * 0` in `global.timezone`; `activeDeadlineSeconds: 3300`; `concurrencyPolicy: Forbid`.
- Token scopes: `write:repository`, `write:issue`, `read:user`, `read:organization`; OpenBao path `renovate/forgejo-token`; catalog entry `forgejo.renovate-token`, period `2160h`, `workstation: true`.
- User `renovate`, team `updates`, marker file `renovate.json5`, commit status `ci/pipeline`, people's teams `Owners` and `developers`.
- No real address of the football club's site, no open weakness, in any file or commit.
- Falco's exception covers `/opt/containerbase/tools/` only, unless the sandbox shows another path a run needs.

## Review Focus

- A repository loses its `renovate.json5`: the next `sync` takes it back from team `updates`, its protection stays (Task 1).
- Someone loosens the protection by hand (another pusher, the status check off): `sync` restores it (Task 1).
- An empty repository with no default branch yet: `sync` skips it without failing the deploy (Task 1).
- No repository opted in: a run ends successfully and nothing alerts (Task 4).
- The first deploy, before `sync` wrote the token: the CronJob waits for its Secret and heals without help (Task 2).

---

### Task 1: `sync` keeps user `renovate`, the protections and team `updates`

**Files:** modify `cli/internal/forgejo/{sync,rotate,fake_test,sync_test,rotate_test}.go`, `cli/internal/rotate/{catalog.yaml,check.go,forgejo.go}` and their tests, `docs/reference/generated/secrets.md` (`lab docs generate`).

**Interfaces produced:** constants `Renovate = "renovate"`, `RenovateTeam = "updates"`, `RenovatePath = "renovate/forgejo-token"`, `RenovateConfig = "renovate.json5"`; `ensureUpdates(c *sdk.Client) error`, called by `Sync` after `ensureCIOrg` and the bots.

- [ ] Failing tests against the fake Forgejo, which learns org repositories, file contents, team repositories and the protection's merge and status fields:
  - `TestSyncCreatesRenovate`: a restricted local user with a full name; team `updates` with units `repo.code`, `repo.pulls`, `repo.issues` at write, `renovate` its only member, not on all repositories, creating none; the token's scopes and path.
  - `TestSyncProtectsBeforeGiving`: for a repository with the file, the recorded requests show the protection before `PUT /teams/{id}/repos/ci/<name>`; the protection has push and merge allowlists of teams `Owners` and `developers`, no user, no deploy key, and the status check `ci/pipeline`. If the protection fails, the repository is not given.
  - `TestSyncGivesOnlyWhoAsked`: no file, or an empty repository: not given, no error; one already given whose file is gone: taken back.
  - `TestSyncRestoresAppProtection`: each loosened field is put back; `TestSyncTwiceWritesNothing` still holds.
  - `TestRotateRenovateToken`, like `TestRotateCIBotToken`.
- [ ] Run `just cli::test`: they fail. Implement; run again: pass.
- [ ] The catalog entry after `forgejo.ci-bot-token`, reader `{namespace: renovate, externalSecrets: [forgejo]}`; `check.go`'s list and `rotate`'s tests; `just cli::check` passes. Commit.

### Task 2: CronJob `renovate-apps`

**Files:** create `platform/renovate/templates/{apps-cronjob,apps-config,external-secret,authorization-policy}.yaml` (the last only if the namespace has none); modify `platform/renovate/values.yaml`, `platform/forgejo/templates/authorization-policy.yaml`, `system/falco/values.yaml`, `renovate.json5`; test `test/offline/renovate_apps_test.go`.

- [ ] Failing test `TestRenovateAppsRender`, both environments: the schedule, time zone, deadline and `Forbid`; ServiceAccount `renovate-apps` with `automountServiceAccountToken: false`; non-root uid 12021, `RuntimeDefault`, all capabilities dropped; `RENOVATE_TOKEN` from Secret `forgejo` key `token` and no other Secret; the image's tag equal to the workflow's version. The config (a ConfigMap, parsed as JSON) equals exactly:

```json
{
  "platform": "forgejo",
  "endpoint": "http://forgejo-http.forgejo:3000",
  "gitUrl": "endpoint",
  "autodiscover": true,
  "autodiscoverFilter": ["ci/*"],
  "onboarding": false,
  "requireConfig": "required",
  "allowedCommands": [],
  "binarySource": "install",
  "githubTokenWarn": false,
  "gitAuthor": "renovate <renovate@noreply.invalid>"
}
```

  plus `timezone` from `global.timezone`.
- [ ] Failing tests: Forgejo's policy admits `cluster.local/ns/renovate/sa/renovate-apps` on 3000 only; `TestRenovateManagers` finds the chart's Renovate image.
- [ ] Implement. `renovate.json5` groups the workflow's version and the chart's image as `renovate`, so one pull request moves both. The Falco exception is `3fbd3047`'s with the first path only.
- [ ] `scripts/ci-check policy`, `scripts/check-mesh-policies`, `scripts/check-secret-stores` and the offline tests pass. Commit.

### Task 3: `RenovateAppsStale`

**Files:** `platform/renovate/templates/prometheus-rule.yaml`; the promtool test beside `RenovateStale`'s.

- [ ] Failing promtool cases: quiet at 7 days 23 hours since the last success; firing past 8 days and 1 hour; never succeeded counts from the CronJob's creation; `RenovateStale` unchanged.
- [ ] Implement with the same expression on `cronjob="renovate-apps"` and `8 * 86400`, `for: 1h`, severity `warning`. Commit.

### Task 4: the sandbox proves it

**Files:** `test/e2e/renovate_test.go` (new `Describe("RenovateApps", Label("sandbox", "renovate"))`), `test/scopes.yaml` (group `renovate` needs `ci` and `security`; `cli/internal/forgejo/**` also selects `renovate`).

- [ ] Specs, in order, on repository `ci/renovate-sample`: a crate with `Cargo.toml` and `Cargo.lock` pinning an old `itoa`, a `Containerfile` from an old pinned Alpine tag, a `renovate.json5` with `minimumReleaseAge` unset:
  1. a Job from the CronJob before the repository opts in completes and opens nothing;
  2. after `sync`: a run opens one pull request changing `Cargo.toml`, `Cargo.lock` and `Containerfile`, and the golden path posts `ci/pipeline` on its head;
  3. with `renovate`'s token: a push to `main` through the contents API is refused, so are a merge and a read of `ops/homelab`;
  4. an owner's commit to `main` succeeds, and a merge without the status is refused;
  5. Loki holds no Falco event for namespace `renovate` from the runs, and one after a binary is copied to `/tmp` and run in a pod of the same image.
- [ ] `just dev --tests 'renovate || forgejo || ci'` passes. Commit.

### Task 5: the docs and the pull request

**Files:** `docs/how-to/operate/{renovate,in-cluster-ci,deploy-to-forgejo,secrets,runtime-detection}.md`, `docs/reference/decisions/renovate-for-apps.md` (new, in `mkdocs.yml`), `CLAUDE.md` (10d's line).

- [ ] The how-to: bring an app (the file, `lab infra forgejo sync`, a run by hand), read a run's log, what `RenovateAppsStale` asks.
- [ ] `scripts/ci-check all`; a fresh reviewer on the whole branch; fixes; the pull request; merge when green.

### Task 6: after v0.16.0's deploy

- [ ] `renovate.json5` in the football club's repository (the spec's point 4), `lab infra forgejo sync`, one run by hand, its pull request read with the user.
