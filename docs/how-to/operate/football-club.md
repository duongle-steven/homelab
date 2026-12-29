# The football club's site

An amateur team's site: matches, each player's rating, rankings by week, month and year. Anyone with the address reads
it, and only its admins change it. Its code is a private repository, `ci/football-club`, and it travels the app road
([App delivery](app-delivery.md)) like [the blog](blog.md), with a PostgreSQL database of its own
(`docs/superpowers/specs/2026-12-29-football-club-design.md`).

## The address

Git knows the site only as `football-club.<domain>`. Production's own label is a kept value outside git
([why](../../reference/decisions/private-app-addresses.md)):

1. In 1Password, create the item `football-host` whose password is the label alone: `team`, not `team.example.org`.
2. Add its line to `~/.config/homelab/secrets.env`:
   `HOMELAB_FOOTBALL_HOST=op://Homelab/football-host/password`. Create the item first: a deploy stops at a reference
   that does not resolve.
3. Deploy. OpenTofu writes it on Argo CD's cluster Secret (annotation `footballHost`), and the route, the site's own
   links, the check before a release and the weekly scan follow it.

Later deploys without the variable keep the address. A label that is not a DNS label stops the deploy.

Hidden from git is not secret: anyone who has the link, or guesses the name, opens the site.

**Changing it later** breaks every passkey, which belongs to one domain: after the deploy, invite each admin again with
`--replace-passkeys` (below).

## The first admin

The site has no sign-up. Print an invitation from the running site:

```sh
kubectl -n football-club exec svc/football-club-active -- /usr/local/bin/football-club admin invite --name <name>
```

It prints a link that works once, for 24 hours. Open it on the phone that will hold the passkey. That admin invites the
others from the site's own pages. The command raises the alert for an exec by a person, as any does
([Security logs](security-logs.md)).

**More devices**: a passkey kept in iCloud, Google or a password manager signs in wherever it is. For any other device,
the page "Passkey của tôi" makes a link (and a QR code) that adds one. That page also removes a passkey and signs every
other device out, which ends every invitation not used yet.

**A lost passkey**: another admin invites the same name again and marks the passkey as lost, or run the command with
`--replace-passkeys`. The old passkeys and sessions end when the link is used.

## What a push does

The CI builds, tests and signs the image (about 15 minutes), Kargo verifies the signature and writes
`ops/releases/football-club.yaml`, and Argo Rollouts releases it blue-green: `static-site-responds` on the preview, then
`gateway-success-rate` on the live site. The new version migrates the database when it starts, while the old one still
serves: a migration only adds, so both run on it. A version whose migration fails never becomes ready, and the site
stays on the old one.

**Going back**: promote the previous Freight ([When a version is aborted](app-delivery.md#when-a-version-is-aborted)).
The database keeps the newer version's additions, which the older one ignores.

Until the first promotion the address shows a "coming soon" page.

## Backup and restore

Everything is in the database, pictures too. It is backed up like the other daily volumes: hourly in the cluster, off-site
every night ([Backup and restore](backup-and-restore.md)).

```sh
lab backup restore football-club                  # the newest hourly copy (--at <time> for an older one)
lab backup restore football-club --from offsite   # last night's
```

`lab` restarts the site's pods once the data is back: they bring an older copy's tables up to date when they start. What was
entered since the copy is lost. Someone removed as an
admin since then is an admin again: check the list.

The database is one instance: a node's drain or death stops the site for about a minute, and loses nothing.

## In the sandbox

It never has the private image, so it runs the "coming soon" page. The spec `FootballClub` (`just dev --tests football`)
checks that page, who reaches the database, and a restore.
