# Tutorial, part 1: the machinery and chapters 0 to 2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The tutorial's first three chapters (0 Build your sandbox, 1 GitOps, 2 Network and mesh), with the machinery
that proves every "check yourself" command: an offline test for the offline snippets and a Ginkgo spec per chapter for
the sandbox snippets.

**Architecture:** Each command a chapter asks the reader to run is a snippet file under
`docs/tutorial/checks/<chapter>/`, included into the page with `pymdownx.snippets`. A snippet is a bash script whose
`# expect:` comment lines name text its output must contain. One small package, `test/internal/tutorial`, loads and runs
snippets; `test/offline` runs every chapter's offline snippets, and `test/e2e/tutorial_test.go` runs each chapter's
sandbox snippets in a spec labelled with that chapter's scope. `test/scopes.yaml` stops skipping the sandbox snippets,
so changing one runs its chapter's spec.

**Tech Stack:** MkDocs Material (`pymdownx.snippets`, `pymdownx.details`), Go (testify offline, Ginkgo/Gomega e2e),
`lab test scope` (`cli/internal/scope`).

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md`, section 3 "Tutorial" and Delivery step 6.

**Delivery split** *(builder's call, the spec's "chapter by chapter")*: this plan is part 1 of four pull requests:
part 1 the machinery and chapters 0–2 (the core), part 2 chapters 3–5 (secrets, identity, policy: still the core),
part 3 chapters 6–8 (observability, storage and backups, CI and delivery: each its own groups), part 4 chapters 9–10
(the apps, from sandbox to real nodes). Parts 2 to 4 reuse this plan's machinery without changing it.

## Global Constraints

- Docs only, plus the test machinery: no chart, template, app file or `cli/` change.
- Sandbox snippets only read (`kubectl get`, `describe`, `logs`, a `curl` to the Gateway): nothing a parallel spec could
  notice. What disturbs the sandbox is shown by naming the existing `alone` spec and its log.
- Every chapter has these parts, in order: `## What this layer does`, `## Where it lives`, `## See it run`,
  `## Check yourself`, `## Next`.
- Every "why" question is a `??? question "<question>"` block whose answer links a page under `reference/decisions/`.
- Each chapter builds what it needs with `just dev --tests '<filter>'`; a chapter never relies on an earlier chapter's
  groups (chapters 0–5 share the core).
