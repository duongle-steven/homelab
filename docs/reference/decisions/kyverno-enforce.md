# Kyverno enforcing at admission from the first deploy

Kyverno refuses at admission any pod that breaks Pod Security restricted, uses an unpinned image or one from a registry
not allowed, unless a `PolicyException` beside it in git says why. Replaces: Kyverno in Audit, and two weeks of Audit
planned before Enforce.

## Context

Audit mode finds problems but lets them run. The homelab's first deploys are a test level whose data may be wiped, so
enforcing from the first deploy costs little and proves the policies on production's own workloads early. Kyverno down
must not stop the cluster from healing, and who may grant an exception decides what the policies are worth.

## Decision

- `system/kyverno`: Pod Security restricted, pinned images and allowed registries, refused (`Deny`) and
  fail-closed, except in `kube-system`, `kyverno`, `rook-ceph` and `istio-system`.
- Policies match pods only, and only changes to their spec: controllers are judged in CI by `scripts/ci-check policy`
  (Kyverno's CLI on every render), so Argo CD's syncs and CronJobs survive a Kyverno outage, and a metadata update passes.
- A workload that cannot comply carries a `PolicyException` with `homelab/reason`, a sync wave before it. Only
  Argo CD's application controller and `system:masters` may create one (`exception-admission`, a native policy), and
  apps delivered through Kargo cannot.
- Three admission replicas with a PodDisruptionBudget in production; `KyvernoAdmissionUnavailable` alerts.
- Pod Security Admission `baseline` on every managed namespace as a second layer the API server enforces itself.
- `PolicyReportFail` and `PolicyViolationEvent` alert on new failures, `ImageSignatureRefused` on an image refused for its
  signature.

## Alternatives considered

- **Audit for the first weeks:** a softer start, but production would run things the policies would refuse later.
- **Pod Security Admission alone:** no image rules, and exceptions only per namespace.
- **OPA Gatekeeper:** Rego policies, no image verification of its own, a separate CLI for CI.

## Consequences

- A refused pod shows as its controller's `FailedCreate` event; the fix is in git (the workload, or an exception).
- The sandbox runs Kyverno in its core, so every test run is under Enforce.
- An exception is reviewed like code, since only Argo CD can apply one.

## What would change it

Kubernetes' native `ValidatingAdmissionPolicy` covering image rules and exceptions well enough to drop Kyverno.

## Sources

- [Policy](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-27-policy-design.md)
- [Kyverno Enforce](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md)
- [The policy report alert](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-27-policy-report-alert-design.md)
