# Measurements and records

Numbers measured on the homelab's environments, and records of what a scan or a run found and what was decided. Each
has its date: a later bump can change it. The pages that act on them link here.

## Falco

Falco's pod, measured during a full suite on a fresh sandbox (`just dev-fresh`, step 15g, November 2026). Its requests in
`values-local.yaml` are near the median and its limits about twice the peak (production keeps the chart's: 100m and
512Mi requested, 1 core and 1Gi at most).

| | Median | Peak | Request | Limit |
|---|---|---|---|---|
| Memory | 145Mi | 165Mi | 160Mi | 1Gi |
| CPU | 0.036 core | 0.095 core | 40m | 200m |

The memory limit is set by the start, not the run. Loading the modern probe, Linux 7.0's BPF verifier keeps its
states in unreclaimable slab charged to Falco's pod: 544Mi at the peak on a GitHub runner's 7.0 kernel (82Mi once
Falco runs), against about 165Mi on WSL's 6.18. The old 384Mi limit OOM-killed Falco at every start there, before it
loaded (the OOM report's `slab_unreclaimable` and `bpf_prog_load` in its trace). The nodes run 7.0 or later too
(7.3 since 2026-12), and production's 1Gi is about twice that peak: measure it again on a kernel bump
(`memory.peak` of the pod's cgroup).

No event was dropped during that run, so `base_syscalls` stays at Falco's default. If `FalcoEventsDropped` fires on a
busy node, raise the CPU limit first.

## Cluster scans

### The first scans (2026-11-05)

**kube-bench**: 64 pass, 5 fail, 49 warn on each node before this step.

| Check | Decision |
|---|---|
| 1.2.30 `service-account-extend-token-expiration` | Fixed: `false` on the nodes and k3d |
| 1.3.7, 1.4.2 `bind-address`, 4.3.1 kube-proxy metrics | Accepted: bound beyond localhost for Prometheus; `nixos-fw` admits only pods and nodes on those ports |
| 4.2.4 `read-only-port` | Accepted, a false report: the journal's line ends `read-only-port=0"`, the check reads `0"`; nothing listens on 10255 |

The fourteen warnings outside section 5's manual policy checks (section 5 is what Kyverno and kubescape read):

| Warning | Reading |
|---|---|
| 1.2.3 `DenyServiceExternalIPs` | Left: no Service sets `externalIPs`; Kyverno could refuse it if one ever does |
| 1.2.9 `EventRateLimit` | Left: an alpha admission plugin needing its own config file |
| 1.2.11 `AlwaysPullImages` | Left: every image is pinned, and pulling at every start would make a power cut's recovery wait on the registries |
| 1.2.17 `audit-log-maxage` | Fixed: 30 days, on the nodes and k3d (the size and backup limits still bound it) |
| 1.2.18 `audit-log-maxbackup` | Left at 3: the OpenTelemetry agent ships the audit log to Loki, which keeps 60 days ([Security logs](../how-to/operate/security-logs.md)) |
| 1.2.20 `request-timeout` | Left at the default |
| 1.3.1 `terminated-pod-gc-threshold` | Left at the default |
| 3.1.1 to 3.1.3 authentication for users | People sign in through Kanidm to the apps; only the admin kubeconfig uses a client certificate, kept on the workstation |
| 3.2.2 audit policy | Read in step 15c (`infra/_modules/metal/flake/audit-policy.yaml`) |
| 4.2.12 kubelet ciphers | Left: Go's defaults are strong; pinning a list would need updating as Go changes them |
| 4.2.13 pod PID limit | Fixed: `pod-max-pids=4096`, on the nodes and k3d |
| 4.2.14 `seccomp-default` | Fixed (step 15h): on, on the nodes and k3d, so a pod naming no profile gets `RuntimeDefault`. The golden path's Buildah step needs `unshare`, which it refuses: a native `MutatingAdmissionPolicy` gives it the `Localhost` profile `homelab/buildah.json` (`RuntimeDefault` plus `unshare`, `mount`, `umount2` and `pivot_root`, `infra/_modules/metal/flake/seccomp`), and a `ValidatingAdmissionPolicy` refuses any `Localhost` profile to every other pod in namespace `ci` ([In-cluster CI](../how-to/operate/in-cluster-ci.md)); other namespaces have no such guard, their pods come from git |

**kubescape**: 87 failed controls on the sandbox, about 2,100 control and resource pairs. Fixed:

- Velero was bound to `cluster-admin`, though it moves only volumes: its own ClusterRole now
  (`system/velero/templates/rbac.yaml`). Two tries were short of what it needs: its ServiceAccount plugin lists
  ClusterRoleBindings when it starts, and its controllers watch its own kinds (`datauploads`) at cluster scope, so a
  restore waited for them forever. It may not create volumes: one could be a `hostPath` volume a pod in its own
  namespace mounts, which is the node (restored claims get theirs from the CSI provisioner). `TestBackupRestore` is
  the proof.
- Grafana could read every Secret (the chart's ClusterRole for its sidecars): a Role reading only ConfigMaps in
  `grafana` and `monitoring-system` now.
- kube-state-metrics listed every Secret for `kube_secret_*`, which nothing here reads: that collector is off.

`TestScanNarrowedRBAC` keeps the three narrow. "Credentials in configuration" (C-0012, C-0259) matched names only: each
value was read and none is a credential (the file says what each is). `kyverno-migrate-resources` names a missing
ServiceAccount because both are the chart's post-upgrade hooks and only the ServiceAccount is deleted afterwards.

### Production's first scans (2026-12-14)

Both ran on production's running platform for the first time, from the workstation (`just test e2e --env production
--labels scan`):

- **kube-bench:** no finding outside the accepted list on the three nodes. Its Jobs are privileged, as root, on host
  paths, which Kyverno's Enforce refuses since 12b-3a: the spec creates a `PolicyException` for its temporary
  namespace alone (only when Kyverno's CRD is there: the testbed runs none) and deletes both afterwards.
- **kubescape:** 207 findings the sandbox's scan never met, all accepted by resource with their reasons:
  - Ceph's workloads and bindings: devices, host paths and network, its own Secrets;
  - kube-vip, the VPN routers and Blocky's VIP: the node's network, NET_ADMIN, facing the LAN;
  - the controllers that create pods or read Secrets by design: Kargo, Argo Workflows, Argo Events, Argo Rollouts,
    the OpenTelemetry operator, Kyverno's cleanup controller;
  - Falco's privileged DaemonSet;
  - ConfigMaps whose key names mention a secret but whose values hold none.

  Falco could run with capabilities instead of privileged (its chart's `leastPrivileged`): a deferred minor.

The same day the sandbox's whole platform was scanned again, in three runs that each fit its memory (Backstage, the
CI and delivery; DNS, Glance, the security tools and the small apps; backups, OpenCloud, paperless and the policy
alerts): what it shares with production was already decided, and only its own fixtures were left (the Kargo project
`delivery-test`, Backstage's CloudNativePG instance). Every binding entry now names its subjects, read from the four
reports; four entries no scan used any more went.


## What a sandbox run deploys

On 2026-11-19 a `just dev --tests delivery` run deployed the whole platform: the k3d node held 10–11.6 GiB of its
12.66 GiB, and with no room left for the page cache it re-read its files without pause, **2.5 TB read and 135 GB
written in 66 minutes** (0.6–1 GB/s): the workstation's disk at 100%, k3s losing its leases, new pods' DNS failing. On
2026-11-20, with groups, from scratch (`just dev-clean`, then `just dev --tests ci`: the in-cluster CI's Buildah builds,
the heaviest load `dev` has; `docker stats` of the node every 15 s):

| | Whole platform (2026-11-19) | Groups `backstage ci git` (2026-11-20) |
|---|---|---|
| Applications | every one | 16 |
| First sync, from the ApplicationSets to every Application synced and healthy | about 20 minutes | 7 min 26 s |
| Node memory | 10–11.6 GiB (79–92%) | at most 8.08 GiB (64%), 7.1 GiB on average |
| Block reads | 0.6–1 GB/s | 2.4 MB/s on average, 22.6 MB/s at most (15 s) |
| Block writes | 34 MB/s | 17 MB/s |
| Specs | | 15 passed in 16.5 minutes |

`just dev --tests logs` (groups `metrics observability`, 15 Applications) passed its 13 specs in 3.6 minutes on a
synced sandbox.


## The sandbox suite's duration

Measured on GitHub's runner (the whole suite, `--apps all`):

| Run | Main run | Sandbox job |
|---|---|---|
| Release 6, 1 process (2026-12-13) | 5809 s | |
| Release 7, 1 process (2026-12-15) | 5617 s | 2 h 30 min |
| 14i, 3 processes, shorter windows (2026-12-14; failed: three specs on rate limits and a sign-in) | 2802 s | 63 min |
| 14i, 3 processes (2026-12-15; failed: TrivyOperator timed out after its 30 minutes) | 3596 s | 77 min |

## Production hardware

### Measured on the hardware (2026-11-11)

Three HP EliteDesk Minis (one 800 G4, two 800 G3), one 256 GB NVMe each, on a TP-Link Archer C64:

- **Install:** the three in parallel in about 3 minutes, from `nixie` waking them to the record, over the laptop's Wi-Fi.
- **DNS** through the Archer (DoH): an NXDOMAIN and an AAAA-less name in 110–140 ms on the nodes, 60–110 ms in a pod.
  Through `8.8.8.8` on UDP, the ISP modem's interception made the NXDOMAIN take 5 s.
- **fio, etcd's pattern** (p99 fdatasync, budget 10 ms): `homelab-2` and `homelab-3` (Samsung MZAL8256HDJD) 5.1–5.7 ms;
  `homelab-1` (SK hynix BC901) 10.7, 16.4 and 14.1 ms in three runs, over the budget every time. Its etcd's own WAL
  fsync averaged about 4 times the others'. A finding for step 12b-2.
- **fio on rook-data** (173.5 GB per node): about 2.5 GiB/s sequential write, 3 GiB/s sequential read, 185–210k random 4k
  write IOPS and 260–277k random read IOPS on every node.
- **kube-bench:** no finding outside `.cluster-scan-accepted.yaml`.
- **The VIP:** the API answered through it 3–4 s after its holder powered off; Wake-on-LAN brought the node back in
  2m43s (it tries the network first, finds no `nixie`, then boots its NVMe).
- **A power cut** of the three nodes and the Archer together: every node booted by itself and the API answered at its
  VIP 1m11s after it went. Data written before a cut is checked in 12b-2, with Ceph.

### Restoring one app (2026-12-25)

ntfy restored twice on production with `lab backup restore`, each checked by a marker file written on its volume
before and after the copy it was restored from:

- **From R2** (`--from offsite`, the daily run of 19:00 UTC): 61 s from the command to Argo CD reporting the app Synced
  and Healthy. The marker written after the run was gone, ntfy's cache passed SQLite's `integrity_check`, and
  Alertmanager's next heartbeat was accepted with its token.
- **From the hourly Ceph snapshot**, taken of the claim restored from R2: 31 s. The marker written before the
  snapshot was there, the one written after it gone.
- The snapshots of the claim deleted by the first restore stayed `readyToUse`: ceph-csi keeps each snapshot as an RBD
  image of its own.
- Neither restore raised an alert.

Forgejo then (2026-12-26), from R2 (`--from offsite`, the daily run of 19:00 UTC): `forgejo-data` and the three
CloudNativePG instances' claims replaced in 3m22s, from the command to Argo CD reporting the app Synced and Healthy. A
marker file on `forgejo-data` and a marker row in the database, both written after the run, were gone; the
CloudNativePG cluster came back healthy with its primary and two replicas, `ops/homelab` on the commit it held, and
Argo CD read it with its token again once Forgejo answered. `forgejo doctor check --all --fix` found nothing to repair
beyond its LFS check, which fails while Forgejo's LFS server is off. Only `pending` alerts for Forgejo's pods while
they started, none firing.

That healthy status was wrong (found 2026-12-28): the three volumes were copied at different moments, and neither
replica ever streamed from the restored primary. They stood at the backup's data for two days while the primary kept
all its WAL for them, about 190 MB an hour, until its 10 GB volume was at 99.5% (grown to 20 GB in time). Each replica
deleted and copied again from the primary took about a minute, and the primary's data went back to 634 MB. `lab backup
restore` now restores the primary alone, has CloudNativePG copy the replicas and waits until both stream.

Kanidm then (2026-12-26), from its newest hourly Ceph snapshot: 3m33s from the command to Argo CD reporting the app
Synced and Healthy. A marker group created after the snapshot was gone; the people, their group memberships, the 39
groups and the 12 OAuth2 clients matched what was there before. `lab` deleted the Secrets kaniop writes only once, and
kaniop wrote them again from the restored data: `kanidm-admin-passwords` (with a new `idm_admin` password) and the nine
`*-kanidm-oauth2-credentials`, whose readers restarted and became Ready. Forgejo kept its Kanidm login source, OIDC
discovery answered, and a person signed in with a passkey to Argo CD, then to Grafana and Backstage on the same Kanidm
session. No alert but `AuditSecretReadByPerson` for the admin password read before the restore.

That restore corrupted the database a day later (found 2026-12-29, when a deploy restarted Kanidm and it could not
start): the restored volume was a clone, the next hourly snapshot made ceph-csi flatten its parent while the volume was
mapped, and the kernel then read zeros where the data was
([ceph-csi #6839](https://github.com/ceph/ceph-csi/issues/6839)). A SQLite checkpoint on 2026-12-27 at 19:39 (+7) made
some of them permanent. Kanidm was restored again from the hourly snapshot before that, in 1m37s, moved to another node
so that the volume was mapped anew, and passed SQLite's `integrity_check`; only login sessions and one OAuth2 client's
record had changed since. Matrix's volume read wrong for seven hours the same way, without lasting damage; ntfy's
database and the file system of OpenBao's snapshot volume, restored the same way, were checked and are clean. Kanidm's
copies in the off-site backups `daily-20261227190047` and `daily-20261228190048` were taken after the damage: never
restore Kanidm from them. ceph-csi's clone depth limits in `system/rook-ceph` now prevent the flatten.

OpenBao then (2026-12-27), its raft snapshot from the newest hourly Ceph snapshot: 43 s from the command to Argo CD
reporting the app Synced and Healthy, on the second run. The first run failed before it loaded anything, and OpenBao came
back with its data as it was: `lab` ran the raft restore while OpenBao's old pod was still stopping, since it waited only for
the pods on the claims it replaces, and OpenBao's raft volume is not one. The second run then left the snapshot CronJob
suspended and the automated sync off: the first run's saved state was an annotation on the Application, which its
ApplicationSet had dropped within a second. Both were put back by hand and both are fixed in `lab`. After the restore, a
secret written before the snapshot was there and one written after it was gone; the paths, their versions, the policies, the
roles and the CI's signing key matched; the 30 ExternalSecrets and 24 PushSecrets stayed Ready, the Secrets they write
unchanged (ntfy's holds bcrypt hashes, new at every refresh), and a new raft snapshot succeeded. No alert but the audit ones
for the test itself: `AuditExecByPerson`, `AuditSecretReadByPerson` and `OpenBaoConfigChanged`.

Matrix (2026-12-27), from its newest hourly Ceph snapshot: 31 s from the command to Argo CD reporting the app Synced and
Healthy. A group renamed after the snapshot had its earlier name back and the message sent after it was gone, read in a new
browser session; tuwunel opened its database without an error, and a person signed out and in again on their devices. No
alert fired.

### Recovering from the B2 mirror (2026-12-26)

The mirror bucket rebuilt as it was at 2026-12-25 23:00 UTC (`rclone copy` with `version_at`, after that night's
mirror run) onto the workstation: 2,299 objects, 1.95 GiB, in about 3 minutes. Every namespace's Kopia repository in
it (forgejo, kanidm, matrix, ntfy, openbao) verified with `--verify-files-percent=100` in 36 s, with no error, the newest
snapshot of each from the daily run of 19:00 UTC (forgejo: 64 snapshots, 10.3 GB read).

### WireGuard between the nodes (2026-11-27)

G12 (`docs/reference/architecture/networking.md`, "What crosses the LAN"): the three nodes reinstalled from VXLAN to
flannel's `wireguard-native` (the reinstall in the [deployment guide](../how-to/install/production/deployment.md)), in about 7 minutes from the apply to three Ready nodes. `scripts/node-iperf
production` (iperf3 between pods on `homelab-1` and `homelab-2`, 30 s with 4 streams each way), the same job before and
after:

| | VXLAN | WireGuard |
| --- | --- | --- |
| `homelab-2` to `homelab-1` | 810 Mbit/s | 792 Mbit/s |
| `homelab-1` to `homelab-2` | 898 Mbit/s | 876 Mbit/s |
| CPU busy, the two nodes | 11–14% | 14–17% |

About 2% of the link and 3 points of CPU: the 1 GbE link, not the CPU, limits it here, unlike the testbed's VMs
(below). Afterwards `NodePorts`, `NodeWireGuard`, `TestbedNodes`, `TestbedSecretsEncrypted` and
`TestbedSeccomp` passed (`--labels proof --focus ...`); `TestbedCeph` and `NodeMeshAgents`, also in `proof`, need
12b-2's Ceph and Istio and fail until then.

## The testbed

### Falco, one measurement

Once, on layers 1 and 2 after `just testbed` (2026-11-10, 2 vCPUs, the nodes just upgraded and rebooted), with `system/falco` on
the list; it is off the list since. `TestbedFalco` passed: the modern eBPF probe loaded on all three nodes and a dropped binary was
reported. Then 10-minute windows, with Falco, without it, and with it again:

| | With Falco (30 min) | Without Falco | Falco added again |
| --- | --- | --- | --- |
| k3s exits, leader changes | 0, 0 | 0, 0 | 1 exit (homelab-2), the API's VIP briefly gone |
| API or lease errors (`deadline exceeded`) | 3, 12, 0 | 0, 0, 0 | |
| Heartbeat warnings | 0, 30, 0 | 0, 4, 0 | |
| `k3s server`'s CPU, of 2 vCPUs | 50–88% | 17–33% | load average 11–18 |
| CPU idle in each node | 0–20% | 74–77% (one node 12%, Argo CD catching up) | |
| WSL's lowest available | 2.18 GB | | |

Falco itself used 7–12% CPU per node; the cost is the probe on every system call, which `k3s server` makes the most of. So the
driver's proof on NixOS is this run, by hand: add `system/falco` to `system/argocd/values-testbed.yaml` on a branch, run `just
testbed`, then `just test e2e --env testbed --labels falco`, and take it off again. Taking it off the list leaves it running:
`root` keeps the resources of a path it drops (`preserveResourcesOnDeletion`), so delete them too (`kubectl -n argocd delete
application falco`, `kubectl delete namespace falco`). 15h's upgrade found it still on the nodes, where it restarted kube-vip
and lost the API's address during a drain. Production's nodes are larger; its own numbers come from `FalcoEventsDropped` and
the nodes' load in the first days.

### CloudNativePG, one measurement

Once, not on the list and not in the mark (`just testbed-power --tests cut-postgres`, PowerCutPostgres, the operator rendered and applied by hand with its `PodMonitor`
removed, an instance on each node, 2 vCPUs):

| | |
| --- | --- |
| Result | pass: the same primary with the write after 4m20s, two replicas streaming after 5m37s |
| k3s exits | 1, on one node, 49 s after its boot (below) |
| CPU idle in each node, average over 15 minutes (lowest 0) | 10–30% |
| I/O wait, average; highest | 0–3%; 21% |
| MemAvailable in each node, lowest | 1.08–1.21 GB |
| Disk, average per sample of about a minute | written 120–140 MB, read 330–890 MB |
| WSL's lowest available | 1.69 GB |

The nodes ran short of CPU, not of disk or memory, while everything restarted at once, and rode it out. No lease was lost: 12a-2's finding
did not recur, so it says nothing about that and was not repeated at 4 vCPUs. k3s stopped itself twice across the two runs, both on one node shortly after a boot, and systemd restarted it: `failed to start
networking: unable to initialize network policy controller: error getting node subnet` here, and in a first run (failed by a test reading stale status) a nil pointer in Flannel 0.28.4's
`watchVXLANDevice`. Neither stopped the recovery; both go with k3s's own updates.

### WireGuard between the nodes (G12)

The nodes carry pod traffic through flannel's `wireguard-native` (`docs/reference/architecture/networking.md`, "What
crosses the LAN"). Measured on 2026-11-27 at 4 vCPUs and 3 GB per VM, layers 1 and 2, WireGuard installed fresh from
G12's branch the day before and its VMs started again two minutes apart, VXLAN installed fresh from `dev`; then twice
`just testbed` with 30 minutes watched after each; then `scripts/ceph-fio testbed` (twice) and `scripts/node-iperf
testbed`:

| | VXLAN | WireGuard |
| --- | --- | --- |
| `just testbed`, twice | pass, pass | pass, pass (`NodeWireGuard` fixed between, below) |
| k3s exits during the suites; in the 30 minutes after | 1 (one node); 0 | 0; 0 |
| Ceph, 1 MiB sequential write | 25, 19 MiB/s | 14, 15 MiB/s |
| Ceph, 1 MiB sequential read | 48, 42 MiB/s | 44, 37 MiB/s |
| Ceph, 4 KiB random read and write | 171, 173 IOPS each | 114, 117 IOPS each |
| Nodes' CPU busy during fio | 70–90% | 87–97% |
| iperf3 pod to pod, 4 streams, each way | 1126, 859 Mbit/s | 180, 314 Mbit/s |
| Nodes' CPU busy during iperf3 | 59–85% | 72–95% |

The bar held on both. WireGuard costs about a third of Ceph's writes and random I/O, a tenth of its reads and most of a
pod-to-pod stream here: the three VMs' 12 vCPUs share the workstation's 16 threads, and every packet is encrypted on
that CPU, so the testbed is limited by CPU rather than by a link. It is a comparison only; the gate is on production's
hardware ([its numbers above](#wireguard-between-the-nodes-2026-11-27)). In the first runs `NodeWireGuard` failed on the nodes started
first: they kept a peer for a later node's previous key (flannel makes a new key at every boot and had not removed the
old peer two hours later), with no allowed IPs; the spec now counts the peers that route, by each node's current key.

### The store check, one measurement (G11)

Each node runs `nix-store --verify --check-contents` weekly (`infra/_modules/metal/flake/profiles/node-patches.nix`,
Sundays from 03:30, two hours apart per node, its reads capped at 40 MB/s, `Nice=19`; `docs/how-to/operate/alerts.md`). Measured once on 2026-11-27
by `systemctl start nix-store-verify` on `homelab-2` (4 vCPUs, 3 GB), right after a fresh install with layers 1 and 2:

| | |
| --- | --- |
| Store | 3.2 GB |
| Time | 304 s, result `node_nix_store_verify_success 1` |
| Read | 3.46 GB (about 11 MB/s) |
| CPU | 120 s (the node's CPU 29% user, 39% system, 22% idle on average, the cluster included) |
| I/O wait | 3% on average (before the 40 MB/s cap, which this run's 11 MB/s stayed under) |
| Memory peak | 398 MB |

It reads the whole store and hashes every file, so it scales with the store's size: a node's store grows with each
release until the garbage collector runs. Production's NVMe disks read faster than the VMs' image files.
