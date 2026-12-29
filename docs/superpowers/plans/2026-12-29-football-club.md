# The football-club App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `ci/football-club` reaches production by the app road, with its own backed-up database and an address kept out of git.

**Architecture:** the blog's app file is the model (placeholder, blue-green Rollout, Kargo stages); the database is Backstage's one-instance `Cluster` as `rawResources`; the address travels as R2's endpoint does (cluster Secret annotation → ApplicationSet → `global`).

**Tech Stack:** app-template, CloudNativePG, Argo Rollouts, Kargo, Istio, OpenTofu; Go tests.

**Spec:** `docs/superpowers/specs/2026-12-29-football-club-design.md`

## Global Constraints

- The real address never appears in this repository: file, commit, pull request, test output. Its default label is `football-club`.
- App name, namespace, image and Forgejo repository: `football-club`. Port 8080, user 65532, read-only root filesystem.
- The app's environment: `DATABASE_URL`, `PUBLIC_URL` (`https://<host>`), `TIME_ZONE`, `CLIENT_IP_HEADER`. Probes `/healthz`, `/readyz`.
- One database instance, `enablePDB: false`, label `homelab/backup: daily`, 5Gi.
- Starts after v0.15.0 is on production, so v0.16.0 carries it alone.

## Review Focus

- A deploy without the private variable: the site keeps its address. (Task 1)
- A fresh cluster, no image yet: the app is Healthy on its placeholder. (Tasks 2, 4)
- A preview whose migration fails: visitors stay on the old version. (Task 5: the release file's probes)
- A restore while the site runs: it reconnects by itself, with the restored data. (Task 4)
- The weekly scan and the bookmarks use the real address, without printing it in git. (Task 3)

---

### Task 1: An address kept out of git

**Files:** Modify `infra/_modules/argocd/{main.tf,cluster-secret.sh}`, `infra/production/argocd/terragrunt.hcl`, `system/argocd/values{,-dev,-testbed,-seed}.yaml` where the ApplicationSets pass `global`, `scripts/env-values`. Create `infra/_modules/argocd/resolve-host.sh`. Test: `test/offline/argocd_cluster_secret_test.go` (or the file that tests `cluster-secret.sh` today).

**Interfaces — Produces:** annotation `footballHost` (always written, may be empty) and `global.footballHost` (string) for every component and app; `resolve-host.sh <requested> <current>` prints the label to use.

- [ ] Failing tests: `resolve-host.sh "" "x"` → `x`; `"y" "x"` → `y`; `"" ""` → empty; `"Bad_Host" ""` and `"a.b" ""` → exit 1, the value not printed. `cluster-secret.sh` with `FOOTBALL_HOST=x` writes `metadata.annotations.footballHost: x`, without it `""`. Every `global:` block of the ApplicationSets carries `footballHost`.
- [ ] Run them: FAIL (no such script, no annotation).
- [ ] Implement; production's unit reads `get_env("HOMELAB_FOOTBALL_HOST", "")`; the current value is read from the cluster as the stage is. The variable is not `sensitive` in OpenTofu (that would hide the bootstrap's whole log; the log and the state are private).
- [ ] Tests pass; `just infra check` passes. Commit.

### Task 2: The app file

**Files:** Create `apps/football-club.yaml`. Modify `scripts/check-backup-groups` (`"apps/football-club.yaml:football-club-db": "daily"`). Test: `test/offline/football_club_test.go`.

**Interfaces — Consumes:** `global.footballHost`. **Produces:** Services `football-club-active|preview`, Rollout and Kargo project `football-club`, Cluster `football-club-db` (Secret `football-club-db-app`, key `uri`).

