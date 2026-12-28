# Forgejo on CloudNativePG

The cluster's forge is Forgejo, on a PostgreSQL cluster run by CloudNativePG (three instances in production, one in the
sandbox). Replaces: Gitea, on its bundled database.

## Context

Production syncs from its own forge ([production reads Forgejo](production-reads-forgejo.md)), and the in-cluster CI
and Kargo use it too. Gitea moved to a company-run model; Forgejo is its community fork. The database must fail over
with a node and be backed up consistently with the repositories.

## Decision

- `platform/forgejo` (the chart keeps Gitea's names for its own keys), signing in through Kanidm.
- `platform/cloudnative-pg` runs `forgejo-db`; Velero backs up `forgejo-data` and `forgejo-db` from the same run.
- `lab infra forgejo sync` keeps the organisations, users, protections and webhooks Forgejo needs.

## Alternatives considered

- **Gitea:** company-run since 2022.
- **GitLab:** far heavier.
- **The chart's bundled PostgreSQL:** one instance, no failover.

## Consequences

- A primary failover needs no person; CloudNativePG's operator reaches its instances outside the mesh's strict mode.
- Each instance's volume is backed up, but a restore takes only the primary's and has the replicas copied from it: copies
  from different moments cannot follow each other, and the operator calls such a replica healthy (2026-12-28).
- Forgejo needs Kanidm at start (its login source).

## What would change it

Work moving fully to Forgejo, which would make it the place of pull requests too.

## Sources

- [Forgejo](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-forgejo-design.md)
- [Backups](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-22-backups-design.md)
