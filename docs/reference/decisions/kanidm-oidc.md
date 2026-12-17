# Kanidm as the identity provider, configured in git, with apps on its OIDC

People and groups live in Kanidm; its OAuth2 clients and groups are kaniop resources in git, and each app signs in
through Kanidm's OIDC directly. Replaces: Dex in front of Kanidm, and each app's own users.

## Context

Every admin tool and household app needs sign-in, with groups that decide who sees what, and a single place to remove
someone. Configuration made by hand in an identity provider drifts and is lost with it.

## Decision

- Kanidm (`platform/kanidm`) with the kaniop operator: groups and OAuth2 clients are `KanidmGroup` and
  `KanidmOAuth2Client` resources, each client in its app's namespace; apps read their secret from the Secret kaniop
  writes. Kanidm requires PKCE.
- Admin tools read short role names from the claim `homelab_groups` (each client's `claimMap`); apps holding personal
  data admit only an access group through `scopeMap`.
- People are created with `scripts/onboard-user`, never in git; production groups set no `members`.

## Alternatives considered

- **Dex in front of Kanidm:** helped with client secrets but added a layer and hid Kanidm's features (it was removed).
- **Keycloak or Authentik:** more features, heavier, and more to secure; Kanidm is small, written in Rust, and its
  maintainers' security track record is good.
- **Each app's own accounts:** no single place to add or remove a person.

## Consequences

- Removing someone from Kanidm or a group removes their access at their next sign-in, except where an app keeps its own
  tokens (zot's API keys, sessions until they expire).
- Forgejo, zot and Kargo need Kanidm at start, so after an outage Kanidm comes back first.
- Switching identity providers later means rewriting the clients and the claim mapping, a contained cost.

## What would change it

A feature only another provider has that the homelab needs (for example federation for learners, which the teaching app
would give its own identity provider rather than this Kanidm).

## Sources

- [Sandbox identity](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-12-sandbox-identity-design.md)
- [Sandbox SSO](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-13-sandbox-sso-design.md)
- [Kanidm SSO](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-kanidm-sso-design.md)
- Upstream's decision records (khuedoan/homelab)
