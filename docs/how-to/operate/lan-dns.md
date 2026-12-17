# LAN DNS

What to set by hand so the homelab's names resolve, and what to do when they do not.

Who asks whom for which names, and why the nodes never ask Blocky: [Network and mesh](../../explanation/network-and-mesh.md#names).
Blocky's VIP is `service_vips.dns` in `infra/<env>/cluster/config.json` (`192.168.0.4` in production).

## The tailnet (OpenTofu)

`infra/production/tailscale` sets the tailnet's DNS (until step 13 moves it into Headscale's config):

1. Split DNS: the domain (`hoangduong.dev`) to Blocky's VIP `192.168.0.4`.
2. Global nameservers: `192.168.0.4` and Mullvad's `194.242.2.4` (Tailscale sends it over DoH,
   `base.dns.mullvad.net`: ads, trackers, malware). AdGuard DNS is not used here: Tailscale knows no DoH address for
   it, so it would go out as plain UDP/53, which the modem intercepts exactly when Blocky is down.
3. MagicDNS and override local DNS: on.

`apps/tailscale.yaml` advertises Blocky's VIP beside the Gateway's, and the tailnet's policy approves both routes for the
router's tag: only the router itself is approved by hand, once per install
([VPN setup](../install/vpn-setup.md#tailscale-requires-third-party-account)).

On each device, "Use Tailscale DNS" stays on. On Android, Private DNS is **Automatic** (a hostname there bypasses
Tailscale's DNS, and the LAN apps' names stop resolving); on iOS, remove any DNS profile.

!!! note "Still to test"

    An iOS DNS profile and iCloud Private Relay next to Tailscale's DNS: write the result here.

## The workstation

Windows keeps its own DoH for everything; only the domain goes to Blocky, by a Name Resolution Policy Table rule (an
elevated PowerShell):

```powershell
Add-DnsClientNrptRule -Namespace ".hoangduong.dev" -NameServers "192.168.0.4"
Get-DnsClientNrptRule
```

WSL's mirrored networking follows it (DNS tunnelling). While Blocky is down, every name under the domain fails on the
workstation, the public apps' too; they run in the cluster anyway.

## The Archer's network (`192.168.0.x`)

The Archer's DHCP stays as it is: no device but the nodes and the workstation is on it. A second DNS server that does
not know the LAN names would make a device lose them now and then (clients do not try servers strictly in order, and
they cache the negative answer). A device that joins later sets the same split itself, or waits for G5's router.

## The family's devices

Advice only (filtering the whole house is G5's, with a router of our own):

- Off the tailnet, set Private DNS (Android) to `dns.adguard-dns.com` (DoT: ads, trackers, malware; the fastest from
  here, measured 2026-11-28); on iOS, AdGuard's DNS profile.
- On the tailnet, Private DNS on **Automatic** and no DNS profile (above).
- Without either, a device uses the modem's DNS: unencrypted, unfiltered, as before this step.

## Adding a LAN app

Its route on Gateway `gateway` gives it a host; add that host's first label to `system/blocky/values.yaml`'s
`app-template.blocky.lanHosts`. `TestBlockyLANHosts` (the basic checks) fails until the list and the routes match. A
public app's host never goes there: it would be sent to the LAN Gateway, which does not serve it.

## Allowing a blocked name

Add it to `app-template.blocky.allowlist` with its reason:

```yaml
allowlist:
  - domain: example.com
    reason: the bank's app loads its login page from it
```

## Alerts

- `BlockyDown`: no replica answers. The LAN apps' names fail on the LAN and the tailnet; tailnet devices keep the rest
  through Mullvad.
- `BlockyDegraded`: one replica lost, so one more node's loss stops the LAN's DNS.
- `BlockyBlocklistEmpty`: a replica has no denylist entries, or has not refreshed its lists for two days; it answers
  unfiltered. Check its logs for the download (`cdn.jsdelivr.net`, egress 443).

Grafana's dashboard **Blocky** shows the queries, the blocked share, the cache and the lists.

## If DoT stops passing

If the ISP ever blocks TCP 853, `NodesResolveQuickly` fails and the nodes lose DNS (systemd-resolved has no DoH).
`config.json`'s `network.dns_over_tls` is the setting for it, required in every environment and `strict` in all of
this repository's:

- `opportunistic`: TLS when port 853 answers, plain DNS otherwise. Anyone who drops 853 downgrades it.
- `off`, with `network.dns_servers` naming the resolver: this home's ISP modem also intercepts port 53 to outside
  resolvers, so here that resolver is the Archer (`192.168.0.1`), which forwards over DoH.

Without `strict`, Blocky drops its DoT upstreams and bootstraps over DoH (443) as well. Deploy the change, then roll the
nodes (`lab cluster upgrade`).
