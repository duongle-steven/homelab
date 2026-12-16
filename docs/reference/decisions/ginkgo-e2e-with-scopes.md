# Ginkgo specs on a cluster, selected by what changed; offline tests by package

Tests that need a cluster are Ginkgo specs in `test/e2e`, labelled by environment and family; `lab test scope` picks
those a change can affect from `test/scopes.yaml`. Tests that need no cluster are plain Go tests in `test/offline`.
Replaces: terratest-style Go tests, and the whole suite on every run.

## Context

The whole sandbox suite takes about an hour; most changes affect a few specs. Specs need labels (environment, family,
whether they disturb others), timeouts and reports, which plain `go test` does not give.

## Decision

- `test/e2e`: one top-level `Describe` per subject, labels from `test/scopes.yaml` (the environment, a family,
  extras), `Serial` for those that disturb others, a `SpecTimeout` each; `just test e2e --env <env>` runs them, in
  parallel processes on GitHub.
- `test/scopes.yaml` maps paths to scope groups, and groups to the sandbox's deploy groups; `lab test scope` turns a
  diff into a label filter and the groups to deploy. A new component gets its entry in the same change.
- `test/offline` and `test/internal/*` run by package in the basic checks.

## Alternatives considered

- **terratest:** helpers for OpenTofu, little for long Kubernetes waits; replaced by `test/internal/kube`.
- **chainsaw or kuttl:** declarative, but the specs here drive browsers, APIs and node restarts.
- **The whole suite every time:** an hour per run.

## Consequences

- A scope that misses a spec lets a break through until a release candidate runs everything.
- Each release runs the whole suite once in a fresh sandbox.

## What would change it

A faster sandbox, which would make the scope less important, or specs too entangled to label.

## Sources

- [Test scopes](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-18-test-scopes-design.md)
- [Test layout](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-08-test-layout-design.md)
- [Sandbox groups](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-20-sandbox-groups-design.md)
- [A faster sandbox suite](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-14-faster-sandbox-suite-design.md)
