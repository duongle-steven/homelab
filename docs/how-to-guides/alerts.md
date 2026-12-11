# Alerts

Alertmanager posts alerts to ntfy (`apps/ntfy.yaml`), topic `alerts`, published at `https://ntfy.<domain>` through the
Cloudflare Tunnel. Nothing is readable or writable without a user: `phone` reads, `alerts` (Alertmanager) publishes.

## Subscribe on a phone

1. Install ntfy ([Android](https://play.google.com/store/apps/details?id=io.heckel.ntfy) or
   [iOS](https://apps.apple.com/app/ntfy/id1625396347)).
2. Settings → Users → add server `https://ntfy.<domain>`, user `phone`, password:
   `secret/ntfy/generated/phone-password`, property `password`, read from OpenBao with
   [the admin role](../concepts/secrets-management.md#reading-a-generated-value)
3. Subscribe to topic `alerts` on that server.

iOS gets instant notifications through ntfy.sh, which only receives a poll request (a hash of the topic), never the
message. The sandbox runs ntfy without it.

Critical alerts arrive at ntfy's priority 5: in the app, let that priority bypass Do Not Disturb (the topic's
notification settings), so they ring at night.

## Quiet hours

One person is on call around the clock, so from 23:45 to 08:45 *(user, 2026-12-10; was 22:00 to 07:00)* in the environment's time zone (`global.timezone`)
alerts below `critical` wait: one still firing at 08:45 is sent then, one that resolved during the night is not.
Critical alerts, the security alerts (audit logs and Falco, whatever their severity) and the heartbeat are never held
(`system/monitoring-system/values.yaml`, the route with `mute_time_intervals`). The sandbox and the testbed keep the
same hours on a date that never comes, since nobody is on call there and the tests post warnings at any hour.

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
   `~/.config/homelab/secrets.env`: [External resources](../installation/production/external-resources.md)) and run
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
  reinstall the node (`docs/installation/production/deployment.md`) if someone changed it.
- `NodeStoreVerifyMissing`: no store check ended on a node for 15 days (Sundays at 03:30, 05:30 or 07:30 by its place
  in `hosts.json`; a run missed while the node was off waits for the next Sunday, never caught up at boot, where the
  three nodes would read at once while Ceph and etcd recover). See `systemctl status nix-store-verify.timer`; run one by hand with
  `systemctl start nix-store-verify`.
