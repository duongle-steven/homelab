# 12b-3a, step 1: Kyverno Enforce from the first production deploy

The threat model's G1 (`docs/superpowers/specs/2026-11-14-threat-model-design.md`), changed on 2026-11-29 *(user)*:
production starts in Enforce instead of two weeks of Audit. The first production deploys hold no real data and can be
wiped, so a pod Enforce wrongly refuses costs one `PolicyException` and a reinstall. Brainstormed with the user on
2026-11-29 (CLAUDE.md's Roadmap, 12b-3a).

## Why

In Audit, Kyverno reports but blocks nothing. Pod Security Admission `baseline` already refuses the worst
(privileged, host paths and namespaces, dangerous capabilities), and every workload from git passes the same policies
in the pull request (`scripts/ci-check policy`). What Audit leaves open is what no render shows: pods an operator or a
person creates (CloudNativePG's instances, Trivy's scans, the golden path's steps, `kubectl run`), and anything a
foothold in the cluster would start. Enforce limits what that foothold can run. It does not stop the internet's bots:
there is no inbound port.

Two weaknesses come with Enforce and are fixed here too:
- `failurePolicy: Ignore` (`forceFailurePolicyIgnore`): a dead or overloaded Kyverno admits everything, and an attacker
  who can create pods can try to make it so.
- `PolicyException`s are honoured in every namespace (`policyExceptions.namespace: "*"`): whoever can create one in a
  namespace excuses themselves there.

## Goals

- Every Kyverno policy refuses at admission (`Enforce`, or `Deny` for the `ValidatingPolicy` kinds) in every
  environment that runs Kyverno (the sandbox and production; the testbed runs none), except the two signature
  policies (below).
- A Kyverno outage refuses new pods outside the excluded system namespaces (fail-closed), and the cluster still
  recovers by itself from a node restart or a power cut.
- Losing or draining one node never stops admission in production.
- Only Argo CD (from git) and `homelab-admins` can create or change a `PolicyException`.
- A person hears it when admission stops working.

## Non-goals

- New policies. The set stays 15b-1's (Pod Security restricted, pinned images, allowed registries, the image
  signatures).
- Enforcing `verify-lab-image` and `verify-ci-images` before the first release from `master` signs lab's image and
  the golden path signs its images in production: they stay in Audit, and CLAUDE.md's production checklist says when
  to switch them.
- The golden path's pods rendered for the policy check (10f's deferred minor): Enforce at admission covers them now.

## Anti-goals

- A cluster that cannot come back after a power cut because Kyverno waits for something that waits for Kyverno.
- A second list of accepted failures outside the `PolicyException`s.
- An Enforce that a person with a namespace's edit rights (an editor, user `kargo`'s token) can switch off for their
  namespace.

## Approaches

On what a Kyverno outage does *(user, 2026-11-29)*:

1. **Fail-open** (`Ignore`, today): the cluster never waits for Kyverno, but an outage, accidental or caused, admits
   anything Pod Security `baseline` allows.
2. **Fail-closed except the system namespaces** *(chosen)*: `kube-system`, `kyverno`, `rook-ceph` and `istio-system`
   stay outside the webhooks (Pod Security `baseline` or `privileged` still applies there), so Kyverno itself, DNS,
   Ceph and the mesh start without it; elsewhere a new pod waits until Kyverno answers. After a power cut most pods
   are not new (the kubelet restarts the pods it already has, without admission); new ones (replacements for a node
   gone more than about five minutes, Jobs, rollouts) are retried by their controllers and start once Kyverno is
   ready.
3. **Fail-closed everywhere**: Kyverno depends on the node, DNS and its image; refusing their pods while Kyverno is
   down can deadlock the recovery.

## Decisions *(user, 2026-11-29)*

- Enforce from the first production deploy, in the sandbox too (the suite then proves Enforce), the two signature
  policies excepted.
- Fail-closed, the webhooks excluding `kube-system`, `kyverno`, `rook-ceph` and `istio-system`.
  Only these four *(user, 2026-11-29, after the builder check)*: Blocky and the alert path (Prometheus, Alertmanager,
  ntfy) stay enforced. Losing every Kyverno replica while exactly their pods are recreated is unlikely with three
  admission replicas and their own replicas and PDBs, and an excluded namespace would keep only Pod Security
  `baseline` (`monitoring-system` runs a privileged node-exporter).
- Production runs three admission controller replicas, one per node (required anti-affinity) with a
  PodDisruptionBudget of one unavailable; the reports and cleanup controllers keep one (not on the admission path).
  The sandbox keeps one (one node).
