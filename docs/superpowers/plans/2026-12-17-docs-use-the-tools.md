# Use the tools (docs PR 5) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The "Use the tools" section: one shared page (signing in, the groups, one table of what each group may do in
each tool, each row naming the spec that proves it) and one page per tool, for the people who run the homelab.

**Architecture:** Pages under `docs/tools/`, in the nav's "Use the tools". Two offline tests hold the shape: every tool
page has the same five sections, and every row of the rights table names a Ginkgo spec that exists. A tool page covers
using the tool; operating the component stays in How-to's Operate pages, which the tool page links, and the other way
round. Kiali's how-to page is all usage, so it moves into `docs/tools/` with a redirect.

**Tech Stack:** MkDocs Material, Go offline tests (`test/offline`, testify), `mkdocs-redirects`.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md`, section 2 "Use the tools", Delivery step 5.

## Global Constraints

- One shared page: "signing in through Kanidm, the groups (`homelab-admins`, `homelab-editors`, `homelab-users`), and
  one table of what each group may do in each tool. The table is written by hand"; "each row names the spec that
  proves it".
- One page per tool: "Argo CD; Grafana (metrics, logs, traces); Kiali; Forgejo; zot; Argo Workflows; Kargo; Backstage;
  and OpenBao's admin role".
- Each tool page's outline, in this order: what the tool is for here, where it is (`<host>.<domain>`) and how to sign
  in; what each group may do; common tasks step by step; when it breaks (symptoms, linking Troubleshoot or the Operate
  page); a link to the tool's own docs.
- "The steps are written as text. Screenshots are left out."
- "Steps 3 to 6 each include the page-by-page review of the pages they touch": every claim on a touched page is checked
  against the code or the spec that proves it.
- Every commit leaves `mkdocs build --strict` passing, run **without `-q`** (it hides the warnings).
- Public-repository rules (`CLAUDE.md`, `CLAUDE.local.md`): no real app URLs beyond `<host>.<domain>`, no household app
  choices, no open weakness of the real home, no personal data, no AI model identifier.
- Docs only: no chart, template, Go source or e2e file changes (they would select sandbox specs); a code comment that
  needs a new pointer goes to `docs/superpowers/deferred-minors.md` for 18a-2.

## Review Focus

1. A rights cell that the code no longer grants (the known one: `sandbox.md` and `onboard-a-user.md` say editors push
   to zot; `SSOZot` expects 403): each cell is read from the spec its row names, not from the old pages.
2. A tool page task that needs a right the reader's group lacks (an editor told to promote in Kargo): each task names
   the group it needs.
3. A host that is not the chart's (`backstage.`, `ci.`, `kargo.`, `registry.`, `kiali.<domain>/kiali`): each page's
   host is read from the component's route.
4. Usage text left on an Operate page after it moved to a tool page, so the two drift: the moved sections leave a
   one-line pointer.
5. A link into a moved section (`kiali.md`, the "Who signs in" sections) from another page or `CLAUDE.md`.

---

### Task 1: The shared page and the tests

**Files:**
- Modify: `docs/tools/index.md`, `mkdocs.yml`
- Create: `test/offline/docs_tools_test.go`
- Modify: `docs/how-to/install/sandbox.md` ("What each group may do" → a pointer), `docs/how-to/extend/onboard-a-user.md`
  (the role groups' rights paragraph → a pointer)

**Interfaces:**
- Produces: `var toolPages = []string{"argocd.md", "grafana.md", "kiali.md", "forgejo.md", "zot.md",
  "argo-workflows.md", "kargo.md", "backstage.md", "openbao.md"}` and `var toolSections = []string{"## What it is for",
  "## Who may do what", "## Common tasks", "## When it breaks", "## More"}` in `docs_tools_test.go`; Tasks 2–10 each
  add nothing to them, they only create their page.

- [ ] **Step 1: Write the failing tests** in `test/offline/docs_tools_test.go`:
  - `TestToolPages`: for each of `toolPages`, `docs/tools/<page>` exists, is listed under the nav's "Use the tools"
    (`navLeaves` from `docs_paths_test.go`), and contains each of `toolSections` as a line, in that order.
  - `TestToolRightsNameSpecs`: every row of the table under `## What each group may do` in `docs/tools/index.md` (rows
    after the header and separator) has a last cell naming a backticked spec, and that name is a top-level
    `Describe("<name>"` in `test/e2e/*.go`. At least nine rows.
- [ ] **Step 2: Run** `direnv exec . go -C test test -count=1 ./offline -run 'TestTool'`. Expected: FAIL (no pages,
  no table).
