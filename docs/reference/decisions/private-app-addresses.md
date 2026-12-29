# An app's address can stay out of git

An app whose public address its owner does not want in this public repository gets a stand-in label in git, and
production's own comes from outside. Replaces: nothing.

## Context

The repository is public and names every public host (`public` in `system/istio-system/values.yaml`). The football
club's site belongs to a team, not to the homelab, and its address leads to people's names and pictures. The route, the
app's own links, the check before a release and the weekly scan all need the real one.

## Decision

- Git holds `football-club`, which the sandbox, CI and a fork use as it is.
- Production's label is in the password manager. `just infra deploy production` passes it as `HOMELAB_FOOTBALL_HOST`,
  OpenTofu writes it on Argo CD's cluster Secret (annotation `footballHost`), and the ApplicationSets give it to every
  chart as `global.footballHost`. Without the variable the cluster's own value stays.
- Nothing generated into git shows it: the site has no link on the start page or in Backstage's catalog.

## Alternatives considered

- **`config.json`**, where every other setting lives: public.
- **A Secret from OpenBao.** A route's hostname cannot be read from a Secret, so something would have to render it.
- **A private repository of values.** Right once the household's app choices move out of git (the roadmap's kept
  values); too much for one label.

## Consequences

- It is hidden from readers of the repository, not secret: the DNS name answers anyone who asks for it.
- The deploy's log and OpenTofu's encrypted state hold it. Neither is public.
- The check that public routes match the map (`TestPublicRoutes`) sees the stand-in, not the real name.
- An admin bookmarks the site by hand.

## What would change it

A second app with a private address: then one map of labels instead of one variable each. Or the private repository of
values above.

## Sources

- [The football club's site](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-29-football-club-design.md)
- [Argo CD's cluster Secret](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-09-argocd-cluster-secret-design.md)