- Only Argo CD and `homelab-admins` create `PolicyException`s; user `kargo` (AppProject `delivered`) cannot deliver one.
- "From git" means from the homelab's own repositories *(user, 2026-11-29)*:
  - Argo CD's project `default` accepts only the repositories its Applications use: the seed on GitHub, Forgejo's
    `ops/homelab` and `ops/releases`, and the chart repositories the ApplicationSets name as sources (app-template's).
    An offline test fails when an Application's source is not on the list.
  - `homelab-admins` keep sync, update, delete, live edits (`update/*`, `delete/*`: Argo CD 3 no longer gives them
    with `update` and `delete`) and exec, but lose `applications, create` and `override`: an Application comes from
    an ApplicationSet in git, never from the UI, and an override would let the application controller apply local
    manifests or another revision, PolicyExceptions included (final review, 2026-12-01).
  - An incident can still pause one Application: the ApplicationSets ignore differences in `/spec/syncPolicy`
    (`ignoreApplicationDifferences`), so an admin who turns auto-sync off is not reverted. Fix live, put the fix in
    git, turn auto-sync back on (`docs/how-to-guides/policy.md` and the Argo CD guide).
  - `ArgoCDAutoSyncPaused` (`warning`) when an Application has had auto-sync off for 24 hours.
- When G6 brings `kubectl` through Kanidm OIDC, the exception admission policy also admits the group `homelab-admins`
  from Kanidm's token, and `system:masters` becomes break-glass only. A hand-made exception is not pruned by Argo CD (it
  manages no such object), so 15c's alert on `PolicyException` changes outside Argo CD stays the detection.

## Design *(Claude's calls)*

- **Modes** (`system/kyverno`): `kyverno-policies.validationFailureAction: Enforce`; the repository's own
  `ValidatingPolicy`s (`templates/images.yaml`) `validationActions: [Deny]`; `verify-lab-image` and
  `verify-ci-images` keep `[Audit]` with a comment naming the condition for `[Deny]`. `kyverno-policies.failurePolicy:
  Fail` and `features.forceFailurePolicyIgnore.enabled: false`.
