# Three environments: the sandbox, the testbed and production

The sandbox (k3s in k3d on the workstation) runs everything that one node can prove; the testbed (three NixOS VMs)
proves what needs several nodes; production is three machines. An optional staging on its own hardware replaces the
testbed for whoever has one. Replaces: one sandbox (kind) and production.

## Context

Most changes can be tested on one node, quickly. Some cannot: etcd's quorum, Ceph's replicas, a VIP moving, a power cut
of every node. A workstation cannot run production's whole platform on three VMs.

## Decision

- **Sandbox:** k3d cluster `homelab-dev`, built by `just dev`, deploys only its core and the groups the selected
  tests need, with local substitutes (a local CA, csi-driver-host-path, versitygw for R2).
- **Testbed:** `infra/testbed`, three libvirt VMs installed by nixie like production, syncing an allow-list of layers,
  each layer measured against one bar (the suite passes and, once settled, no k3s restart or etcd leader change for 30
  minutes).
- **Production:** the nodes, deployed only from a release tag.
- What sandbox and testbed share goes in `values-local.yaml`; the sandbox's own settings in `values-dev.yaml`.

## Alternatives considered

- **A staging cluster on hardware for everyone:** the best proof, but more machines; documented as optional.
- **Testing on production:** its data and uptime are the household's.

## Consequences

- A layer the workstation cannot hold on the testbed (CloudNativePG failing over, Falco) is proven only on the sandbox
  and production.
- Production's `release_proof` names which environment proves a release; skipping it is recorded with a reason.

## What would change it

Hardware for a staging cluster, or a workstation able to run the whole platform on the testbed.

## Sources

- [Staging](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-31-staging-design.md)
- [Testbed](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-02-testbed-design.md)
- [Testbed capacity](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-25-testbed-capacity-design.md)
