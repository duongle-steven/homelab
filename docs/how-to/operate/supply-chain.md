# Supply chain

What runs in the cluster is watched for known vulnerabilities and baked-in secrets, our own image is signed where it is
built, and the workflows that build it are checked on every pull request (step 15e,
`docs/superpowers/specs/2026-10-29-supply-chain-design.md`).

| What | Where | Checks |
|---|---|---|
| Images already running | the Trivy Operator (`system/trivy-operator`) | CVEs, fixed or not, at HIGH and CRITICAL; secrets inside images |
| Images new in a pull request | the basic check `images` ([CI](ci.md)) | CRITICAL CVEs with a fix |
| lab's image | `.github/workflows/lab-image.yaml`, Kyverno's `verify-lab-image` | a keyless signature and an SPDX SBOM from that workflow on `master` |
| Tesseract's Vietnamese model (paperless's OCR) | `.github/workflows/tessdata-image.yaml`, Kyverno's `verify-tessdata-image` | the same, read from the pod's image volumes |
| GitHub Actions workflows | the basic check `workflows` (zizmor, offline) | template injection, dangerous triggers, unpinned actions, credentials left in the checkout |

Manifests are Kyverno's ([Policy](policy.md)) and the cluster's configuration is kube-bench's and kubescape's
([Cluster scan](cluster-scan.md)): the operator's config audit, RBAC, infra and compliance scanners are off.

## The Trivy Operator

The operator scans each image a workload runs, once, and again when the image changes or its report is a day old. One
Trivy server in namespace `trivy-operator` keeps the vulnerability database (from `ghcr.io/aquasecurity/trivy-db`:
about 80 MB to download, 1.77 GB unpacked) on its own 4Gi volume, never backed up, so a new pod downloads it only when
it is stale (on an emptyDir every new pod wrote it again); the scan Jobs ask it. The scans
pull the images from their registries (egress 443). In the sandbox one Job runs at a time, with memory limits
(`values-local.yaml`, the testbed too). Measured there: a scan Job peaks under 80Mi (the server does the work), the server at about
100Mi, the operator at about 160Mi.

The server answers `/healthz` only once its database is in place, and the chart's liveness probe (10 failures 10s apart,
not configurable) used to kill it mid-download whenever the download took over 100s, so it downloaded again at every
restart: 19 restarts and about 2GB written to the node's disk during one sandbox suite (2026-11-15), the disk etcd
uses, until k3s lost its lease.

`templates/server-startup-probe.yaml` fixes it without touching the chart: a native
`MutatingAdmissionPolicy` gives the server's container a startup probe of up to 10 minutes, and liveness only starts
after it. Set aside: the volume alone (the first kill leaves the database half written, so every restart still downloads it;
the volume is kept for the other reason above), a StatefulSet of our own for the server (one more thing to keep), and a
longer liveness timeout (the chart does not template it). The policy syncs one wave before the server, or a fresh
cluster's first server pod is made without it.

```sh
kubectl get vulnerabilityreports -A                 # one per container image, with its counts
kubectl get vulnerabilityreports -n <ns> <name> -o yaml
kubectl get exposedsecretreports -A
```

Grafana's dashboard **Security** lists every finding, HIGH included.

### Alerts

They reach ntfy and Telegram like every alert ([Alerts](alerts.md)), after an hour:

| Alert | Fires when | Do |
|---|---|---|
| `ImageCriticalVulnerability` | a running image has a CRITICAL CVE with a fixed release | bump the image |
| `ImageCriticalVulnerabilityUnfixed` | a running image has a CRITICAL CVE with no fix | decide: accept it (below) or replace the app |
| `OwnImageHighVulnerability` | an image our own CI built has a HIGH CVE, with a fix or not | bump the library or the base image in its repository (its Renovate may already have opened the pull request), or accept it (below) |
| `ImageExposedSecret` | a secret was found inside a running image | `kubectl get exposedsecretreports -n <ns>`; rotate it if it is ours |
| `ImageScanMissing` | a running ReplicaSet, StatefulSet or DaemonSet has had no report for 6 hours: its scans fail (out of memory, timed out, an image it cannot pull), so it would show no finding | read the operator's log for the workload (`kubectl logs -n trivy-operator deploy/trivy-operator`); a log that never names it means the operator dropped it (one of its controllers took another's scan result, a bug seen in the sandbox with 0.36.1): `kubectl annotate -n <ns> <kind> <name> homelab/trivy-rescan=$(date +%s) --overwrite` queues its scan |

