# Kyverno Enforce Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Kyverno refuses non-compliant pods at admission (fail-closed outside four system namespaces), only Argo
CD from the homelab's own git or an admin kubeconfig can create a `PolicyException`, and Argo CD's admins lose UI
app creation while keeping the incident pause.

**Architecture:** `system/kyverno` switches its chart policies (`ClusterPolicy`, kyverno-policies 3.9.2) and its own
`ValidatingPolicy`s to Enforce/Deny with `failurePolicy: Fail`, autogen off, the webhooks' namespace selector
excluding `kube-system`, `rook-ceph` and `istio-system` (`kyverno` by the chart), three admission replicas in
production. A native `ValidatingAdmissionPolicy` gates `PolicyException`s. `system/argocd-config` declares AppProject
`default` with a fixed `sourceRepos`; `system/argocd` replaces `role:admin` for `homelab-admins` with a role without
`applications, create`.

**Tech Stack:** Kyverno 1.19 (chart kyverno 3.9.2, kyverno-policies 3.9.2), Kubernetes `ValidatingAdmissionPolicy`
(CEL), Argo CD AppProject and RBAC, PrometheusRule with promtool tests, Go offline tests (testify,
`test/internal/render`), Ginkgo e2e specs.

**Spec:** `docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md`

## Global Constraints

- Enforce in the sandbox and production; `verify-lab-image` and `verify-ci-images` stay `validationActions: [Audit]`
  with `failurePolicy: Ignore` and a timeout of at most 10 s.
- Webhook exclusions: exactly `kube-system`, `kyverno`, `rook-ceph`, `istio-system` *(user)*. No other namespace.
- Production: admission controller `replicas: 3`, required anti-affinity on `kubernetes.io/hostname`, PDB
  `maxUnavailable: 1`. Sandbox: 1 replica (no PDB needed).
- Autogen off for every policy (pods only).
- Exception admitters: Argo CD's application controller service account and `system:masters` only; `argocd-server`
  refused.
- `homelab-admins` lose only `applications, create`; the existing `ignoreApplicationDifferences` on
  `/spec/syncPolicy/automated` (root and apps ApplicationSets) stays and is documented as the incident pause.
- Alerts: `KyvernoAdmissionUnavailable` (`critical`, 2m), `KyvernoAdmissionDegraded` (`warning`, 15m),
  `ArgoCDAutoSyncPaused` (`warning`, 24h); all `source: kyverno` except the Argo CD one (routed like other alerts).
- Every commit ends with the session's attribution lines; stage named paths only.

## Review Focus

1. **A fresh cluster's first sync**, where Kyverno's webhook registers while other Applications sync: pods refused
   in that window must start once Kyverno is ready (Task 5's power-cut and fresh runs).
2. **A pod an operator creates** (CloudNativePG instance, Trivy scan Job, the golden path's steps, Argo Rollouts'
   ReplicaSets) breaking restricted: refused in Enforce without a render ever showing it; Task 5 surveys them first.
3. **The admission controller rolling during its own upgrade** (Renovate bumps Kyverno): with fail-closed and one
   replica in the sandbox, Kyverno's own rollout must not refuse its new pod (namespace `kyverno` excluded; asserted
   in Task 1).
4. **A Helm or OCI chart source added by Renovate** to an ApplicationSet outside `sourceRepos`: the offline test fails
   before merge (Task 3).
5. **Argo CD's application controller service account renamed by a chart bump**: the exception policy must match by
   the rendered name; an offline test derives it from `system/argocd`'s render (Task 2).

---

### Task 1: Kyverno in Enforce, fail-closed, autogen off, three replicas

**Files:**
- Modify: `system/kyverno/values.yaml`, `system/kyverno/values-local.yaml` (sandbox/testbed side), `system/kyverno/templates/images.yaml`, `system/kyverno/templates/ci-image-policy.yaml`, `system/kyverno/templates/signed-image-policies.yaml`
- Create (if the chart has no PDB key): `system/kyverno/templates/admission-pdb.yaml`
- Test: `test/offline/kyverno_enforce_test.go` (new)

