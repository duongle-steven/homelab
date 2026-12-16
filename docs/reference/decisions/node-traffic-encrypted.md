# Traffic between nodes encrypted, and the nodes' cluster ports closed to others

Flannel's `wireguard-native` backend encrypts all pod traffic between nodes, and the nodes' cluster ports answer only
the other nodes. Replaces: Flannel's VXLAN in clear, and cluster ports open to the whole LAN.

## Context

The nodes share a flat home network with other devices. Ceph, etcd and pod traffic crossed it unencrypted, and the
kubelet's and etcd's ports answered any device on the LAN.

## Decision

- k3s runs `--flannel-backend=wireguard-native` (UDP 51820, from the nodes only); Ceph is on the pod network, so
  it is covered without msgr2's encryption.
- The nodes' firewall lets only the nodes reach 2379, 2380, 10250 and 51820 (10250 also the pods); SSH takes keys only;
  the uplink has no IPv6.
- `scripts/lan-flows` measures what crosses the LAN, recorded in the networking reference.

## Alternatives considered

- **Ceph's msgr2 encryption only:** covers Ceph, not etcd's peers or pod traffic.
- **IPsec, or Istio alone:** the mesh covers meshed pods, not Ceph (outside the mesh) or the host network.

## Consequences

- A cost of about 2% of 1 GbE on the hardware, more on CPU-bound VMs.
- Changing the backend cannot be done node by node: `lab cluster upgrade` refuses it, and a cluster is reinstalled.
- A source address stops casual senders, not a forged node; segmentation of the home network is the final control.

## What would change it

A separate network for the nodes (VLANs), which would let the firewall rules relax but not the encryption.

## Sources

- [Node ports](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-24-node-ports-design.md)
- [LAN encryption](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-26-lan-encryption-design.md)
