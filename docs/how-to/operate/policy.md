# Policy: Kyverno and Pod Security Admission

Two layers keep workloads within the rules. Why they work this way: [Policy and security](../../explanation/policy-and-security.md#admission).

- **Kyverno** (`system/kyverno`) applies the Pod Security Standards at **restricted**, plus two rules of this repository:
  every image is **pinned** (a tag other than `latest`, or a digest), and comes from an **allowed registry**
  (`registries` in `system/kyverno/values.yaml`, plus zot). It **refuses** a pod that breaks one at admission
  (12b-3a, `docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md`); the image signature policies
  of the images GitHub Actions signs (`verify-lab-image`, `verify-backstage-image`, `verify-tessdata-image`) refuse too,
  since the first release signed (v0.8.0); `verify-ci-images` audits until 12b-3c.
- **Pod Security Admission** (Kubernetes itself) enforces **baseline** on every managed namespace, and stays in force
  if Kyverno is down. Namespaces whose pods need the node are `privileged`: the mesh (`istio-system`), Ceph
  (`rook-ceph`), `opentelemetry` (its agent), `monitoring-system` (node-exporter), `falco` (its probe), the sandbox's `csi-hostpath`, and the VPN
  routers (`tailscale`, `wireguard`). The labels come from Argo CD's ApplicationSets (`system/argocd/values.yaml`).

## Refused at admission, and when Kyverno is down

A pod breaking a policy is refused when it is created, with the policy's message (`kubectl run`, `kubectl apply`, or
the `FailedCreate` event of its ReplicaSet, Job or StatefulSet). Kyverno judges **pods only** at admission: a
Deployment, StatefulSet, DaemonSet, ReplicaSet, Job or CronJob is accepted, and its controller retries the refused pod
(the controllers are judged before merge by the `policy` check, and in the background reports). This keeps Argo CD's
syncs and the CronJobs' runs going while Kyverno is down.

Kyverno **fails closed**: while no admission replica answers (a crash, out of memory, a lost node, the network), every
new pod and every change to a pod's spec is refused.

- **Still allowed:** a change to a pod's metadata alone (a finalizer, a label), and everything in `kube-system`,
  `kyverno`, `rook-ceph` and `istio-system`, which Kyverno, DNS, Ceph and the mesh need to start without it (Pod Security
  Admission still applies there). Pods that already run keep running, and a node's restart reuses them.
- **Replicas:** production runs three, one per node, with a PodDisruptionBudget, so a drain or a lost node never stops
  admission; the sandbox runs one.

Two ways of taking Kyverno away do the opposite of each other:

- **Stopped gracefully** (scaled to zero), it removes its own webhook configurations: admission is **open** until it
  starts again. Never scale it to zero to unblock something, and treat a scale-down nobody announced as a security event
  (`docs/how-to/operate/security-logs.md`).
- **Deleted** (its Application or its namespace), it leaves them behind, since it made them itself and Argo CD does not
  track them: every pod outside those four namespaces is **refused** until Kyverno is back. With the admin kubeconfig,
  and only while Kyverno is really gone:

    ```sh
    kubectl delete validatingwebhookconfigurations,mutatingwebhookconfigurations -l webhook.kyverno.io/managed-by=kyverno
    ```

- **`KyvernoAdmissionUnavailable`** (critical, at night too): no admission replica is available for 2 minutes. Check
  `kubectl -n kyverno get pods`; new pods start by themselves once one is ready.
- **`KyvernoAdmissionDegraded`** (warning): fewer replicas than desired for 15 minutes.

## Who creates an exception

