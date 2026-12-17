# Policy and security

What keeps a workload within the rules, what proves our images are ours, what watches the cluster while it runs, and
what records who did what. The steps are in [Policy](../how-to/operate/policy.md),
[Supply chain](../how-to/operate/supply-chain.md), [Runtime detection](../how-to/operate/runtime-detection.md),
[Security logs](../how-to/operate/security-logs.md) and [Cluster scan](../how-to/operate/cluster-scan.md).

## Where the work comes from

The security work follows one threat model: what the homelab holds, who might attack it and how, and its gaps, each
closed by a step of its own. A step that closes a gap writes the design that closed it into its spec.
Why: [A threat model orders the security work](../reference/decisions/threat-model.md).

## Admission

Two layers judge every pod.

**Pod Security Admission**, which is part of Kubernetes, enforces `baseline` on every namespace Argo CD manages. It
holds even while Kyverno is down. A namespace whose pods need the node (the mesh, Ceph, the telemetry and Falco agents,
node-exporter, the VPN routers) is `privileged`, and its `PolicyException`s say why.

**Kyverno** enforces the Pod Security Standards at `restricted`, plus two rules of this repository: every image is
pinned, and every image comes from an allowed registry. It refuses a breaking pod at admission, from the first deploy
on.

- It judges pods only. Their controllers are judged before merge by the `policy` check, which runs the same policies
  on the renders. So Argo CD's syncs and the CronJobs keep running while Kyverno is down, and a refused pod is retried
  by its controller.
- It fails closed. While no admission replica answers, new pods are refused, except in the four namespaces Kyverno, DNS,
  Ceph and the mesh need to start. Production runs three replicas, one per node, so a drain or a lost node never stops
  admission.
- An exception is a `PolicyException` beside its workload, in git, with its reason. Only Argo CD's application
  controller and an admin kubeconfig may create one (a native admission policy, which holds while Kyverno is down).
  Argo CD deploys only this repository's sources, so "from Argo CD" means reviewed in a pull request.

Why: [Kyverno enforcing at admission from the first deploy](../reference/decisions/kyverno-enforce.md).

Every pod gets the kubelet's `RuntimeDefault` seccomp profile unless it names another. The in-cluster CI's image
builds (Buildah) need four more system calls. A native `MutatingAdmissionPolicy` gives those pods a narrow `Localhost`
profile, and a `ValidatingAdmissionPolicy` refuses that profile to every other pod in namespace `ci`.
Why: [RuntimeDefault seccomp for every pod](../reference/decisions/seccomp-default.md).

## Our images, and everyone else's

The images this repository builds on GitHub Actions (lab's, Backstage's, Tesseract's model) are signed keyless where
they are built, and their SPDX SBOMs are attested. Kyverno's `verify-*-image` policies check both at admission in
production, so only an image built by that workflow on `master` runs. The in-cluster CI signs our apps' images with
OpenBao's transit key. Its policy audits until Kyverno can read zot.

Every running image, ours or not, is scanned by the Trivy Operator for known vulnerabilities and baked-in secrets. A
pull request's new images are scanned by the basic check `images`.
Why: [Our images signed and verified at admission; every image scanned](../reference/decisions/signed-images.md).

## While it runs

Falco watches every node's system calls through its eBPF probe. It reports what should not happen in a container (a
shell nobody expected, a read of `/etc/shadow`, a binary not in the image, a miner naming its pool) and alerts on error
and above. It blocks nothing: a response comes later, for a short list of near-certain rules, once production's
numbers say which.
Why: [Falco detects at runtime and alerts](../reference/decisions/runtime-detection-falco.md).

## Who did what

The API server's audit log (one policy for the nodes and the sandbox) and OpenBao's audit device go into Loki, beside
the other logs, and are kept 60 days. Loki's ruler alerts on what a person should know about: an exec or a Secret read
by a person, a cluster-admin binding or a `PolicyException` changed outside Argo CD, an anonymous success, an OpenBao
root token, an audit trail gone quiet.
Why: [The API server's and OpenBao's audit logs in Loki](../reference/decisions/audit-logs-in-loki.md).

## The scans

Two scanners are run by hand: kube-bench against the nodes (the CIS benchmark for k3s) and kubescape against the
platform through the API. Each fails on a finding the accepted list does not name. Each also fails when the scan did
not really run, because both tools were seen to report clean while skipping checks:

- kube-bench's image lacks the tools its k3s checks call, so the checks report false results;
- without explicit targets, kube-bench finds no control plane on k3s and skips three sections;
- kubescape can see too little of the cluster.

The targets check each of these. What the scans found, and what was decided for each finding, is recorded in
[Measurements and records](../reference/measurements.md#cluster-scans).