- **Excluded namespaces**: the chart's `config.webhooks.namespaceSelector` (`NotIn`) lists `kube-system`,
  `rook-ceph` and `istio-system`; `kyverno` is excluded by the chart itself (`excludeKyvernoNamespace`). The same list
  goes into the policies' own match conditions where a `ValidatingPolicy` is evaluated outside Kyverno's webhook (the
  builder checks how Kyverno 1.19 runs each kind: a `ValidatingPolicy` may be compiled into a native
  `ValidatingAdmissionPolicy`, which ignores Kyverno's webhook selector and whose `failurePolicy` is its own).
  `kube-system`'s exceptions (`templates/kube-system-exceptions.yaml`) stay: the background scan still reports there.
- **Replicas**: `admissionController.replicas: 3` in `values.yaml`, `1` in `values-local.yaml`'s sandbox side (or
  `values-dev.yaml`), a required `podAntiAffinity` on `kubernetes.io/hostname` and a PodDisruptionBudget
  (`maxUnavailable: 1`, the chart's or a template).
- **Who creates exceptions**:
  - Kyverno honours exceptions in every namespace still (they live beside what they excuse), and a native
    `ValidatingAdmissionPolicy` (`system/kyverno/templates/exception-admission.yaml`; native so it holds while Kyverno
    is down) refuses a `PolicyException` create or update unless the requester is Argo CD's application controller's
    service account or in `system:masters` (k3s's admin kubeconfig: the API server has no OIDC, so that is what an
    admin is until G6). Argo CD's `argocd-server` (live edits and resource actions in the UI) is refused: an exception
    comes from git *(Claude's call, from the builder check)*.
  - AppProject `delivered` (`system/argocd-config`) blacklists `kyverno.io/PolicyException`, so a release file
    cannot carry one even through Argo CD.
  - Kyverno's default ClusterRoles that aggregate `policyexceptions` write into `admin`/`edit` are checked and, if they
    do, overridden (the builder reads the chart's `rbac` values).
- **Pods only, not their controllers** *(Claude's call, from the builder check: the anti-goal on recovery)*: Kyverno's
  autogen also checks each pod rule on Deployments, StatefulSets, DaemonSets, Jobs and CronJobs. Fail-closed on those
  would refuse Argo CD's applies during an outage (a sync Argo CD gave up is not retried for the same revision) and the
  CronJob controller's Jobs (a missed rotation or backup run). Autogen goes off; pods are refused at creation and their
  controllers retry, and the controllers' specs are still checked before merge by `scripts/ci-check policy`.
- **The signature policies stay fail-open** *(Claude's call)*: in Audit, `verify-lab-image` (Sigstore, GitHub, ghcr) and
  `verify-ci-images` (zot) keep `failurePolicy: Ignore` and a short timeout, so a slow signature service never refuses
  a pod for a policy that only audits; `Deny` and `Fail` come together after the first release signs.
- **Alert**: `KyvernoAdmissionUnavailable` (a `PrometheusRule` in `system/kyverno`, `severity: critical`): no
  ready admission controller endpoint for 2 minutes (kube-state-metrics' `kube_deployment_status_replicas_available`),
  past the night's mute like Kyverno's other alerts (`source: kyverno`). `KyvernoAdmissionDegraded` (`warning`): fewer
  than desired for 15 minutes.
- **What Enforce refuses first**: before the switch, every Application's renders already pass `scripts/ci-check
  policy`. Pods no render shows are listed from the sandbox's PolicyReports after a full suite under Audit
  (`kubectl get policyreports -A`, results `fail`), and each gets a fix or a `PolicyException` with its reason and
  wave before the switch. Production's own (Ceph is excluded; cloudflared, the VPN routers, jellyfin, kube-vip and
  Renovate's initContainer render, so `ci-check policy` covers them) are found by the first deploys.

## Tests

- Offline (`test/offline`): every Application's sources within project `default`'s `sourceRepos`; `homelab-admins`
  without `applications, create`; the ApplicationSets ignoring `/spec/syncPolicy`; every policy's mode as above; the webhook configuration's namespace selector; the
  exception admission policy's expression (allowed: Argo CD's controller, `homelab-admins`; refused: a namespace
  admin); the AppProject's blacklist; three replicas with anti-affinity and a PDB in production, one in the sandbox;
  the alerts with promtool cases.
- Sandbox (`test/e2e`, family `policy`):
  - a pod breaking restricted is refused at creation, with the policy's message;
  - a pod allowed by a `PolicyException` from git starts;
  - a `PolicyException` created by a service account the test grants `create` on `policyexceptions` in its namespace
    (RBAC allows it, so the refusal is the admission policy's) is refused, and as the admin kubeconfig accepted;
  - a Deployment whose pods break restricted is accepted by the API server and its ReplicaSet reports the refusal
    (autogen off);
  - with the admission controller scaled to zero, a new pod in an app namespace is refused and one in `kube-system`
    is admitted; scaled back, the refused pod's controller starts it;
  - `TestPolicy` expects no `fail` result in the repository's workloads;
  - an Application whose auto-sync an admin turns off stays off (the ApplicationSet does not revert it), and turning
    it back on resumes syncing.
- The whole suite under Enforce (`just dev-fresh`, split into batches by `--tests` as the sandbox's memory needs),
  `TestNodePowerCut` and `TestNodeRestart` included: the recovery stays within their limits.

## Found on the sandbox (2026-12-01)

- **Kyverno's `config.matchConditions` reach only its own webhooks** (exceptions, global context), not the
  ValidatingPolicies'. Pods-only at admission is therefore a matchCondition on every policy
  (`request.resource.resource == 'pods'`: the chart's `vpolExclude.matchConditions`, ours in `templates/images.yaml`).
- **A Kyverno stopped gracefully removes its webhook configurations** (scaled to zero, they were gone within 10 s and
  admission was open), and puts them back when it starts. Fail-closed holds for what an outage usually is (a crash, out
  of memory, a lost node, an unreachable Service: shown on the sandbox by pointing `kyverno-svc` at no pod), not for a
  deliberate scale-down, which only someone with rights on namespace `kyverno` can do. Accepted *(Claude's call)*: the
  three replicas and their PDB keep drains from evicting them all, and the guide says never to scale it down to
  unblock a deploy.
- **The repository's PolicyExceptions are `policies.kyverno.io/v1`** (the ValidatingPolicies'), so the exception
  admission policy and AppProject `delivered` cover both groups.

## Docs and records

- `docs/how-to-guides/policy.md`: Enforce, what a refusal looks like, the exception procedure (in git, beside the
  workload, its wave; never `kubectl apply` by hand), the excluded namespaces, the outage alert and what to do.
- The threat model's G1: done; CLAUDE.md's Roadmap (12b-3a's first step done) and production checklist (the two
  signature policies' switch to Deny after the first release; Enforce first meets production's pods there).
- `docs/superpowers/deferred-minors.md`: what this step defers.

## Left to the builder

- The exact chart keys of kyverno 3.9.2 for the webhook selector, the replicas, the PDB and the RBAC aggregation.
- How Kyverno 1.19 evaluates each policy kind (its webhook or native admission) and so where the exclusion and the
  failure policy must also be set.
- The name of Argo CD's application controller service account and how the admission policy matches it.
