# Docs PR 3b: the decision records Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace upstream's placeholder `reference/architecture/decision-records.md` with one record per decision that
holds today, consolidated from the 81 specs and `CLAUDE.md`'s roadmap, each checked against the code, and a test that
keeps their format and sources honest.

**Architecture:** One Markdown file per record in `docs/reference/decisions/`, named `<slug>.md`, grouped on an index
page by the Explanation's areas. An offline Go test (`test/offline/decision_records_test.go`) reads every record and
fails on a missing or out-of-order section, a source naming a spec that does not exist, or a record absent from the
index or the nav. The old page redirects to the index.

**Tech Stack:** Markdown, mkdocs-material (`mkdocs build --strict`), mkdocs-redirects, Go (testify) offline tests.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md` (section "6. Reference", "Decision records"; "Left to the
builder", last item; Anti-goals).

## Global Constraints

- "One record per decision that holds today, in one format: context, decision, alternatives considered, consequences,
  what would change it, and the specs it comes from."
- "A decision a later step replaced gets one record, for the decision that holds now, and that record names what it
  replaced."
- "Which decision records to write. The rule: one per decision that a reader of the tutorial or explanation would ask
  'why?' about."
- "Every page is reviewed against the code and states what the code does today": each claim a record makes about the
  repository (a path, a setting, a number) is checked in the checkout before it is written.
- No household app choices and no open weakness of the real home (`CLAUDE.md`, "Open weaknesses stay private";
  `CLAUDE.local.md` is never quoted). Apps are described as a catalog.
- The specs stay off the site (`exclude_docs: superpowers/`): a record links its specs by their GitHub URL,
  `https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/<file>`.
- No `Explanation` or `How-to` page is rewritten here (PR 4); the old decision-records page is replaced by a redirect.
- Each record is short: a reader gets the why in under a page. A decision's mechanics belong to Explanation and
  How-to, which link here.

## The record format (exact)

```markdown
# <Decision, stated as what holds: "Istio's ambient mesh with strict mTLS">

<One sentence: what was decided.> Replaces: <what it replaced, or "nothing">.

## Context
## Decision
## Alternatives considered
## Consequences
## What would change it
## Sources
```

`## Sources` is a bullet list. Each bullet is a link to a spec by its GitHub URL, the literal
`` `CLAUDE.md`, roadmap step <N> `` for a decision recorded only there, or the literal
`Upstream's decision records (khuedoan/homelab)` where the record carries upstream's reasoning. At least one bullet.

**Upstream's records** *(user, 2026-12-16)*: where this homelab holds the same decision as upstream's
`docs/reference/architecture/decision-records.md` (`git show upstream/master:docs/reference/architecture/decision-records.md`),
the record copies its text, corrected against this checkout and written in the docs' voice (no "I"), and names
upstream in Sources. No link or commit pin. Where this homelab chose differently, upstream's choice is an alternative
with the reason it was not taken. Upstream's historical decisions get no record: a relevant one is named on a
"Replaces:" line (Fedora and Ansible, VolSync, Dex, Woodpecker).

## The records (slugs, by area)

