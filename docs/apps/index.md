# Using the apps

One page per app of the catalog, for the people who use it, not for whoever runs the cluster: what it is for, where it
is and who gets in, the first sign-in, daily use, phone apps, what happens to your data, and what to know before
trusting it with something. Which apps a deployment runs is its own choice: an app not on your start page is not
deployed where you are.

Before any of them: an account in Kanidm with a passkey ([your account](account.md)), and on a phone away from home,
Tailscale ([VPN setup](../how-to/install/vpn-setup.md)). Every app but the public ones (the blog, Excalidraw, ntfy)
answers only on the home LAN or the tailnet. The tools for whoever runs the homelab (Argo CD, Grafana, Forgejo and the
rest) have pages of their own: [Use the tools](../tools/index.md).

| App | For | Page |
|---|---|---|
| Glance (`home.`) | the start page: every app, news, weather | [Glance](../how-to/operate/glance.md) |
| Kanidm (`auth.`) | your account and passkeys | [Your account](account.md) |
| Matrix (`chat.`) | chat between the household's accounts | [Matrix](matrix.md) |
| Actual Budget (`budget.`) | budgets and transactions | [Actual Budget](actual-budget.md) |
| paperless (`paperless.`) | every paper, scanned, OCR'd and searchable | [paperless](paperless.md) |
| OpenCloud (`drive.`) | files and shares | [OpenCloud](opencloud.md) |
| PairDrop, Speedtest, Excalidraw | quick tools | [Small tools](small-tools.md) |
| Jellyfin and its media apps | films and shows | [Media](../how-to/operate/media-management.md) |
| ntfy | the alerts, for admins | [Alerts](../how-to/operate/alerts.md) |

## What happens to your data

Each app's data lives on the cluster's disks, copied on two machines, with a snapshot every hour kept two days: a
deleted file can come back within that window, by asking an admin. Off the house, apps differ:

- **daily**: copied off-site every night (Matrix).
- **manual**: copied off-site only when an admin runs a backup by hand (Actual Budget, paperless, OpenCloud: they can
  be large). Ask for one after entering something you would hate to lose, until the house has a NAS.
- **none**: nothing is kept beyond the disks (PairDrop and Excalidraw keep nothing on the server anyway).

The details, for admins: [backup and restore](../how-to/operate/backup-and-restore.md).
