# LAN DNS: Blocky in the cluster for the LAN apps' names and filtering, the nodes on DNS over TLS

The step before 12b-3 (CLAUDE.md's Roadmap, *(user, 2026-11-15)*). Brainstormed with the user on 2026-11-28.

## Why

Nothing resolves the LAN apps' names in production yet. external-dns publishes routes to Cloudflare, and the LAN
apps' names (`git.`, `auth.`, `grafana.`, `registry.`…) would only work through public DNS pointing at a private
address, which this fork does not want. Today two stopgaps cover what the platform itself needs: a hosts entry for
`registry.<domain>` on the nodes (`infra/_modules/metal/flake/profiles/network.nix`) and a CoreDNS rewrite for the
same name (`system/istio-system/templates/coredns-custom.yaml`). People (a phone at home or away, the workstation) have
nothing, and several unproven production paths wait for it (Kargo's API reaching `auth.<domain>`, the rotation
CronJob and `ci`'s pods reaching `git.` and `registry.<domain>`).

DNS is also where the house leaks and gets hurt: the ISP's ZTE modem intercepts every UDP/53 query leaving the LAN
(slow NODATA, then REFUSED after 6 s; memory `home-network-dns-interception`), and nothing on the homelab's side blocks
ads, trackers or malware domains. The nodes resolve through the Archer C64's single DoH server.

## Network facts

- The family's devices are on the ZTE modem's network, `192.168.1.x`. The Archer C64's network, `192.168.0.x`, holds
  only the homelab's nodes and the workstation, behind a double NAT.
- Phones reach the LAN apps away from home through Tailscale (`apps/tailscale`, a subnet router advertising the LAN
  Gateway's VIP; Tailscale's own service until Headscale in step 13).

## Goals

- A phone on the tailnet and a device on `192.168.0.x` reach every LAN app by its name, `<app>.<domain>`, at home and
  away, with the same name.
- Pods resolve the LAN apps' names to the LAN Gateway (replacing the `registry.` stopgap in CoreDNS).
- The homelab's DNS and the tailnet's block ads, trackers and malware domains, and leave the house only encrypted
  (DoT/DoH), so the modem's interception never sees them.
- The nodes resolve through DNS over TLS to filtering resolvers, independent of the cluster and of the Archer.
- The cluster being down costs only the LAN apps' names, never a device's ordinary browsing.

## Non-goals

- The family's devices on `192.168.1.x`: only advice in the how-to guide (below). Filtering the whole house is G5's
  (an OPNsense or OpenWrt router, later).
- A query log, per-client statistics or a UI: Blocky keeps no query log (privacy), its metrics and dashboard are
  aggregate.
- Moving the tailnet's DNS settings into git: Tailscale's admin console holds them until step 13 moves them into
  Headscale's config.
- The testbed running Blocky: it runs only what needs several nodes; Blocky is proven on the sandbox.

## Anti-goals

- A node or the workstation depending on Blocky: a node needing the cluster's DNS to start the cluster is a boot
  loop.
- The LAN apps' names in public DNS (upstream's external-dns publishes every HTTPRoute; this fork does not).
- A device that loses all DNS when the cluster is down.
- Any plain UDP/53 query leaving the house from the homelab.

## Approaches

1. **Blocky in the cluster** *(chosen, user, 2026-11-28)*: one stateless Go binary, its whole config (custom
   mappings, blocklists, allowlist, upstreams) a YAML file in git, DoT and DoH upstreams in parallel, Prometheus
   metrics, no database. Several replicas behind a kube-vip VIP survive a node.
2. **AdGuard Home or Pi-hole in the cluster**: a UI and a query log the homelab does not want, state on a volume
   (settings changed in the UI drift from git), one replica in practice.
3. **CoreDNS's `k8s_gateway` plugin** (names served straight from the Gateway API's routes): no filtering, so it covers
   only the first goal and a second resolver would still be needed for the rest.