**Interfaces:**
- Produces: admission controller Deployment `kyverno-admission-controller` (pods labelled `app.kubernetes.io/component: admission-controller`) for Task 4's alert.

- [ ] **Step 1: Find how Kyverno 1.19 evaluates each policy kind.** Read the vendored charts' templates and Kyverno's docs for v1.19: whether `ClusterPolicy` (kyverno-policies) and `ValidatingPolicy` (our templates) go through Kyverno's webhook (then `config.webhooks.namespaceSelector` and `failurePolicy` apply) or are compiled to native `ValidatingAdmissionPolicy` (then the exclusion must be a `matchConstraints.namespaceSelector` on each policy). Record the answer in the ledger; it decides where Step 3 puts the exclusion.
- [ ] **Step 2: Write `TestKyvernoEnforce`** (for env `""` and `"dev"`, via `render.Yq` on `system/kyverno`):
  - every `ClusterPolicy`'s `spec.validationFailureAction` (or each rule's `failureAction`) is `Enforce`, `spec.failurePolicy` is `Fail`, and it carries the annotation `pod-policies.kyverno.io/autogen-controllers: none`;
  - every `ValidatingPolicy` except `verify-lab-image` and `verify-ci-images` has `validationActions: [Deny]` and `failurePolicy: Fail`, and autogen disabled (`spec.autogen` off or its annotation, per Step 1);
  - `verify-lab-image` and `verify-ci-images`: `[Audit]`, `failurePolicy: Ignore`, a webhook timeout ≤ 10;
  - the rendered `kyverno` ConfigMap's webhooks namespace selector excludes exactly `kube-system`, `rook-ceph`, `istio-system` (and the chart's own `kyverno` exclusion stays on), or the per-policy selectors do, per Step 1;
  - no `forceFailurePolicyIgnore` flag on the admission controller;
  - prod: admission controller `replicas: 3`, `requiredDuringSchedulingIgnoredDuringExecution` with `topologyKey: kubernetes.io/hostname`, a PDB selecting it with `maxUnavailable: 1`; dev: `replicas: 1`.
- [ ] **Step 3: Run it, see it fail** — `cd test && direnv exec .. go test ./offline -run TestKyvernoEnforce -count=1` → FAIL on the modes.
- [ ] **Step 4: Implement** per the Global Constraints and Step 1's answer; update the comments in `values.yaml` (no more "Audit (step 15b-1; Enforce is 15b-2)").
- [ ] **Step 5: Run** `TestKyvernoEnforce`, `TestCheckPolicy`, `TestCheckPolicyExceptionWaves` → PASS; `direnv exec . scripts/ci-check policy render` → PASS.
- [ ] **Step 6: Commit** `feat(kyverno-enforce): policies refuse at admission, fail-closed outside the system namespaces`.

### Task 2: Only Argo CD and admins create a PolicyException

**Files:**
- Create: `system/kyverno/templates/exception-admission.yaml` (`ValidatingAdmissionPolicy` + `ValidatingAdmissionPolicyBinding`)
- Modify: `system/argocd-config/templates/delivered-project.yaml` (`namespaceResourceBlacklist` with `kyverno.io/PolicyException`)
- Modify (only if Step 1 finds an aggregation): `system/kyverno/values.yaml` (`rbac` aggregation off for `policyexceptions` into `admin`/`edit`)
- Test: `test/offline/kyverno_enforce_test.go` (`TestPolicyExceptionAdmission`)

**Interfaces:**
- Consumes: Argo CD's application controller service account name, read from `scripts/render-chart system/argocd` (kind `ServiceAccount`, name containing `application-controller`).

