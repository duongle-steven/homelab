# The nodes' egress to the family network

12b-3a, step 2 (after Kyverno Enforce). The threat model's G5 names the flat home network
(`docs/superpowers/specs/2026-11-14-threat-model-design.md`): a compromised node reaches every family device. This step closes what
the nodes themselves can close; G5's segmentation (VLANs or a router of our own, before real production) stays the final control.

## The network

The nodes sit on the Archer C64's LAN (`192.168.0.0/24`). The Archer's WAN is the ISP modem's LAN (`192.168.1.0/24`), where the
family's phones, laptops and IoT devices are. The Archer NATs the homelab out, so a family device cannot open a connection to a node,
but a node can open one to any family device.

## What is already closed, and what is not

- Pods in every namespace Argo CD manages (except `istio-system` and `rook-ceph`) reach the internet only as `0.0.0.0/0` minus the
  private ranges (`system/egress`, `192.168.0.0/16` among them): they cannot reach the family network today.
- Open: the nodes' own processes (k3s, SSH sessions, systemd units), `hostNetwork` pods, and pods in `istio-system`, `rook-ceph` and
  `kube-system`, which have no egress policy.

## Approaches

1. **The Archer filters it.** Not possible: the Archer C64's Access Control blocks whole devices by MAC address; it has no rule by
   destination subnet (TP-Link's FAQ 1535 and its forum's answers for the same line).
2. **Every node drops it (chosen).** One rule in each node's firewall catches the node's processes and every pod it forwards,
   whatever namespace or network mode.
3. **Segmentation (G5).** The final control, but it needs hardware; decided with the UPS or step 13's hardware, before real
   production.

## Design

- `infra/<env>/cluster/config.json` gains `network.blocked_egress`, a list of CIDRs (production: `["192.168.1.0/24"]`). Absent or empty,
  no rule is made. No address in the Nix files (the repository's rule on environment settings).
- The node profile (`infra/_modules/metal/flake/profiles/k3s-server.nix`, beside G2's rules) drops packets to those CIDRs in the `raw`
  table: `OUTPUT` for the node's own processes, `PREROUTING` for what pods send. `raw` runs before every chain kube-proxy, flannel and
  k3s's network policy controller add, so none of their `ACCEPT`s can pass such a packet first. The rules live in a chain of their own
  that the firewall flushes and refills at each start and reload, so a reload never duplicates them.
- DROP, not REJECT (`raw` cannot reject): a blocked connection times out.
- The nodes need nothing on that network: they resolve over DoT to public resolvers and route through the Archer (`192.168.0.1`), not
  to the modem's address.
- Tests: an offline test that the rendered node configuration has the rule for production's CIDR and none where `blocked_egress` is
  absent; an e2e spec `NodeEgressFamily` (production only) that a connection to the blocked range's first address (the modem) fails
  from every node (`OUTPUT`, which `hostNetwork` pods share) and from a pod in a namespace without egress policies (`PREROUTING`),
  while the workstation, on the Archer's LAN but no node, reaches it (the control) and every node still reaches the internet.
  *(Claude's call: a plain pod instead of a `hostNetwork` one, which Pod Security and Kyverno would refuse without an exception, and it
  takes the node's own path; the testbed has no family network, so it sets no range and the spec runs on production only.)*
- Docs: `docs/reference/architecture/networking.md`, the threat model's G5 (what this closes and what it does not), and the 12b-3a line
  in `CLAUDE.md`.

## Limits (not goals)

- Root on a node can remove the rule.
- Any other device on the Archer's Wi-Fi or ports still reaches the family network, and the family's devices stay one hop from the
  Archer. Both are G5's.
- No filter of the nodes' egress to the internet: the threat model's G5 proposal leaves that to the segmentation's router too.