HIGH findings in others' images alert on nothing: base images carry many, and they would bury these.
Trivy reads a compiled program's libraries only when the program lists them: Go's do, Rust's when built with
[`cargo auditable`](https://github.com/rust-secure-code/cargo-auditable), so build our own Rust apps with it.
MEDIUM and lower are not scanned, and neither is a Rust hole only RustSec knows (Trivy reads GitHub's advisories):
for those, Renovate's nightly look at the libraries an app names itself, and its weekly lock file update for the rest.
A rollout leaves the old ReplicaSet at 0 replicas, with its report, as the Deployment's history: the alerts and the
dashboard leave those out.

### Accepting a finding

When no image fixes a CVE yet (or the fix is not reachable here), accept it in `system/trivy-operator/values.yaml`
under `trivy.ignoreFile.vulnerabilities`, and the same entry in `.trivyignore.yaml` (read by the basic checks):

```yaml
        - id: CVE-2026-12345
          statement: >-
            <package and version> in <image and tag> (the latest): why it cannot be exploited here, or what limits
            it (default-deny egress, mTLS, Pod Security, who can reach the app). Bump when <image> is rebuilt
          expired_at: "2026-12-31T00:00:00Z"
```

- `expired_at` at most 90 days away. In `values.yaml` write it in RFC 3339 and quoted: the chart writes the file with
  `toYaml`, which turns a bare date into a string, and Trivy reads a string only in RFC 3339 (any other form stops
  every scan Job). `.trivyignore.yaml` keeps the bare date.
- Trivy ignores by id: one entry hides that CVE in every image. Name every image it covers in the statement.
- The operator reads Trivy's settings only at start: `TestTrivyOperatorRender` prints the new value of the pod
  annotation `homelab/trivy-config` (in `values.yaml` and `values-local.yaml`), which restarts it when Argo CD syncs.
- An expired entry no longer applies: the finding is reported and alerts again.
- The operator applies the ignore file only to new scans, and rescans a report once it is a day old
  (`OPERATOR_SCANNER_REPORT_TTL`): to clear an alert now, delete the workload's reports and it is scanned again
  (`kubectl delete vulnerabilityreports -n <ns> -l trivy-operator.resource.name=<workload>`).

`TestTrivyOperator` fails while any running image in the sandbox has a CRITICAL finding that is neither fixed nor
accepted.

## lab's image: signature and SBOM

`.github/workflows/lab-image.yaml` builds lab's image on `master`, generates its SBOM with Syft (SPDX), signs the image
by digest with cosign keyless (GitHub's OIDC token, Sigstore's Fulcio and Rekor) and attests the SBOM. No key is kept.

```sh
cosign verify ghcr.io/duongle-steven/homelab-lab@sha256:<digest> \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity https://github.com/duongle-steven/homelab/.github/workflows/lab-image.yaml@refs/heads/master
cosign verify-attestation --type spdxjson <same arguments>
```

Kyverno's `ImageValidatingPolicy` `verify-lab-image` (`system/kyverno/templates/signed-image-policies.yaml`, production
only: the sandbox runs lab's image built from the checkout, unsigned) checks both for every pod running
`ghcr.io/duongle-steven/homelab-lab`. Since the first release signed (v0.8.0) it refuses an image without them at
admission, fail-closed like every other policy, on pods only (not their controllers), with Kubernetes' longest webhook
timeout, 30 s: production's verification took 6 to 12 s. While Sigstore or GitHub cannot answer, a new pod of lab's
image waits and its controller retries (the rotation's CronJob alerts if a night's run never starts). Its last results:

```sh
kubectl get policyreports -n secrets-rotation -o yaml | grep -B2 -A6 verify-lab-image
```

In the sandbox, `TestSupplyChain` proves the same path with zot: it signs a test image with a key it generates, runs a
signed and an unsigned pod under an Audit policy with that key, and expects the unsigned pod's `fail` (Kyverno keeps
no `pass` results, `--allowedResults`). Kyverno's admission and reports controllers trust the sandbox CA for that
(`system/kyverno/values-local.yaml`).

Tesseract's Vietnamese model for paperless's OCR is an image too (`tessdata/Dockerfile`: the model and its licence,
downloaded at a pinned commit with their sha256), built, signed and attested the same way by
`.github/workflows/tessdata-image.yaml`. paperless mounts it as an image volume, not a container, so
`verify-tessdata-image` reads the pod's image volumes (an `images` extractor), and `require-pinned-images` and
`allowed-registries` judge image volumes like containers. After its first build on `master`, check that the package
`homelab-tessdata-vie` answers an anonymous pull, as lab's and Backstage's do (a new package can start private: then
paperless's pod cannot pull it and Kyverno cannot read its signature); if not, make it public in the package's settings.

Our own apps' images are signed by the in-cluster CI's golden path with OpenBao's transit key `ci-signing`
([In-cluster CI](in-cluster-ci.md)). Kargo checks that signature before an image reaches production
([App delivery](app-delivery.md)).

## Workflows

`scripts/ci-check workflows` runs `zizmor --offline .github/`; any finding fails it. Fix it, or ignore it in
`.github/zizmor.yml` with the reason ([CI](ci.md)).