4. **Public DNS pointing at private addresses** (upstream's way): no component, but it publishes the LAN's map, many
   resolvers drop private answers (DNS rebinding protection), and it filters nothing. Rejected by the anti-goals.

## Decisions *(user, 2026-11-28)*

- **Blocky** runs in the cluster as `system/blocky`, with app-template as a dependency (like `system/cloudflared`),
  two replicas on different nodes, behind a `LoadBalancer` Service with its own kube-vip VIP, a new `service_vips`
  entry `dns` (production `192.168.0.4`, testbed `192.168.100.4`, sandbox empty: ServiceLB serves it on the node). It
  serves `192.168.0.x` and the tailnet.
- **It answers the LAN apps' names with the LAN Gateway's VIP**, and blocks ads, trackers and malware with Hagezi Pro
  plus an allowlist in git.
- **Upstreams**: DoT/DoH to Cloudflare and Quad9 in parallel (Blocky's `parallel_best`).
- **Observability**: metrics, a Grafana dashboard, and alerts `BlockyDown` and a blocklist that failed to load. No
  query log.
- **The LAN apps' names stay out of public DNS**: external-dns publishes only the routes on Gateway `public`.
- **The tailnet's DNS** (tailnet-wide in Tailscale and Headscale; each device has only a "Use Tailscale DNS" switch): a
  split route sends `<domain>` to Blocky only; every other name goes to Blocky and Mullvad's `base` resolver
  (`194.242.2.4`: ads, trackers, malware), both filtering, so a device keeps working while the cluster is down.
  Mullvad, not AdGuard *(user, 2026-11-28)*: Tailscale upgrades a global nameserver to DoH only for the IPs it knows
  (`net/dns/publicdns`: Cloudflare, Google, Quad9, Mullvad, Control D, CIRA, Wikimedia; no AdGuard), and AdGuard in
  plain UDP/53 would meet the modem exactly when the fallback is needed. Mullvad over Control D for its record (no
  logs, the 2023 police visit found nothing, its blocklists public), though slower from Vietnam (measured 2026-11-28
  from the workstation, a new DoH connection each time: Mullvad about 475 ms, Control D 96–134, Quad9 130, AdGuard
  92; Cloudflare over a reused connection 55, the Archer's DoH today 55–60, uncached): it answers only while
  Blocky is down.
- **The nodes and the workstation never depend on Blocky** *(user: in this step)*. The nodes' systemd-resolved uses
  DoT to Quad9 (`9.9.9.9`) and Cloudflare's malware-blocking resolver (`1.1.1.2`), in `infra/_modules/metal`. Pods get
  the same filtering through CoreDNS. The change runs on the testbed, together with the owed `NodePatches` run (G11,
  #119).
- **Family devices**: advice only, in the how-to guide: Android's Private DNS (iOS: a DNS profile) set to AdGuard DNS;
  devices on the tailnet set Private DNS to "Automatic" and drop any DNS profile, which would bypass Tailscale's DNS. The
  iOS DNS profile and iCloud Private Relay with Tailscale's DNS still need a test, written into the guide.
- **Later, G5**: a router of our own (OPNsense or OpenWrt, with AdGuard or Unbound and DNS blocklists) gives the whole
  house and its IoT a filtering resolver that forwards `<domain>` to Blocky; Blocky stays the homelab's and the
  tailnet's DNS. Step 13 moves the tailnet's DNS config to Headscale; WireGuard stays for learning and as a backup path.

## Design *(Claude's calls, unless marked)*

### Blocky (`system/blocky`)

- **Which names it answers**: Blocky's `customDNS` maps each LAN app's name (`<host>.<domain>`) to the LAN Gateway's
  VIP, and nothing else under the domain: the public apps' names (`www.`, `draw.`, `ntfy.`, Gateway `public`, the
  map in `system/istio-system/values.yaml`) go upstream like any name, to their Cloudflare records. A wildcard for the
  whole domain would send the public names to the LAN Gateway, which does not serve them. The list is the hosts of the
  routes attached to Gateway `gateway` (LAN): it lives in `system/blocky/values.yaml` as host labels, the template
  appends `global.baseDomain`, and a check (`scripts/check-env-config` or its own `scripts/check-*`, the builder's
  pick) renders every chart and app file and fails when the list and the LAN routes' hosts differ. Forgejo's SSH
  (`TCPRoute`) uses `git.`, already in the list. `customDNS.filterUnmappedTypes` on, so an `AAAA` for a LAN name gets
  an empty answer instead of going upstream.
- **Listening**: the container listens on unprivileged ports (DNS on 5353 UDP and TCP, HTTP on 4000 for metrics), the
  Service maps port 53 to 5353: Pod Security restricted, no `NET_BIND_SERVICE`. `externalTrafficPolicy: Cluster` (no
  query log, so the client's address is not needed).
- **Out of the mesh** (`istio.io/dataplane-mode: none`): ztunnel carries TCP only, so the mesh's policies would govern
  DNS over TCP but not over UDP. A NetworkPolicy opens 5353 (UDP and TCP) to everyone (the LAN through the VIP, the
  tailnet through the subnet router, CoreDNS) and 4000 to Prometheus only: Blocky's HTTP API can switch blocking off,
  so nothing else reaches it. `scripts/check-mesh-policies` sees it like the other off-mesh pods.
- **Replicas**: two, a required anti-affinity by hostname (the sandbox, one node: one replica in `values-dev.yaml`), a
  PodDisruptionBudget of one unavailable, so a drain (`lab cluster upgrade`) keeps one answering.
- **Upstreams**: `tcp-tls:` and `https:` to Quad9 and Cloudflare with their IPs written next to their names (no
  bootstrap lookup in plain DNS: a UDP/53 query would meet the modem), `parallel_best`. The upstreams are
  Quad9's and Cloudflare's malware-blocking resolvers, so a name Hagezi misses still meets their lists.
- **Blocklists**: Hagezi Pro (pinned to a release tag's URL where Hagezi offers one, otherwise its CDN URL; the
  builder checks), refreshed every 4 hours (daily until 2026-12-19: a start whose download failed blocked nothing for a day), downloaded at start (`loading.strategy: fast`: Blocky answers at once and blocks
  once the list is in; `failOnError` off, so a GitHub outage never stops DNS). The allowlist in `values.yaml` with a
  reason per entry. The sandbox loads a small list (`values-dev.yaml`) for its memory, and the spec proves a blocked
  name with it.
- **Egress** (`system/egress/values.yaml`): `blocky: [{port: 853}, {port: 443}]` (DoT, DoH, the blocklists). No 53.
- **Caching**: Blocky's own cache with prefetching on (popular names refreshed before they expire), sized by the
  builder within a memory limit measured on the sandbox.
- **Policy, backups, secrets**: no PVC (stateless), no secret, so no entry in `scripts/check-backup-groups` or the
  rotation catalog; securityContext restricted, no `PolicyException`.

### Pods

- CoreDNS (`system/istio-system/templates/coredns-custom.yaml`) forwards the zone `<domain>` to Blocky's Service
  (a `<domain>.server` key), in production, replacing the `registry.` rewrite. Every LAN name then resolves the same
  for pods and people, and the paths waiting on it (Kargo to `auth.`, the rotation CronJob and `ci` to `git.` and
  `registry.`) are unblocked. The sandbox keeps its rewrite (`*.127-0-0-1.nip.io` is a public wildcard to the
  loopback, so pods need the Gateway's name there whatever Blocky says).
- Every other name: CoreDNS forwards to the node's resolver, as k3s sets it up (`forward . /etc/resolv.conf`, which
  k3s points at systemd-resolved's upstream list). With the nodes on DoT, that list would be `9.9.9.9` and `1.1.1.2`
  in plain UDP/53 from the pods, which the modem intercepts. So resolved also listens on the node's own address
  (`DNSStubListenerExtra`), k3s's `--resolv-conf` points at a file naming that address, and the node's firewall
  (G2's `infra/_modules/metal`) accepts 53 (UDP and TCP) from the pod range only. Pods then get the nodes' DoT and
  filtering. CoreDNS sits outside the mesh (`kube-system`), so no AuthorizationPolicy is involved.

### Nodes (`infra/_modules/metal`)

- `network.nix`: systemd-resolved with `DNSOverTLS=yes` (strict: an unreachable DoT server fails, never falls back to
  plain UDP), servers `9.9.9.9#dns.quad9.net`, `149.112.112.112#dns.quad9.net`,
  `1.1.1.2#security.cloudflare-dns.com`, `1.0.0.2#security.cloudflare-dns.com`, the same in every environment.
  `config.json`'s `network.dns` goes away (production's Archer DoH was its only user), and `NodesResolveQuickly` keeps
  proving the nodes resolve fast.
- The hosts entry for `registry.<domain>` stays: the nodes never ask Blocky, and containerd pulls our images by that
  name.
- DoT leaves the house: measured from the workstation on `192.168.0.x` (behind the Archer and the modem, the nodes'
  path) on 2026-11-28, `kdig +tls` to Quad9 (`dns.quad9.net`) and AdGuard answered `NOERROR`: the modem intercepts
  UDP/53, not TCP 853. If the ISP ever blocks 853, the nodes (resolved has no DoH) lose DNS while Blocky, on DoH,
  keeps working: `NodesResolveQuickly` fails, and the way back is `network.dns` on the Archer's DoH again.
- Testbed: the change and its firewall rule run there (`NodesResolveQuickly`, `NodePorts`, plus a check that a pod
  resolves a public name through the node), with the owed `NodePatches` run.

### Public DNS

- external-dns (`system/external-dns/values.yaml`) reads only the routes attached to Gateway `istio-system/public`
  (its `--gateway-name` and `--gateway-namespace` flags), so no LAN name reaches Cloudflare. Production never ran
  external-dns, so no LAN record exists to delete; the first plan of `infra/production/cloudflare` and the zone are
  checked anyway (`policy: upsert-only` never deletes).
- `scripts/get-dns-config` stays a way to print the routes' addresses.

### Tailnet

- `apps/tailscale.yaml`'s `TS_ROUTES` also advertises Blocky's VIP (`global.addresses.dnsVIP`, the builder names it
  like `gatewayVIP`), so tailnet devices reach it.
- Tailscale's admin console, by hand, in the how-to guide: a split DNS route `<domain>` → Blocky's VIP; global
  nameservers Blocky's VIP and Mullvad `194.242.2.4` (Tailscale upgrades it to `https://base.dns.mullvad.net/dns-query`),
  "Override local DNS" on.

### The workstation and the Archer

- The workstation keeps Windows' own DoH. Only the domain goes to Blocky: a Windows NRPT rule (`Add-DnsClientNrptRule
  -Namespace .<domain> -NameServers <dns VIP>`), which WSL's mirrored networking follows through DNS tunnelling. Blocky
  answers the public apps' names under the domain too (by asking its upstreams, as for any unmapped name). If Blocky is
  down, every name under the domain fails on the workstation, the public apps' included; those run in the cluster
  anyway, and nothing else does.
- The Archer's DHCP stays as it is. No device joins the Archer's Wi-Fi today (the nodes and the workstation are
  static), and a second server that answers NXDOMAIN for the LAN names would make a device lose them now and then while
  Blocky is healthy (clients do not try servers strictly in order, and cache the negative answer). On `192.168.0.x`
  the goal therefore holds for the workstation (its NRPT rule); a device joining the Archer later sets the same split
  itself, or waits for G5's router forwarding the domain to Blocky. The how-to guide says so.

### Monitoring

- A ServiceMonitor or PodMonitor on port 4000, an `allow` for Prometheus in Blocky's NetworkPolicy.
- Alerts (a PrometheusRule in `system/blocky`, `severity: warning`, routed like the others):
  - `BlockyDown`: no replica answering (scrape down) for 5 minutes.
  - `BlockyDegraded`: fewer replicas up than desired for 15 minutes (one node lost).
  - `BlockyBlocklistEmpty`: a replica's denylist holds no entries for 30 minutes (download failed at start), or its
    last refresh is older than two days.
- A Grafana dashboard: Blocky's published dashboard, vendored and adjusted to the data source uid, beside the others.

### Sandbox

- A deploy group `dns` (its generator in `system/argocd/values-dev.yaml`, `test/scopes.yaml`'s `deployGroups:`), off
  the core. The k3d node's ServiceLB serves port 53 on the node IP.
- What a LAN name answers in the sandbox: `global.addresses.gatewayVIP` is empty there, and the public wildcard
  `*.127-0-0-1.nip.io` already answers `127.0.0.1` for every name, so an answer of `127.0.0.1` could not tell Blocky's
  mapping from the upstream. `values-dev.yaml` sets the LAN answer to `127.0.0.2` (still the loopback, which nobody
  browses through Blocky in the sandbox): the spec then sees a LAN name answer `127.0.0.2` and a public app's name
  answer the upstream's `127.0.0.1`.
- A spec `DNS` (family `dns`), dialling the node IP on 53 over UDP and TCP: a LAN name answers the mapped address;
  a public app's name is not mapped; a public name resolves; a name on the sandbox's small blocklist answers
  `0.0.0.0`/NXDOMAIN per Blocky's setting; an allowlisted name resolves; Prometheus scrapes Blocky and the alerts load.
- An offline test: the LAN host list equals the LAN routes' hosts (the check above), and every rendered Blocky upstream
  is DoT or DoH.

## Docs and records

- `docs/how-to-guides/lan-dns.md` (new): how names resolve, for whom; the Tailscale admin console's settings; the
  Archer's DHCP; the workstation's NRPT rule; the family's advice (AdGuard as Private DNS (`dns.adguard-dns.com`, DoT) on devices off the tailnet: the fastest measured, tailnet devices on "Automatic",
  the iOS profile and Private Relay test); adding a LAN app (its host goes in Blocky's list, the check says so); an
  allowlist entry with its reason.
- `docs/reference/architecture/networking.md`: DNS paths for nodes, pods, the LAN and the tailnet.
- The threat model (`docs/superpowers/specs/2026-11-14-threat-model-design.md`): DNS encrypted from the homelab; G5
  keeps the house's filtering.
- CLAUDE.md: the Roadmap (LAN DNS done), the "Before the first production deploy" lines that wait for it (Kargo to
  Kanidm, the rotation CronJob and `ci` to Forgejo and zot, the nodes' hosts entry), and Blocky in the sandbox.
- `docs/superpowers/deferred-minors.md`: what this step defers.

## Left to the builder

- Blocky's latest stable version and config keys (checked against its docs for that version), including how
  `customDNS` matches names and what a blocked answer returns.
- Hagezi Pro's URL and whether a pinned release exists.
- How the LAN host check walks the renders (reusing `lab test charts` or `scripts/render-all`).
- The alert expressions from Blocky's metric names.
- Whether `TS_ROUTES` takes both VIPs comma-separated as rendered.