- [ ] **Step 1: Check the RBAC aggregation** in the kyverno 3.9.2 chart's ClusterRoles (`rbac.authorization.k8s.io/aggregate-to-admin|edit` with `policyexceptions` write). Ledger the finding.
- [ ] **Step 2: Write `TestPolicyExceptionAdmission`**: the VAP matches `kyverno.io` `policyexceptions` on `CREATE` and `UPDATE`, `failurePolicy: Fail`, binding `validationActions: [Deny]`; its expression, evaluated with a CEL evaluator in Go (`github.com/google/cel-go`, already a dependency of the module if present; otherwise assert on the expression's text) or by `kubectl` dry-run in the e2e task, admits `system:serviceaccount:argocd:<controller SA from the argocd render>` and a user in group `system:masters`, refuses `system:serviceaccount:argocd:argocd-server`, `system:serviceaccount:kargo:kargo-controller` and a user `editor` in group `homelab-editors`; AppProject `delivered`'s `namespaceResourceBlacklist` holds `{group: kyverno.io, kind: PolicyException}`; no Kyverno ClusterRole aggregates `policyexceptions` `create|update|patch` into `admin` or `edit`.
- [ ] **Step 3: Run it, see it fail.**
- [ ] **Step 4: Implement**; the VAP's message names `docs/how-to-guides/policy.md`.
- [ ] **Step 5: Run** the test and `scripts/ci-check render mesh env-config` → PASS.
- [ ] **Step 6: Commit** `feat(kyverno-enforce): only Argo CD and admins create a PolicyException`.

### Task 3: From the homelab's own git only

**Files:**
- Create: `system/argocd-config/templates/default-project.yaml` (AppProject `default`, `sourceRepos` from values, every destination and resource kind as the built-in default allows)
- Modify: `system/argocd-config/values.yaml` (`sourceRepos:` list), `system/argocd/values.yaml` (`rbac.policy.csv`: role `role:homelab-admin`, every `role:admin` permission except `applications, create`; `g, homelab-admins, role:homelab-admin`)
- Create: the `ArgoCDAutoSyncPaused` rule (in `system/argocd-config/templates/prometheus-rule.yaml` or beside Argo CD's ServiceMonitors)
- Test: `test/offline/argocd_test.go` (`TestArgoCDSourceRepos`, `TestArgoCDAdminCannotCreate`, `TestArgoCDAutoSyncPausedRule`)

- [ ] **Step 1: Write the tests.**
  - `TestArgoCDSourceRepos`: for prod and dev, every `repoURL` of every source of both ApplicationSets' templates (after resolving the cluster Secret's `repository` annotation as `scripts/env-values` does: the seed for dev, `http://forgejo-http.forgejo:3000/ops/homelab` for prod) and Forgejo's `ops/releases` matches a pattern of AppProject `default`'s `sourceRepos` (Argo CD's glob semantics: `*` and `**`), and the list holds no bare `*`.
  - `TestArgoCDAdminCannotCreate`: `policy.csv` maps `homelab-admins` to a role that has `applications, update|sync|override|delete|action/*`, `exec, create`, `logs, get` on `*/*` and has no `applications, create` and no `*` action on `applications`; `homelab-admins` is not mapped to `role:admin`.
  - `TestArgoCDAutoSyncPausedRule`: promtool case: an `argocd_app_info{autosync_enabled="false"}` series for 25h fires `ArgoCDAutoSyncPaused` with the app's name; 23h does not.
  - Both ApplicationSets keep `ignoreApplicationDifferences` with `/spec/syncPolicy/automated` (already true: pin it).
- [ ] **Step 2: Run, see them fail** (no default project template, admins on `role:admin`).
- [ ] **Step 3: Implement**. `sourceRepos` patterns: the seed repository (from `global.seedRepository`), `http://forgejo-http.forgejo:3000/ops/*`, app-template's chart repository, and any other chart source the test finds. A comment says the test lists them.
- [ ] **Step 4: Run** the three tests and `TestArgoCD*` → PASS; `scripts/ci-check render env-config` → PASS.
- [ ] **Step 5: Commit** `feat(kyverno-enforce): Argo CD deploys only the homelab's git; admins pause but do not create apps`.

### Task 4: Kyverno's admission alerts

**Files:**
- Modify: `system/kyverno/templates/prometheus-rule.yaml` (two rules), `test/offline/fixtures/` (new `kyverno-admission-rule-tests.yaml`)
- Test: `test/offline/kyverno_enforce_test.go` (`TestKyvernoAdmissionRules`)

- [ ] **Step 1: Write the test** (promtool like `TestPolicyReportRule`): `kube_deployment_status_replicas_available{namespace="kyverno",deployment="kyverno-admission-controller"}` at 0 for 3m fires `KyvernoAdmissionUnavailable` (`severity: critical`, `source: kyverno`); at 2 of 3 desired for 16m fires `KyvernoAdmissionDegraded` (`warning`); at 3 of 3 nothing fires. Each description says new pods outside the four system namespaces are refused while it fires.
- [ ] **Step 2: Fail, Step 3: implement, Step 4: pass** (`go test ./offline -run TestKyvernoAdmissionRules`).
- [ ] **Step 5: Commit** `feat(kyverno-enforce): alerts when admission stops answering`.

### Task 5: Prove it on the sandbox

**Files:**
- Modify: `test/e2e/policy_test.go` (or a new `test/e2e/policy_enforce_test.go`, family `policy`), PolicyExceptions or fixes the survey finds, `test/scopes.yaml` if a new spec file needs a path

- [ ] **Step 1: Survey under Audit first.** On the current `dev` sandbox state (before Tasks 1–4 sync), `just dev --full` split into batches (`--tests`, memory `split-heavy-sandbox-runs`), then `kubectl get policyreports -A -o json | jq` for `fail` results on pods no render shows. Ledger each with its fix (securityContext) or a `PolicyException` beside its component with `homelab/reason` and a wave below its workloads; commit those first.
- [ ] **Step 2: Write the e2e spec `PolicyEnforce`** (Label `sandbox`, `policy`): in a fresh namespace,
  - a bare pod breaking restricted (no `runAsNonRoot`) is refused by the API server with a Kyverno message;
  - a Deployment breaking restricted is accepted and its ReplicaSet reports `FailedCreate` with Kyverno's message (autogen off);
  - a service account bound to a Role allowing `create` on `policyexceptions` cannot create one (the VAP's message); the admin kubeconfig can (then deletes it);
  - scale `kyverno-admission-controller` to 0: a new pod in the test namespace is refused (fail-closed) and one in `kube-system` is admitted (then deleted); scale back to its replicas: the refused Deployment's pod becomes Running within 5 minutes;
  - a root Application's auto-sync turned off with `kubectl patch` stays off for 2 minutes (the ApplicationSet does not revert it), and turning it on resumes.
- [ ] **Step 3: Run** `just dev --tests 'policy || policy-alerts'` → PASS.
- [ ] **Step 4: The whole suite under Enforce**: `just dev-fresh` in batches (`--tests` per group, then the `alone` specs `node-power-cut`, `node-restart`, `backup-restore`, `rotation`) → all pass; ledger the recovery times of the power cut and restart against their limits.
- [ ] **Step 5: Commit** the spec and any fixes.

### Task 6: Docs and records

**Files:**
- Modify: `docs/how-to-guides/policy.md`, the Argo CD guide (`docs/how-to-guides/` where Argo CD's access is described), `docs/superpowers/specs/2026-11-14-threat-model-design.md` (G1 done), `CLAUDE.md` (Roadmap 12b-3a step 1 done; production checklist: the two signature policies to `Deny`/`Fail` after the first release, Enforce first meets production's operator pods, the three admission replicas first run there), `docs/superpowers/deferred-minors.md`

- [ ] **Step 1: Write** the refusal and exception procedure, the four excluded namespaces, the outage alerts and what to do, the incident pause (turn auto-sync off on one Application, fix, put the fix in git, turn it on; `ArgoCDAutoSyncPaused` after 24h), "applications come from git".
- [ ] **Step 2: Run** `direnv exec . mkdocs build --strict` → no warnings.
- [ ] **Step 3: Commit** `docs(kyverno-enforce): the guide and records`.

### Task 7: Final review and PR

- [ ] **Step 1:** `direnv exec . scripts/ci-check all` → PASS (stop the sandbox and testbed first if the offline tests time out).
- [ ] **Step 2:** a fresh reviewer subagent over the branch against the spec and this Review Focus; fix Critical/Important with a failing test first.
- [ ] **Step 3:** PR into `dev` (no `sandbox` label: the local sandbox proved it), merge on green `checks`.
