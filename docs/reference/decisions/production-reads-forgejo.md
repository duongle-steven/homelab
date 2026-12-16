# Production syncs Forgejo, updated only by a verified push

GitHub is where work happens; production's Argo CD syncs `ops/homelab` on the cluster's own Forgejo, which changes
only when `just infra deploy production` pushes a verified release to it. Replaces: production syncing GitHub.

## Context

The point of a homelab is to self-host, Git included: the platform should not depend on a closed third-party service to
reconcile. But pull requests, CI and Renovate work best on GitHub, where the repository is public.

## Decision

- Production's Argo CD reads `ops/homelab` on Forgejo with a read-only token (user `argocd`).
- `lab infra forgejo push` (run by `just infra deploy production`) pushes as user `deploy`, the only one allowed to
  push `master` there, with no force-push or deletion. `lab infra forgejo verify` runs first: with `--version` it
  accepts only a promoted release tag ([releases by tag](releases-by-tag.md)); without it, the earlier rule still
  applies until it is removed (`origin/master` whose `checks` passed and whose pull request's `sandbox` passed).
- Until Argo CD's token reads `ops/homelab`, a new cluster syncs the seed repository (GitHub); it switches once and
  never back.
- `--break-glass <reason>` deploys while GitHub is down.

## Alternatives considered

- **Production syncing GitHub directly:** simplest, but production then depends on GitHub, and anything merged reaches
  it without a deliberate deploy.
- **Forgejo as the only forge:** no public pull requests, Actions or Renovate on GitHub.

## Consequences

- Deploying is an explicit act with a gate, and the deployed revision is what Forgejo holds.
- Forgejo must run for production to change; it starts only once Kanidm answers, so after an outage Kanidm comes
  back first.
- Managed commodity services stay where they add value with little lock-in: DNS, S3-compatible storage, the tunnel.

## What would change it

Work moving to Forgejo itself (its Actions, its pull requests), which would make the push unnecessary.

## Sources

- [Forgejo](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-forgejo-design.md)
- [Deploying to Forgejo](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-20-forgejo-deploy-design.md)
- Upstream's decision records (khuedoan/homelab)
