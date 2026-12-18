# 11. From sandbox to real nodes

## What this layer does

Everything so far ran on one k3d node on your machine. This chapter is a read-through: what changes when the same
repository runs on several nodes, and on real hardware. Nothing here runs a cluster; its checks read files.

**Roles: where an environment runs.**

- **The sandbox** (k3d, `infra/sandbox`) is required: every change is proved there first.
- **A testbed or a staging** is optional, and either can prove a release. Today `just infra deploy production`
  wants the proof of the one `release_proof` names, or `--skip-proof <reason>` recorded at each release. The testbed is three NixOS VMs on the
  workstation (`infra/testbed`), for what needs several nodes: etcd's quorum, Ceph's replicas, a virtual IP moving, a
  power cut of every node. A staging is the same on its own hardware ([Staging](../how-to/install/staging.md)).
  Production's `release_proof` names which one must prove a release.
- **Production** is real hardware: NixOS nodes installed over the network by nixie, every node a k3s server, kube-vip
  holding the API's and the Gateway's addresses, Rook-Ceph on the nodes' disks.

**Features: what reaches outside the home**, each with what it gives and what it costs:

| Feature | Gives | Costs | Today |
|---|---|---|---|
| The public path (Cloudflare Tunnel) | a few public apps, with no port open at home | a Cloudflare account and a domain there | required |
| Remote access (Tailscale) | the LAN apps away from home | a tailnet | required |
| Off-site backups (R2, mirrored to B2) | the data survives losing every node | an R2 bucket (R2 also holds OpenTofu's state) and a B2 account | required |
| Alerts outside (Telegram) | a second path when ntfy is down | a bot | optional (Alertmanager starts without it) |

The three required features stay required: a staging is production on other hardware, with the same features, and a
cluster without them (LAN only, its own certificate authority) runs in no home here, so it would be code nobody runs.
A fork that wants one changes the providers by hand ([the alternatives](../how-to/install/production/external-resources.md#alternatives)).

## Where it lives

1. `infra/<env>/`: each environment's OpenTofu units. Production adds `metal` (the nodes), `cloudflare`, `tailscale`
   and `backup`.
2. `infra/production/cluster/config.json`: where production lives (its domain, addresses, time zone) and
   `release_proof`: the sandbox's keys, plus the nodes' (`disk`, `init_host`) and `release_proof`.
3. `infra/_modules/metal`: the nodes' NixOS flake, shared by the testbed and production.
4. `just infra deploy production --version vX.Y.Z`: a release, proved by the sandbox and the testbed, onto the nodes.

## See it run

The testbed needs KVM and libvirt in WSL ([Testbed](../how-to/install/testbed.md)); production needs the hardware,
nixie reaching the LAN through WSL's Hyper-V firewall, and the accounts above
([Production](../how-to/install/production/prerequisites.md)).
What the testbed and production prove is in their specs: `just test e2e --env testbed` and
`just test e2e --env production`, with the labels `proof`, `power` and `hardware-proof` for what disturbs a cluster.

## Check yourself

??? question "Why three environments, and not the sandbox alone?"

    One node cannot show etcd's quorum, Ceph's replicas or a virtual IP moving; a workstation cannot run production's
    whole platform on VMs, so the testbed proves layers, not everything. See
    [Three environments](../reference/decisions/three-environments.md).

??? question "Why NixOS on the nodes, installed over the network?"

    A node is a declaration in git, rebuilt the same way every time, and a new or replaced machine installs itself
    from the network. See [NixOS as the nodes' OS](../reference/decisions/nixos-base-os.md) and
    [nixie installs the nodes](../reference/decisions/nixie-install.md).

??? question "Why is every node a k3s server?"

    Three servers keep etcd's quorum through one node lost, and kube-vip moves the API's address to a node that is
    up. See [k3s servers and kube-vip](../reference/decisions/k3s-servers-and-kube-vip.md).

??? question "Why does production deploy only a tag?"

    A tag names one commit the whole suite passed on, in a fresh sandbox; deploying it is repeatable, and its upgrade
    notes say what a person must do. See [Releases by tag](../reference/decisions/releases-by-tag.md).

??? question "Why do the public apps go through a Cloudflare Tunnel, and the rest through Tailscale?"

    The home sits behind its provider's NAT, and a Tunnel opens no port; the admin apps never face the internet and
    are reached over the tailnet. See
    [The public path through Cloudflare](../reference/decisions/public-path-through-cloudflare.md) and
    [A tailnet for remote access](../reference/decisions/tailnet-for-remote-access.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/11-from-sandbox-to-real-nodes/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/11-from-sandbox-to-real-nodes/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/11-from-sandbox-to-real-nodes/offline-3.sh"
```

```sh
--8<-- "docs/tutorial/checks/11-from-sandbox-to-real-nodes/offline-4.sh"
```

## Next

The tutorial ends here. Installing a testbed or production is in [Install](../how-to/install/requirements.md); how
each part works in depth is in [Explanation](../explanation/index.md); every decision, with what was rejected, is in
[Decision records](../reference/decisions/index.md).
