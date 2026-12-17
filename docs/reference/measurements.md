# Measurements and records

Numbers measured on the homelab's environments, and records of what a scan or a run found and what was decided. Each
has its date: a later bump can change it. The pages that act on them link here.

## Falco

Measured on a fresh sandbox during a full suite (`just dev-fresh`, step 15g, November 2026).

In the sandbox, Falco's pod was measured during a full suite on a fresh sandbox (`just dev-fresh`). Its requests in
`values-local.yaml` are near the median and its limits about twice the peak (production keeps the chart's: 100m and
512Mi requested, 1 core and 1Gi at most).

| | Median | Peak | Request | Limit |
|---|---|---|---|---|
| Memory | 145Mi | 165Mi | 160Mi | 1Gi |
| CPU | 0.036 core | 0.095 core | 40m | 200m |

The memory limit is set by the start, not the run. Loading the modern probe, Linux 7.0's BPF verifier keeps its
states in unreclaimable slab charged to Falco's pod: 544Mi at the peak on a GitHub runner's 7.0 kernel (82Mi once
Falco runs), against about 165Mi on WSL's 6.18. The old 384Mi limit OOM-killed Falco at every start there, before it
loaded (the OOM report's `slab_unreclaimable` and `bpf_prog_load` in its trace). The nodes run 7.0 too
(`linuxPackages_latest`), and production's 1Gi is about twice that peak: measure it again on a kernel bump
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

