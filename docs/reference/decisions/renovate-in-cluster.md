# Renovate in the cluster, through a GitHub App

Renovate runs daily in production as a CronJob, opening pull requests through our own GitHub App whose token it mints
per run. Replaces: hosted Renovate, and versions bumped by hand.

## Context

The rules ask for the latest stable release of everything, pinned exactly. That is dozens of charts, images and tools
to bump, and a hosted Renovate would need write access to the repository from outside.

## Decision

- `platform/renovate` at 23:17, 02:17 and 05:17; pull requests into `master`, labelled `sandbox` so each runs a sandbox
  (the nodes' lock-file pull request and the majors excepted): one new a run, three open at most, so its sandboxes run at night, seldom together, and
  none during the day (2026-12-18). Minors, patches and digests are grouped by area (Backstage, Go modules, OpenTofu,
  Kyverno, the other charts, the rest); a major waits for its box in the Dependency Dashboard. Renovate sets no commit status (its App only reads them), and waits out
  `backstage/.yarnrc.yml`'s three-day age gate for the same npm packages.
- The GitHub App's key reaches OpenBao through OpenTofu; an initContainer alone mounts it, mints an installation token
  for the run and revokes it after.
- Renovate reads the charts' dependencies, the images in app files and values, the workflows' actions and the flake's
  lock files; the nodes' `flake.lock` gets its own weekly pull request ([node patches](node-patches.md)).
- Our own registry is skipped (Kargo handles our apps).

## Alternatives considered

- **Mend's hosted Renovate:** a third party with write access.
- **Dependabot:** fewer managers (no Helm values, no Nix).
- **Bumps by hand:** they do not happen.

## Consequences

- Each pull request runs the basic checks; one that changes CRDs needs `scripts/vendor-crds`.
- The GitHub App's key is a rotated secret in the catalog.

## What would change it

The repository moving to Forgejo (Renovate supports it).

## Sources

- [Renovate](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-20-renovate-design.md)
- [Node patches](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-27-node-patches-design.md)
