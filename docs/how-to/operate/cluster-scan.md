# Cluster scan

What is misconfigured in the cluster itself and in what it runs: the API server's and kubelets' flags, RBAC, and what
workloads may do on a node (step 15d, `docs/superpowers/specs/2026-11-05-cluster-scan-design.md`). Two scanners, run by
hand, each against the environment it can read:

| Target | Tool | Where | Reads |
|---|---|---|---|
| `just testbed-scan`, or `just test e2e --env production --labels scan` | kube-bench (CIS benchmark `k3s-cis-1.11`) | the testbed's or production's three NixOS nodes | k3s's flags, files and permissions on each node |
| `just dev-scan`, or `just test e2e --env production --labels scan` | kubescape 4.0.20 (`allcontrols`, `--keep-local`) | the sandbox's or production's whole platform | RBAC and workloads through the API |

Run them before step 12b's hardware, and again when k3s, the node profile (`infra/_modules/metal`) or a component's
RBAC changes. Neither is part of `just dev`, `just testbed` or a release's proof. Production's hardware ran the
same Job in step 12b-1 (`just test e2e --env production --labels scan`).

Both read `.cluster-scan-accepted.yaml`: a finding it does not list fails the target. Each fails rather than passes
when the scan did not really run (below).

## Running them

```sh
just testbed            # VMs up (just testbed-stop after)
just testbed-scan       # one kube-bench Job per node, in a temporary privileged namespace, deleted afterwards

k3d cluster start homelab-dev   # every pod Ready first
just dev-scan
```

A failure names what nobody decided on: `homelab-2: undecided, ...: 1.2.30` for kube-bench (one line per node), one
`C-0057 <namespace>/<Kind>/<name>` per line for kubescape. Reports hold command lines and config: they stay in the
test's temporary directory and the failures name only checks, controls and resources. kubescape downloads its controls
at each run, so a new control can fail the target with no change here: read it like any other finding.

## Deciding a finding

Fix it if the fix is small and contained, otherwise accept it in `.cluster-scan-accepted.yaml` with its reason. A
finding that would let someone reach a node, every Secret or the whole API and has no small fix is raised before it is
accepted.

- **kube-bench, by check number** (`kubeBench`). Only FAILs fail the target. WARNs are manual checks, read once below.
- **kubescape, two levels** (`kubescape`):
  - `controls`: noise here, accepted whole (limits, labels, probes, signatures, what Kyverno already checks).
  - `resources`: a group of controls on a group of resources, for one reason. The resource is
    `<namespace>/<Kind>/<name>` (a cluster-scoped one starts with `/`), and a pattern only inside the name
    (`kube-system/DaemonSet/svclb-*`), so a new workload holding the same power fails the target. A binding names
    each subject it is accepted for, `<binding>@<namespace>/<Kind>/<name>` (`/ClusterRoleBinding/cluster-admin@/Group/system:masters`),
    with no pattern there, so a subject added to an accepted binding fails the target too; a binding without a
    subject covers only a finding on the binding object itself, never a subject's. The dangerous
    controls (cluster-admin, wildcards, impersonation, bind and escalate, privileged, host path, network and PID,
    capabilities, credentials in configuration) can only be accepted here; the file is refused otherwise. So are
    who may read every Secret, exec, create pods or volumes, port-forward or reach the kubelets' proxy
    (`Dangerous` in `test/internal/clusterscan/clusterscan.go`), and a name pattern keeps at least three characters of its own.

Sort by what a finding would let someone do, not by the tool's score.

## Not fooled by the tools

The spike found each of these reporting clean or wrong; the targets now fail instead:

- kube-bench's image has no `journalctl`, which every k3s check calls: 21 false FAILs until the node's `/nix` and
  `/run/current-system` are mounted and on `PATH`. A result whose audit command was `not found` fails the target.
- Without `run --targets master,etcd,controlplane,node,policies` it detects no control plane on k3s and skips three
  sections with 0 fails. Each of sections 1 to 5 must have results on every node, and every node must report.
- kube-bench v0.16.0's image has k3s benchmarks only up to 1.9: `k3s-cis-1.11` is vendored from its `main`
  (`test/kube-bench-cfg/`, the commit in `config.yaml`'s header). Drop the directory when a release has it.
- No benchmark maps to Kubernetes 1.37 (the table ends at 1.35): this is the nearest, not an exact match.
- kubescape must have seen at least 500 resources and `istio-system/DaemonSet/ztunnel`, or the target fails.

Each guard was seen to fail: without the `/nix` mount (`1.2.1: its audit command was not found` on every node), without
`--targets` (`section 1 did not run`), and kubescape found a privileged Pod applied for the purpose
(`C-0057 scan-probe/Pod/scan-probe`).

## What was found and decided

Each scan's findings and the decision on each (fixed, accepted with a reason, left) are recorded in
[Measurements and records](../../reference/measurements.md#cluster-scans): the first scans of 2026-11-05 and
production's first, 2026-12-14.

## Encryption at rest

k3s encrypts Secrets in etcd (`--secrets-encryption`, AES-CBC, in `infra/_modules/metal/flake/profiles/k3s-server.nix`
since step 12a-1). `TestTestbedSecretsEncrypted` (part of `just testbed`) writes a Secret and reads it raw from etcd
with `etcdctl`: it must start with `k8s:enc:aescbc:` and hold no trace of the value. The sandbox (k3d) has no such flag.

It protects a copy of etcd's data taken without the key: an etcd snapshot, a disk image of the database alone. It does
**not** protect against:

- someone with the cluster's credentials or a pod that may read Secrets: the API server decrypts for them;
- a stolen or thrown-away disk: the key is on the same disk
  (`/var/lib/rancher/k3s/server/cred/encryption-config.json`, mode 0600). Disk encryption (LUKS) would; it is set aside
  for now, an accepted risk on the before-production list (adding it later means reinstalling each disk).

Public clouds' "encryption at rest" works the same way at the storage layer, with the key in a separate KMS: it guards
the media, not against valid credentials.

### Rotating the key

Only by a person, when there is a reason (`k3s.encryption-key` in `cli/internal/rotate/catalog.yaml`): k3s warns a
wrong rotation can corrupt the cluster for good, and with stolen disks set aside a schedule guards little. Run once on
the testbed (2026-11-05):

```sh
ssh root@<a server> k3s secrets-encrypt status       # Enabled, All hashes match
ssh root@<a server> k3s secrets-encrypt rotate-keys  # "keys rotated, reencryption finished"
# restart k3s on each server in turn, waiting for it to be Ready
ssh root@<each server> systemctl restart k3s
ssh root@<a server> k3s secrets-encrypt status       # All hashes match, a little after the last restart
```

`rotate-keys` reports `reencrypt_finished` at once, but the hashes differ until every server has restarted: the
status said `hash does not match` for minutes before the restarts and for a little after the last one. Afterwards each
node had one key, dated that run; every Secret in etcd (27) began with the new key's name, every node listed them
through the API, and `TestTestbedSecretsEncrypted` passed.

The k3s token (`k3s.token`) has an entry too, with k3s's documented steps (`k3s token rotate`); it was never run here.
