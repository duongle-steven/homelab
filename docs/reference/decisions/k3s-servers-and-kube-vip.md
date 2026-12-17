# k3s, every node a server, with kube-vip

The cluster is k3s on every node, all three of them servers (etcd members), with kube-vip holding the API's address and
the Services' addresses. Replaces: kubeadm (planned in an earlier roadmap) and k3s's ServiceLB on the nodes.

## Context

Three small machines must survive the loss of any one, so the control plane runs on all of them. A LAN needs addresses
for the API and for LoadBalancer Services without a cloud.

## Decision

- k3s from nixpkgs with its NixOS module, this repository's flags (audit policy, secrets encryption, `seccomp-default`,
  `pod-max-pids`), embedded etcd on all three nodes.
- kube-vip (`kube-vip.nix`) holds the API's VIP and serves Services of class `kube-vip.io/kube-vip-class` at the
  addresses in `config.json`'s `service_vips`; ServiceLB is off on the nodes (it emptied the Gateway's status).
- Traefik and local-path are off (Istio and Ceph instead).
- Upgrades one node at a time with `lab cluster upgrade`.

## Alternatives considered

- **kubeadm:** the exams' tool, more to operate by hand; practised in the teaching app instead.
- **A single control-plane node:** losing it stops the cluster.
- **MetalLB:** another component for what kube-vip already does for the API.

## Consequences

- etcd's quorum is two of three; a slow disk on one node costs little, on two it costs elections.
- A minor version is upgraded one at a time.

## What would change it

More nodes than etcd should have as members (agents would join instead), or k3s's packaging falling behind.

## Sources

- [Staging (the first NixOS nodes)](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-31-staging-design.md)
- [Production nodes](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-11-production-nodes-design.md)
- Upstream's decision records (khuedoan/homelab)
