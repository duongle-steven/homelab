# Docs PR 4: Explanation and How-to Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Split the how-to pages by what they hold (steps stay, the what-and-why goes to ten Explanation pages, look-up
tables and records go to Reference) and review every page this touches against the code it describes.

**Architecture:** Mechanical checks come first (repository paths, `just` recipes and `lab` commands named in the docs
exist; link anchors resolve; redirect targets exist), so the page-by-page review starts from a list of real defects.
Then one task per Explanation area builds its page from the sections it takes out of the how-to pages and reviews
those pages line by line. Install, Extend and the final nav, redirects and `CLAUDE.md` links close it.

**Tech Stack:** MkDocs Material (`mkdocs build --strict`), Go offline tests in `test/offline` (testify), `just`, the
generated CLI pages in `docs/reference/generated/cli/`.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md` (sections 4 How-to guides and 5 Explanation, Delivery
step 4: "Steps 3 to 6 each include the page-by-page review of the pages they touch").

## Global Constraints

- Every commit leaves `mkdocs build --strict` passing.
- How-to keeps **steps**, grouped as Install (sandbox, testbed, staging, production), Operate (release, deploy, backup
  and restore, rotate, upgrade Kubernetes, power, nodes), Extend (add an app, add a component, onboard a user, write
  the docs) and Troubleshoot.
- **What a component is and why** moves to Explanation; **tables to look things up in** move to Reference; **tool
  clicks** stay where they are in this PR and move to Use the tools in PR 5 (spec Delivery step 5).
- Explanation: one page per area, in this order: GitOps, network and mesh, secrets, identity, policy and security,
  observability, storage and backups, CI and delivery, nodes and power, testing. Each covers what the area does and how
  its parts fit, and links each choice to its decision record. The five pages of old `concepts/` (now
  `docs/explanation/*.md`) are folded in.
- A moved page keeps its URL through a redirect in `mkdocs.yml`; every file outside `docs/` that names a page is
  updated (`TestDocsPathsExist`). Specs and plans in `docs/superpowers/` keep their old links.
- No screenshots. No model identifier anywhere.
- The household's choices stay private: the docs describe the catalog, never which apps run or a real URL
  (`media-management.md` included).
- No open, exploitable weakness of the real home in a public file: a "what is proven where" section moves only as what
  is proven, never as a list of what production lacks.
- Each review finding is checked against the code it describes (file, recipe, flag, value) before the text changes; a
  claim that cannot be checked is removed or rewritten to what the code shows.
- British spelling and the repository's plain style (as the existing pages).

## Review Focus

1. A link into a moved section (`page.md#anchor`) from another page: the anchor must still resolve (Task 1 turns
   anchor validation on, so `--strict` fails).
2. A fact lost in the split: every sentence taken out of a how-to page lands in an Explanation or Reference page or is
   deleted on purpose with the reason in the commit message (each area task's diff check, Step 5 of Tasks 2–11).
3. A code comment, CLI message or `CLAUDE.md` line that points to a how-to page for a section that moved: the path
   still exists, so `TestDocsPathsExist` passes; each area task greps the repository for its pages' names and
   retargets the pointers whose subject moved.
4. An illustrative path in backticks (`apps/<name>.yaml`, `system/*/values.yaml`) taken by the path check for a
   missing file: placeholders (`<`, `*`, `{`) are skipped, everything else must exist (Task 1's test).
5. A "what is proven where" or measurements section turning into a list of production's gaps in a public page
   (Global Constraints): the reviewer reads every moved proof section for it.

---

### Task 1: The mechanical checks, and what they find

**Files:**
- Create: `test/offline/docs_content_test.go`
- Modify: `mkdocs.yml` (validation), the pages the tests flag
- Test: `test/offline/docs_content_test.go`

**Interfaces:**
- Produces: `docsReviewPages(t) []string` (every `.md` under `docs/` except `docs/superpowers/`,
  `docs/reference/generated/` and `docs/reference/decisions/`), used by the tests below and by Task 14.

- [ ] **Step 1: Write the failing tests**

```go
// Every repository path a page names in backticks exists (placeholders with <, *, { or absolute paths skipped)
func TestDocsRepoPathsExist(t *testing.T)
// The first word after `just ` in a code span or block is a recipe or module of the justfile (`just --summary`)
func TestDocsJustRecipesExist(t *testing.T)
// `lab a b c` names a command with a generated page: the longest prefix whose docs/reference/generated/cli/lab_a_b.md exists has at least one word after lab
func TestDocsLabCommandsExist(t *testing.T)
// Every redirect in mkdocs.yml points to a page that exists under docs/
func TestDocsRedirectTargetsExist(t *testing.T)
```

A path counts when it starts with one of `apps/ backstage/ cli/ docs/ infra/ platform/ scripts/ system/ test/
.github/` or is one of the root files (`justfile`, `mkdocs.yml`, `renovate.json5`, `flake.nix`, `CLAUDE.md`); a
trailing `:<line>` or `#anchor` is stripped. Each failure message names the page and the path.

- [ ] **Step 2: Run them**

Run: `go -C test test ./offline -run 'TestDocs(RepoPaths|JustRecipes|LabCommands|RedirectTargets)' -v`
Expected: FAIL, listing the stale paths and commands the docs name today (the review's first findings).

- [ ] **Step 3: Turn anchor validation on**

`mkdocs.yml`: `validation: {links: {anchors: warn}}` (MkDocs 1.6), so `mkdocs build --strict` fails on a dead anchor.
Run `mkdocs build --strict`; Expected: the dead anchors today, as warnings that fail the build.

- [ ] **Step 4: Fix each finding against the code**

For each flagged path, recipe, command or anchor: find what it became (`git log --follow`, the justfile, the CLI
pages) and correct the text, or delete the sentence when the thing is gone. A rename recorded in a spec is followed.

- [ ] **Step 5: Run the tests and the build**

Run: `go -C test test ./offline -run TestDocs -v && mkdocs build --strict`
Expected: PASS, build clean.

- [ ] **Step 6: Commit** — `test(docs): paths, recipes, lab commands, anchors and redirects named in the docs exist`,
  listing in the body the corrections by page.

### Tasks 2–11: One Explanation area each

Each area task has the same steps; the table gives its page, what it takes and the how-to pages it reviews.

| Task | Page (`docs/explanation/`) | Takes (sections moved in, then cut from the how-to page) | Reviews line by line | Decision records it links (the index's area) |
|---|---|---|---|---|
| 2 | `gitops.md` | `deploy-to-forgejo.md` "What `lab infra forgejo sync` owns" (the why); `releases.md` "Versions" (the why, the semver rule stays as a table in the how-to) | `deploy-to-forgejo.md`, `releases.md`, `post-installation.md` | GitOps |
| 3 | `network-and-mesh.md` | `lan-dns.md` "Who asks whom"; `public-surface.md` "Cloudflare's edge"; `expose-services-to-the-internet.md`'s explanation; `certificate-management.md` (whole, folded) | `lan-dns.md`, `alternate-dns-setup.md`, `public-surface.md`, `expose-services-to-the-internet.md`, `vpn-setup.md` | Network |
| 4 | `secrets.md` | `secrets-management.md` "Overview", "Unsealing and configuration", "Generated secrets" (the why); its steps ("Reading a secret", "Emergency access", "Reading a generated value", "Adding a destination", "Rotating", "Forgejo's deploy tokens…", "Secrets from OpenTofu") go to a new how-to `docs/how-to/operate/secrets.md`; `secrets-management.md` is removed | `secrets-rotation.md`, the new `operate/secrets.md` | Secrets |
| 5 | `identity.md` | `onboard-a-user.md` "Where everything is" (the why); `backstage.md` "Who signs in" (the groups' part) | `onboard-a-user.md` | Identity |
| 6 | `policy-and-security.md` | `policy.md` "Refused at admission, and when Kyverno is down", "Who creates an exception"; `runtime-detection.md` "What it costs", "What is proven where" (proof only); `supply-chain.md` intro; `cluster-scan.md` "Not fooled by the tools" | `policy.md`, `runtime-detection.md`, `supply-chain.md`, `cluster-scan.md`, `security-logs.md` | Security |
| 7 | `observability.md` | `alerts.md` "What a notification says", "Heartbeat"; `traces.md` "What sends spans"; `security-logs.md` "Where they come from" | `alerts.md`, `logs.md`, `traces.md`, `kiali.md` | Observability |
| 8 | `storage-and-backups.md` | `backup-and-restore.md` "Three layers", "Which volumes" | `backup-and-restore.md`, `single-node-cluster-adjustments.md` | Storage |
| 9 | `ci-and-delivery.md` | `in-cluster-ci.md` "How a push becomes an image"; `app-delivery.md` "The two roads", "How a version travels"; `backstage.md` "What the catalog shows"; `renovate.md` "What it updates", "How many pull requests" (the why); `ci.md` intro | `ci.md`, `in-cluster-ci.md`, `app-delivery.md`, `backstage.md`, `blog.md`, `renovate.md`, `glance.md`, `media-management.md` | CI and delivery |
| 10 | `nodes-and-power.md` | `power.md` intro (why no UPS, the marker); `pxe-boot.md` (explanation, whole, folded); `kubernetes-upgrades.md` "Order on a running cluster" moves as steps to a new how-to `docs/how-to/operate/upgrade-kubernetes.md` (the rest stays in Reference) | `power.md`, `add-or-remove-nodes.md`, `troubleshoot/pxe-boot.md`, the new `upgrade-kubernetes.md` | Nodes |
| 11 | `testing.md` (rewritten) | `sandbox-tests.md` "Groups: the sandbox runs what the specs need" (the why); the old `testing.md` (Terratest, gone since 14f: replaced); `development-shell.md` moves as steps to `docs/how-to/install/development-shell.md` | `sandbox-tests.md`, `development-shell.md` | Testing |

Measured numbers met in these sections ("What a run deploys, measured", "Measured on the hardware", the testbed's
"one measurement" sections, Falco's cost) move to `docs/reference/measurements.md` (Task 12 creates it; an area task
that meets one first creates it with its section). A history record ("What was found and decided (2026-11-05)",
"Production's first scans") moves there too, under "Records".

- [ ] **Step 1: Pin the area in the test.** Add the area to `explanationAreas` in `test/offline/docs_content_test.go`:

```go
// The Explanation pages, in the spec's order; each is in mkdocs.yml's Explanation nav in this order and links at
// least one record of its area on the decision records' index
var explanationAreas = []struct{ page, recordArea string }{ /* {"gitops.md", "GitOps"}, ... one per finished task */ }
func TestExplanationAreas(t *testing.T)
```

  The test reads the index's `## <area>` sections for the record files and requires the page to link one of them.
- [ ] **Step 2: Run it.** `go -C test test ./offline -run TestExplanationAreas -v` — Expected: FAIL, the page is
  missing.
- [ ] **Step 3: Write the page and cut the how-to sections.** Outline: what the area does; how its parts fit (in the
  order a reader meets them); each choice in one paragraph ending with its record's link; where to go for steps
  (the how-to pages) and values (Reference). The how-to page keeps a one-line pointer where a section left.
- [ ] **Step 4: Review the area's how-to pages line by line** against the code: each command, path, value, alert
  name, label and behaviour checked in the repository; a claim the code contradicts is corrected; a step that no
  longer exists is deleted. Keep a list of findings for the commit body.
- [ ] **Step 5: Check nothing was lost.** `git diff --word-diff` of the moved sections: every removed sentence appears
  in the new page or Reference, or the commit body says why it was dropped. Grep the repository (outside
  `docs/superpowers/`) for the reviewed pages' names; retarget pointers whose subject moved (Review Focus 3).
- [ ] **Step 6: Nav, tests, build.** Add the page to the Explanation nav in the spec's order; a removed page gets its
  redirect. Run `go -C test test ./offline -run 'TestDocs|TestExplanation|TestDecision' && mkdocs build --strict` —
  Expected: PASS.
- [ ] **Step 7: Commit** — `docs(explanation): <area>; its how-to pages reviewed`, findings by page in the body.

### Task 12: Install, and the Reference pages for measurements and records

**Files:**
- Create: `docs/reference/measurements.md` (if no area task made it)
- Move: `docs/how-to/install/production/first-deploy.md` → `docs/reference/first-deploy.md` (a record, not steps)
- Modify: the Install pages, `mkdocs.yml`, the files naming `first-deploy.md` (`CLAUDE.md`, `CLAUDE.local.md` is not
  in git and is updated by hand after the merge)

- [ ] **Step 1:** Add `docs/reference/first-deploy.md` and `docs/reference/measurements.md` to a `referencePages` list
  in `TestDocsRedirects`' neighbour test `TestReferencePagesInNav` (each listed page exists and is in the Reference
  nav); run it, Expected: FAIL.
- [ ] **Step 2:** Move `first-deploy.md` (`git mv`), redirect its old path, retarget its pointers. Move the testbed's
  and production deployment's measurement sections into `measurements.md`, one section per environment, each with
  its date.
- [ ] **Step 3:** Review line by line `requirements.md`, `sandbox.md`, `testbed.md`, `staging.md`,
  `production/{prerequisites,external-resources,configuration,deployment}.md`, `post-installation.md` as in Tasks
  2–11 Step 4. The sandbox's identity section (the spec's known correction) is checked against
  `scripts/onboard-user` and the identity specs; it is already written, so only its accuracy is reviewed.
- [ ] **Step 4:** Tests and build as Tasks 2–11 Step 6. **Step 5: Commit** — `docs(install): reviewed; the first
  deploy's record and the measurements in Reference`.

### Task 13: Extend: add an app, add a component

**Files:**
- Create: `docs/how-to/extend/add-an-app.md`, `docs/how-to/extend/add-a-component.md`
- Modify: the Operate pages whose "adding" sections they gather, `mkdocs.yml`

- [ ] **Step 1:** Add both pages to a `howToGroups` table in `TestHowToNav` (`mkdocs.yml`'s How-to nav has exactly the
  groups Install, Operate, Extend, Troubleshoot, in that order, and Extend lists these four pages:
  `add-an-app.md`, `add-a-component.md`, `onboard-a-user.md`, `write-the-docs.md`). Run it, Expected: FAIL.
- [ ] **Step 2:** Write `add-an-app.md` as one ordered checklist: the app file (`apps/<name>.yaml`, app-template, the
  rules in `CLAUDE.md`'s Sandbox section), its Kanidm client and `oauth2ClientNamespaces`, the backup label, the
  securityContext or a `PolicyException`, egress, the LAN route and Blocky (`lan-dns.md` "Adding a LAN app"), the
  public route (`public-surface.md` "Publishing an app"), the delivery road (`app-delivery.md` "Adding an app to the
  road"), the catalog description, `test/scopes.yaml`, the sandbox run. Each item links the section that holds its
  detail; the source sections stay where they are (no duplicate text).
- [ ] **Step 3:** Write `add-a-component.md` the same way: the wrapper chart under `system/` or `platform/`, its
  `values-dev.yaml`, its CRDs (`scripts/vendor-crds`, `lab crds generate`), the mesh's `allow` policy and HBONE,
  egress, secrets (`ExternalSecret`, the rotation catalog), the `policy` check, `test/scopes.yaml`'s group and
  `deployGroups:` (`sandbox-tests.md` "Adding a component or a spec"), a CI check if it needs one (`ci.md` "Adding a
  check"). Every rule cited is checked against the check that enforces it.
- [ ] **Step 4:** Order Operate's nav: release, deploy, backup and restore, rotate (`secrets-rotation.md`,
  `secrets.md`), upgrade Kubernetes, power, nodes (`add-or-remove-nodes.md`, `single-node-cluster-adjustments.md`),
  then the other Operate pages as they are. Tests and build. **Step 5: Commit** — `docs(how-to): add an app, add a
  component; Operate in the spec's order`.

### Task 14: The whole site

**Files:** `mkdocs.yml`, `docs/explanation/index.md`, `test/offline/docs_paths_test.go`, `CLAUDE.md`

- [ ] **Step 1:** `TestExplanationAreas` gains: all ten areas present, and every decision record linked from at least
  one Explanation page. `TestDocsRedirects`' `moved` list gains each page this PR moved, with the new count. Run,
  Expected: FAIL on whatever is missing.
- [ ] **Step 2:** `explanation/index.md` lists the ten pages with one line each; fix what Step 1 found.
- [ ] **Step 3:** `CLAUDE.md`: every docs path it names that moved (`explanation/secrets-management.md` and the
  others) retargeted, checked by `TestDocsPathsExist`.
- [ ] **Step 4:** Run `direnv exec . scripts/ci-check all`. Expected: PASS (a network failure in a state test is
  rerun, not ruled away).
- [ ] **Step 5: Commit** — `docs: the Explanation index; redirects and pointers for the pages PR 4 moved`.

Then the final whole-branch review on the most capable model, the fix pass, and the pull request (no sandbox spec is
selected by docs-only changes; check `lab test scope --base origin/master`).
