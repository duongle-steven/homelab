# A threat model orders the security work

One threat model names what the homelab protects, from whom, and through which entry points; its gaps become steps,
done in an order agreed before production. Replaces: security decided one component at a time.

## Context

Security steps done one service at a time miss what crosses services: the deploy path, the signing key, the flat home
network. A single picture lets each new step (a public app, a VPS, the teaching app) be checked against it before it
opens a new entry point.

## Decision

- `docs/superpowers/specs/2026-11-14-threat-model-design.md` lists the assets (secrets, personal data, identity, the
  deploy path, the signing key, backups, the home network), the attackers (the internet, a compromised dependency, a
  device on the LAN, a member acting beyond their role, later strangers in the teaching app) and the entry points.
- Each gap is a step with its own spec. A gap that closes is written as the design that closed it.
- Out of scope: an attacker with physical access to the house, and the providers themselves.
- Weaknesses of the real home that are still open are not published.

## Alternatives considered

- **A checklist per component:** misses paths between components.
- **A public list of open gaps:** useful to readers, and to an attacker of this particular home.

## Consequences

- Several steps came from it (node ports, encryption between nodes, node patches, the policy alert, LAN DNS, Kyverno
  enforcing, the family network blocked from the nodes, passkeys, the tailnet in OpenTofu, the locked backup mirror).
- A step that adds an entry point updates the threat model.

## What would change it

The teaching app's strangers running code, which adds attackers the model already names but has not yet designed for.

## Sources

- [Threat model](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-14-threat-model-design.md)
- [Node ports](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-24-node-ports-design.md)
- [Family egress](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-02-family-egress-design.md)
