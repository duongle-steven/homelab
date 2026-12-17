# This repository's CI on GitHub Actions, in the dev shell

Pull requests run the basic checks on GitHub Actions in the same Nix dev shell as the workstation; a fresh sandbox runs
the suite on a label, on demand and for every release candidate. Replaces: Woodpecker for this repository.

## Context

The repository is public on GitHub, where its pull requests and rulesets are. The checks must be the ones a developer
runs locally, or CI and the workstation disagree. A full sandbox takes about an hour, so it cannot run on every push.

## Decision

- `checks.yaml` runs each basic check of `scripts/ci-check` as its own job in `nix develop`; the ruleset
  `protect-master` requires `checks`.
- `sandbox.yaml` builds a fresh sandbox and runs the tests a change can affect when a pull request is labelled
  `sandbox`, or on demand; `sandbox-rc.yaml` runs the whole suite for every release candidate.
- The checks include rendering every changed chart, the policies, the mesh and secret-store checks, OpenTofu, the
  offline tests, and the security scans (gitleaks, Trivy, zizmor, govulncheck and gosec).

## Alternatives considered

- **Woodpecker or Forgejo Actions in the cluster:** CI for this repository would then depend on the cluster it deploys.
- **Running the sandbox on every push:** an hour of runner time per push.

## Consequences

- A developer runs `scripts/ci-check all` and `just dev` before the pull request, and CI repeats the basic checks.
- GitHub sometimes disables a fork's workflows; the Actions tab re-enables them.
- The in-cluster CI is for repositories in Forgejo org `ci`, not this one ([Argo Workflows](argo-workflows-ci.md)).

## What would change it

The repository moving to Forgejo as its main forge.

## Sources

- [CI checks](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-19-ci-checks-design.md)
- [The sandbox in CI](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-19-ci-sandbox-design.md)
- [Go SAST](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-03-go-sast-design.md)
- [A faster sandbox suite](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-14-faster-sandbox-suite-design.md)