| Area | Slug | Decision | Main specs |
|---|---|---|---|
| GitOps | `wrapper-charts-and-applicationsets` | wrapper charts synced by ApplicationSets, rendered and checked offline, not Argo CD Applications in OpenTofu | apps-layout, infra, argocd-cluster-secret |
| GitOps | `apps-as-app-template-values` | each app is one app-template values file | apps-layout |
| GitOps | `argocd-bootstrapped-by-opentofu` | Argo CD does not manage itself; OpenTofu bootstraps it and writes the cluster Secret it reads | ci-sandbox, argocd-cluster-secret |
| GitOps | `crds-outside-the-components` | every CRD from `system/crds`, applied before the ApplicationSets | sandbox-groups |
| GitOps | `settings-in-config-json` | where the homelab runs lives only in `infra/<env>/cluster/config.json` | network-config, env-settings |
| GitOps | `opentofu-and-terragrunt` | OpenTofu with Terragrunt, state encrypted on R2 with a lock | infra, state-r2, state-s3-lock, workstation-secrets |
| GitOps | `production-reads-forgejo` | production syncs a Forgejo repository that only an explicit, verified push updates | forgejo-deploy, forgejo |
| GitOps | `releases-by-tag` | trunk-based, a release is a proven tag, production deploys only tags | releases-by-tag |
| GitOps | `just-and-lab` | `just` for recipes, `lab` (Go) only for commands with state and decisions | just; upstream |
| GitOps | `nix-dev-shell` | every tool from the flake's dev shell, pinned, no Docker wrapper | `CLAUDE.md` step 14c; upstream |
| Network | `k3s-networking-defaults` | k3s's Flannel, kube-proxy and network policy, no Cilium | k3d-istio, kind-cilium-sandbox |
| Network | `istio-ambient-mesh` | Istio ambient mode, strict mTLS everywhere managed | istio-ambient, mesh-node-restart, mesh-watchdog, istio-cni-k3s-name |
| Network | `gateway-api-on-istio` | Gateway API served by Istio, no Ingress | gateway-api, k3d-istio |
| Network | `default-deny` | default-deny ingress (AuthorizationPolicy, NetworkPolicy) and egress | mesh-authorization, egress |
| Network | `public-path-through-cloudflare` | public apps only through the Cloudflare Tunnel and Gateway `public`'s allow-list | cloudflare, public-surface, blog |
| Network | `lan-dns-blocky` | Blocky answers the LAN apps' names and filters; nodes resolve over strict DoT | lan-dns |
| Network | `node-traffic-encrypted` | flannel's `wireguard-native` between nodes, node ports limited to nodes | lan-encryption, node-ports |
| Network | `tailnet-for-remote-access` | Tailscale managed by OpenTofu until a VPS hosts Headscale | tailnet-opentofu |
| Secrets | `openbao-behind-eso` | OpenBao behind External Secrets, not an injecting webhook | openbao, infra-secrets, generated-secrets |
| Secrets | `rotation-catalog` | every secret in a catalog, rotated by `lab secrets rotate` | secrets-rotation |
| Identity | `kanidm-oidc` | Kanidm through kaniop, apps use its OIDC directly (Dex dropped) | sandbox-identity, kanidm-sso, sandbox-sso |
| Identity | `passkeys-only` | passkeys are the only credential for people | kanidm-passkey |
| Security | `kyverno-enforce` | Kyverno enforcing from the first deploy, pods only at admission, exceptions restricted | policy, kyverno-enforce, policy-report-alert |
| Security | `runtime-detection-falco` | Falco detects and alerts, responds to nothing | runtime-detection |
| Security | `signed-images` | images signed and verified at admission; Trivy scans | supply-chain, detection |
| Security | `seccomp-default` | `RuntimeDefault` for every pod, a narrow profile for Buildah | buildah-seccomp |
| Security | `audit-logs-in-loki` | k3s's and OpenBao's audit logs in Loki, alerted by its ruler | security-logs |
| Security | `threat-model` | the threat model drives the security steps' order | threat-model |
| Observability | `logs-and-traces` | Loki and the OpenTelemetry Collector (and Tempo), not Promtail or Alloy | logs, opentelemetry |
| Observability | `kiali-read-only` | Kiali as a read-only mesh view | kiali |
| Storage | `rook-ceph` | Rook-Ceph on the nodes' own disks | staging, staging-platform, production-nodes |
| Storage | `velero-volume-backups` | Velero backs up volumes only; restore by command; read-only until enabled | backups |
| Storage | `locked-backup-mirror` | a second, locked copy on a separate provider | backup-mirror |
| Storage | `forgejo-on-cloudnative-pg` | Forgejo (not Gitea) on CloudNativePG | forgejo, backups |
| CI and delivery | `ci-on-github-actions` | this repository's CI on GitHub Actions, checks in the dev shell, the sandbox on demand | ci-checks, ci-sandbox, go-sast |
| CI and delivery | `argo-workflows-ci` | Argo Workflows and Events for the in-cluster CI (Woodpecker replaced) | argo-ci, woodpecker |
| CI and delivery | `kargo-and-rollouts` | our apps promoted by Kargo and released by Argo Rollouts | app-delivery, blog |
| CI and delivery | `backstage-portal` | Backstage as the portal, catalog generated, built like lab's image | backstage |
| CI and delivery | `renovate-in-cluster` | Renovate in the cluster through a GitHub App | renovate, node-patches |
| Nodes | `nixos-base-os` | NixOS as the nodes' OS (not Talos, not Fedora with Ansible) | staging; upstream |
| Nodes | `nixie-install` | nodes installed by nixie over PXE from the NixOS configuration | staging, production-nodes; upstream |
| Nodes | `k3s-servers-and-kube-vip` | k3s, every node a server, kube-vip for the API's and Services' addresses | staging, production-nodes; upstream |
| Nodes | `power-without-ups` | no UPS: every outage is a cut, recovery is automatic | power, power-cut |
| Nodes | `node-patches` | nodes patched by a weekly lock-file pull request, their store verified | node-patches |
| Testing | `three-environments` | sandbox (k3d), testbed (VMs), production; an optional staging | testbed, staging |
| Testing | `ginkgo-e2e-with-scopes` | Ginkgo specs selected by scope and labels; offline tests by package | test-layout, test-scopes, sandbox-groups, faster-sandbox-suite |

