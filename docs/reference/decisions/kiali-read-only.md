# Kiali as a read-only view of the mesh

Kiali shows the mesh's graph from Prometheus and validates Istio's configuration, read-only, on the LAN, for admins
signed in through Kanidm. Replaces: no mesh view.

## Context

The ambient mesh and the deny-by-default policies make traffic harder to reason about: which service calls which,
what an `AuthorizationPolicy` refuses. Kiali draws that from the metrics Prometheus already has.

## Decision

- `system/kiali`, rendered without the `kiali-server` chart (it cannot take the issuer from `global.baseDomain`,
  and its login signing key changed at every render), `view_only_mode` with a read-only ClusterRole.
- Sign-in through Kanidm's OIDC, admins only; its signing key generated in OpenBao.
- PodMonitors scrape ztunnel, istiod and the Gateways for it and for Grafana.

## Alternatives considered

- **Grafana's dashboards alone:** metrics, but no graph and no configuration check.
- **Kiali with write access:** a second way to change Istio's configuration outside git.

## Consequences

- L4 metrics between services (ztunnel's TCP); L7 only at the Gateways until waypoints.
- Its series add to Prometheus's load, scaled by nodes and Gateways.

## What would change it

Waypoints (L7 inside the mesh) making the view much richer, or its cost on Prometheus too high.

## Sources

- [Kiali](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-27-kiali-design.md)
