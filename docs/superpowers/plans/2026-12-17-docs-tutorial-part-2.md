# Tutorial part 2 (chapters 4–6) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tutorial chapters 4 Secrets, 5 Identity and 6 Policy and security, on part 1's snippet machinery.

**Architecture:** Each chapter is a page `docs/tutorial/<n>-<slug>.md` with the five parts, snippets under
`docs/tutorial/checks/<n>-<slug>/`, a row in `test/offline/tutorial_test.go`'s `tutorialChapters`, a group in
`test/scopes.yaml` (`docs/tutorial/checks/<n>-<slug>/**`, tests `(<filter>) && tutorial`) and a `Tutorial*` spec in
`test/e2e/tutorial_test.go`. No new machinery.

**Tech Stack:** mkdocs-material, pymdownx.snippets, Go (testify, Ginkgo), bash snippets.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md` (section 3 "Tutorial", Delivery step 6)

## Global Constraints

- Parts in order: `## What this layer does`, `## Where it lives`, `## See it run`, `## Check yourself`, `## Next`.
- Each "why" is a `??? question` linking `../reference/decisions/<record>.md`.
- Sandbox snippets only read: kubectl's reading verbs and text filters (`sandboxSnippetReads`). Disturbing specs are named, never copied.
- Every chapter's filter builds the core only (`TestTutorialChaptersCoreOnly`); the spec: "the core chapters 1 to 6 share the core".
- No real domain, no household app choice, no open weakness of the real home.

## Review Focus

1. A sandbox snippet reading a namespace or kind the core does not deploy (grafana, forgejo, falco): it fails in a core-only run.
2. An `# expect:` naming a value only production has (a real host, `letsencrypt` issuer output).
3. A claim about OpenBao's roles, Kanidm's groups or Kyverno's policies that the code contradicts.
4. A snippet reading a Secret's data (`-o yaml`, `jsonpath='{.data}'`): the tutorial never prints a secret value.
5. A chapter naming a filter for its fuller run (`secrets`, `falco`) without the groups and memory it costs.

---

### Task 1: Chapter 4, Secrets

**Files:** Create `docs/tutorial/4-secrets.md`, `docs/tutorial/checks/4-secrets/{offline-1..3,sandbox-1..3}.sh`; modify `test/offline/tutorial_test.go` (row `"4-secrets": "smoke"`), `test/scopes.yaml` (group), `test/e2e/tutorial_test.go` (`TutorialSecrets`, labels `sandbox, tutorial, smoke`), `mkdocs.yml`, `docs/tutorial/index.md`, `docs/tutorial/3-network-and-mesh.md` (Next → chapter 4).

Filter `smoke`: the label `secrets` pulls groups observability, git and ci (its specs check consumers there; about 6.9Gi), so "See it run" builds the core (OpenBao, External Secrets, generated secrets are in it) and names `just dev --tests 'secrets'` with its groups and memory.

- [ ] Step 1: add the row; run `go -C test test ./offline -run TestTutorialChapters` → FAIL naming `4-secrets`.
- [ ] Step 2: snippets. Offline: `platform/generated-secrets/values.yaml`'s entry `argocd.backstage-password` (expect `argocd/generated/backstage-password`); `scripts/check-secret-stores` (expect `0 failures`); `lab secrets check --root "$PWD"` (expect `all secrets are in the catalog`). Sandbox: `kubectl -n openbao get pods` (expect `Running`); `kubectl -n argocd get secretstore openbao` (expect `True` or `Valid`, from its READY/STATUS columns); `kubectl -n argocd get externalsecret argocd-backstage-account` (expect `SecretSynced`).
- [ ] Step 3: page. Questions link `openbao-behind-eso`, `rotation-catalog`, and the unseal key (`openbao-behind-eso` or `opentofu-and-terragrunt`). Name `SecretsNamespaceBranches` (a namespace refused another's branch) as the spec that shows the wall.
- [ ] Step 4: scope group and spec; `go test ./offline -run 'TestTutorial|TestScopes'` → PASS; `mkdocs build --strict` clean.
- [ ] Step 5: commit `docs(tutorial): chapter 4, secrets`.

### Task 2: Chapter 5, Identity

Same files for `5-identity`; filter `identity` (core only); spec `TutorialIdentity`, labels `sandbox, tutorial, identity`.

- [ ] Step 1: row → TestTutorialChapters FAIL naming `5-identity`.
- [ ] Step 2: snippets. Offline: `platform/kanidm/templates/groups.yaml` (expect `credentialTypeMinimum: passkey`); render `system/argocd-config` and grep the client (expect `kind: KanidmOAuth2Client`, `homelab_groups`); `oauth2ClientNamespaces` in `platform/kanidm/values.yaml` (expect `argocd`). Sandbox: `kubectl -n kanidm get kanidmgroups` (expect `homelab-admins`); `kubectl -n argocd get kanidmoauth2client argocd`; `kubectl -n argocd get secret argocd-kanidm-oauth2-credentials` (name only; expect the name).
- [ ] Step 3: page. Questions link `kanidm-oidc`, `passkeys-only`; people are not in git (`scripts/onboard-user`). Name `IdentityPasskeyPolicy` and `IdentityLogin`.
- [ ] Step 4–5: tests, build, commit `docs(tutorial): chapter 5, identity`.

### Task 3: Chapter 6, Policy and security

Same files for `6-policy-and-security`; filter `policy` (core only); spec `TutorialPolicy`, labels `sandbox, tutorial, policy`.

- [ ] Step 1: row → FAIL naming `6-policy-and-security`.
- [ ] Step 2: snippets. Offline: `system/kyverno/values.yaml`'s `podSecurityStandard: restricted` and `validationFailureAction: Enforce`; excalidraw's `PolicyException` with `homelab/reason` from its render; `scripts/ci-check policy` (expect its pass line, read from a run). Sandbox: `kubectl get validatingpolicies` (expect `require-pinned-images`, `restrict-seccomp`); `kubectl -n excalidraw get policyexception` (expect `pod-security`); the namespace label `pod-security.kubernetes.io/enforce` (expect `baseline`).
- [ ] Step 3: page. Questions link `kyverno-enforce`, `seccomp-default`, `runtime-detection-falco`, `signed-images`. Falco (group `security`) and the supply chain (groups `ci`, `git`) named with their filters, groups and memory.
- [ ] Step 4–5: tests, build, commit `docs(tutorial): chapter 6, policy and security`.

### Task 4: Proof and record

- [ ] `just dev --tests 'tutorial'` from `/home/nixos/homelab` with the branch checked out → every `Tutorial*` spec passes; `just dev-stop`.
- [ ] `scripts/ci-check all` → exit 0.
- [ ] CLAUDE.md's 18a-1 line: chapters 0–6 done, 7–11 in two more parts. Commit.
