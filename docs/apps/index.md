# Using the apps

For the people who use the apps, not for whoever runs the cluster. Each page starts from nothing: the first time, the
everyday tasks step by step, the phone, and what to do when something goes wrong. The facts an admin needs are in its
last section, **For admins**.

`<domain>` in these pages stands for your homelab's address: ask whoever runs it. An app that is not on your start page
is not installed where you are.

## Start here

1. **Get an account.** An admin sends you a link; you open it on your phone and create a passkey. There is no password
   to remember. [Your account](account.md) takes you through it.
2. **Open the start page**, `home.<domain>`, and bookmark it: it links to every app, with the news and the
   weather.
3. **Away from home**, turn on Tailscale on your phone first ([VPN setup](../how-to/install/vpn-setup.md)). Most apps
   answer only at home or through it. The blog and Excalidraw work from anywhere.

## Which app for what

| I want to… | App | Guide |
|---|---|---|
| chat with the household, send photos in a chat | Matrix (`chat.`) | [Matrix](matrix.md) |
| know where the money goes and plan the month | Actual Budget (`budget.`) | [Actual Budget](actual-budget.md) |
| keep a bill, a receipt or a contract and find it later | paperless (`paperless.`) | [paperless](paperless.md) |
| keep files and share them with someone | OpenCloud (`drive.`) | [OpenCloud](opencloud.md) |
| send a file to the phone or laptop beside me, now | PairDrop (`drop.`) | [Small tools](small-tools.md) |
| sketch something | Excalidraw (`draw.`) | [Small tools](small-tools.md) |
| check whether the Wi-Fi is slow | Speedtest (`speedtest.`) | [Small tools](small-tools.md) |
| watch a film or a show | Jellyfin (`jellyfin.`) | [Films and shows](media.md) |

A **paper** goes to paperless, which reads the text in it. A **file** you still work on goes to OpenCloud. A **photo or
file to hand over once** goes through PairDrop.

## If something goes wrong

| What you see | What to do |
|---|---|
| The page does not open at all | At home: are you on the home Wi-Fi? Away: is Tailscale on? |
| "Access Denied" after signing in | Your account is not in that app's group: ask an admin to add you |
| A page that worked now shows an error | Reload it, then sign out and in again. If it stays, tell an admin which app and when |
| You deleted something by mistake | Look in the app's own trash first. If it is not there, tell an admin **the same day**: the hourly copies are kept for two days |

## What happens to your data

Your data stays on the homelab's own disks, copied on two machines, with a copy of every hour kept for two days. What
also leaves the house, encrypted, in case of fire or theft, depends on the app:

- **Every night:** Matrix.
- **Only when an admin runs it:** Actual Budget, paperless and OpenCloud. Ask for one after entering something you would
  hate to lose.
- **Never:** PairDrop, Excalidraw and Speedtest, which keep nothing, and films and shows.

The details, for admins: [backup and restore](../how-to/operate/backup-and-restore.md). The tools for whoever runs the
homelab have pages of their own: [Use the tools](../tools/index.md).
