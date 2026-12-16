# Default deny, both ways

Nothing reaches a pod unless a policy allows it, and pods reach only the cluster, the API server and the Gateway unless
their namespace is allowed more. Replaces: open traffic inside the cluster and to the internet.

## Context

One compromised pod should not reach every other service or the internet. The mesh authenticates every call, so
ingress can be allowed by identity; egress to the internet is not in the mesh and needs NetworkPolicies.

## Decision

- **Ingress:** `deny-all` in `istio-system` applies to the whole mesh; each meshed namespace has an
  `AuthorizationPolicy` `allow` naming its callers (its own namespace, its Gateway on the route's ports, Prometheus
  on metrics, named services). Pods outside the mesh get a NetworkPolicy opening only their ports.
- **Egress:** `system/egress` renders a NetworkPolicy into every Application's namespace (except `istio-system` and
  `rook-ceph`) allowing the cluster, the API server and the Gateway; a namespace that calls the internet is listed
  with its ports in `system/egress/values.yaml`.
- `scripts/check-mesh-policies` and `scripts/check-env-config` fail a render that misses either.

## Alternatives considered

- **NetworkPolicies only:** by address and port, not identity, and blind to which workload calls.
- **Egress through an Istio egress gateway:** finer (by host), but every external call through one more proxy, and
  ESO and others would need it before the mesh works.

## Consequences

- A new component or app adds its callers to its `allow` and, if it calls out, its namespace to the egress table, in
  the same change; in-cluster calls the renders cannot show go in the check's `EXTRA`.
- External Secrets never gets internet egress: a token from outside is minted in its user's namespace (Renovate's is).
- Egress is by port, not host: an allowed namespace reaches any address on that port.

## What would change it

Egress by hostname (an egress gateway or a DNS-aware policy) once a namespace's allowance is judged too wide.

## Sources

- [Mesh authorization](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-15-mesh-authorization-design.md)
- [Egress](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-15-egress-design.md)
