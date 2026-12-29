# Network and mesh

How traffic reaches an app, how pods talk to each other, what may leave the cluster, and how names resolve. The
details of the mesh, egress and the LAN's flows are in the [networking reference](../reference/architecture/networking.md);
the steps are in [LAN DNS](../how-to/operate/lan-dns.md), [Public surface](../how-to/operate/public-surface.md) and
[VPN setup](../how-to/install/vpn-setup.md).

## The layers

k3s keeps its own networking: Flannel between the nodes, kube-proxy for Services, and its NetworkPolicy controller. The
sandbox (k3d) runs the same, so what passes there passes on the nodes. k3s's Traefik is off. In the sandbox ServiceLB
gives the Gateway its address; on the nodes kube-vip serves the Service addresses and the API's VIP.
Why: [k3s's own networking](../reference/decisions/k3s-networking-defaults.md).

Flannel's backend between the nodes is WireGuard, so every pod's traffic that crosses the LAN is encrypted, Ceph's
included. The nodes' cluster ports answer only the other nodes.
Why: [Traffic between nodes encrypted](../reference/decisions/node-traffic-encrypted.md).

Istio's ambient mesh runs on top. ztunnel, one per node, carries pod-to-pod traffic over HBONE with mTLS, with no
sidecar. Every namespace Argo CD manages joins the mesh, except `istio-system` and `rook-ceph`. Pods the API server
calls (webhooks) opt out, because the API server is not in the mesh.
Why: [Istio's ambient mesh](../reference/decisions/istio-ambient-mesh.md).

## How a request reaches an app

There are no `Ingress` objects. Apps publish `HTTPRoute`s on one of two Istio Gateways in `istio-system`:

- `gateway`, the LAN's, at its own kube-vip address. Every admin app lives here.
- `public`, reached only through the Cloudflare Tunnel.

Because Istio serves the Gateways, they are part of the mesh and its telemetry.
Why: [Gateway API, served by Istio](../reference/decisions/gateway-api-on-istio.md).

The internet reaches only `public`, and only for the namespaces on its allow-list: the Tunnel connects outbound, so
the home opens no port. Cloudflare's edge sits in front of `public` with its rate limit and its WAF, and a weekly scan
looks at the public hosts as an outsider does.
Why: [The public path only through Cloudflare's Tunnel](../reference/decisions/public-path-through-cloudflare.md).

One public app's own address is not in git: `football-club` stands for it here.
Why: [An app's address can stay out of git](../reference/decisions/private-app-addresses.md).
Cloudflare, like the tailnet and the off-site buckets, is required, not an option a cluster can leave out: [The
outward features stay required](../reference/decisions/outward-features-required.md).

## Certificates

Apps request no certificates. One wildcard `Certificate`, `wildcard` in `istio-system`
(`system/istio-system/templates/certificate.yaml`), covers every app's host, and both Gateways terminate TLS with its
Secret `wildcard-tls`. cert-manager gets it from Let's Encrypt through a DNS-01 challenge: it writes a TXT record at
Cloudflare, so no port has to answer the ACME server, and the LAN-only names get real certificates too. Let's
Encrypt's certificates last 90 days, and cert-manager renews them after 60. Kanidm has a `Certificate` of its own,
because it serves TLS itself: the Gateway re-encrypts to it and checks its certificate (`BackendTLSPolicy`).

The sandbox issues the same names from a local CA, `homelab-dev-ca`, under the production issuer's name
`letsencrypt-prod`, so the charts do not differ. cert-manager's own diagram shows a
[certificate's lifecycle](https://cert-manager.io/docs/concepts/certificate/#certificate-lifecycle) step by step.

## Nothing in or out unless allowed

Inside the mesh, `deny-all` in `istio-system` refuses everything. Each meshed namespace then has an
`AuthorizationPolicy` `allow` that names its callers: its own namespace, its Gateway on the route's ports, Prometheus
on the metrics port, and any other service by name. A pod outside the mesh gets a NetworkPolicy that opens only its
ports.

Egress is denied too. `system/egress` renders a NetworkPolicy into every Application's namespace that allows the
cluster, the API server and the Gateway, and nothing else. A namespace that calls the internet is listed with its
ports in `system/egress/values.yaml`. Checks in CI (`scripts/check-mesh-policies`, `scripts/check-env-config`) fail a
render that misses either side.
Why: [Default deny, both ways](../reference/decisions/default-deny.md).

## Names

| Who | Asks | For the LAN apps' names | For everything else |
|---|---|---|---|
| The nodes | their own systemd-resolved, DNS over TLS | the hosts file (`registry.<domain>` only) | Quad9 and Cloudflare's `1.1.1.2`, strict DoT |
| Pods | k3s's CoreDNS | forwarded to Blocky's VIP | the node's resolved (on the node's own address), so DoT |
| Devices on the tailnet | Tailscale's DNS (MagicDNS) | split DNS: Blocky only | Blocky and Mullvad `194.242.2.4` (DoH) |
| The workstation | Windows' DNS client | NRPT rule: Blocky | Windows' own DoH |
| The family's devices (`192.168.1.x`) | the ISP modem, or their Private DNS | not reachable from there | the modem, or AdGuard DNS when set |

Blocky (`system/blocky`) runs two replicas on different nodes, behind its own VIP (`service_vips.dns` in
`infra/<env>/cluster/config.json`). It answers the LAN apps' names with the LAN Gateway's VIP. It blocks ads, trackers
and malware (the Hagezi Pro list), and it sends every other name to Quad9 and Cloudflare over DoT and DoH. That
includes the public apps' names, which resolve to Cloudflare. It keeps no query log.

The nodes never ask Blocky: a node that needed the cluster's DNS to start the cluster would never boot. The ISP's
modem intercepts every UDP/53 query leaving the LAN, while TCP 853 (DoT) and 443 (DoH) pass it, so every resolver
here uses DoT or DoH.
Why: [Blocky for the LAN's names, strict DoT on the nodes](../reference/decisions/lan-dns-blocky.md).

## From outside the house

Remote access is a tailnet. Its policy, its DNS settings and its OAuth client come from OpenTofu. Members reach only
the LAN Gateway's address (80 and 443), Blocky's (53) and their own devices, never a node. The router in the cluster
holds no auth key: it logs in once, through the link in its log. Headscale replaces Tailscale's service once step 13's
VPS exists.
Why: [Remote access through Tailscale](../reference/decisions/tailnet-for-remote-access.md).
