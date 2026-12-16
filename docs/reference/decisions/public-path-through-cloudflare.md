# The public path only through Cloudflare's Tunnel, to an allow-list

Apps meant for the internet are reached only through a Cloudflare Tunnel that cloudflared opens from the cluster to
Gateway `public`, which admits only listed namespaces; admin apps stay on the LAN. Replaces: the earlier `external/`
Cloudflare module.

## Context

The home network is behind the ISP's CGNAT and a double NAT, so no port can be opened, and opening one would expose
the home address. The public apps need TLS, DDoS protection and some filtering; admin tools must never be public.

## Decision

- cloudflared dials out to Cloudflare; Cloudflare's edge serves the public names, proxied, and the Tunnel routes them to
  Gateway `public` (`infra/_modules/cloudflare`, `system/cloudflared`).
- Gateway `public` admits routes only from the namespaces in `system/istio-system/values.yaml`'s `public`;
  `TestPublicRoutes` fails a route off that map or not proxied.
- The zone has one rate limit and the WAF's Free Managed Ruleset; `system/public-scan` runs nuclei weekly against
  the public names through Cloudflare and alerts on findings.
- external-dns publishes only Gateway `public`'s routes.

## Alternatives considered

- **A port forward on the router:** impossible behind CGNAT, and it would expose the home address.
- **A VPS reverse proxy (WireGuard to home):** possible later (step 13 adds a VPS for other reasons), but one more
  server to run and patch for what Cloudflare's free plan does.
- **Cloudflare Access in front of apps:** for an outsider who needs one app, later; no admin app is public, so none
  needs it now.

## Consequences

- No inbound port at home; the public apps depend on Cloudflare, a commodity service that can be replaced.
- Cloudflare terminates TLS for the public names, so it sees that traffic.
- Admin apps are reached on the LAN or over the tailnet ([remote access](tailnet-for-remote-access.md)).

## What would change it

An app that cannot sit behind Cloudflare's proxy, or a VPS that takes over the public path.

## Sources

- [Cloudflare](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-16-cloudflare-design.md)
- [Public surface](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-06-public-surface-design.md)
- [Blog](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-21-blog-design.md)
