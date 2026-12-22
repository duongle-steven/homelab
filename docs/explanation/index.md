# Explanation

What each area of the homelab does, how its parts fit together, and why it was built that way. Each choice links to
the decision behind it, in the [decision records](../reference/decisions/index.md). For steps to follow, see the How-to guides. For values to look up, see the Reference.

| Area | What it covers |
|---|---|
| [GitOps](gitops.md) | git as the source of truth, Argo CD's ApplicationSets, the bootstrap, Forgejo serving production, releases by tag |
| [Network and mesh](network-and-mesh.md) | k3s's networking, the ambient mesh, the Gateways, default deny, names and certificates, the public path, the tailnet |
| [Secrets](secrets.md) | OpenBao behind External Secrets, where each secret comes from, generated secrets, the rotation catalog |
| [Identity](identity.md) | Kanidm for every app, role and access groups, passkeys only |
| [Policy and security](policy-and-security.md) | the threat model, admission, signed images, runtime detection, audit logs, the scans |
| [Observability](observability.md) | metrics, logs, traces, Kiali, how an alert reaches a person |
| [Storage and backups](storage-and-backups.md) | Ceph's volumes, what a backup holds, the three layers, the locked mirror |
| [CI and delivery](ci-and-delivery.md) | this repository's CI, the in-cluster CI, the two roads to production, the portal, dependency updates |
| [Nodes and power](nodes-and-power.md) | NixOS, k3s and kube-vip, installing over PXE, patches, power without a UPS |
| [Nix](nix.md) | the store, flakes, generations, reading a Nix file, where the homelab uses them |
| [Testing](testing.md) | the three environments, offline tests and cluster specs, selection by what changed, the sandbox's groups |
