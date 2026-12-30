# Renovate for our own apps, in the cluster

Status: approved in chat 2026-12-30 *(user)*. Decisions marked *(user)* or *(Claude's call)*.

## Why

The apps in Forgejo's org `ci` have no one bumping them: the football club's site pins about thirty crates, three base
images and a `flake.lock`. This repository's Renovate runs on GitHub Actions and cannot reach Forgejo, which is on the
LAN only.

## Approaches

- **A second Renovate in the cluster, for Forgejo only (chosen).** This repository's stays on GitHub Actions.
- **One Renovate in the cluster for both.** Possible for GitHub too, as it was until 2026-12-18, but it saves nothing: a
  Renovate run has one `platform`, so GitHub and Forgejo stay two runs with two configurations and two tokens. It would
  also bring back what the move removed
  ([Renovate on GitHub Actions](2026-12-18-renovate-actions-design.md)): a ticked dashboard box waiting for the next
  schedule, the bot that repairs the platform stopping with it, and the App's key in the cluster.
- **GitHub Actions reaching Forgejo.** Needs Forgejo public, or a tunnel from GitHub's runners into the LAN.
- **Argo Workflows' golden path.** It builds one repository per push; a scheduled job over every repository with a
  writing token does not belong in namespace `ci`.
- **By hand.** It does not happen.

The reasons against the cluster for this repository do not hold for the apps: their Git server, CI and registry are in
the cluster already, so a bot that stops with it loses nothing, and a weekly run needs no quick answer to a tick.

## Design

1. **The run.** `platform/renovate` gains a CronJob `renovate-apps` beside `renovate-watch`: Renovate's image, the
   version `.github/workflows/renovate.yaml` runs (an offline test keeps both equal, one Renovate pull request bumps
   both), `platform: forgejo`, endpoint `http://forgejo-http.forgejo:3000` over the mesh, `autodiscover` limited to
   `ci/*`, `requireConfig: required`, `onboarding: false`, `binarySource: install`, no command allowed
   (`allowedCommands` empty). Sundays at 22:00 in `global.timezone`, clear of the night's backups, rotation and store
   checks; one at a time, 55 minutes at most. By hand: `kubectl -n renovate create job --from=cronjob/renovate-apps
   <name>`. Non-root, `RuntimeDefault`, no Kubernetes token.
2. **The account.** `lab infra forgejo sync` keeps a user `renovate` with a full name and an email, in a team `updates`
   of org `ci` with write on code, pull requests and issues. Its token has the scopes Renovate's documentation asks for
   (`write:repository`, `write:issue`, `read:user`, `read:organization`), lives in OpenBao `renovate/forgejo-token` and
   has a catalog entry `forgejo.renovate-token` like `ci-bot`'s (90 days, from the workstation). It never sees org
   `ops`: Forgejo's `ops/homelab` and `ops/releases` stay writable by `deploy` and `kargo` only.
3. **Opting in, protected first** *(Claude's call)*. A repository joins by having a `renovate.json5` on its default
   branch. For each one, `sync` first protects that branch (pushes and merges only by the team `Owners`, and
   by `developers` where that team has the repository: Forgejo drops a team without access from the lists; a merge
   needing the commit status `ci/pipeline`, no force push or deletion) and only then gives it to
   team `updates`, which does not include every repository. So the token can never push to a default branch, and a
   repository not yet synced is invisible to it rather than unprotected. `sync` runs in every deploy, and by hand for a
   new app.
4. **What it opens.** A shared preset is not worth it for one repository: each `renovate.json5` holds its rules. The
   football club's: minors, patches and digests in one pull request, majors behind their Dependency Dashboard box,
   `flake.lock` in the same weekly run, `minimumReleaseAge` 7 days (a compromised release is usually pulled within
   days; `timestamp-optional` for images, since most registries but Docker Hub give no date), nothing merges
   automatically. The PostgreSQL image of its tests waits for the homelab's own pin, which moves
   first: a rule disables it.
5. **From pull request to production.** The golden path builds the pull request (the app's tests run in its
   Containerfile) and reports `ci/pipeline`. A person merges; the push is built, signed, promoted by Kargo and released
   blue-green, as any change ([app delivery](../../how-to/operate/app-delivery.md)). No homelab release is involved.
6. **Network.** Namespace `renovate` already has egress 443 for the watch; crates.io, the registries and GitHub need
   no more. Forgejo's `AuthorizationPolicy` admits only `renovate-apps`' own service account, on port 3000.
7. **No GitHub token at first** *(Claude's call)*. crates.io and the registries need none. Without one Renovate may
   leave changelogs out, and GitHub limits anonymous requests; its documentation warns of unstable pull requests where
   many dependencies come from github.com, which these do not. If a run shows it, add a read-only token with no
   repository access, manual in the catalog.
8. **Falco.** `binarySource: install` downloads cargo and nix and runs them, which alerted at every run before
   2026-12-18. The exception returns narrower: Renovate's image, namespace `renovate`, `/opt/containerbase/tools/`;
   the Go toolchain's path stays out until an app is in Go.
9. **Knowing it stopped.** `RenovateAppsStale`: no successful run for 8 days, written like `RenovateStale`.
   `exitCodeForErrors` makes a run fail when a repository's does: by default Renovate only logs it. A failed Job
   already alerts (`KubeJobFailed`).

## Tests

- **Offline:** the render (schedule, version equal to the workflow's, no command, no Kubernetes token, the security
  context), the alert (promtool), egress, the mesh and secret checks, the catalog; `sync` against the fake Forgejo:
  protection before the team, a repository without the file never given, a stray repository taken back.
- **Sandbox** (group `renovate`, now needing `ci`), a spec with a sample repository holding an old crate and an old
  base image:
  1. a run opens the pull request with `Cargo.lock` updated, and the golden path reports on it;
  2. the bot's token is refused a push to `main` and a merge, and cannot read `ops/homelab`;
  3. a person's push to `main` still works;
  4. a `renovate.json5` that is not valid fails the run;
  5. where the run deploys Falco (`just dev --tests 'renovate || falco'`, every release candidate: group `security` with
     `ci` is too much memory for every scoped run), it stays quiet with the exception, and still alerts on a new binary
     elsewhere in the same pod.
- **Production, after the deploy:** one run by hand on the football club's repository, its pull request read together.

## Order

1. The homelab: `sync`, the chart, catalog, tests, docs (`docs/how-to/operate/renovate.md`, `in-cluster-ci.md`) and a
   new decision record beside [Renovate on GitHub Actions](../../reference/decisions/renovate-on-github-actions.md).
2. It goes in v0.16.0 *(user, 2026-12-30: the release waits for it)*.
3. After the deploy: the app's `renovate.json5`, `lab infra forgejo sync`, the first run.

## Not in scope

Automerge, a webhook for dashboard ticks, Renovate for `ops/homelab`, and the app's copies outside the homelab.

## Checked before the plan

- Forgejo refuses a merge without `ci/pipeline` while still letting a permitted person push directly (both on the
  sandbox); otherwise the status stays advice.
- The Go SDK can set a team's repositories and a protection's team lists.
