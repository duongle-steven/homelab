# Our apps promoted by Kargo and released by Argo Rollouts

An app of our own moves from build to production through Kargo, which writes its version to Forgejo's
`ops/releases/<app>.yaml` after checking the CI's signature, and Argo Rollouts releases it as a canary or blue-green.
Replaces: plain updates through Argo CD.

## Context

The platform's components arrive by pull request and release tag. An app of our own changes more often, from its own
repository, and a broken version should stop before all its traffic reaches it.

## Decision

- Two roads: the platform's is unchanged; our apps' versions go through Kargo (`platform/kargo`, LAN only, Kanidm:
  admins administer, editors view).
- Stage `verify` checks the image's signature from `ci-signing` before `production` may take it; Kargo writes the
  release file as Forgejo user `kargo`.
- Argo Rollouts (`system/argo-rollouts`, with the Gateway API plugin) releases canary or blue-green, judged by
  analyses such as `gateway-success-rate` at the Gateway.
- Delivered apps sync under AppProject `delivered`, which allows only namespaced resources in their namespaces.

## Alternatives considered

- **Renovate or image updaters bumping versions in git:** no stages, no gate on the signature.
- **Flagger:** progressive delivery without the promotion pipeline.
- **Plain Argo CD updates:** most apps here run one replica on one volume, so they keep `Recreate`; only apps that
  can run two copies use Rollouts.

## Consequences

- An app on the road needs no pull request to this repository to release.
- zot's writers become the gate before Kargo: only the CI and admins push.
- The sandbox drives it end to end with a test app (`delivery-test`).

## What would change it

More than one production stage, or apps that cannot run two copies at once.

## Sources

- [App delivery](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-18-app-delivery-design.md)
- [Blog](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-21-blog-design.md)