- No real domain, no household app choice, no open weakness of the real home in any page (`CLAUDE.md`, "Open weaknesses
  stay private").
- `mkdocs build --strict` without `-q`; no model identifier in the docs.
- Paths of the pages: `docs/tutorial/<n>-<slug>.md`; their snippets: `docs/tutorial/checks/<n>-<slug>/offline-<k>.sh`
  and `sandbox-<k>.sh`, `k` from 1.

## Review Focus

1. A snippet whose `# expect:` text also appears when the command fails (an error message containing the expected
   word): every snippet must also exit 0, and the runner fails on a non-zero exit.
2. A snippet file no page includes, or a page including a snippet that does not exist: the first is caught by
   `TestTutorialChecksIncluded`, the second by `check_paths: true`.
3. A sandbox snippet that writes (`kubectl apply`, `delete`, `annotate`, `rollout restart`) and so races the parallel
   main run: `TestTutorialSandboxChecksRead` refuses those verbs.
4. A docs file outside `docs/tutorial/checks/` that stops being skipped once `docs/**` is narrowed, so a typo fix in a
   how-to page runs the whole suite: `TestScopesSkipDocs` pins it.
5. A chapter whose `just dev --tests` filter needs a group outside the core (chapter 2 naming `mesh`, which needs
   `metrics`): the filter is checked with `lab test scope --groups` in its task.

---

### Task 1: The snippet runner

**Files:**
- Create: `test/internal/tutorial/tutorial.go`
- Test: `test/internal/tutorial/tutorial_test.go`

**Interfaces:**
- Produces:
  - `type Check struct { Path string; Expect []string }` (`Path` relative to the repository root)
  - `func Load(root, kind string) ([]Check, error)`: every `docs/tutorial/checks/*/<kind>-*.sh`, sorted by path;
    `kind` is `"offline"` or `"sandbox"`; an error when a file has no `# expect:` line
  - `func Run(ctx context.Context, root string, c Check) (string, error)`: runs `bash -euo pipefail <Path>` in `root`
    with the caller's environment, returns combined output; error on a non-zero exit, or naming the first `Expect`
    text the output lacks
  - `func Chapters(root string) ([]string, error)`: the directory names under `docs/tutorial/checks/`, sorted

- [ ] **Step 1: Write the failing tests** in `tutorial_test.go`, each on files in `t.TempDir()` laid out as
  `docs/tutorial/checks/1-x/`:
  - `TestLoadReadsExpectLines`: a file with `echo hello` and `# expect: hello` and `# expect: world` gives
    `Expect == []string{"hello", "world"}`
  - `TestLoadRefusesNoExpect`: a file without `# expect:` makes `Load` return an error naming its path
  - `TestRunPasses`: `echo hello world` with expects `hello`, `world` returns no error
  - `TestRunFailsOnMissingText`: `echo hello` with `# expect: world` returns an error containing `world`
  - `TestRunFailsOnExit`: `echo hello; false` with `# expect: hello` returns an error (exit, not text)
- [ ] **Step 2: Run** `direnv exec . go -C test test -count=1 ./internal/tutorial/`
  Expected: FAIL (package has no `Load`/`Run`)
- [ ] **Step 3: Implement** the four functions in `tutorial.go`: an `# expect:` line is `# expect: ` followed by the
  text, trimmed; `Run` uses `exec.CommandContext` with `cmd.Dir = root`.
- [ ] **Step 4: Run** the same command. Expected: PASS (5 tests)
- [ ] **Step 5: Commit** `test(tutorial): load and run the tutorial's snippet checks`

### Task 2: The offline and page tests, and the scope

**Files:**
- Create: `test/offline/tutorial_test.go`
- Modify: `test/scopes.yaml` (`skip:`'s `docs/**`; a group per chapter; the label `tutorial` in `labels:` and `full`)
- Test: `test/offline/tutorial_test.go`

**Interfaces:**
- Consumes: Task 1's `Load`, `Run`, `Chapters`
- Produces:
  - `var tutorialSections = []string{"## What this layer does", "## Where it lives", "## See it run", "## Check yourself", "## Next"}`
  - `var tutorialChapters = map[string]string{"0-build-your-sandbox": "smoke", "1-gitops": "argocd", "2-network-and-mesh": "gateway || egress"}`:
    each chapter's label filter, the one its page's `just dev --tests` uses and its e2e spec carries (parts 2–4 add
    rows)

- [ ] **Step 1: Write the failing tests** in `test/offline/tutorial_test.go`:
  - `TestTutorialOfflineChecks`: for each `Load(root, "offline")` check, a subtest named by its path runs it with a
    5-minute context; `assert.NoError`
  - `TestTutorialChapters`: for each key of `tutorialChapters`, `docs/tutorial/<key>.md` exists, is in mkdocs.yml's
    nav under "Tutorial" (use `navSection` from `docs_tools_test.go`), has `tutorialSections` in order, has at least
    one `??? question` and every `??? question` block links `reference/decisions/`, and contains
    ``just dev --tests '<filter>'`` with its filter
  - `TestTutorialChecksIncluded`: every file `Load` finds (both kinds) is included by exactly one page in
    `docs/tutorial/` (`--8<-- "<path>"`), and every directory `Chapters` returns is a key of `tutorialChapters`
  - `TestTutorialSandboxChecksRead`: no sandbox snippet contains `kubectl apply`, `create`, `delete`, `edit`, `patch`,
    `annotate`, `label`, `scale`, `rollout restart`, `exec` or `cordon`
  - `TestScopesSkipDocs`: with `test/scopes.yaml`'s config, `Select` skips `docs/how-to/install/sandbox.md`,
    `docs/tutorial/1-gitops.md` and `docs/superpowers/specs/x.md`, and selects (not skips) the term `argocd` for
    `docs/tutorial/checks/1-gitops/sandbox-1.sh`: read `skip:` and `groups:` with `gopkg.in/yaml.v3` and match with
    `github.com/bmatcuk/doublestar/v4` at `cli/go.mod`'s version (`go -C test get` it), skip first, as
    `cli/internal/scope`'s `Select` does
- [ ] **Step 2: Run** `direnv exec . go -C test test -count=1 ./offline -run 'TestTutorial|TestScopesSkipDocs'`
  Expected: FAIL (no chapter pages; `docs/**` skips the snippets)
- [ ] **Step 3: Change `test/scopes.yaml`:** replace `skip:`'s `docs/**` with `docs/*.md`, `docs/apps/**`,
  `docs/tools/**`, `docs/how-to/**`, `docs/explanation/**`, `docs/reference/**`, `docs/superpowers/**` and
  `docs/tutorial/*.md`; add one group per chapter, `paths: [docs/tutorial/checks/<chapter>/**]`, `tests:` its filter
  `&& tutorial`; add `tutorial` to `labels:` and to `full`. Then run `cd cli && go run ./cmd/lab test scope --groups
  --tests 'tutorial && (gateway || egress)'`.
  Expected: no deploy group printed (the core only)
- [ ] **Step 4:** the chapter tests stay red until Tasks 3–5 write the pages; run
  `direnv exec . go -C test test -count=1 ./offline -run 'TestScopesSkipDocs|TestTutorialSandboxChecksRead'`
  Expected: PASS; and `direnv exec . go -C test test -count=1 ./offline -run 'TestE2E|TestScopes'` Expected: PASS
  once Task 3's specs exist. `TestE2EKeepsSelection` compares every group and `full` with
  `test/offline/fixtures/e2e-selection.json`: add the new groups' rows and the tutorial specs to `full`'s, and
  nothing else may change
- [ ] **Step 5: Commit** `test(tutorial): the chapters' outline, their snippets run offline, and the scope`

### Task 3: The sandbox spec per chapter

**Files:**
- Create: `test/e2e/tutorial_test.go`

**Interfaces:**
- Consumes: Task 1's `Load`, `Run`; Task 2's chapter filters
- Produces: one top-level `Describe` per chapter: `TutorialSandbox` `Label("sandbox", "tutorial", "smoke")`,
  `TutorialGitOps` `Label("sandbox", "tutorial", "argocd")`, `TutorialNetwork` `Label("sandbox", "tutorial",
  "gateway", "egress")`; each has one `It` per `sandbox-*.sh` of its chapter, `SpecTimeout(5*time.Minute)`, running it
  with `Run` and `Expect(err).NotTo(HaveOccurred(), out)`

- [ ] **Step 1: Write the spec file**; a chapter directory with no sandbox snippet yet gives a `Describe` with no `It`
  (Ginkgo accepts it).
- [ ] **Step 2: Run** `direnv exec . go -C test vet ./e2e/ && direnv exec . go -C test test -count=1 ./offline -run 'TestE2E'`
  Expected: PASS (labels known to `test/scopes.yaml`; not alone, so not `Serial`)
- [ ] **Step 3: Commit** `test(tutorial): a sandbox spec per chapter runs its read-only snippets`

### Task 4: Chapter 0, Build your sandbox

**Files:**
- Create: `docs/tutorial/0-build-your-sandbox.md`, `docs/tutorial/checks/0-build-your-sandbox/offline-1.sh`,
  `sandbox-1.sh`, `sandbox-2.sh`
- Modify: `docs/tutorial/index.md` (the chapter list), `mkdocs.yml` (nav under "Tutorial")

Content, from `docs/how-to/install/requirements.md` and `sandbox.md` (link them; do not copy their steps):
- What this layer does: k3d, one k3s server, the caches, the localhost proxy; what the later chapters build on it.
- Where it lives: `infra/sandbox/` (units `cluster`, `openbao`, `secrets`, `argocd`), `infra/_modules/k3d/k3d.yaml`,
  `infra/sandbox/cluster/config.json`, `justfile`'s `dev`.
- See it run: `just dev --tests 'smoke'`, `just dev-stop` when done; a fork sets `seed_repository` first.
- Check yourself: questions on why k3d (`three-environments.md`), why settings in `config.json`
  (`settings-in-config-json.md`), why OpenTofu builds the sandbox (`opentofu-and-terragrunt.md`); `offline-1.sh`:
  `jq -r .seed_repository infra/sandbox/cluster/config.json` (expect: `github.com`); `sandbox-1.sh`:
  `kubectl get nodes` (expect: `Ready`); `sandbox-2.sh`: `kubectl -n argocd get applications` (expect:
  `excalidraw`, `Synced`).
- Next: chapter 1; [Use the tools](../tools/index.md) for Argo CD's UI.

- [ ] **Step 1: Run** `direnv exec . go -C test test -count=1 ./offline -run TestTutorial`
  Expected: FAIL naming `0-build-your-sandbox`
- [ ] **Step 2: Write the page and its snippets**; run each offline snippet by hand and confirm its output carries
  the `# expect:` text for the reason the page gives.
- [ ] **Step 3: Run** the offline tests and `direnv exec . mkdocs build --strict -d <scratch>/site`
  Expected: chapter 0's tests PASS (chapters 1–2 still fail); no WARNING
- [ ] **Step 4: Commit** `docs(tutorial): chapter 0, build your sandbox`

### Task 5: Chapter 1, GitOps

**Files:** `docs/tutorial/1-gitops.md`, `docs/tutorial/checks/1-gitops/*.sh`, `mkdocs.yml`

Content, checked against the code:
- What this layer does: the bootstrap applies Argo CD and the cluster Secret; the ApplicationSets `root` and `apps`
  turn every component and app file into an Application; what comes before it (chapter 0) and after.
- Where it lives, in reading order: `infra/_modules/argocd/cluster-secret.sh`, `system/argocd/values.yaml` (the two
  ApplicationSets), `system/argocd/values-dev.yaml`, `apps/excalidraw.yaml`, `scripts/render-chart`.
- See it run: `just dev --tests 'argocd'`.
- Check yourself: why Argo CD does not manage itself (`argocd-bootstrapped-by-opentofu.md`), why app-template values
  (`apps-as-app-template-values.md`), why a cluster Secret and not yq patches (`wrapper-charts-and-applicationsets.md`
  or the record that covers 14g); offline: `scripts/render-chart apps/excalidraw.yaml dev | grep '^kind:' | sort`
  (expect: `HTTPRoute`, `AuthorizationPolicy`), and one on `system/argocd/values.yaml`'s generators (expect: the
  cluster generator's selector `homelab/bootstrap`); sandbox: the cluster Secret's annotations
  (`kubectl -n argocd get secret in-cluster -o jsonpath='{.metadata.annotations}'`, expect: `revision`,
  `repository`) and the Application of excalidraw's source and sync (expect: `apps/excalidraw.yaml` or the chart
  path, `Synced`).
- Next: chapter 2; Explanation's [GitOps](../explanation/gitops.md).

- [ ] **Step 1: Run** `TestTutorial`. Expected: FAIL naming `1-gitops`
- [ ] **Step 2: Write the page and snippets**; run the offline ones by hand; read each sandbox snippet's command
  against the chart that makes the object (the sandbox runs in Task 7).
- [ ] **Step 3: Run** the offline tests and the strict build. Expected: chapter 1 PASS; no WARNING
- [ ] **Step 4: Commit** `docs(tutorial): chapter 1, GitOps`

### Task 6: Chapter 2, Network and mesh

**Files:** `docs/tutorial/2-network-and-mesh.md`, `docs/tutorial/checks/2-network-and-mesh/*.sh`, `mkdocs.yml`

Content, checked against the code:
- What this layer does: the Gateway API on Istio, the ambient mesh with strict mTLS, default-deny ingress
  (`deny-all` plus each namespace's `allow`), default-deny egress (`system/egress`).
- Where it lives: `system/istio-system/` (`templates/deny-all.yaml`, the Gateways, `values.yaml`'s `public`),
  `system/egress/values.yaml`, an app's `AuthorizationPolicy` in `apps/excalidraw.yaml`'s render,
  `scripts/check-mesh-policies`.
- See it run: `just dev --tests 'gateway || egress'` (the core only: Task 2's `--groups` check).
- Check yourself: why Istio serves the Gateways (`gateway-api-on-istio.md`), why ambient (`istio-ambient-mesh.md`),
  why default deny both ways (`default-deny.md`); offline: `scripts/render-chart system/istio-system dev` showing
  `deny-all` with `spec: {}`, `scripts/render-chart system/egress dev` showing `deny-all-egress`; sandbox: the
  Gateway's status (`kubectl -n istio-system get gateway gateway`, expect: `True` under PROGRAMMED), excalidraw's
  namespace label (expect: `istio.io/dataplane-mode=ambient`), and the egress policy in excalidraw's namespace (expect:
  `deny-all-egress`); what a refused connection looks like is shown by naming `MeshMTLS`'s check of ztunnel's "policy
  rejection" (no snippet: it writes).
- Next: part 2's chapter 3 (until it exists, the Explanation page [Network and mesh](../explanation/network-and-mesh.md)).

- [ ] **Step 1: Run** `TestTutorial`. Expected: FAIL naming `2-network-and-mesh`
- [ ] **Step 2: Write the page and snippets**; offline ones run by hand.
- [ ] **Step 3: Run** `direnv exec . go -C test test -count=1 ./offline -run 'TestTutorial|TestScopes|TestDocs|TestE2E'`
  and the strict build. Expected: PASS; no WARNING
- [ ] **Step 4: Commit** `docs(tutorial): chapter 2, network and mesh`

### Task 7: Prove the sandbox snippets, and the basic checks

- [ ] **Step 1: Run** `cd cli && go run ./cmd/lab test scope --base origin/master` in the worktree.
  Expected: the tutorial specs' chapters' labels (`argocd`, `gateway`, `egress`, `smoke`, `tutorial`), nothing full
- [ ] **Step 2:** from the main checkout `/home/nixos/homelab` (never a worktree: `just dev` refuses it), with the
  branch checked out and committed, run `just dev --tests 'tutorial'`, then `just dev-stop`.
  Expected: `TutorialSandbox`, `TutorialGitOps`, `TutorialNetwork` pass. A snippet that fails is fixed in its chapter
  (its command or its `# expect:` against the real output), committed, and the run repeated.
- [ ] **Step 3: Run** `direnv exec . scripts/ci-check all` in the worktree. Expected: every check passes
- [ ] **Step 4: Commit** any fix as `docs(tutorial): what the sandbox showed`; update `docs/tutorial/index.md`'s list
  and `CLAUDE.md`'s roadmap line for 18a-1 (tutorial part 1 done)
