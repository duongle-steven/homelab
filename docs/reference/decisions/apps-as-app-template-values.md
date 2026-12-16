# Each app is one app-template values file

Every app is a values file `apps/<name>.yaml` for the bjw-s app-template chart, deployed by one ApplicationSet.
Replaces: the last app with a chart of its own (Matrix's Dendrite).

## Context

Platform requirements apply to every app the same way: the ambient mesh, the restricted securityContext, a Kanidm
client in its own namespace, an `HTTPRoute` on the right Gateway, the backup label on each volume. With one chart per
app, each would carry them in its own shape.

## Decision

- All apps use [app-template](https://bjw-s-labs.github.io/helm-charts/docs/app-template) at one pinned version, set
  on the `apps` ApplicationSet's source in `system/argocd/values.yaml`.
- The ApplicationSet passes the globals every app needs (`global.baseDomain`, `global.publicGateway`, the sandbox's
  CA switch), so an app file holds no domain or address.
- Resources app-template has no field for (a `KanidmOAuth2Client`, an `ExternalSecret`) go in `rawResources`.

## Alternatives considered

- **Each app's upstream chart.** Less to write for apps that ship one, but every chart names its settings differently,
  some cannot set what the platform needs, and the checks would need a case per chart.
- **A chart of our own for apps.** Full control, but a chart to maintain that app-template already is.

## Consequences

- An app is one file to read and review; the platform's rules (`scripts/ci-check policy`, the mesh and backup checks)
  apply to every app's render in the same way.
- Upstream charts are not reused directly: each app is converted by hand, so far without one that could not be.
- `rawResources` accepts any kind, so the chart is not a guardrail on its own. Apps released through Kargo sync under
  AppProject `delivered`, which allows only namespaced resources in their namespaces.
- A major app-template release changes every app at once (selectors changed from 3 to 5, so Deployments were recreated).

## What would change it

An app that app-template cannot express without most of it in `rawResources`, or app-template no longer maintained.

## Sources

- [Apps layout](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-apps-layout-design.md)
- [App delivery](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-18-app-delivery-design.md)
- Upstream's decision records (khuedoan/homelab)
