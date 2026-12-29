# Backstage

Backstage (`backstage.<domain>`, LAN only) is the homelab's developer portal: a catalog of every app and component, this
repository's docs (TechDocs), and a template that starts a repository in Forgejo's org `ci`
(`docs/superpowers/specs/2026-11-16-backstage-design.md`). [Glance](glance.md) is the family's start page; Backstage is for
whoever runs the homelab.

Who signs in and what each group may do: [Backstage](../../tools/backstage.md).

## What the catalog shows

Every app and component describes itself once, in its own files: a `homelab:` list in `apps/<name>.yaml` (one item per
route) or `homelab/*` annotations in a chart's `Chart.yaml`. `lab catalog generate` writes the catalog (`catalog/`,
`catalog-info.yaml`) and Glance's bookmarks and monitor from them; the basic check `catalog` fails when either is stale.

```yaml
homelab:
  - route: main            # the app-template route whose host Glance links (omit: no page)
    name: Jellyfin
    description: Media system (movies, music, etc.)
    group: Everyday        # Glance's group: Everyday, Money & papers, Media, Tools (page Home), Operations, Development (page Admin); omit: not on Glance
    icon: jellyfin.svg     # a dashboard-icons name, or a URL
    docs: how-to/operate/media-management # its page under docs/, opened by its TechDocs tab (omit: the docs' first page)
```

The icon also shows in Kanidm's application list: `lab catalog generate` downloads each Glance entry's icon once, as a
128-pixel PNG (dashboard-icons at the commit `dashboardIcons` pins in `cli/internal/catalog/icons.go`; a URL must give a
PNG), into `platform/kanidm/icons/<host>.png` with its source and sha256 in `sources.yaml`. A small server in namespace
`kanidm` (`templates/icons.yaml`) serves them, and each `KanidmOAuth2Client` names its own in `spec.image`, so kaniop
sets the images without reaching the internet (`TestKanidmClientIcons`). The basic check `catalog` fails, offline, on
an icon that differs from its record. To move to newer icons, change the pinned commit and generate again.

Backstage reads the catalog from the repository Argo CD syncs (`global.gitRepository` at `global.gitRevision`): GitHub's
branch `sandbox` in the sandbox, Forgejo's `ops/homelab` in production. On GitHub's runners the sandbox's Backstage
reads GitHub with the job's read-only token, anonymously at home (`docs/how-to/operate/ci.md`). A component's page shows its pods (the
Kubernetes plugin: no Secrets, ConfigMaps, logs or exec) and its Argo CD Application (account `backstage`, read-only).

## A new repository

**Create** → "A repository in org ci" (admins): a name and a description make a repository in Forgejo's org `ci` with a
`Containerfile`, a `README.md` and its `catalog-info.yaml`, registered in the catalog. Its first push runs the golden
path (`in-cluster-ci.md`). Backstage publishes as Forgejo's user `backstage` (team `templates`: creates repositories),
whose token `lab infra forgejo sync` writes; Forgejo makes it an admin collaborator of each repository it creates (the
threat model's G7).

A template's registration lives only in Backstage's database (`backstage-db`, never backed up). After a restore or a
lost database, the generated catalog comes back by itself but repositories the template made do not: register each
again (**Create** → **Register Existing Component**, its `catalog-info.yaml` on Forgejo). A lost volume does not heal a
one-instance CloudNativePG cluster: `kubectl -n backstage delete cluster backstage-db`, and Argo CD recreates it. Its
one instance has no PodDisruptionBudget (`enablePDB: false`), which would block every drain: while its node is upgraded,
Backstage is down until the database starts on another one.

A pod cut while it migrates its database can leave it broken (`Migration table is already locked`, or
`relation … already exists` at every start), and restarting its container does not repair it. Delete the pod:

```sh
kubectl -n backstage delete pod -l app.kubernetes.io/name=backstage
```

The new pod's init container releases the locks and remakes a schema whose first migration was never recorded. A later
migration cut the same way is not repaired: delete the cluster `backstage-db` as above, then register the
repositories again.

### Production's first deploy

Backstage reads its Forgejo token only at start, and the token exists only once `lab infra forgejo sync` has run. After
the first `just infra deploy production`, refresh its secret and restart it, or its catalog (read from `ops/homelab`)
and the template stay broken:

```sh
kubectl -n backstage annotate externalsecret backstage-forgejo force-sync="$(date +%s)" --overwrite
kubectl -n backstage rollout restart deployment/backstage
```

## Docs

TechDocs builds this repository's MkDocs site on first view, inside Backstage's pod, from the Domain `homelab`.

## The image

Backstage's app is `backstage/` (Backstage 1.58, made by `@backstage/create-app`). The sandbox builds it from the
checkout (`scripts/build-backstage-image`, run by every `just dev`); production runs
the image `.github/workflows/backstage-image.yaml` builds from `master`, signed keyless with its SBOM attested, which
Kyverno's `verify-backstage-image` refuses any other. Its digest is pinned in `platform/backstage/values.yaml`: to
move to a newer build, check the run's digest first (`cosign verify` and `cosign verify-attestation --type spdxjson`
with the identity `.github/workflows/backstage-image.yaml@refs/heads/master`, as
[Supply chain](supply-chain.md) shows for lab's image), then pin it.

The sandbox always runs it (`just dev` builds its image each time; Docker reuses the layers that did not change). Its
specs are labelled `backstage` (`just dev --tests backstage`).