Short spec names in the table drop the date and `-design.md`; the record's Sources use the full file name.

## Review Focus

1. A record that states a number, path or setting that changed after its spec (e.g. the spec's Audit before Enforce):
   the record says what the code does today. Each task's verification step greps the checkout for every path a record
   names.
2. A record that leaks a household choice (which apps run) or an open weakness: the content step forbids it; the final
   review greps for `CLAUDE.local`, `jellyfin`, `hoangduong` and private addresses in `docs/reference/decisions/`.
3. A record whose Sources name a spec that was renamed or never existed: `TestDecisionRecordsFormat` fails.
4. A record missing from the index page or the nav: `TestDecisionRecordsListed` fails.
5. The old URL `reference/architecture/decision-records/` stops resolving: the redirect is in `mkdocs.yml`, and
   `TestDocsRedirects` (updated in Task 1) checks the redirect's source is gone and its target exists.

---

### Task 1: The format test, the index and the first record

**Files:**
- Create: `test/offline/decision_records_test.go`
- Create: `docs/reference/decisions/index.md`
- Create: `docs/reference/decisions/wrapper-charts-and-applicationsets.md`
- Delete: `docs/reference/architecture/decision-records.md`
- Modify: `mkdocs.yml` (nav: Reference → `Decision records:` with the index and the record; redirect
  `reference/architecture/decision-records.md: reference/decisions/index.md`)
- Modify: every file naming `reference/architecture/decision-records.md` (`grep -rn` it; `docs_paths_test.go` fails
  otherwise)
- Modify: `test/offline/docs_paths_test.go` (`TestDocsRedirects`: 48 redirects, and `reference/architecture/` joins
  `moved`; it fails first with 48 against 47 once the redirect is added)

**Interfaces:**
- Produces: the record format above; `docs/reference/decisions/index.md` with one `## <Area>` heading per area (the
  table's Area column, in its order) and under it a bullet `- [<title>](<slug>.md): <one sentence>`; the nav block
  `Decision records:` under Reference listing `reference/decisions/index.md` then each record, by area order.

- [ ] **Step 1: Write the failing tests**

`TestDecisionRecordsFormat`: for every `docs/reference/decisions/*.md` except `index.md`:
- the first line starts with `# `;
- the second paragraph contains `Replaces: `;
- the `## ` headings are exactly `Context, Decision, Alternatives considered, Consequences, What would change it,
  Sources`, in that order;
- under `## Sources`, at least one bullet; each bullet is either a link whose URL matches
  `^https://github\.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/([^)]+)$` with that file existing
  in `docs/superpowers/specs/`, or matches ``^- `CLAUDE\.md`, roadmap step \S+$``, or is exactly `- Upstream's decision records (khuedoan/homelab)`.

`TestDecisionRecordsListed`: every record's slug appears as `(<slug>.md)` in `index.md` and as
`reference/decisions/<slug>.md` in `mkdocs.yml`; every `(<x>.md)` link in `index.md` names an existing record; at
least one record exists.

- [ ] **Step 2: Run them to see them fail**

Run: `cd test && go test ./offline -run DecisionRecords -count=1`
Expected: FAIL (no records directory, or "at least one record").

- [ ] **Step 3: Write the index, the first record, the nav and the redirect; remove the old page and fix its links**

The index opens with what a record is and that the specs are history (link the specs directory on GitHub), then the
areas. Record `wrapper-charts-and-applicationsets`, checked against `system/argocd/values.yaml`, `scripts/render-chart`,
`lab test charts`: Context (upstream defines Applications in OpenTofu with values in HCL), Decision, Alternatives
(upstream's OpenTofu Applications; plain Helm releases), Consequences (renders checked offline in CI, Renovate reads
the charts, Helm cannot delete a key), What would change it, Sources.

- [ ] **Step 4: Run the tests and the site build**

Run: `cd test && go test ./offline -run 'DecisionRecords|Docs' -count=1 && cd .. && mkdocs build --strict -q`
Expected: PASS, no warnings.

- [ ] **Step 5: Commit**

```bash
git add test/offline/decision_records_test.go docs/reference/decisions mkdocs.yml <files whose links changed>
git rm docs/reference/architecture/decision-records.md
git commit -m "docs: decision records, their format checked, and the first one"
```

### Tasks 2–8: the records, one area per task

Each task writes its area's records from the table, adds them to the index and the nav, and is verified the same way.

| Task | Areas | Records |
|---|---|---|
| 2 | GitOps (rest) | the other nine GitOps rows |
| 3 | Network | eight rows |
| 4 | Secrets, Identity | four rows |
| 5 | Security | six rows |
| 6 | Observability, Storage | six rows |
| 7 | CI and delivery | five rows |
| 8 | Nodes, Testing | seven rows |

**Files (each task):** Create `docs/reference/decisions/<slug>.md` per row; Modify `docs/reference/decisions/index.md`,
`mkdocs.yml`.

**Interfaces:** Consumes the format, index and nav layout from Task 1.

- [ ] **Step 1: For each record, read its specs (Sources) and the roadmap step in `CLAUDE.md`, then check each claim
  against the checkout** (`grep`/read the paths it names). Where a later spec or the code replaced a spec's choice,
  the record states today's, and its "Replaces:" line names the earlier one.
- [ ] **Step 2: Write the records, the index bullets and the nav entries.**
- [ ] **Step 3: Verify**

Run: `cd test && go test ./offline -run 'DecisionRecords|Docs' -count=1 && cd .. && mkdocs build --strict -q && grep -rnoE '\b(system|platform|apps|infra|cli|scripts|test)/[A-Za-z0-9_./-]+' docs/reference/decisions/<this task's files> | while IFS=: read f l p; do p=${p%.}; [ -e "$p" ] || echo "missing $f:$l $p"; done`
Expected: tests PASS, no warnings, no `missing` line.

- [ ] **Step 4: Commit** `docs(decisions): <area>`, staging the named files.

### Task 9: Explanation links and the basic checks

**Files:**
- Modify: `docs/explanation/index.md` (one line pointing to the decision records)
- Modify: `docs/how-to/extend/write-the-docs.md` (a short section: when a step's decision changes, update its record in
  the same pull request; the format; the test)
- Modify: `CLAUDE.md` (Rules: a step that changes a decision updates its record)

- [ ] **Step 1: Write the three edits.**
- [ ] **Step 2: Run the whole basic checks**

Run: `direnv exec . scripts/ci-check all > <workspace>/ci-all.log 2>&1; echo rc=$?`
Expected: `rc=0`.

- [ ] **Step 3: Commit** `docs: decision records kept with the decisions`.
