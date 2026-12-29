# Backstage

## What it is for

Backstage is the homelab's developer portal: a catalog of every app and component with their pods and Argo CD state,
these docs (TechDocs), and a template that starts a repository in Forgejo's org `ci`. Glance ([Use the apps](../apps/index.md)) is the
family's start page; Backstage is for whoever runs the homelab. How the catalog is written and the image built:
[Backstage](../how-to/operate/backstage.md).

It is at `https://backstage.<domain>`, on the LAN Gateway only (the sandbox: `https://backstage.127-0-0-1.nip.io`).
Choose **Sign in** with Kanidm.

## Who may do what

- `homelab-admins`: everything, templates included, and adding or removing what the catalog reads.
- `homelab-editors`: read and refresh the catalog; no templates.
- `homelab-users` and anyone else: refused by Kanidm.

Backstage takes who you are from Kanidm's token, your name and those groups; people are not in the catalog. Someone
removed from those groups keeps their access until Backstage refreshes their token (about an hour), which runs the
sign-in again. Even an admin's template runs only `fetch:*`, `publish:gitea`, `catalog:register` and `debug:log`. The
rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Find a component and see what runs

1. **Catalog**, then filter by kind (Component, System) or type a name.
2. A component's page shows its description and links; **Kubernetes** lists its pods and their state (no logs, Secrets
   or exec), and **Argo CD** its Application's sync and health.

### Read the docs

**Docs** lists the homelab's documentation: this site, built on first view inside Backstage. A component's own **TechDocs** tab
(or **View TechDocs** on its page) opens the same site at the page about it.

### Start a repository from the template (admins)

1. **Create**, then one of the two templates: **A repository in org ci** (any image: a `Containerfile`, a `README.md`
   and its `catalog-info.yaml`) or **A Hugo site in org ci** (a website like the blog, served by `static-web-server`).
2. Give a name and a description. Backstage makes the repository in Forgejo's org `ci` and registers it.
3. Push real content before anything else: the first push to its default branch builds and publishes it.

### Refresh a component (editors and admins)

On a component's page, the refresh icon beside **About** reads its `catalog-info.yaml` again now, instead of at the
next scheduled pass.

## When it breaks

- **The catalog is empty or the template fails right after a production install:** Backstage reads its Forgejo token
  only at start; restart it once the token exists ([Backstage](../how-to/operate/backstage.md#productions-first-deploy)).
- **A repository the template made is gone from the catalog:** its registration lived in Backstage's database; an admin
  registers it again (**Create** → **Register Existing Component**).
- **Access Denied at sign-in:** you are in neither `homelab-admins` nor `homelab-editors`.

## More

- [Backstage's documentation](https://backstage.io/docs/)
