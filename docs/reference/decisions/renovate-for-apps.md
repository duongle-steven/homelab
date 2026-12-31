# Renovate for our own apps, in the cluster

A second Renovate, a nightly CronJob in the cluster, opens pull requests on the repositories of Forgejo's org `ci` that
ask for it. Their default branch is protected before its account reaches them. This repository's Renovate stays on
GitHub Actions. Replaces: the apps' versions bumped by hand.

## Context

Our own apps live in Forgejo's org `ci`, on the LAN only, where GitHub's runners do not reach. They pin crates, base
images and lock files that nobody bumped. This repository's Renovate left the cluster on 2026-12-18
([Renovate on GitHub Actions](renovate-on-github-actions.md)), because it waited for its schedule, stopped with the
platform it repairs and kept a GitHub App's key in the cluster.

## Decision

- `platform/renovate`'s CronJob `renovate-apps` runs Renovate on Forgejo every night at 22:00, with the version this
  repository's workflow runs, no command of a repository's allowed, and one credential: user `renovate`'s token.
- A repository joins with a `renovate.json5` on its default branch. `lab infra forgejo sync` first protects that branch
  (only `Owners`, and `developers` where that team has the repository, push and merge; a merge needs `ci/pipeline`),
  then gives the repository to the account's team. One whose protection fails is taken back.
- The run is nightly for security fixes, since an app may be public: `osvVulnerabilityAlerts` opens them past the
  repository's `schedule` and its seven days of waiting, which keep ordinary updates to Sundays. It covers direct
  dependencies; `OwnImageHighVulnerability` covers the libraries of the running image for the HIGH and CRITICAL holes
  GitHub's advisories know, and the weekly lock file update brings the rest.
- Nothing merges automatically. A merged change goes through the golden path and the app road, with no homelab release.
- `RenovateAppsStale` alerts after 3 days without a successful run; a run fails when any repository's does
  (`exitCodeForErrors`).

## Alternatives considered

- **One Renovate in the cluster for both:** a run has one platform, so it would still be two runs with two tokens, and
  this repository would get back what it left the cluster for.
- **GitHub Actions reaching Forgejo:** Forgejo would have to be public, or the runners get a way into the LAN.
- **The golden path running it:** a scheduled job with a writing token does not belong in the namespace that builds.
- **A team with every repository:** simpler, but a repository created since the last `sync` would be writable before it
  is protected.
- **Bumps by hand:** they do not happen.

## Consequences

- A new app needs one `sync` (every production deploy runs it) before its first run. The protection is as of the last
  `sync`: a repository's admin can still remove it, and the next `sync` restores it.
- The apps' bot stops with the cluster, as their Git server and CI do; a ticked dashboard box waits for the next run.
- Falco accepts the package managers Renovate installs under `/opt/containerbase/tools`, for its image and namespace.

## What would change it

This repository moving to Forgejo (one run would then serve both), or an app that needs its bumps within the hour (a
webhook).

## Sources

- [Renovate for our own apps](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-30-renovate-apps-design.md)
- [Renovate on GitHub Actions](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-18-renovate-actions-design.md)
