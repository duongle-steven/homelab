# k3s's own networking: Flannel, kube-proxy and its network policy

The pod network is k3s's default (Flannel, kube-proxy and k3s's network policy controller), with Istio on top for the
mesh and the Gateways. Replaces: kind with Cilium (the first sandbox) and ingress-nginx.

## Context

The first sandbox ran kind with Cilium as CNI, Gateway and network policy. Production runs k3s on NixOS, which ships
Flannel, kube-proxy and a network policy controller. Two CNIs in two environments meant the sandbox did not prove the
nodes' networking, and Cilium's Gateway and Istio's mesh overlapped.

## Decision

- The sandbox (k3d) and the nodes both run k3s's defaults: Flannel, kube-proxy, k3s's NetworkPolicy controller.
- Istio does the rest: Gateway API, the ambient mesh's mTLS and authorization
  ([Istio's ambient mesh](istio-ambient-mesh.md)).
- k3s's bundled Traefik and local storage are off. ServiceLB serves the sandbox's Gateway; on the nodes kube-vip
  serves the Service addresses and the API's VIP instead.

## Alternatives considered

- **Cilium** as CNI, Gateway and policy: one powerful component with eBPF observability, but it would replace what k3s
  ships, duplicate what Istio already does, and differ from a managed cluster's networking.
- **Calico:** policy without the mesh's identity, and the same replacement of k3s's defaults.

## Consequences

- Keeping the distribution's CNI makes the platform easier to port to a managed Kubernetes cluster that brings its own.
- Flannel's `wireguard-native` backend encrypts traffic between nodes ([node traffic](node-traffic-encrypted.md)).
- Pods get IPv4 only (istio-cni's `ipv6: false`), a choice to revisit if the cluster becomes dual-stack.
- Cilium's practice (for the certifications) belongs to the teaching app's kubeadm extension, not this cluster.

## What would change it

A need Istio and k3s's defaults cannot meet: L3/L4 policy by identity outside the mesh, or Flannel no longer shipped.

## Sources

- [kind and Cilium sandbox](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-12-kind-cilium-sandbox-design.md)
- [k3d and Istio](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-k3d-istio-design.md)
- Upstream's decision records (khuedoan/homelab)
