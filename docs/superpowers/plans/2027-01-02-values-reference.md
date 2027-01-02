# Values Reference (pull request 1) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `lab docs generate` writes one page per chart and app with every value we set, its default and its reason, and
`lab docs check` refuses a new choice without a reason.

**Architecture:** Three small units in `cli/internal/docsgen`: reading a values file into rows with the comment that
covers each, reading the pinned charts' defaults, and the rule for what needs a reason. A `Values` generator joins them
into pages; the check compares today's unexplained choices with a list that may only shrink.

**Tech Stack:** Go 1.27, `go.yaml.in/yaml/v4` (`yaml.Node`, already used), testify, bash, MkDocs.

**Spec:** `docs/superpowers/specs/2027-01-02-values-reference-design.md`

**Scope:** the spec's delivery item 1. Items 2 to 6 write comments against the list this produces and need no plan of
their own; item 7 is the deferred minors.

## Global Constraints

- No render changes in this pull request: under `system/`, `platform/` and `apps/` only comments and blank lines may
  change (the final review: file headers stood as their first key's reason).
- Pages live only under `docs/reference/generated/values/`; only `values/index.md` is in `mkdocs.yml`'s `nav`.
- A page never shows an image's version (tag or digest), and never says which catalogue apps run anywhere.
- No new Go module and no new basic check: everything runs in `docs-generated`.
- Never `git add -A`. Commits end with the two attribution lines.
- Heavy runs one at a time, none beside a running local sandbox.

## Review Focus

- A value that holds `|`, a newline, `<`, `{{` or backticks must show as written and not break the table (Task 4).
- A comment above a key that follows a blank line, or a file's header comment, must not be taken for the first key's
  reason (Task 1).
- `null` in an overlay removes what `values.yaml` set, as Helm 4 does (checked 2027-01-02), and shows as `null` (Task 4).
- A dependency with an `alias`, or the same chart twice, finds its defaults under the key our values use (Task 3).
- A file moved or a key renamed must give a message that names the exact line to delete from the list (Task 5).

---

### Task 1: Reading a values file with its comments

**Files:** Create `cli/internal/docsgen/values_read.go`, `values_read_test.go`

**Interfaces — Produces:**

```go
// entry is one value a file sets
type entry struct {
	Path   string     // dotted, full: app-template.blocky.cacheItems; a key holding a dot is quoted: a."b.c"
	Node   *yaml.Node // alias resolved
	Line   int        // in the file, 1-based
	Reason string     // the comment covering it, one line, without "#"; "" when none does
}
const coveredMax = 6 // values a block's comment covers
func readValues(path string) ([]entry, error) // in the file's order
```

A list, a multi-line text and each child of a `rawResources` mapping are one entry. An empty map is one entry. An app
file's top-level `homelab:` list is its description, not a value: skipped.

- [ ] **Step 1: Write the failing tests** over inline YAML written to `t.TempDir()`:

```go
// "# size\ncacheItems: 20000"            -> Reason "size"
// "cacheItems: 20000  # size"            -> Reason "size"
// "# two\n# lines\na: 1"                 -> Reason "two lines"
// "resources:" commented, 3 values below -> all three carry its reason
// a block commented, 7 values below      -> none of the seven does; a commented child keeps its own
// both a block's and the value's comment -> the value's own wins
// "# file header\n\na: 1"                -> Reason "" (TestReadValuesFileHeader)
// "b: 1\n\n# about c\nc: 2"              -> c has "about c", b has ""
// "x: &p {cpu: 1}\ny: *p"                -> y.cpu is an entry, Node resolved
// rawResources: {a: {...}, b: {...}}     -> two entries
// `a: {"b.c": 1}`                        -> Path `a."b.c"`
// "homelab: [...]" in an app file        -> no entry
```

- [ ] **Step 2:** Run `go -C cli test ./internal/docsgen -run TestReadValues`. Expected: FAIL, `undefined: readValues`.
- [ ] **Step 3: Implement** `readValues`. yaml/v4 attaches a file's header to the document or the first key: take only the
  comment lines that touch the key, by comparing line numbers with the source.
- [ ] **Step 4:** Same command. Expected: PASS.
- [ ] **Step 5: Try the limit** on `system/{blocky,loki,rook-ceph,monitoring-system,kyverno}`,
  `platform/{forgejo,zot,kargo}` and `apps/{matrix,ntfy}.yaml`: list each block whose comment stops covering its values at
  6 and would at 8 or 10. Move `coveredMax` once if most of those comments do explain every value; record the count in
  the commit message and the spec.
- [ ] **Step 6: Commit** `feat(docs): values files read with the comment that covers each value`

### Task 2: What needs a reason

**Files:** Create `cli/internal/docsgen/values_rule.go`, `values_rule_test.go`

**Interfaces — Consumes:** `entry`. **Produces:**

```go
type need int
const (
	plain    need = iota // shown, never asked for
	standard             // the house's security settings: one shared reason
	choice               // needs a reason
)
func classify(e entry) need
```

Order of the rule: standard, then plumbing by the last key (`name image repository registry tag digest port targetPort
containerPort path mountPath subPath kind apiVersion protocol key accessMode defaultContainerOptionsStrategy`), then
choice, then plain.

- [ ] **Step 1: Write the failing test** `TestClassify`, a table of YAML line, path and expected need:

```go
{"replicas: 2", choice}, {"enabled: false", choice}, {"memory: 256Mi", choice}, {"cpu: 50m", choice},
{"retention: 30d", choice}, {`schedule: "0 2 * * *"`, choice}, {"failurePolicy: Fail", choice},
{"NTFY_AUTH_DEFAULT_ACCESS: deny-all", choice}, {"strategy: RollingUpdate", choice}, {"args: [--x]", choice},
{"allowlist: []", plain}, {"script: |\n  a\n  b", choice}, {"port: 80", plain}, {"name: web", plain},
{"host: example", plain}, {"lanAddress: \"\"", plain}, {"accessMode: ReadWriteOnce", plain},
{"securityContext: {allowPrivilegeEscalation: false}", standard}, {"securityContext: {allowPrivilegeEscalation: true}", choice},
{"securityContext: {runAsNonRoot: true}", standard}, {"securityContext: {runAsNonRoot: false}", choice},
{"capabilities: {drop: [ALL]}", standard}, {"capabilities: {add: [NET_ADMIN]}", choice},
{"seccompProfile: {type: RuntimeDefault}", standard}, {"seccompProfile: {type: Unconfined}", choice},
```

- [ ] **Step 2:** Run `-run TestClassify`. Expected: FAIL, `undefined: classify`.
- [ ] **Step 3: Implement** `classify`.
- [ ] **Step 4:** Expected: PASS. **Step 5: Commit** `feat(docs): which values need a reason`

### Task 3: The charts' defaults

**Files:** Create `scripts/chart-archives`, `cli/internal/docsgen/values_chart.go`, `values_chart_test.go`; Modify
`scripts/render-chart`

**Interfaces — Produces:**

```go
type source struct{ Name, Version, Repo string } // a pinned chart, for the page's heading
// chartDefaults gives a component's defaults under the keys our values use (the dependency's alias, else its name)
func chartDefaults(root, target string) (*yaml.Node, []source, error) // target: system/blocky or apps/ntfy.yaml
func defaultOf(defaults *yaml.Node, path string) (*yaml.Node, bool)
func upstreamLink(s source) string
```

`scripts/chart-archives <target>` prints the path of each pinned chart's archive, downloading it if missing. Its download
functions (`locked`, `retry`, `pull_chart`, `update_dependencies`, `drop_undeclared`) move out of `render-chart` into
`scripts/lib/chart-cache.sh`, which both source, so there is one cache and one lock.

`upstreamLink` is Artifact Hub's page for the version where a small table in the file maps the repository to its name
there; otherwise the repository's address, and the page then says "no page for this version". An `oci://` address becomes
`https://`.

- [ ] **Step 1: Write the failing tests** with archives built in the test (`archive/tar`), the script replaced by a
  package variable as `render` is in `alerts.go`:

```go
// chart "web" with values "a: 1", dependency {name: web}              -> default web.a = 1
// the same with alias: front                                          -> front.a = 1, web.a absent
// web holding charts/db/values.yaml "size: 1Gi"                       -> web.db.size = 1Gi
// web's own values set db.size: 2Gi                                   -> web.db.size = 2Gi (the parent wins)
// two aliases of one chart                                            -> both keys
// apps/x.yaml                                                         -> app-template's defaults at the top level
// a wrapper with no dependencies (system/egress)                      -> no defaults, no sources, no error
// TestUpstreamLinks: every repository in system/*/Chart.yaml, platform/*/Chart.yaml and the apps source gives a link
//   starting with https://
```

- [ ] **Step 2:** Run `-run 'TestChartDefaults|TestUpstreamLinks'`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement**, the shell library first.
- [ ] **Step 4:** The tests pass; then `scripts/render-chart system/blocky`, `scripts/render-chart system/loki dev` and
  `scripts/render-chart apps/ntfy.yaml` are byte-identical to `origin/master`'s.
- [ ] **Step 5: Commit** `feat(docs): the pinned charts' default values`

### Task 4: The pages

**Files:** Create `cli/internal/docsgen/values.go`, `values_test.go`; Modify `docsgen.go` (`Generators`), `mkdocs.yml`;
Create `docs/reference/generated/values/*.md` (generated)

**Interfaces — Consumes:** Tasks 1 to 3, `deployed` (`alerts.go`), `table`, `inert`. **Produces:**

```go
func Values(root string) ([]Page, error)
func overlay(base, over *yaml.Node) *yaml.Node // Helm's merge: maps merge, lists and scalars replace, null keeps base
```

The page is the spec's "The page" section. Decided here:

- Environments: `prod` Production, `dev` Sandbox, `testbed` Testbed, each only when `deployed(root, env)` says so; files
  in order `values.yaml`, `values-local.yaml` (dev, testbed), `values-<env>.yaml`. The same value as Production's shows
  `same`.
- A component no environment deploys fails the generator, naming it.
- The name, description and how-to come from `Chart.yaml`'s annotations and an app file's `homelab:` list.
- A standard setting's reason is `standard (policy)`, linking `../../../how-to/operate/policy.md`; a plain value without a
  comment has an empty cell; a choice without one shows `not explained yet`.
- Version fields are skipped: keys `tag`, `digest`; any text matching `[:@](sha256:|v?\d)` after an image's name is cut at
  the version.
- Links to a line point at `https://github.com/<seed repository>/blob/master/<file>#L<n>`, the repository read from
  `infra/production/cluster/config.json`. To keep pages from going stale on every shifted line, only summarised rows
  (long lists, scripts, `rawResources`) carry one.

- [ ] **Step 1: Write the failing tests**: a golden page for a fixture component `testdata/values/` holding
  `values.yaml`, `values-local.yaml` and `values-dev.yaml`, plus:

```go
// TestOverlayAsHelm: a list replaces; a map merges; null in the overlay keeps the base
// TestValuesColumns: deployed only in dev -> no Production column; testbed equal to prod -> no Testbed column
// TestValuesCells: values `a|b`, "<x>", "{{ .Values.global.baseDomain }}", "`q`" each show as written in one cell
// TestValuesNoImageVersions: "repo/app:1.2.3@sha256:ab" shows "repo/app"; tag and digest rows are absent
// TestValuesLists: 5 plain items shown whole; 6 -> "6 entries" with a link; a 40-line script -> "text, 40 lines"
```

- [ ] **Step 2:** Run `-run 'TestValues|TestOverlay'`. Expected: FAIL. **Step 3: Implement.** **Step 4:** PASS.
- [ ] **Step 5: Check the real pages.** `go -C cli run ./cmd/lab docs generate`, then `mkdocs build --strict`; read
  blocky's, monitoring-system's and ntfy's built pages against their files. For three components, compare the Sandbox
  column of ten values with the value in `scripts/render-chart <dir> dev`'s output.
- [ ] **Step 6: Commit** the code, `mkdocs.yml` and the pages: `feat(docs): a page of values for each chart and app`

### Task 5: The list that only shrinks

**Files:** Create `cli/internal/docsgen/values_missing.go`, `values_missing_test.go`, `values_missing.txt`; Modify
`docsgen.go` (`Check`), `cli/internal/cli/docs.go`

**Interfaces — Produces:** `func checkReasons(root string, listed []byte) error`; `lab docs missing` prints today's list
in the file's format (`<file> <path>`, sorted).

- [ ] **Step 1: Write the failing tests:**

```go
// a choice without a reason, not listed -> error holds "system/x/values.yaml:3 a.replicas: say why in a comment"
// listed and still unexplained          -> nil
// listed, now explained                 -> error holds "delete from values_missing.txt: system/x/values.yaml a.replicas"
// listed, file or key gone              -> the same error
// the same path in values-dev.yaml      -> judged on its own
// both kinds of failure at once         -> one error naming all of them
```

- [ ] **Step 2:** Expected: FAIL. **Step 3: Implement**; `Check` runs it after the pages and reports both.
- [ ] **Step 4:** PASS; write the real list with `lab docs missing`; `lab docs check` exits 0. Remove a comment from
  `system/blocky/values.yaml`'s `cacheItems` neighbour by hand, see it fail with the line, and restore it.
- [ ] **Step 5: Commit** `feat(docs): a new choice without a reason fails docs-generated`

### Task 6: Renovate's hook

**Files:** Modify `scripts/renovate-post-upgrade`, `renovate.json5`, `cli/internal/docsgen/docsgen.go`,
`cli/internal/cli/docs.go`, `docs/how-to/operate/renovate.md`, `docs/superpowers/deferred-minors.md`; Test
`cli/internal/docsgen/docsgen_test.go`, `test/offline/renovate_test.go`

**Interfaces — Produces:** `var Generators = map[string]Generator` keyed `alerts cli config just scripts secrets values`;
`func Generate(root string, only ...string) error`. With `only`, other generators do not run and no file is removed
except stale ones in `values/` when `values` is named. An unknown name is an error listing the known ones.

- [ ] **Step 1: Write the failing tests:** `TestGenerateOnly` (`values` leaves a hand-changed `just.md` alone and never
  calls `Just`; an unknown name fails); in `TestRenovatePostUpgradeTasks`, `fileFilters` gains
  `docs/reference/generated/alerts.md` and `docs/reference/generated/values/**`, and the script's `go_version` equals the
  dev shell's `go version`.
- [ ] **Step 2:** FAIL. **Step 3: Implement.** The script gains `go_version=`, `install-tool golang "$go_version"`, and
  after `scripts/vendor-crds`: `go -C cli run ./cmd/lab crds generate`, then
  `go -C cli run ./cmd/lab docs generate --only values,alerts`. Remove the deferred minor "10d on Actions" about
  `lab crds generate`.
- [ ] **Step 4:** PASS, then prove the script where Renovate runs it: in the container image the workflow pins, with this
  checkout copied in and one chart's version bumped; it exits 0, changes only files the filters match, and takes under
  15 minutes (the job stops at 55). Record the time in the pull request.
- [ ] **Step 5: Commit** `feat(renovate): a chart bump arrives with its values and alerts pages`

### Task 7: Comparing renders, and the guide

**Files:** Create `scripts/compare-renders`, `test/offline/compare_renders_test.go`; Modify
`docs/how-to/extend/write-the-docs.md`, `docs/how-to/extend/add-a-component.md`, `docs/how-to/extend/add-an-app.md`,
`docs/how-to/operate/sandbox-tests.md`, `docs/superpowers/specs/2026-12-16-docs-design.md` (18a-2's status)

**Interfaces — Produces:** `scripts/compare-renders [base]` (default `origin/master`): for every component and app the
branch changes, renders base (a temporary `git worktree`) and working tree for `prod`, `dev` and `testbed`; prints each
that differs and exits 1, else prints how many it compared and exits 0. Nothing changed is exit 0 with "nothing to
compare".

- [ ] **Step 1: Write the failing test** `TestCompareRenders` in a temporary clone: a comment added to
  `system/blocky/values.yaml` exits 0; `replicas: 3` exits 1 and names `system/blocky`.
- [ ] **Step 2:** FAIL. **Step 3: Implement.** Charts whose templates give random values at each render are found by
  rendering base twice: they are reported as "not comparable" and fail, so nobody takes them for proven.
- [ ] **Step 4:** PASS, and a run with a comment added to one file of each of `system/`, `platform/`, `apps/`.
- [ ] **Step 5: Write the guide:** the new pages, what needs a reason, how far a comment reaches, what to write when
  nobody knows why, the list, and that a comment-only pull request shows `scripts/compare-renders`'s output instead of a
  sandbox run.
- [ ] **Step 6: Commit** `docs: how to explain a value, and a script proving comments change no render`

### Task 8: The pull request

- [ ] `scripts/ci-check all` passes; `lab test scope --base origin/master` says what the sandbox must run, and it ran.
- [ ] A fresh reviewer reads the whole branch against the spec; its findings are handled.
- [ ] Push, open the pull request into `master` with the number of pages, the length of the list and the hook's time.
