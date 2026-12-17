# Remote access through Tailscale, managed by OpenTofu, until Headscale

People reach the LAN apps from outside through a Tailscale tailnet whose policy, DNS and settings are OpenTofu
(`infra/production/tailscale`); a router in the cluster advertises only the Gateway's and Blocky's addresses.
Replaces: WireGuard as the first way in.

## Context

The home is behind CGNAT, so a WireGuard server at home cannot be reached without a public relay. Tailscale works
through NAT out of the box. Its control plane is a managed service, which a self-hosted Headscale would replace, but
Headscale needs a public server.

## Decision

- Tailscale's service until step 13's VPS runs Headscale with Kanidm sign-in.
- The tailnet's policy lets members reach only the Gateway's address on 80/443, Blocky's on 53 and their own devices;
  the router's two routes are approved for `tag:homelab-router`; user and device approval are on; the console's
  policy edits are off.
- OpenTofu uses an OAuth client with only the scopes it needs, kept outside the cluster. No auth key is stored: the
  router logs in once through the link in its log.

## Alternatives considered

- **WireGuard alone at home:** unreachable behind CGNAT without a relay (upstream keeps Tailscale as its fallback for
  the same reason).
- **Headscale now:** needs a public server, which comes with step 13.
- **Publishing admin apps through Cloudflare Access:** puts them on the internet behind one more login.

## Consequences

- A member reaches no node and no other home device through the tailnet.
- The tailnet depends on Tailscale's service until Headscale replaces it.

## What would change it

Step 13's VPS (Headscale), or the router accepting a pre-auth key from Headscale.

## Sources

- [Tailnet through OpenTofu](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md)
- Upstream's decision records (khuedoan/homelab)
