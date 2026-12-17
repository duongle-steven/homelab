# Backstage as the portal: a generated catalog, these docs, admin-only templates

Backstage shows a catalog generated from each component's and app's description, these docs (TechDocs), read-only
Kubernetes and Argo CD views, and templates that start new repositories. Replaces: no portal.

## Context

Admins and editors need one place to see what runs, who owns it, how it is synced and where its docs are, and a way to
start a new app on the golden path without copying files by hand.

## Decision

- `backstage/` is our app, built and signed like `lab`'s image (GitHub Actions); `platform/backstage` runs it on
  the LAN.
- Sign-in from Kanidm's token for `homelab-admins` and `homelab-editors`, with no directory read; people are not in
  the catalog.
- `lab catalog generate` writes the catalog, and Glance's bookmarks, from each chart's and app file's annotations.
- Templates are for admins only, and limited to fetching, publishing to Forgejo and registering.

## Alternatives considered

- **Port or a hosted portal:** a managed service holding the cluster's map.
- **No portal (Glance and the docs):** no catalog or templates.

## Consequences

- The catalog is never edited by hand; a description changes in the component's files.
- Backstage's own image follows the release (pinned by digest after it is built).
- A plugin of our own is a later step.

## What would change it

More people and teams than one household, which Backstage's ownership model is made for, or its upkeep outweighing its use.

## Sources

- [Backstage](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-16-backstage-design.md)
