# Renovate on GitHub Actions, through a GitHub App

Renovate runs from a GitHub Actions workflow, three times a night, by hand and when a box in its Dependency Dashboard is
ticked, opening pull requests through our own GitHub App whose token the workflow mints per run. The cluster only
watches that it runs. Replaces: Renovate as a CronJob in production (2026-12-11 to 2026-12-18), hosted Renovate, and
versions bumped by hand.

## Context

The rules ask for the latest stable release of everything, pinned exactly: dozens of charts, images and tools to bump.
Renovate's pull requests, its dashboard and the checks they run are all on GitHub. In the cluster it waited for its
schedule (a ticked box was read up to a night later), stopped whenever production did, and cost an egress rule, a
Falco exception, the App's key in OpenTofu and OpenBao, and an initContainer minting the token.

## Decision

- `.github/workflows/renovate.yaml` runs `renovatebot/github-action` with a pinned Renovate at 23:17, 02:17 and 05:17
  in the homelab's time zone, on demand, and when someone with write access ticks a dashboard box (Renovate's own edits
  of the dashboard are skipped). One run at a time, never cancelled. Global settings in `.github/renovate-global.json5`;
  the repository's rules stay in `renovate.json5`.
- `actions/create-github-app-token` mints an installation token for this repository only with Renovate's permissions;
  the App's key is a secret of environment `renovate`, which only `master` may use.
- Pull requests into `master`, labelled `sandbox` (the nodes' lock-file pull request and majors excepted): one new a
  run, three open at most. Minors, patches and digests are grouped by area; a major waits for its box. A bump under
  `system/` or `platform/` arrives with its CRDs and the Trivy Operator's config hash regenerated
  (`scripts/renovate-post-upgrade`, the only command Renovate may run).
- The cluster's CronJob `renovate-watch` asks GitHub's public API every four hours whether the workflow is enabled and
  succeeded within a day; `RenovateStale` alerts after 9 hours without a successful watch.
- Our own registry is skipped (Kargo handles our apps).

## Alternatives considered

- **In the cluster (until 2026-12-18):** the key stayed in OpenBao, but runs waited for the schedule and stopped with
  production.
- **Mend's hosted app:** webhooks and Merge Confidence, but a third party with write access to the repository and its
  workflows.
- **Forgejo Actions, as upstream:** its pull requests would open on Forgejo, where nobody works.
- **Dependabot:** fewer managers (no Helm values, no Nix).
- **Bumps by hand:** they do not happen.

## Consequences

- A major is minutes from a tick to its pull request: tick, the run, the changelog, the fix, `just dev`, the label.
- GitHub disables a fork's scheduled workflows without a word: the watch and `RenovateStale` say so.
- The App's key is a manual secret in the catalog, set with `gh secret set --env renovate`.

## What would change it

The repository moving to Forgejo (Renovate supports it), or GitHub Actions' minutes running out.

## Sources

- [Renovate on GitHub Actions](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-18-renovate-actions-design.md)
- [Renovate](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-20-renovate-design.md)
- [Node patches](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-27-node-patches-design.md)
