# The outward features stay required

Production needs Cloudflare (the domain's DNS, certificates by DNS-01, the Tunnel), Tailscale, R2 and B2, and
`just infra deploy production` keeps requiring them. Telegram, the alerts' second path, is optional. Replaces: a plan
to make each feature optional in `config.json`.

## Context

A fork without one of these accounts cannot deploy production unchanged. Making them optional would let a cluster run
LAN only (no public apps, its own certificate authority or another DNS-01 provider), or a staging run without them.

## Decision

- The four stay required; the alternatives section of the production guide says what a fork changes by hand.
- A staging is production on other hardware, with the same features (its own zone and tailnet recommended).
- What a fork does change by configuration: the images' source and Renovate's scope (`image_source`,
  `seed_repository`), and how the nodes reach their resolvers (`network.dns_over_tls`).

## Alternatives considered

- **Each feature a switch in `config.json`:** code paths that run in no home here: proven only by renders and the
  sandbox, they would break unnoticed.
- **A LAN-only mode:** every device in the home would trust a private certificate authority, and nothing here runs it.

## Consequences

- A fork needs the same accounts, or edits the providers by hand.
- The tutorial and the production guide describe the features as required.

## What would change it

A home running this repository without one of them, which would also run and prove that path.

## Sources

- [Portability](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-17-portability-design.md)
- [Docs](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-16-docs-design.md)