Only Argo CD's application controller (from git) and an admin kubeconfig (`system:masters`) create or change a
`PolicyException`: a native admission policy refuses everyone else, Argo CD's UI included
(`system/kyverno/templates/exception-admission.yaml`; it holds while Kyverno is down), AppProject `delivered` refuses
the kind in a release file, and Kyverno's ClusterRoles no longer give namespace admins the kind. Argo CD deploys only
the homelab's own repositories (AppProject `default`'s `sourceRepos`, `system/argocd-config`), and `homelab-admins` may
not create Applications in its UI, so "from git" means from the reviewed repository. An exception made with the admin
kubeconfig is break-glass: Argo CD does not prune it (it never managed it), and the security logs alert on the change
(`docs/how-to/operate/security-logs.md`). Delete it once the fix is in git. When G6 brings `kubectl` through Kanidm, the
group `homelab-admins` joins the allowed requesters.

## An incident: pausing one Application

To fix something live without Argo CD putting it back, turn off that Application's auto-sync (Argo CD's UI:
**App details → Disable Auto-Sync**, or `kubectl -n argocd patch application <name> --type=json -p
'[{"op":"remove","path":"/spec/syncPolicy/automated"}]'`). The ApplicationSets leave `/spec/syncPolicy/automated` alone
(`ignoreApplicationDifferences`), so it stays off. Fix live, put the same fix in git, then turn auto-sync back on.
**`ArgoCDAutoSyncPaused`** (warning) reminds a person after a day.

## The `policy` check

`scripts/ci-check policy` (a basic check, also in CI) renders every chart and app file for both environments and runs
the same policies with the `kyverno` CLI. A pull request whose workload breaks one fails before it merges.

## A new workload

Set its securityContext:

- **The pod:** `seccompProfile: {type: RuntimeDefault}`, and `runAsNonRoot: true` with the image's numeric user
  (`runAsUser`, `runAsGroup`, `fsGroup`) when the image has a non-root user.
- **Each container:** `allowPrivilegeEscalation: false`, and `capabilities: {drop: [ALL]}` when it runs as non-root.

In app files, use `defaultPodOptions.securityContext` and each controller's `defaultContainerOptions`
(`defaultContainerOptionsStrategy: merge`).

## An exception

When the image cannot meet a rule (it runs only as root, it needs the node), write a `PolicyException` beside the
workload, in its own chart (`templates/policy-exception.yaml`) or app file (`rawResources.policy-exception`):

```yaml
apiVersion: policies.kyverno.io/v1
kind: PolicyException
metadata:
  name: pod-security
  annotations:
    # Before its workloads (scripts/ci-check policy checks it)
    argocd.argoproj.io/sync-wave: "-1"
    homelab/reason: "the image runs as root (no USER)"
spec:
  policyRefs:
    - {name: require-run-as-nonroot, kind: ValidatingPolicy}
  matchConditions:
    - name: app
      expression: "object.metadata.name.startsWith('app')"
```

Name only the policies it breaks, and match only its workload by name. Read the current exceptions with
`kubectl get policyexceptions.policies.kyverno.io -A`. If the workload also breaks baseline (hostPath, host
namespaces, privileged, added capabilities), its namespace must be `privileged` in Argo CD's `templatePatch`.

## Reports

```sh
kubectl get policyreports -A                      # one per resource (its scope)
kubectl -n <namespace> get policyreports -o yaml  # each result: fail, error or warn (passes are not kept)
```

`TestPolicy` checks that no workload of this repository fails.

Every `PolicyException` carries `argocd.argoproj.io/sync-wave` below its workloads' (`"-1"` where they sit at the
default `0`), and `scripts/ci-check policy` refuses one that does not. Argo CD applies the kinds it does not know last
within a wave, so without the wave a pod was admitted before the exception that excuses it and kept a false `fail`.

