# Every CRD from system/crds, applied before the ApplicationSets

The components install no CRDs; `system/crds` holds them all, generated from each component's pinned chart, and the
bootstrap applies them first. Replaces: each chart installing its own CRDs, with `SkipDryRunOnMissingResource` and
CRD-ordering sync waves.

## Context

When a component's chart installed its CRDs, another component using those kinds failed its first sync until they
existed, and Argo CD's workarounds (skipping the dry run, sync waves across Applications) kept failing in new ways: a
workload waiting on a Secret whose `ExternalSecret` was refused kept its sync running forever. A chart that stopped
rendering a CRD also let Argo CD prune it, and with it every object of its kind.

## Decision

- `scripts/vendor-crds <component>` writes each pinned chart's CRDs into `system/crds`; the basic check `crds`
  fails when a chart changed and its CRDs were not regenerated (a Renovate bump, for example).
- Each environment applies only its list, `system/crds/environments/<env>.txt` from `lab crds generate`; the
  sandbox applies every CRD.
- The bootstrap (`infra/_modules/argocd/apply-crds.sh`) applies them server-side before Argo CD's ApplicationSets,
  and nothing prunes them. Charts' own CRD switches are off and the `root` source sets `skipCrds`.

## Alternatives considered

- **Each chart's CRDs with Argo CD ordering** (sync waves, retries, skipping the dry run): the failures it caused are
  the context above.
- **A separate Application per component for its CRDs:** still ordered by Argo CD, still pruned by it.

## Consequences

- No Application waits on another's CRD; first syncs fail only while webhooks come up, which Argo CD's retry covers.
- A chart bump that changes CRDs needs `scripts/vendor-crds`, and reaches a cluster at its next bootstrap.
- Exceptions remain: Argo CD's own CRDs (`system/argocd`), rook-ceph's `csi.ceph.io` (its operator has no switch)
  and Gateway API's, which k3s's auto-deploy manifests install with the cluster.
- A small cluster stays under the number of CRDs its API server handles (the testbed's k3s failed with 205).

## What would change it

Argo CD ordering CRDs across Applications reliably, or charts that never install CRDs.

## Sources

- [Sandbox groups](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-20-sandbox-groups-design.md)
- [Testbed capacity](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-25-testbed-capacity-design.md)
