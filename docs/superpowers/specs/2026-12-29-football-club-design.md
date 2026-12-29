# The football-club app on the app road

An amateur team's site (matches, ratings, rankings; Rust and PostgreSQL) joins the catalog as `apps/football-club.yaml`.
Its code is private, in Forgejo's `ci/football-club`: the in-cluster CI builds, tests and signs it. It is the first app on
the app road with a database.

Goals: every push to `main` reaches production by itself, checked before anyone sees it; the data is backed up off-site
every day and restored by one command; the public address is not in git. Not goals: more than one database instance, a
second copy for another team (that is the app's own Helm chart, later).

## Decisions

- **A site's address can stay private.** The host's first label is a value OpenTofu passes on, as R2's endpoint: 1Password
  → `HOMELAB_FOOTBALL_HOST` → the cluster Secret's annotation `footballHost` → `global.footballHost`. Unset keeps what the
  cluster has (as the stage does): passkeys are bound to the address, so forgetting the variable must not move the site.
  Empty on a new cluster means `football-club`, the name git, the sandbox and the checks use. The zone's certificate is a
  wildcard, so the name is not in the certificate logs. It is still a public site: whoever has the link reads it. The app
  file itself is in the catalog like every other app.
- **Blue-green, as the blog.** Pages name their styles by a hash of the assets, so two versions cannot share visitors. The
  preview runs against the live database: the app's migrations stay compatible with the version before, and its
  `/readyz` answers only after them.
- **"Coming soon" until the first promotion.** The image is private and the sandbox never has it, so the app file runs the
  blog's placeholder server, which also answers `/readyz` and `/healthz` as plain files. The release file replaces image and
  page. The sandbox therefore proves the wiring, the database, the backup and the restore; the app's own repository proves
  the app.
- **One CloudNativePG instance**, as Backstage's: `enablePDB: false`, a Ceph volume that follows the pod, about a minute
  down in a drain. Backup group `daily` (photos are in the database). Three instances would triple disk and memory for a
  site that can miss a minute.
- **Nothing outside.** No egress; the sign-in limit reads `CF-Connecting-IP`, as ntfy.
- **The first admin** comes from a command in the pod, documented; it raises the exec alert, as it should.

## Rejected

- The address in git, as the blog's: simpler, but ties the owner of this repository to where and when a team plays.
- The app's own Helm chart: the road, its checks and Kargo's release file are written for app-template.
- Forgejo's database cluster: one restore or upgrade would touch both.