- [ ] Failing tests on the production render: host `football-club.<domain>` without the value, `other.<domain>` with `global.footballHost=other`, `PUBLIC_URL` and the preview check's `site-origin` equal to it; `CLIENT_IP_HEADER` is `CF-Connecting-IP` on `public`, `X-Forwarded-For` otherwise; two replicas, blue-green, both analyses; one instance, `enablePDB: false`; the AuthorizationPolicy admits the Gateway on 8080 only, the CNPG operator on 8000 and Prometheus on 9187 only. The release file the Stage writes sets the image by digest and turns the placeholder off.
- [ ] Run: FAIL (no file). Write the file from `apps/blog.yaml` and `platform/backstage/templates/database.yaml`; the placeholder's ConfigMap has `index.html`, `readyz`, `healthz`.
- [ ] Tests pass; `scripts/ci-check render policy mesh backup-groups` pass (a claim or port they find missing is fixed here). Commit.

### Task 3: On the road and on the public map

**Files:** Modify `system/argocd/values.yaml` and `values-dev.yaml` (both `(list "blog" "delivery-test")`, the sandbox generator with group `football`), `system/argocd-config/values.yaml`, `platform/kargo/values{,-dev}.yaml`, `system/secret-store/values.yaml`, `platform/generated-secrets/values.yaml`, `cli/internal/rotate/catalog.yaml`, `platform/openbao/values.yaml` (policy `rotator`), `platform/ci/values.yaml`, `system/istio-system/values.yaml` (`football-club: [football-club]`), `system/public-scan/{values.yaml,templates}`, `test/scopes.yaml` (group `football`, needs `delivery`), `cli/internal/catalog` if an entry cannot stay out of Glance. Tests: the existing `argocd_delivered`, `kargo`, `public_surface`, `public_scan` tests.

- [ ] Failing tests: `TestPublicScanTargets` also renders with `global.footballHost=other` and expects `other` scanned instead of `football-club`; the catalog's bookmark for this app carries no wrong address (it is left out of Glance).
- [ ] Run: FAIL. Make the changes in the guide's order (`docs/how-to/operate/app-delivery.md`, "Adding an app to the road").
- [ ] `just cli check`, `scripts/ci-check all` pass. Commit.

### Task 4: Proven in the sandbox

**Files:** Create `test/e2e/football_club_test.go` (`FootballClub`, labels `sandbox`, `football`). Modify `test/e2e/backup_restore_test.go` only if the app needs an entry of its own.

- [ ] The spec: the Application is Healthy with the placeholder on its host; the database is ready and `uri` connects from the app's namespace; a pod of another namespace is refused; a row written, `lab backup restore football-club` from a local snapshot, the row changed since is back as it was.
- [ ] `just dev --tests football` passes, then `just dev` for what the branch selects. Commit.

### Task 5: The app's side

**Files:** `/home/nixos/doi-banh` (`ci/football-club`): `docs/deploy.md`; `src/` only if the check below fails.

- [ ] Run the released image as production will, locally: user 65532, read-only root, the four variables, `CLIENT_IP_HEADER=CF-Connecting-IP`, a second version started beside the first on one database: both answer, `/readyz` of a version whose migration fails never answers 200. `static-site-responds.sh` passes against it.
- [ ] Two sign-in attempts from different `CF-Connecting-IP` values are limited apart. Commit, push.

### Task 6: Docs, pull request, release

**Files:** Create `docs/how-to/operate/football-club.md` (the first admin, a lost passkey, the private address, backup and restore, rollback). Modify `docs/apps/index.md`, `docs/how-to/operate/public-surface.md`, `docs/how-to/install/production/external-resources.md`, `docs/how-to/operate/app-delivery.md` (the lists), `mkdocs.yml`, `CLAUDE.md`, a decision record for private addresses.

- [ ] `scripts/ci-check all`; a fresh reviewer; pull request labelled `sandbox`; merge when green.
- [ ] The user adds the 1Password item and its line in `~/.config/homelab/secrets.env`; `just release`; when proven, **ask the user**, then deploy.
- [ ] OpenBao's running policy `rotator` is changed by hand before the deploy (the commit's `Upgrade:` footer says how).
- [ ] On production: the site answers through Cloudflare, the release was verified and blue-green, the first backup holds the database, no alert over the whole deploy. The user signs in as the first admin from a phone.