Kyverno 1.20 keeps an old `fail` or `error` in a running pod's report even after a background scan finds the pod
excused or passing (measured 2026-12-30: with a new exception, a corrected policy and a registry it could read again).
Recreating the pod clears it, and so does [clearing its report](#clearing-an-old-result).

k3s's own pods in `kube-system` (CoreDNS, metrics-server,
kube-vip, the sandbox's ServiceLB) have exceptions in `system/kyverno` (`kubeSystemExceptions`), applied after
Kyverno's own workloads, since Kyverno's exception webhook fails closed and Kyverno must be able to sync itself: on a
fresh cluster they can keep a `fail` from before their exceptions, so `TestPolicy` leaves `kube-system` out.

## When it alerts

Three alerts reach ntfy and Telegram, at night too (`source: kyverno`, routed like Falco's: a short-lived pod's alert resolves within minutes, so a muted one would never be sent), so a failure does not wait for someone reading the reports (the threat model's G1, `docs/superpowers/specs/2026-11-27-policy-report-alert-design.md`):

- **`PolicyReportFail`** (Prometheus, `system/kyverno/templates/prometheus-rule.yaml`): a report holds a `fail` or
  `error`. kube-state-metrics exports each result, and the rule names the workload at the top of the pod's owners
  (the Deployment, Argo Rollout, StatefulSet, DaemonSet or CronJob; an operator's resource such as CloudNativePG's
  `Cluster`; the pod itself when kube-state-metrics shows it has none), so a rollout's new pod or a CronJob's next run
  is the same alert. A report whose resource is already gone names nothing new. Pods of Argo Workflows share one per namespace, policy
  and rule (owner kind `Workflow`, no name: a new Workflow every run). It keeps firing 15 minutes after the report is
  gone, so a short-lived pod still notifies.
- **`PolicyViolationEvent`** (Loki's ruler, `system/loki/files/policy-rules.yaml`): Kyverno's admission event for a
  violation, per namespace, kind and policy. It catches a pod deleted before any scrape saw its report (a passing CI
  step). While `PolicyReportFail` fires (silenced or not) for the same namespace and policy, Alertmanager holds it back
  (`inhibit_rules`), so a known failure's next pods do not notify again; two workloads of one namespace breaking the
  same policy share it.
- **`ImageSignatureRefused`** (the same file): Kyverno blocked a pod because it could not confirm our signature on its image
  (`verify-*-image`), per namespace and policy. Read Kyverno's log first ("image verification failed", in each
  `kyverno-admission-controller` pod): Sigstore away gives the same alert as an image nobody signed. When Kyverno could
  not read the image at all (the registry or DNS away), the pod is blocked too but this stays quiet: the pod is tried
  again, and one that never starts alerts as `KubeDeploymentReplicasMismatch`.

What to do:

1. Read the report: `kubectl -n <namespace> get policyreports -o yaml` (the alert's description has the command).
2. Fix the workload's securityContext (above), or add a `PolicyException` beside it with its `homelab/reason` and its
   wave. The alert resolves 15 minutes after the report is clean (`keep_firing_for`): the report of a fixed
   workload is clean once its new pods are; after a new exception, or an `error` whose cause is gone, clear the old
   result (below).
3. Until then, silence it in Alertmanager by its labels (`alertname`, `namespace`, `owner_kind`, `owner_name`,
   `policy`): the labels stay the same across pods and runs, and a silence expires by itself.

An `ImageSignatureRefused` with Sigstore answering, or a failure nobody expected (a pod no chart renders, in a namespace that should hold none) is a security event, not a
fix to make: find who created it first (`docs/how-to/operate/security-logs.md`).

### Clearing an old result

For a pod you would rather not recreate. Deleting a report also drops the failures that are still real, so the second
command makes Kyverno judge everything again; they are back within a few minutes.

```sh
# The reports of one namespace that hold a result of one policy
namespace=<namespace> policy=<policy>
kubectl -n "$namespace" get policyreports.wgpolicyk8s.io -o json |
  jq -r --arg p "$policy" '.items[] | select(any(.results[]?; .policy == $p)) | .metadata.name' |
  xargs -r kubectl -n "$namespace" delete policyreports.wgpolicyk8s.io
kubectl -n kyverno rollout restart deployment kyverno-reports-controller
```