- [ ] **Step 3: Write `docs/tools/index.md`:** who the section is for (keep today's intro), signing in (Kanidm, a
  passkey, the LAN or the tailnet, `homelab_groups`), the three role groups, then `## What each group may do`: one row
  per tool (Argo CD, Grafana, Kiali, Forgejo, zot, Argo Workflows, Kargo, Backstage, OpenBao's admin role), columns
  `homelab-admins`, `homelab-editors`, `homelab-users`, `Proved by`. Read each cell from the spec it names:
  `SSOArgoCD`, `SSOGrafana`, `SSOKiali`, `SSOForgejo`, `SSOZot`, `SSOArgoWorkflows`, `SSOKargo`, `BackstageSignIn`,
  `SecretsAdmin`. A cell the spec does not check says so ("not checked") rather than guessing. Under it, one line: a
  change that breaks a row fails its spec, and that pull request updates the row.
- [ ] **Step 4:** Replace `sandbox.md`'s "What each group may do" table and `onboard-a-user.md`'s rights paragraph
  ("The role group decides access to the admin tools…") with a one-line pointer to
  `../../tools/index.md#what-each-group-may-do`; keep the personal-data access-group table in `onboard-a-user.md`
  (it is about apps).
- [ ] **Step 5: Run** `direnv exec . go -C test test -count=1 ./offline -run 'TestToolRightsNameSpecs|TestDocs'` and
  `direnv exec . mkdocs build --strict -d <scratchpad>/site`. Expected: PASS for the rights test and the docs tests,
  no WARNING; `TestToolPages` still fails (no tool pages yet).
- [ ] **Step 6: Commit** — `docs(tools): the shared page: signing in, the groups, what each may do`, the corrected
  cells (zot's editors, at least) listed in the body.

### Tasks 2–10: One page per tool

Each task writes one page from the outline below, reviews the Operate pages it links, and commits. The table gives
each task's page, its sources (what to read and check against), and what moves into it.

| Task | Page | Read and check against | Moves in (leaving a one-line pointer) |
|---|---|---|---|
| 2 | `argocd.md` | `system/argocd/values.yaml` (RBAC, `exec`, `apps/*`), `system/argocd-config`, `SSOArgoCD`, `policy.md` "An incident: pausing one Application" | — |
| 3 | `grafana.md` | `platform/grafana`, `SSOGrafana`, `operate/logs.md`, `operate/traces.md`, `operate/alerts.md` | — (logs.md and traces.md stay: chart comments point to them; the page's tasks link their queries) |
| 4 | `kiali.md` | `system/kiali`, `SSOKiali` | the whole of `how-to/operate/kiali.md` (`git mv`, redirect, `CLAUDE.md`'s pointer, the Explanation's link) |
| 5 | `forgejo.md` | `platform/forgejo`, `SSOForgejo`, `deploy-to-forgejo.md` | — |
| 6 | `zot.md` | `platform/zot`, `SSOZot`, `system/secret-store`'s `zot-pull`, `app-delivery.md` | — |
| 7 | `argo-workflows.md` | `platform/argo-workflows`, `SSOArgoWorkflows`, `in-cluster-ci.md` | `in-cluster-ci.md` "Who signs in" |
| 8 | `kargo.md` | `platform/kargo`, `SSOKargo`, `app-delivery.md` | — |
| 9 | `backstage.md` | `platform/backstage`, `backstage/packages`, `BackstageSignIn`, `operate/backstage.md` | `operate/backstage.md` "Who signs in" |
| 10 | `openbao.md` | `platform/openbao`, `SecretsAdmin`, `operate/secrets.md` | — (secrets.md's "Emergency access" stays: the page links it) |

**The outline** (`toolSections`, in order):
1. `## What it is for` — what the tool does here, its address `https://<host>.<domain>` (read from the component's
   route), sign-in (Kanidm, or for OpenBao the admin role through `kubectl`), LAN or tailnet only.
2. `## Who may do what` — the tool's row of the shared table in words, with what the tool calls each role; link the
   shared table.
3. `## Common tasks` — at least three, each a `###` with numbered steps, naming the group it needs. The spec's
   examples are required where they apply: Kargo (read Freight, promote to production, read why `verify` held one
   back), Argo Workflows (follow a pipeline, read a build step's log), zot (make an API key, `docker login`, pull and
   push), Kiali (read the graph, find a call an AuthorizationPolicy refused), Grafana (a pod's logs in Loki, a trace
   from the Gateway).
4. `## When it breaks` — the usual symptoms with the cause and the fix or the page that has it (Troubleshoot,
   Operate, an alert); dependencies such as "does not start while Kanidm is unreachable" where the private file or
   the code says so, written as a symptom, never as an open weakness.
5. `## More` — the tool's upstream docs (a link to the version this repository pins where the docs are versioned).

**Each task's steps:**
- [ ] **Step 1:** Run `direnv exec . go -C test test -count=1 ./offline -run TestToolPages`. Expected: FAIL naming
  this task's page.
- [ ] **Step 2:** Write the page from the outline and the sources; move the section the table names, leaving a
  pointer; add the page to the nav under "Use the tools" (Task 4: replace the Operate entry and add the redirect
  `how-to/operate/kiali.md: tools/kiali.md`, grow `TestDocsRedirects`' moved list and count).
- [ ] **Step 3:** Review the linked Operate pages line by line against the sources; fix what is stale.
- [ ] **Step 4:** `grep -rn "<moved page or section>"` outside `docs/superpowers` and retarget pointers; a code comment
  goes to `deferred-minors.md` instead (Global Constraints).
- [ ] **Step 5:** Run `direnv exec . go -C test test -count=1 ./offline -run 'TestTool|TestDocs'` and
  `direnv exec . mkdocs build --strict -d <scratchpad>/site` (no `-q`). Expected: this page passes
  `TestToolPages` (later pages still fail), no WARNING.
- [ ] **Step 6: Commit** — `docs(tools): <tool>; its Operate pages reviewed`, findings in the body.

### Task 11: The whole section

**Files:** `docs/tools/index.md`, `mkdocs.yml`, `CLAUDE.md`

- [ ] **Step 1:** Run `direnv exec . go -C test test -count=1 ./offline -run 'TestTool|TestDocs|TestExplanation|TestReference|TestHowToNav'`.
  Expected: PASS (all nine pages exist).
- [ ] **Step 2:** The shared page lists the nine tool pages with one line each; `apps/index.md` and `tools/index.md`
  link each other; `CLAUDE.md`'s docs paths that moved are retargeted.
- [ ] **Step 3:** Run `direnv exec . scripts/ci-check all`. Expected: PASS. Run `lab test scope --base origin/master`.
  Expected: nothing selected (docs only).
- [ ] **Step 4: Commit** — `docs(tools): the section's index; pointers for what moved`.

Then the final whole-branch review on the most capable model, the fix pass, and the pull request.
