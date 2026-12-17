# Blocky for the LAN's names, strict DoT on the nodes

Blocky answers the LAN apps' names with the LAN Gateway's address and forwards the rest to filtering resolvers over
DoT and DoH, with a blocklist; the nodes resolve over strict DNS over TLS themselves. Replaces: the router's DNS and the
nodes' `network.dns` setting.

## Context

The LAN apps need names that resolve at home and over the tailnet to the LAN Gateway's address. The ISP's modem
intercepts plain DNS on port 53. And names should not leave the home in plain text.

## Decision

- `system/blocky`: two replicas on different nodes, at its own kube-vip address, outside the mesh, no query log. It
  answers the names of the LAN Gateway's routes (`app-template.blocky.lanHosts`, kept equal to the routes by a test)
  and sends everything else to Quad9 and Cloudflare's `1.1.1.2` over DoT and DoH, blocking Hagezi Pro with an
  allowlist in git.
- CoreDNS forwards the domain to Blocky's address; pods resolve through the node's resolver.
- The nodes resolve over strict DoT on their own (systemd-resolved), never through Blocky, so the cluster starts
  without the cluster. A network that blocks port 853 sets `network.dns_over_tls` (`opportunistic` or `off`, with
  `dns_servers`), and Blocky then leaves out its DoT upstreams.
- The tailnet's split DNS sends the domain to Blocky.

## Alternatives considered

- **Pi-hole or AdGuard Home:** heavier, with a web UI and state to back up; Blocky is configured from git.
- **The router's DNS:** cannot answer the cluster's names, and the modem intercepts it anyway.
- **Public DNS records for LAN names:** leaks the LAN's layout and needs the internet to resolve at home.

## Consequences

- A LAN app's name works at home and on the tailnet; its public counterpart, if any, comes from public DNS.
- A node whose clock is far off fails strict DoT's certificate check, so it may boot with no DNS until the clock is
  right.
- Family devices use Blocky only by choice; that is advice, not enforced.

## What would change it

A router that serves DNS over TLS to the whole LAN (the network segmentation idea).

## Sources

- [LAN DNS](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-28-lan-dns-design.md)
