# First deploy (12b-3b)

The record of production's first deploys, and what later releases found: what ran, when, what it found and what fixed it
(`docs/superpowers/specs/2026-12-05-first-production-deploy-design.md`). Production is in its test level: no real data,
wiped and reinstalled freely.

## Before the deploy (2026-12-10)

- Release 1: pull request #151 (`dev` → `master`), its sandbox green on the third run (`f874d552`). The two earlier runs
  failed on AppDelivery (a Backstage task with no reason shown: #159 prints its log) and SSOKargo (Kargo's API answering
  500 while Kanidm's discovery failed: #160 makes it wait), the third was cut at the job's 150 minutes inside the last
  alone spec (#161: 240 minutes).
- The testbed's proof on `f874d552` (`just testbed`: 18 specs, 10 minutes): the last mark was 20 commits older and did
  not cover `cli/internal/cli/cluster_*`. On the first deploy every path counts as changed (Forgejo has no `ops/homelab`
  yet), so the mark must cover them all.
- Hardening by hand, before anything was public: passkeys on Google, GitHub and Cloudflare, TOTP on Backblaze in
  1Password, the Archer's admin password, UPnP, remote management and WPS off and its firmware current; on each node a
  BIOS administrator password (in 1Password), Intel AMT off and Wake-on-LAN booting the normal order (below).
- Intel AMT: all three nodes are vPro (an i5-8500T on Q370, two i5-7600T on Q270) and had AMT enabled in the BIOS,
  unprovisioned (ports 16992/16993 closed). Root on a node could have provisioned it from the OS (`/dev/mei0`) for a
  remote KVM that survives a reinstall. Checked after: the AMT SOL device (`00:16.3`) is gone on all three; the G3s'
  BIOS also hides the ME interface.
- Wake-on-LAN boots the normal order (M.2 first) *(user, 2026-12-10)*: every node is recorded in `hosts.json`, so
  `nixie` never reinstalls one, and booting the network first let any LAN device wake a node into an image a rogue PXE
  server offers. A reinstall now needs F12 (or the BIOS, behind its password).
- The workstation's NRPT rule for the domain (`docs/how-to/operate/lan-dns.md`) is a prerequisite: `lab infra forgejo
  sync` reaches `git.<domain>`, which only Blocky answers.

## The deploy (stage `platform`)

`HOMELAB_PRODUCTION_STAGE=platform just infra deploy production`, from 14:44 to 16:06 UTC with four reruns; each
rerun resumed cleanly (the review focus' first point). Argo CD switched from the seed to Forgejo's `ops/homelab` once
its token read `master`. Tag `prod-2026.12.10`.

## Findings

| # | Seen | Cause | Fix |
|---|---|---|---|
| 1 | `cf has no OAuth login` at the first unit | cf's OAuth token lives an hour; it refreshed while Terragrunt's units read it in parallel | rerun; run `cf auth whoami` after its expiry, before a deploy |
| 2 | Tailscale: `httpsEnabled: calling actor does not have enough permissions` | the OAuth client lacked `networking_settings` (HTTPS certificates are outside `feature_settings`) | the scope added; `external-resources.md` |
| 3 | The wildcard and Kanidm certificates pending 25 minutes, so Kanidm and every app needing it waited | cert-manager's DNS01 self-check asks the authoritative servers on UDP/53, which the ISP modem intercepts | #162 (DoH only); a live patch with the Application paused until it lands |
| 4 | `lab infra forgejo sync`: OpenBao `503`/`EOF` | the API server's service proxy reaches a meshed pod only from that pod's node (strict mTLS) | #167 (a port-forward; the rotation's pod through the mesh); the deploy finished through `192.168.0.12` |
| 5 | Untracked `.terraform.lock.hcl` under `infra/production` | three units first applied here | #164 |
| 6 | R2's state lock: `401` on one unit | a fresh state credential not yet active everywhere (again at `v0.8.0`'s deploy) | rerun; then `lab` waits for three answers in a row and the units share one token |
| 7 | `sync` waited on `git.<domain>` | the workstation had no NRPT rule | the rule added; a prerequisite above |
| 8 | No Kyverno at all (`Cannot set both .minAvailable and .maxUnavailable`) | Argo CD renders with Helm 4, which keeps a subchart default a parent's null names; the checks ran Helm 3 | #165 (Helm 4 in the dev shell, `render-chart` as Argo CD, no nulls) |
| 9 | zot rendered two ConfigMaps `zot-config` | the same Helm 4 merge kept the chart's default config | #165 |
| 10 | Telegram: `message length exceeds Telegram limits` | the default template lists every label and annotation | #165 (one line per alert) |
| 11 | `onboard-user` printed `idm_admin`'s password | by design until then | #166 (`KANIDM_PASSWORD`) |
| 12 | Trivy: Forgejo's and cephcsi's critical CVEs, Renovate's `linux-libc-dev`, postgresql's snakeoil key | images | #168 (accepted with reasons), Forgejo 17 |
| 13 | systemd-boot's editor on | NixOS's default | #164 |

Production's live deviation until release 2: Application `cert-manager`'s auto-sync paused with the DoH flags patched
in (`ArgoCDAutoSyncPaused` reminds daily).

## Watched

- `EtcdSlowDisk` on all three nodes for the deploy's first hour (until then only `homelab-1`'s disk missed fio's
  budget): measured again after 24 hours settled.
- `CephNodeDiskspaceWarning` on two nodes: a prediction from the first hour's image pulls (27–29% of 63G used).

## Release 2 (2026-12-11)

Release 2 (pull request #173) shipped the fixes above: `just testbed` proved it on its head. It deployed at stage
`platform`, still with every Application Synced and Healthy (33). After that, cert-manager's auto-sync was turned back
on and the tag `prod-2026.12.11` set. `just test e2e --env production` passed 27 of 30 specs. The three failures were
the specs' own (#178), and the rerun passed. `lab backup enable` ran, and the first off-site backup started at once.

| # | Seen | Cause | Fix |
|---|---|---|---|
| 14 | Kyverno's pods `ImagePullBackOff` for minutes after the nodes' upgrade (`connection reset` from GitHub's CDN) | ghcr's blobs reset on the uplink while every node pulled at once | none: the pulls succeeded on retry, and a node's `curl` of the same blob was fast |
| 15 | Argo CD `failed to list refs: EOF` after the nodes' upgrade | Forgejo's pod moved while the nodes drained | none: it recovered by itself |
| 16 | The specs for Glance and the router failed: their namespaces were absent | stage `platform` deploys no app | #178: the specs skip an absent app's namespace at that stage |
| 17 | `TestbedSeccomp` refused at admission | Kyverno Enforce refuses the spec's deliberately unconfined probe | #178: its exception names `restrict-seccomp-strict` too |
| 18 | `rotate --all` failed on Kargo's namespace | Kargo's Project makes its namespace, so the namespace exists without its app | #177: an app counts as deployed only in a namespace Argo CD manages |
| 19 | Telegram floods `AlertmanagerFailedToSendAlerts` | ntfy is an app, absent at stage `platform`, so Alertmanager's ntfy receiver fails (and the Watchdog, delayed through ntfy, checks nothing) | stage `all`; silence it in Grafana until then |
| 20 | Renovate never opened a pull request (`Repository is a fork and not manually configured - skipping`) | autodiscover skips forks by default | #179 (`forkProcessing: enabled`) |
| 21 | `NodePackagesStale` on every node | the nodes' nixos-26.05 lock dates from 2026-10-29, and no Renovate pull request moved it (20) | the lock-file pull request on the first Monday after #179 |
| 22 | Trivy's alerts of 12 stayed after release 2 accepted them | reports live 24 hours, and the release changed only the ignore list | the stale reports deleted by hand; they rescanned clean |
| 23 | Transmission answered without a login (found reading the apps for the onboarding guide) | linuxserver's image sets one only from `USER` and `PASS` | #181 (a generated password) |
| 24 | The first daily backup stuck `InProgress`; all 102 hourly snapshots unready | the `ceph-csi-drivers` chart defaults RBD's `snapshotPolicy` to `none`: no `csi-snapshotter` beside the RBD controller. The sandbox runs csi-driver-host-path, and the testbed never took a snapshot | #182 (`volumeSnapshot`, and `TestbedCeph` snapshots and restores a volume); a live patch until release 3 (below) |

Production's live deviation until release 3: Application `rook-ceph`'s auto-sync paused, with the RBD `Driver`'s
`snapshotPolicy` patched to `volumeSnapshot` (2026-12-11 08:05 UTC). The snapshots turned ready at once, and the new
spec passed. Auto-sync resumed after release 3.

## Watched

- `EtcdSlowDisk` 16 hours on: p99 WAL fsync 14–15 ms on all three nodes (p50 under 2 ms), no leader change in 24
  hours, disks under 10% busy. The Samsung disks now miss the budget too, so it is not only `homelab-1`'s disk. Ceph's
  OSD shares each disk with etcd. Not acted on: the rule's trigger is a leader change or k3s losing leases, and
  neither happened. Look again after the power cut with data. Decided on 2026-12-12 (#196): 10 ms stays the target
  on Grafana's etcd dashboard, and `EtcdSlowDisk` alerts at 50 ms for an hour.
- `CephNodeDiskspaceWarning` on every node for `/` and `/nix/store`: Ceph's rule extrapolates the last 48 hours, which
  hold the first image pulls. The disks are 33–38% used. It ends once the growth flattens.

## Release 3 and the power cut (2026-12-11)

`homelab-2` went dark at 18:46 (UTC+7) with nothing in its journal (no panic, OOM or disk error) and booted at 19:08: a
loose power socket, not a fault of the machine. The cluster recovered by itself (Ceph `HEALTH_OK`, every
Application Healthy). It showed two gaps in monitoring:

| # | Seen | Cause | Fix |
|---|---|---|---|
| 25 | Every alert arrived at once at 19:09, 22 minutes late | Alertmanager's only replica ran on `homelab-2`; a StatefulSet's pod does not move off an unreachable node, and the Watchdog's delayed ntfy message cannot fire at stage `platform` (no ntfy) | #185: three Alertmanagers, one per node; Loki's ruler sends to each |
| 26 | Silences gone and Prometheus's history empty after a restart | both ran on `emptyDir` | #185: a volume each; Prometheus also gets two replicas and `retentionSize` |

At 19:22, while checking that socket, the power to all three nodes and the Archer went off at once: the plan's power
cut with data, by accident. The nodes booted by themselves at 19:22:46–51, k3s was up at 19:23:13 (about 1m15s) and
Ceph `HEALTH_OK` at 19:25:46 (about 3m45s). OpenBao unsealed itself, every ExternalSecret read it, `forgejo-db` came
back with three instances, Argo CD read Forgejo again, the 126 snapshots stayed ready, and `Smoke`, `TestbedCeph` and
`TestbedNodes` passed. Prometheus's history was lost (26). The workstation's Wi-Fi had fallen back to the modem's
network (`192.168.1.0/24`), which the nodes drop, so nothing showed the recovery for 25 minutes. After a power cut,
check that the workstation is back on the Archer before reading any timing.

Release 3 (pull request #183: #177–#182, #184) deployed at stage `platform` and was tagged `prod-2026.12.11.2`.
Application `rook-ceph` then matched git, and its auto-sync was resumed. `just infra deploy production` needed two
reruns: 1Password's approval timed out while nobody was at the workstation, and `cf`'s hour-long token expired (run
`cf auth whoami` just before a deploy, finding 1).

## Release 4 and stage `all` (2026-12-11)

Release 4 (pull request #187: #185, #186) deployed at stage `platform` and was tagged `prod-2026.12.11.3`: two
Prometheus pods on different nodes and three Alertmanagers, each on its own volume, and `MonitoringHA` passed on
production. `lab infra forgejo verify` first refused the merge commit until its own `checks` ran, though its tree was
the pull request's head, which had passed: the releases-by-tag step makes the gate accept a commit with the same tree.

Stage `all` then deployed every app: 47 Applications Synced and Healthy, no pod refused by Kyverno, ntfy and Telegram
both delivering, and `just test e2e --env production` passed once the router had logged in (`TailnetRouter`: open the
link in its log, approve the device). One finding:

| # | Seen | Cause | Fix |
|---|---|---|---|
| 27 | `www`, `draw` and `ntfy` answered Cloudflare's error 1016 | Gateway `public`'s external-dns target is `homelab-tunnel.<domain>`, OpenTofu named the Tunnel's record `homelab-production-tunnel.<domain>`; the sandbox has no Tunnel and the offline checks never compared the two | live: a CNAME `homelab-tunnel.<domain>` to the Tunnel made by hand (its comment says so); release 5: OpenTofu names the record `homelab-tunnel.<domain>` and `TestPublicTunnelTarget` with the module's tofu test keep both equal |

Two changes asked for after the first nights on call: one alert format on ntfy and Telegram (`[FIRING:n] alertname`,
a line per alert with its start time, the runbook and Grafana: `docs/how-to/operate/alerts.md`), replacing ntfy's
block of every field and Telegram's one-liners; and `FalcoEventsDropped` only past one event in ten thousand, after
it rang for one dropped event of 60 million.

**Release 5's deploy:** delete the hand-made `homelab-tunnel` record just before `just infra deploy production`
(OpenTofu renames its own record to that name, and Cloudflare refuses a second CNAME of the same name), then check
`https://ntfy.<domain>/v1/health` and that the old `homelab-production-tunnel` record is gone.

## Release 5 (2026-12-12)

Release 5 (pull request #189: #188, #190, #191) deployed at stage `all` and was tagged `prod-2026.12.12`: the
Tunnel's record renamed in place (the plan showed `~ name`, after the hand-made record was deleted), `www`, `draw` and
`ntfy` answering, the new alert format and Falco's threshold live. Its first sandbox run failed `BackupRestore`'s
local restore, which crossed the hour: the hourly snapshot taken after the spec lost its data was the newest, so the
spec now restores `--at` its own snapshot (#190). The first `just infra deploy production` after `cf auth login`
failed in unit `cloudflare` with R2's 401: `lab` had just made the state's R2 token, and its first use came within the
same second; the run again passed with the same token.

| # | Seen | Cause | Fix |
|---|---|---|---|
| 28 | `ImageExposedSecret` for an app the sandbox never runs | its image carries upstream's self-signed TLS key for a port the app neither serves nor allows | accepted by path in `system/trivy-operator` with the reason (#191) |
| 29 | A phone on the tailnet reached the router (through DERP) but no LAN page loaded | Tailscale chose legacy iptables, which the nodes' kernel lacks: its router config failed and the subnet routes had no SNAT, so the Gateway's replies left by the node's default route; `TailnetRouter` checked only the login and the routes | live: Application `tailscale`'s auto-sync off and `TS_DEBUG_FIREWALL_MODE=nftables` set on the Deployment; the phone then opened Argo CD and Glance; release 6: the same setting in `apps/tailscale.yaml` (#192), `TailnetRouter` failing on Tailscale's firewall health warning, then auto-sync back on |

## v0.11.0 (2026-12-20)

| # | Seen | Cause | Fix |
|---|---|---|---|
| 30 | The nodes' upgrade stopped: Ceph was `HEALTH_WARN` (`MON_DISK_LOW`) | the kubelet kept unused images until 85% of the disk, Ceph's monitors warn at 70% | the kubelet's limits are 60% and 50% (#296) |
| 31 | The drain of a node never ended | CloudNativePG gives a one-instance cluster a PodDisruptionBudget that allows no eviction | `enablePDB: false` on `backstage-db` (#296) |
| 32 | The blog's rollout aborted (`RolloutAborted`) | `static-site-responds` refused the "coming soon" page, so a bump of its server could never release | it accepts the page while the placeholder's own image runs (#296) |
| 33 | `RenovateStale`, the `renovate-watch` Jobs failing | the pinned lab image was older than the command the Job runs | the image that has it (#294) |
| 34 | The CI's EventSource and Sensor in a crash loop | Argo Events made them before the EventBus had its TLS status, and does not look again | restart its controller ([In-cluster CI](../how-to/operate/in-cluster-ci.md)) |

## v0.12.0 (2026-12-22)

19 minutes, no drain blocked; every Application healthy on the release, 14 of 14 production specs passed. The
database's budget (31) was patched by hand before it, the blog's rollout retried after.

| # | Seen | Cause | Fix |
|---|---|---|---|
| 35 | About ten alerts rang during the deploy, with nothing wrong | a drained node takes its Ceph daemons, its etcd member and an Alertmanager with it | the deploy silences them (#302) |
| 36 | `CephNodeDiskspaceWarning` for a day after it | the rule draws a line through two days, and a deploy's images are one step | the rule is off (#302) |
| 37 | `ImageScanMissing` for Kanidm | one pull from Docker Hub failed, and the Trivy Operator did not try again | the annotation in [Supply chain](../how-to/operate/supply-chain.md) queues the scan |

## v0.14.0 (2026-12-29)

The nodes were upgraded, then the deploy stopped for about six hours: Forgejo waits for Kanidm at its start, and Kanidm
could not open its database. The second run, after the restore, took two minutes.

| # | Seen | Cause | Fix |
|---|---|---|---|
| 38 | Kanidm crash-looped after its node's reboot (`database disk image is malformed`), and Forgejo and Argo CD's syncs with it | the restore test of 2026-12-26 had left its volume a clone, and ceph-csi flattened the clone's parent while it was mapped ([measurements](measurements.md)) | restored from the last snapshot before the damage; ceph-csi's clone depth limits are 14 |
| 39 | `ImageScanMissing` for two of Ceph's pods | their scan was lost while their node rebooted | restart the Trivy Operator |

## Next (as of 2026-12-12)

Later releases are tags from `v0.8.0` on ([Releases](../how-to/operate/releases.md)); what was planned then:

Release 6 with the router's nftables (29), then auto-sync back on for `tailscale`:
`kubectl -n argocd patch application tailscale --type merge -p '{"spec":{"syncPolicy":{"automated":{"prune":true,"selfHeal":true}}}}'`. healthchecks.io, the external dead man's switch, waits for real production
*(user, 2026-12-11)*.
