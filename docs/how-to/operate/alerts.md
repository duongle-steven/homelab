# Alerts

How alerts are routed and why (the two paths, quiet hours, the heartbeat): [Observability](../../explanation/observability.md#how-an-alert-reaches-a-person).

Alertmanager posts alerts to ntfy (`apps/ntfy.yaml`), topic `alerts`, published at `https://ntfy.<domain>` through the
Cloudflare Tunnel. Nothing is readable or writable without a user: `phone` reads, `alerts` (Alertmanager) publishes.

## What a notification says

One notification per alert and namespace, the same text on ntfy and Telegram
(`system/monitoring-system/templates/alertmanager-templates.yaml`), in Alertmanager's usual form:

```text
🔥 [FIRING:2] KubePodCrashLooping · warning · rook-ceph
• Pod is crash looping. · since 01:56 12/12
  Pod rook-ceph/rook-ceph-osd-1 (osd) is in waiting state (reason: "CrashLoopBackOff").
• Pod is crash looping. · since 02:20 12/12
  Pod rook-ceph/rook-ceph-mgr-a (mgr) is in waiting state (reason: "CrashLoopBackOff").
Resolved:
✓ Pod is crash looping. · since 01:40 12/12
📖 Runbook: https://runbooks.prometheus-operator.dev/runbooks/kubernetes/kubepodcrashlooping
📊 Grafana: https://grafana.<domain>/alerting/list
```

The count is the firing alerts. Each shows its summary (what happened) and when it started, in the environment's
time zone: a notification that arrives late (Alertmanager down, the network) or again (`repeat_interval`, 12 hours)
shows how old the alert is. Under the first three, their description: kube-prometheus's name the pod or the node,
this repository's say what to do. At most ten firing alerts, then the group's alerts that resolved since the last
notification (summaries only, at most five); each annotation is cut at 160 characters, so a message stays under
ntfy's 4096 bytes. When every alert resolved, the title is `✅ [RESOLVED] …`.
On ntfy the priority follows the severity: critical 5, warning 3, info 1, resolved 2. The links open over the LAN or
the tailnet.

## Subscribe on a phone

1. Install ntfy ([Android](https://play.google.com/store/apps/details?id=io.heckel.ntfy) or
   [iOS](https://apps.apple.com/app/ntfy/id1625396347)).
2. Settings → Users → add server `https://ntfy.<domain>`, user `phone`, password:
   `secret/ntfy/generated/phone-password`, property `password`, read from OpenBao with
   [the admin role](secrets.md#reading-a-generated-value)
3. Subscribe to topic `alerts` on that server.

iOS gets instant notifications through ntfy.sh, which only receives a poll request (a hash of the topic), never the
message: the phone then reads the whole notification from this ntfy. The sandbox runs ntfy without it.

Critical alerts arrive at ntfy's priority 5: in the app, let that priority bypass Do Not Disturb (the topic's
notification settings), so they ring at night.

## Quiet hours

One person is on call around the clock, so from 23:45 to 08:45 *(user, 2026-12-10; was 22:00 to 07:00)* in the environment's time zone (`global.timezone`)
alerts below `critical` wait: one still firing at 08:45 is sent then, one that resolved during the night is not.
Critical alerts, the security alerts (audit logs and Falco, whatever their severity) and the heartbeat are never held
(`system/monitoring-system/values.yaml`, the route with `mute_time_intervals`). The sandbox and the testbed keep the
same hours on a date that never comes, since nobody is on call there and the tests post warnings at any hour.

## During an upgrade

`just infra deploy production` drains and reboots the nodes one after another, and each takes its Ceph mon and OSD, its
etcd member and an Alertmanager with it for a few minutes. The recipe silences the alerts that causes, and only those
(`cli/internal/silence/silence.go`: each was seen firing in a deploy with nothing wrong), before it applies anything:

- the deploy succeeded: they stay silent 15 minutes more, while Argo CD syncs; one still firing then is real, and is sent;
- it failed or was interrupted (Ctrl-C, the terminal closed): the silences end at once, since a node may be left
  drained;
- it was cut off (WSL gone): they end by themselves, an hour after the start.

Everything else rings as always, a failed Job or a pod in a crash loop too. By hand, around another upgrade:
`lab cluster silence start --env production`, then `lab cluster silence end --env production`.

## Telegram, the second path (production)

Every alert also goes to Telegram, so it still arrives while ntfy is down and the cluster is up (a cluster that is
down entirely sends nothing on either path). Alertmanager reads the bot token and the chat id from OpenBao
(`secret/monitoring-system/telegram`), never from git: the chat id names a person's chat. They come from 1Password
through every `just infra deploy production` (OpenTofu, then `platform/infra-secrets`), so a reinstall needs nothing
by hand.

1. In Telegram, ask [@BotFather](https://t.me/BotFather) for a new bot (`/newbot`): it answers with the bot's token.
2. Send the bot any message, then read the chat id from
   `https://api.telegram.org/bot<token>/getUpdates` (`message.chat.id`).
3. Keep both in 1Password's item `telegram` (the chat id as `username`, the token as `password`, referenced from
   `~/.config/homelab/secrets.env`: [External resources](../install/production/external-resources.md)) and run
   `just infra deploy production`.

Until then Alertmanager runs without it and reports the failed Telegram notifications
(`AlertmanagerFailedToSendAlerts`). A new token: `lab secrets rotate telegram.bot-token` gives the steps
(BotFather's `/revoke` ends the old one at once).

## Heartbeat

The `Watchdog` alert fires all the time. Each heartbeat replaces a message scheduled 15 minutes ahead ("Monitoring
heartbeat missing"): if Prometheus or Alertmanager stop, it is delivered. If ntfy, the Tunnel or the whole cluster
stop, nothing is: an external dead man's switch is an idea in `CLAUDE.md`.

## Backups

`VeleroNoRecentBackup` fires when no daily off-site copy succeeded for 26 hours: the schedule fails, or the cluster
was never enabled (every new cluster starts read-only: `lab backup enable`, [Backup and restore](backup-and-restore.md)).

## The nodes' packages and store (production)

Each node publishes how old the nixpkgs it runs is, and the result of its weekly store check (G11,
`docs/superpowers/specs/2026-11-27-node-patches-design.md`; files under `/var/lib/node-exporter`, read by
node-exporter's textfile collector). Production only: the sandbox's k3d node is no NixOS node.

- `NodePackagesStale`: a node's nixpkgs is over 14 days old, or the node publishes no age. Merge Renovate's
  `renovate/lock-file-maintenance-nodes` pull request and release ([Renovate](renovate.md)); with no such pull request
  open, check status.nixos.org first, since a channel that has not moved alerts too.
- `NodeStoreVerifyFailed`: `nix-store --verify --check-contents` found a store path that does not match its recorded
  hash. `journalctl -u nix-store-verify` on the node names it; `nix-store --repair-path <path>` fetches it again, or
  reinstall the node (`docs/how-to/install/production/deployment.md`) if someone changed it.
- `NodeStoreVerifyMissing`: no store check ended on a node for 15 days (Sundays at 03:30, 05:30 or 07:30 by its place
  in `hosts.json`; a run missed while the node was off waits for the next Sunday, never caught up at boot, where the
  three nodes would read at once while Ceph and etcd recover). See `systemctl status nix-store-verify.timer`; run one by hand with
  `systemctl start nix-store-verify`.

## Forgejo's database (production)

`ForgejoDatabaseReplicaNotStreaming` fires when `forgejo-db`'s primary has streamed to fewer than its two replicas for
half an hour, or reports no metrics. CloudNativePG can still call the cluster healthy. What to do:
[backup and restore](backup-and-restore.md#a-database-replica-that-does-not-follow-forgejodatabasereplicanotstreaming).

## A node that restarted (production)

`NodeRebootedUnexpectedly`: a node booted within the last half hour, was not drained before, `lab cluster upgrade` did not
ask for the reboot (it writes ConfigMap `kube-system/node-reboot-<node>` right before) and no `lab cluster shutdown` stopped it within the hour (after a longer one it fires once for every node: expected). It
fires for ten hours, so a restart at night is still sent in the morning. Each restart is an alert of its own (its label
`booted`, the boot's time in UTC): a node that keeps restarting keeps sending.

1. Which nodes? All of them at the same minute is a power cut. One alone is its own power or hardware.
2. How it ended: `journalctl -b -1 -e` on the node. A log that stops mid-work, with no `systemd-shutdown`, means the power
   went or the hardware reset; a panic leaves a trace in `/sys/fs/pstore` or `/var/lib/systemd/pstore`.
   A node that froze looks the same, since its watchdog reset it
   ([One node lost](power.md#one-node-lost-while-the-others-run)). The disk's count of power cycles (`ceph device
   get-health-metrics`) does not tell them apart for sure: a board that resets itself can cut the disk's power too.
3. Swap its adapter, cable and socket with another node's: if the restarts follow the adapter, replace it; if they stay
   with the node, test its memory (memtest86+), then suspect the board.

## Renovate

- `RenovateStale`: no `renovate-watch` Job succeeded for 9 hours. `kubectl -n renovate logs job/<the last one>` says
  why: the workflow is disabled (GitHub does that to a fork's scheduled workflows: re-enable it in the repository's
  Actions tab) or has not succeeded for a day (read its runs on GitHub) ([Renovate](renovate.md)).
- `RenovateAppsStale`: no `renovate-apps` Job succeeded for 3 days. `kubectl -n renovate logs job/<the last one>` names
  the repository and the error: a registry that refused, or a `renovate.json5` that is not valid
  ([our own apps](renovate.md#our-own-apps)).
- `RenovateAppsNoVulnerabilityData`: a `renovate-apps` run could not read the OSV database, so it looked for no security
  fix. Run it again; if it fails again, its log says why.
