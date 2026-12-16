# Releases are proven tags, and production deploys them

Work is trunk-based on `master`; a release is a tag `vX.Y.Z` that a fresh sandbox proved, and
`just infra deploy production --version` deploys such a tag. The earlier rule (a merged `master` commit) remains
without `--version` until it is removed. Replaces: branch `dev` merged into `master`, and
production deploys tagged `prod-YYYY.MM.DD` by hand.

## Context

With a `dev` branch, `master` meant "merged and tested once", and nothing named what production ran. Deploys need a
version that was proven as a whole, notes on what an upgrade needs, and a way to tell a patch from a change that needs
manual steps.

## Decision

- Pull requests go into `master`; the ruleset lets in only those whose `checks` passed.
- `just release` cuts a candidate `vX.Y.Z-rc.N` (workflow `release`); `sandbox-rc` runs the whole suite on it in
  a fresh sandbox and, if it passes, promotes the same commit to `vX.Y.Z`.
- Semantic versions: a patch for fixes and bumps, a minor for new apps or features, a major for manual steps. Upgrade
  notes come from the commits' `Upgrade:` footers (check `upgrade-notes`).
- Forgejo's `ops/homelab` receives and locks release tags.

## Alternatives considered

- **Continuing with `dev`:** two long-lived branches and merges between them, with no single proven version.
- **Deploying `master`'s head:** what production runs would be whatever merged last, proven only by the parts each
  pull request's scope selected.

## Consequences

- Every release runs the whole suite once (about an hour on GitHub's runners), even when the changes were scoped.
- A fix reaches production as a new patch release, never as a hand-picked commit.
- One minor at a time: a running cluster is upgraded release by release.

## What would change it

More than one production, or a second person deploying, which would add environments to the promotion.

## Sources

- [Releases by tag](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-12-releases-by-tag-design.md)
