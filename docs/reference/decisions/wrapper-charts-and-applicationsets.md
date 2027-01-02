# Wrapper charts synced by ApplicationSets

Each platform component is a wrapper Helm chart in `system/` or `platform/`, and Argo CD's ApplicationSets turn every
directory into an Application. Replaces: nothing (upstream's way is the alternative below).

## Context

A component is usually an upstream chart plus a few resources of our own: an `ExternalSecret`, an `AuthorizationPolicy`,
a Kanidm client, a `PolicyException`. Its settings differ a little between the sandbox and production. Upstream's
`master` defines each component as an Argo CD `Application` in OpenTofu (`infra/src/modules/platform`), with the
chart's values written in HCL.

## Decision

- Every component is a directory with a `Chart.yaml` that depends on the upstream chart at an exact version, a
  `values.yaml`, optional `values-local.yaml` (sandbox and testbed) and `values-dev.yaml` (sandbox only), and a
  `templates/` directory for our own resources.
- The ApplicationSet `root` in `system/argocd/values.yaml` makes one Application per directory under `system/` and
  `platform/`; apps are the `apps` ApplicationSet's ([app-template values](apps-as-app-template-values.md)).
- What git cannot hold (the revision, the backup endpoint, the sandbox's groups) reaches the ApplicationSets through
  Argo CD's cluster Secret, which [OpenTofu writes](argocd-bootstrapped-by-opentofu.md).

## Alternatives considered

- **Upstream's Applications in OpenTofu.** One language for infrastructure and platform, but a values change needs
  `tofu apply` instead of a commit Argo CD syncs, values in HCL are not what a chart's docs show, and Renovate and the
  offline checks cannot read them as charts.
- **Plain Applications pointing at upstream charts** with inline values: no place for our own resources beside the
  chart, and one file per component and environment.

## Consequences

- `scripts/render-chart` renders any component or app the way Argo CD does, so CI checks every render offline
  (`lab test charts`, the policy, mesh and secret-store checks) before anything reaches a cluster.
- Renovate bumps the dependency in `Chart.yaml` like any Helm chart, and the change is an ordinary pull request.
- Adding a component is adding a directory; removing one needs its resources deleted by hand, since `root` preserves
  them (`preserveResourcesOnDeletion`).
- Helm merges values files: `{}` removes nothing from a lower file's map, and a `null` removes some keys and leaves
  others `null`, so an environment overrides with an inert value.

## What would change it

A platform that must be created by the same tool that creates the cluster (for example, to pass values only OpenTofu
knows at apply time and that the cluster Secret cannot carry), or a move away from Argo CD.

## Sources

- [Apps layout](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-apps-layout-design.md)
- [Infra](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-16-infra-design.md)
- [Argo CD's cluster Secret](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-09-argocd-cluster-secret-design.md)
