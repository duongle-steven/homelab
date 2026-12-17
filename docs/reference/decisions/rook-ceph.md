# Rook-Ceph on the nodes' own disks

Persistent volumes come from Ceph, run by Rook on the nodes' NVMe disks, with two replicas; the sandbox uses
csi-driver-host-path so it has CSI snapshots too. Replaces: local volumes and NFS.

## Context

On three nodes, a volume tied to one node's disk is lost or stuck when that node is. Backups need CSI snapshots. A
single NFS server would be a single point of failure for every app.

## Decision

- Rook (`system/rook-ceph`) with the `ceph-csi-drivers` chart: one OSD per node, pools replicated twice, CephX keys
  AES256K only.
- The sandbox's `system/csi-hostpath` gives it snapshots like Ceph's, so backups run the same way there.
- Databases stay on Ceph; bulk data that needs no high availability may go to a NAS later.

## Alternatives considered

- **Longhorn:** simpler, but upstream ran into volume detachment problems with it.
- **NFS from one server:** a single point of failure.
- **Local volumes:** no failover and no move to another node.

## Consequences

- Ceph is more to operate, and its OSD shares each node's single disk with etcd.
- Two replicas double what large data costs in disk space.
- AES256K keys need a recent kernel on the nodes.

## What would change it

A NAS for bulk data, or nodes with a second disk for Ceph.

## Sources

- [Staging (the testbed's nodes)](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-31-staging-design.md)
- [The testbed's platform](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-01-staging-platform-design.md)
- [Production nodes](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-11-production-nodes-design.md)
- Upstream's decision records (khuedoan/homelab)
