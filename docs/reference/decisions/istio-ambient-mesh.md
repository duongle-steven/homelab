# Istio's ambient mesh, with strict mTLS

Every namespace Argo CD manages joins Istio's ambient mesh, which encrypts and authenticates traffic between pods with
strict mTLS, without sidecars. Replaces: no mesh.

## Context

The homelab wants encryption and workload identity between pods, metrics and traces for traffic, and authorization by
identity rather than address, plus Gateway API for routes. Sidecars double the containers and restart every pod to
change.

## Decision

- Istio in ambient mode (`system/istio-system`, profile `ambient`, platform `k3s`): ztunnel on each node carries
  pod traffic over HBONE with mTLS; `PeerAuthentication` is strict.
- Managed namespaces get the ambient label from Argo CD's shared `managedNamespaceMetadata`; `istio-system` and
  `rook-ceph` are left out, and pods the API server calls (webhooks) opt out with
  `istio.io/dataplane-mode: none`.
- No waypoints yet: L7 metrics and traces exist at the Gateways only.
- Recovery after a node restart is designed in: istio-cni uses native nftables, IPv4 only, and the CronJob
  `istio-cni-watchdog` restarts a node's istio-cni (and then ztunnel) when pods there cannot join the mesh.

## Alternatives considered

- **Istio with sidecars:** more mature L7 features, but a sidecar in every pod and restarts to change it.
- **Linkerd:** lighter, but its stable releases now come only from a vendor, and it has no Gateway of its own to serve routes.
- **Cilium's mutual authentication:** tied to Cilium as CNI ([k3s's networking](k3s-networking-defaults.md)).

## Consequences

- Inside the mesh nothing is reachable unless an `AuthorizationPolicy` allows it ([default deny](default-deny.md)).
- A chart's own NetworkPolicies must let in TCP 15008 (HBONE); `scripts/check-mesh-policies` checks it.
- After a node restart, pods created before the node's ztunnel connects can fail istio-cni's 5-second add; the
  watchdog clears it, and the sandbox's node-restart and power-cut specs prove recovery.
- On the nodes, istio-cni's nftables mode looks for a process named exactly `k3s`, so the nodes run a small stand-in
  (`k3s-name-for-istio`) until Istio recognises `k3s-server`.

## What would change it

Waypoints needed everywhere (L7 policy inside the mesh), or ambient's node-restart recovery still failing on the
hardware.

## Sources

- [Istio ambient](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-15-istio-ambient-design.md)
- [The mesh after a node restart](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-18-mesh-node-restart-design.md)
- [The mesh watchdog](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-07-mesh-watchdog-design.md)
- [istio-cni and k3s's name](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-25-istio-cni-k3s-name-design.md)
- Upstream's decision records (khuedoan/homelab)
