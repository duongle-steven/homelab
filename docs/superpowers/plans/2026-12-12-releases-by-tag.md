# Releases by tag Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A release is a tag `vX.Y.Z` promoted from a candidate `vX.Y.Z-rc.N` that the whole sandbox proved, and
`just infra deploy production --version vX.Y.Z` deploys only such a tag, pushing it to Forgejo where only `deploy`
may push `v*`.

**Architecture:** A Go package `cli/internal/release` owns the rules (version arithmetic from conventional commits and
`Upgrade:` footers, candidate numbering, promotion, the deploy order); `lab release` exposes them to two workflows
(`release.yaml` cuts a candidate with a GitHub App's token, `sandbox-rc.yaml` proves and promotes it) and to `checks`
(a Renovate major or a breaking commit without `Upgrade:` fails the pull request). `cli/internal/guard` gains
`VerifyRelease` beside the old `Verify` (both modes live for release 7), and `cli/internal/forgejo` pushes and protects
the tag. git-cliff renders the changelog only.

**Tech Stack:** Go (cobra, the Forgejo SDK v3), GitHub REST API, GitHub Actions, git-cliff, just.

**Spec:** `docs/superpowers/specs/2026-12-12-releases-by-tag-design.md`

## Global Constraints

- Tags: candidates `vX.Y.Z-rc.N` (N from 1), finals `vX.Y.Z`; the ruleset and Forgejo pattern is `v*`.
- First version `v0.7.0` when no final `v*` tag exists; the commits counted then start at the newest `prod-*` tag.
- 0.x: a breaking change bumps the minor; from 1.0.0 the major. `feat` bumps the minor; anything else the patch.
- Breaking = a subject `type(scope)!:`, a `BREAKING CHANGE:` or `BREAKING-CHANGE:` footer, or an `Upgrade:` footer
  whose value is not `none` (the user's rule: major = manual steps). A breaking commit without `Upgrade:` is refused.
- Merge commits are not counted (`git log --no-merges`); their branches' commits are.
- Deploy order: no `v*` on Forgejo allows any; otherwise refuse a lower version, more than one minor ahead in the same
  major, or a major jump other than to `(major+1).0.z`. The same version again is allowed (a re-run).
- A release's proof is only workflow `.github/workflows/sandbox-rc.yaml`, event `push`, `head_branch`
  `vX.Y.Z-rc.N`, run concluded `success` with its job `sandbox` concluded `success`.
- The release App: `duongle-lab-release`, Contents read/write, Metadata read; repository variable `RELEASE_APP_ID`,
  secret `RELEASE_APP_KEY`. Actions pinned by full SHA with the version in a comment (`scripts/check-workflows`).
- No model identifier in any commit, comment or document. Commits end with the attribution line; stage named paths only.
- Branches: this work goes to `dev` as feature branches (release 7, old rules); Task 10 and 11 happen after.

## Review Focus

1. A candidate whose tag was pushed by `GITHUB_TOKEN` (or by hand without the App) starts no `sandbox-rc` run: verify
   must then refuse for "no proof", never pass on a `sandbox` check from another workflow (Task 3's
   `TestVerifyReleaseRefusesAnotherWorkflowsSandbox`).
2. A re-run of `sandbox-rc` after a flaky failure: the run's conclusion becomes `success` in place; verify must take
   the newest attempt (the run object's own conclusion), not refuse because an earlier attempt failed (Task 3's
   `TestVerifyReleaseAcceptsARerun`).
3. A candidate superseded while proving (`rc.1` still running when `rc.2` is cut): `rc.1`'s promote must stop
   (Task 2's `TestPromotableRefusesASupersededCandidate`).
4. A local tag `v0.7.0` that differs from GitHub's (fetched before a deletion, or made by hand): verify compares both
   with HEAD (Task 3's `TestVerifyReleaseRefusesALocalTagElsewhere`).
5. Forgejo holding a `v*` tag newer than the target (someone deployed ahead from another checkout): refused as a
   downgrade, and a deploy of the same version re-runs (Task 1's `TestAllowed` cases).

---

### Task 1: Release rules (`cli/internal/release`)

**Files:**
- Create: `cli/internal/release/version.go` (Version, Parse, ordering, Allowed)
- Create: `cli/internal/release/commits.go` (Commit, Commits, Classify, Next, UpgradeNotes, PullProblems)
- Create: `cli/internal/release/tags.go` (LastFinal, Base, Candidate, Promotable)
- Test: `cli/internal/release/version_test.go`, `commits_test.go`, `tags_test.go` (tags with a temp git repo, as
  `cli/internal/guard/verify_test.go`'s `repos` helper does)
- Modify: the spec's Versions section: the arithmetic is Go's, git-cliff renders the changelog only (git-cliff cannot
  count a non-`none` `Upgrade:` footer as breaking).

**Interfaces:**
- Produces:
  - `type Version struct{ Major, Minor, Patch, RC int }` (`RC == 0` is a final); `Parse(tag string) (Version, error)`
    (requires the leading `v`); `(Version) String() string` (`v0.7.0`, `v0.7.0-rc.2`); `(Version) Final() Version`;
    `(Version) Less(Version) bool` (semver: a candidate is below its final).
  - `Allowed(running *Version, target Version) error` (`running == nil`: nothing deployed).
  - `type Commit struct{ SHA, Subject, Body string }`; `Commits(root, from, to string) ([]Commit, error)`
    (`git log --no-merges --format=%H%x00%s%x00%b%x1e from..to`; `from == ""` means all of `to`).
  - `type Change int` with `Patch`, `Minor`, `Breaking`; `Classify(Commit) (change Change, upgrade string)`
    (`upgrade` is the `Upgrade:` footer's value, `""` when absent, multi-line values joined by the footer's
    continuation lines).
  - `Next(last Version, commits []Commit) (Version, error)`: errors `ErrNothing` (no commit) and a `*MissingUpgrade`
    listing every breaking commit without `Upgrade:` (subject and short SHA).
  - `UpgradeNotes(commits []Commit) []string`: `"<subject> (<sha12>): <upgrade>"` for each value other than `none`,
    oldest first.
  - `PullProblems(commits []Commit, labels []string) []string`: the breaking commits without `Upgrade:`, and, when
    `labels` holds `major`, `"a major bump needs a commit with Upgrade: <what to do> or Upgrade: none"` unless some
    commit carries `Upgrade:`.
  - `LastFinal(root string) (string, error)`: the highest final `v*` tag merged into HEAD, `""` when none.
  - `Base(root string) (from string, last *Version, err error)`: `LastFinal`, else the newest `prod-*` tag merged into
    HEAD with `last == nil` (the first release is then `First = Version{0, 7, 0, 0}` whatever the commits say,
    provided `Next`'s refusals pass).
  - `Candidate(root string, v Version) (Version, error)`: `v` with `RC` one above its existing `-rc.*` tags; refuses
    when HEAD already carries any `-rc.*` of `v` ("re-run its failed jobs instead").
  - `Promotable(tags []string, rc Version) error`: refuses when a higher `-rc.N` of the same final exists or the final
    exists.

- [ ] **Step 1: Write the failing tests**

```go
func TestNext(t *testing.T) {
	v := func(s string) Version { x, err := Parse(s); require.NoError(t, err); return x }
	c := func(subject, body string) Commit { return Commit{SHA: "0123456789abcdef", Subject: subject, Body: body} }
	for _, tc := range []struct {
		last, want string
		commits    []Commit
	}{
		{"v0.7.0", "v0.7.1", []Commit{c("fix(blog): typo", ""), c("chore(deps): update x", "")}},
		{"v0.7.1", "v0.8.0", []Commit{c("feat(apps): glance", "")}},
		{"v0.7.1", "v0.8.0", []Commit{c("refactor!: rename", "Upgrade: delete Deployment x once")}},
		{"v0.7.1", "v0.8.0", []Commit{c("chore(deps): update app-template to v6", ""), c("chore: upgrade notes", "Upgrade: delete each Deployment once")}},
		{"v0.7.1", "v0.7.2", []Commit{c("chore(deps): update chart to v3", ""), c("chore: upgrade notes", "Upgrade: none")}},
		{"v1.2.3", "v2.0.0", []Commit{c("fix: x", "BREAKING CHANGE: y\nUpgrade: z")}},
	} {
		got, err := Next(v(tc.last), tc.commits)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got.String())
	}
	_, err := Next(v("v0.7.0"), nil)
	assert.ErrorIs(t, err, ErrNothing)
	_, err = Next(v("v0.7.0"), []Commit{c("feat!: drop dev", "")})
	var missing *MissingUpgrade
	assert.ErrorAs(t, err, &missing)
}

func TestAllowed(t *testing.T) // nil → any; v0.7.0→v0.8.3 ok; v0.7.0→v0.9.0 refused; v0.8.0→v0.7.5 refused;
                               // v0.8.0→v0.8.0 ok; v0.9.2→v1.0.0 ok; v1.4.0→v2.1.0 refused; v1.4.0→v3.0.0 refused
func TestParse(t *testing.T)   // "v0.7.0-rc.2" round-trips; "0.7.0", "v0.7", "v0.7.0-beta.1", "prod-2026.12.12" refused
func TestUpgradeNotes(t *testing.T)   // "none" skipped, order kept, multi-line value kept
func TestPullProblems(t *testing.T)   // label major without Upgrade → 1 problem; with "Upgrade: none" → 0; breaking "!" without → 1
func TestCandidate(t *testing.T)      // rc.1 then rc.2 on a new commit; refused when HEAD carries v0.7.0-rc.1
func TestPromotableRefusesASupersededCandidate(t *testing.T) // tags rc.1, rc.2: Promotable(rc.1) errors, rc.2 passes; with v0.7.0 present both error
func TestBase(t *testing.T)           // only prod-2026.12.12 → from that tag, last nil; with v0.7.0 → v0.7.0; v0.7.0-rc.1 ignored
```

- [ ] **Step 2: Run them to see them fail**

Run: `go -C cli test ./internal/release/`
Expected: FAIL (package does not build: undefined names).

- [ ] **Step 3: Implement the three files with the signatures above**

Footers are trailer-style lines at the start of a body line (`^(Upgrade|BREAKING[ -]CHANGE): `); a continuation is a
following line indented by whitespace. Tags come from `git tag --merged HEAD --list 'v*'` / `'prod-*'` and
`git tag --points-at HEAD`; order with `Less`, never with string sort.

- [ ] **Step 4: Run the tests**

Run: `go -C cli test ./internal/release/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cli/internal/release docs/superpowers/specs/2026-12-12-releases-by-tag-design.md
git commit -m "feat(lab): release rules: versions, upgrade notes, candidates, deploy order"
```

### Task 2: `lab release` and the changelog

**Files:**
- Create: `cli/internal/cli/release.go`, test `cli/internal/cli/release_test.go`
- Modify: `cli/internal/cli/root.go` (`root.AddCommand(newReleaseCmd())`)
- Create: `cliff.toml` (groups by conventional type; `filter_unconventional = true`; no bump section: Go computes the
  version)
- Modify: `flake.nix` (`git-cliff` in the dev shell's packages, with a comment: the release notes)

**Interfaces:**
- Consumes: Task 1's package.
- Produces (commands; exit 1 with the reason on refusal):
  - `lab release plan [--json]`: `Base`, `Commits(from, HEAD)`, `Next` (or `First`), `Candidate`; prints the version,
    the candidate and the notes. `--json` prints `{"version":"v0.7.0","candidate":"v0.7.0-rc.1","notes":"..."}`.
    Notes: `## Upgrade notes` with `UpgradeNotes` (or `None.`), then git-cliff's output for `from..HEAD`
    (`git-cliff --config cliff.toml --tag <version> --strip all <from>..HEAD`; `from == ""` → `HEAD`).
  - `lab release check-pull --base <sha> [--labels a,b]`: `Commits(base, HEAD)`, prints `PullProblems`, fails when any.
  - `lab release promotable <candidate-tag>`: `git tag --list 'v*'`, `Promotable`; prints the final tag on success.
  - `lab release notes --from <tag|""> --to <tag>`: prints `UpgradeNotes` of the range for the deploy (`None.` when empty).

- [ ] **Step 1: Write the failing tests** (cobra commands run against a temp repo, as `infra_forgejo_test.go` runs its
  commands)

```go
func TestReleasePlanJSON(t *testing.T)        // repo with tag prod-2026.12.12 then "feat: x" → version v0.7.0, candidate v0.7.0-rc.1, notes start "## Upgrade notes"
func TestReleasePlanRefusesMissingUpgrade(t *testing.T) // "feat!: y" without footer → error naming the commit's short SHA
func TestReleaseCheckPullMajorLabel(t *testing.T)       // --labels sandbox,major, no Upgrade: → error; add "Upgrade: none" commit → ok
func TestReleasePromotable(t *testing.T)                // prints v0.7.0 for the newest candidate
```

Skip `TestReleasePlanJSON`'s notes body check when `git-cliff` is not on PATH (`exec.LookPath`), so `go test`
outside the dev shell still runs the rest.

- [ ] **Step 2: Run them to see them fail** — `go -C cli test ./internal/cli/ -run Release` → FAIL.
- [ ] **Step 3: Implement `newReleaseCmd() *cobra.Command` with the four subcommands; add `cliff.toml` and git-cliff.**
- [ ] **Step 4: Run** `direnv exec . go -C cli test ./internal/cli/ -run Release` → PASS; `direnv exec . lab release plan`
  on the checkout prints a v0.7.0 plan from `prod-2026.12.12` (`scripts/lab release plan`).
- [ ] **Step 5: Commit** `git add cli/internal/cli/release.go cli/internal/cli/release_test.go cli/internal/cli/root.go cliff.toml flake.nix flake.lock`
  `git commit -m "feat(lab): lab release plan, check-pull, promotable, notes"`

### Task 3: Verify a release (`cli/internal/guard`)

**Files:**
- Create: `cli/internal/guard/release.go`, test `cli/internal/guard/release_test.go`
- Modify: `cli/internal/guard/github.go` (a `getOptional` returning `found == false` on 404; the methods below)

**Interfaces:**
- Consumes: `release.Version`.
- Produces:
  - `type Release struct{ Draft, Prerelease bool; URL string \`json:"html_url"\` }`;
    `(GitHub) Release(ctx, repository, tag string) (*Release, error)` (`GET /repos/{r}/releases/tags/{tag}`, nil on 404).
  - `(GitHub) TagCommit(ctx, repository, tag string) (string, error)` (`GET /repos/{r}/commits/{tag}` → `sha`, `""` on 404).
  - `type WorkflowRun struct{ ID int64; HeadBranch string \`json:"head_branch"\`; Event, Path, Status, Conclusion string; URL string \`json:"html_url"\` }`;
    `(GitHub) WorkflowRuns(ctx, repository, sha string) ([]WorkflowRun, error)` (`GET /repos/{r}/actions/runs?head_sha=&event=push&per_page=100`).
  - `(GitHub) JobConclusion(ctx, repository string, runID int64, name string) (string, error)` (`GET /actions/runs/{id}/jobs`).
  - `VerifyRelease(ctx context.Context, root, repository string, v release.Version, gh GitHub) (string, error)`:
    returns HEAD when: `Clean(root)`; `git rev-parse <tag>^{commit}` is HEAD; `TagCommit` is HEAD; `Release` is
    published (not nil, not draft, not prerelease); some run in `WorkflowRuns(HEAD)` has
    `Path == ".github/workflows/sandbox-rc.yaml"`, `Event == "push"`, `HeadBranch` matching `^<v>-rc\.[0-9]+$`,
    `Status == "completed"`, `Conclusion == "success"` and `JobConclusion(..., "sandbox") == "success"`; `checks`
    succeeded on HEAD (`succeeded`) or, failing that, on `HEAD^2` when `HEAD^{tree}` equals `HEAD^2^{tree}`.
    Each refusal names the tag and what is missing, with the run's URL when there is one.

- [ ] **Step 1: Write the failing tests** (extend `verify_test.go`'s `github` fake with `/releases/tags/`,
  `/commits/{tag}`, `/actions/runs` and `/actions/runs/{id}/jobs`)

```go
func TestVerifyRelease(t *testing.T)                          // everything present → HEAD
func TestVerifyReleaseRefusesAPrerelease(t *testing.T)        // a candidate not promoted
func TestVerifyReleaseRefusesAnotherWorkflowsSandbox(t *testing.T) // check-run "sandbox" from sandbox-label.yaml only → "no sandbox-rc run"
func TestVerifyReleaseAcceptsARerun(t *testing.T)             // one run, conclusion success after a rerun (the run's own fields)
func TestVerifyReleaseRefusesALocalTagElsewhere(t *testing.T) // local v0.7.0 on another commit than HEAD
func TestVerifyReleaseRefusesHEADNotTheTag(t *testing.T)      // GitHub's tag on another commit
func TestVerifyReleaseChecksOnTheSameTree(t *testing.T)       // no checks on HEAD (a merge), success on HEAD^2 with the same tree → passes; different tree → refused
```

- [ ] **Step 2: Run** `go -C cli test ./internal/guard/ -run VerifyRelease` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go -C cli test ./internal/guard/` → PASS (the old `Verify` tests untouched).
- [ ] **Step 5: Commit** `git add cli/internal/guard/release.go cli/internal/guard/release_test.go cli/internal/guard/github.go cli/internal/guard/verify_test.go`
  `git commit -m "feat(lab): verify a promoted release tag"`

### Task 4: Forgejo holds the release tags

**Files:**
- Modify: `cli/internal/forgejo/push.go` (`DeployedVersions`, `PushTag`)
- Modify: `cli/internal/forgejo/sync.go` (`ensureTagProtection`, called from `Sync` after `ensureProtection(admin, Repo, ...)`)
- Test: `cli/internal/forgejo/push_test.go` (a local bare repository as the endpoint: `Endpoint{URL: "file://..."}` —
  check how `RepositoryURL` composes and add a test-only constructor if needed), `sync_test.go` if one exists for
  protections, else the e2e spec below
- Modify: `test/e2e/forgejo_test.go` (the spec that proves `ops/homelab`'s protection: `deploy` may push `v9.9.9-test`,
  `argocd` may not; delete the tag afterwards as admin)

**Interfaces:**
- Produces:
  - `DeployedVersions(ctx context.Context, ep Endpoint, root, token string) ([]string, error)` (`ls-remote --tags <url> 'refs/tags/v*'`, peeled `^{}` lines dropped, names only).
  - `PushTag(ctx context.Context, ep Endpoint, root, token, tag string) error` (no-op when Forgejo's tag already names
    the same commit; never forced, so a tag elsewhere fails).
  - `ensureTagProtection(c *sdk.Client, repo, pattern, pusher string) error`: one rule `v*` whose
    `WhitelistUsernames` is exactly `[deploy]` and no teams; a wrong one is edited back.

- [ ] **Step 1: Write the failing tests** `TestDeployedVersions`, `TestPushTagIdempotent`, `TestPushTagRefusesAMovedTag`.
- [ ] **Step 2: Run** `go -C cli test ./internal/forgejo/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go -C cli test ./internal/forgejo/` → PASS.
- [ ] **Step 5: Commit** `git commit -m "feat(lab): push release tags to ops/homelab, only deploy may"` (named paths).

The e2e change runs with `just dev --tests '<the Forgejo deploy spec's labels>'` in Task 9.

### Task 5: Deploy by version (`lab infra forgejo`, `just infra deploy`, `just release`)

**Files:**
- Modify: `cli/internal/cli/infra_forgejo.go`, test `cli/internal/cli/infra_forgejo_test.go`
- Modify: `infra/justfile` (`--version`), `justfile` (recipe `release`)

**Interfaces:**
- Consumes: `release.Parse`, `release.Allowed`, `release.Commits`, `release.UpgradeNotes`, `guard.VerifyRelease`,
  `guard.ProofCandidates`, `forgejo.DeployedVersions`, `forgejo.PushTag`.
- Produces:
  - Flag `--version vX.Y.Z` on `verify` and `push` (a final only: a candidate is refused by `Parse` + `RC != 0`).
  - With `--version`: `verifyProduction` calls `guard.VerifyRelease` instead of `guard.Verify`; the proof's
    candidates are `guard.ProofCandidates(root, deployed, head)` (no `MergedPullHead`); `running` = the highest of
    `DeployedVersions` (Forgejo unreachable with `--version` → refuse: the order needs it, unlike the proof's gate);
    `release.Allowed(running, target)`; then it prints `Upgrade notes from <running> to <target>:` and
    `UpgradeNotes(Commits(<running tag or "">, <target>))`.
  - With `--version --break-glass`: `Clean`, the local tag at HEAD, `Allowed`, `FastForwards`; no GitHub.
  - `push --version` pushes `master` then `PushTag`.
  - Without `--version`: unchanged (release 7's old mode).
  - `just infra deploy production --version vX.Y.Z` passes `--version` to verify and push; `--version` with `--force`
    or a non-production env is refused.
  - `just release [--dry-run]`: dry run runs `lab release plan`; otherwise
    `gh workflow run release.yaml --ref master`, then waits for the new run (`gh run list --workflow release.yaml
    --limit 1` until its `createdAt` is after the dispatch) and `gh run watch` it, then prints the candidate's URL.

- [ ] **Step 1: Write the failing tests**

```go
func TestVersionFlagRefusesACandidate(t *testing.T)       // --version v0.7.0-rc.1 → error before any API call
func TestVersionOrderFromForgejo(t *testing.T)            // a fake DeployedVersions [v0.7.0 v0.7.1] and target v0.9.0 → refused
func TestBreakGlassVersionChecksTheLocalTag(t *testing.T) // local tag on another commit → refused, no GitHub client used
```

Make the Forgejo and GitHub reads injectable the way `pushCommit` takes `verify` as a function, so these run offline.

- [ ] **Step 2: Run** `go -C cli test ./internal/cli/ -run 'Version|BreakGlass'` → FAIL.
- [ ] **Step 3: Implement the flags, the order, the notes and the recipes.**
- [ ] **Step 4: Run** `just cli::test cli::check` → PASS; check the recipes with `just --show infra::deploy` and
  `just --show release` (never `just -n`: it runs `{{ just_executable() }}` lines).
- [ ] **Step 5: Commit** `git commit -m "feat(deploy): just infra deploy production --version, just release"` (named paths).

### Task 6: `checks` refuses a Renovate major or a breaking commit without upgrade notes

**Files:**
- Modify: `scripts/ci-check` (check `upgrade-notes`: `go -C cli run ./cmd/lab release check-pull --base "${BASE:-origin/dev}" --labels "${LABELS:-}"`; a push event's `BASE` is the previous commit, a new branch's forty zeros → skip)
- Modify: `.github/workflows/checks.yaml` (`upgrade-notes` in the matrix; `LABELS: ${{ join(github.event.pull_request.labels.*.name, ',') }}` in the step's env)
- Modify: `renovate.json5` (a packageRule `matchUpdateTypes: ['major']`, `addLabels: ['major']`, with a comment naming the check)
- Modify: `docs/how-to-guides/ci.md` (the check's row: what fails it and the empty commit that fixes it)

- [ ] **Step 1:** Run `BASE=$(git rev-parse HEAD~1) LABELS=major scripts/ci-check upgrade-notes` on a scratch branch
  with a `chore(deps): update x to v2` commit → expect FAIL naming the rule; add
  `git commit --allow-empty -m "chore: upgrade notes" -m "Upgrade: none"` → expect PASS. Discard the scratch branch.
- [ ] **Step 2:** `scripts/ci-check workflows lint` → PASS (actionlint, zizmor on the new env line).
- [ ] **Step 3: Commit** `git commit -m "ci: upgrade notes required on Renovate majors and breaking commits"` (named paths).

### Task 7: The workflows and the tag ruleset

**Files:**
- Create: `.github/workflows/release.yaml`, `.github/workflows/sandbox-rc.yaml`
- Create: `.github/rulesets/protect-release-tags.json` (target `tag`, include `refs/tags/v*`, rules `creation`,
  `update`, `deletion`; bypass: `{"actor_type": "Integration", "actor_id": <the App's id>, "bypass_mode": "always"}`;
  if GitHub refuses an Integration on this repository, also `RepositoryRole` 5, as the spec allows)
- Modify: `test/offline/sandbox_apps_test.go` (`sandbox-rc` joins the list passing `--apps all`)

**Interfaces:**
- Consumes: `lab release plan --json`, `lab release promotable`, `guard`'s `succeeded` logic is NOT reused: the
  workflow reads `checks` on HEAD with `gh api repos/{r}/commits/$SHA/check-runs?check_name=checks` and requires the
  newest to be `completed`/`success`.
- `release.yaml`: `workflow_dispatch`; one job, `if: github.ref == 'refs/heads/master'`; `permissions: contents: read`;
  checkout (`fetch-depth: 0`, `fetch-tags: true`, `persist-credentials: false`); Nix as `checks.yaml` does;
  `nix develop --command scripts/lab release plan --json > plan.json`; the checks gate; then
  `actions/create-github-app-token` (pinned; `app-id: ${{ vars.RELEASE_APP_ID }}`, `private-key: ${{ secrets.RELEASE_APP_KEY }}`);
  with `GH_TOKEN` = the App token: `gh api repos/{r}/git/refs -f ref=refs/tags/$CANDIDATE -f sha=$GITHUB_SHA` and
  `gh release create $CANDIDATE --prerelease --verify-tag --title $CANDIDATE --notes-file notes.md`.
- `sandbox-rc.yaml`: `on: push: tags: ['v*-rc.*']`; `concurrency: {group: sandbox-rc, cancel-in-progress: false}`;
  job `sandbox` exactly as `sandbox-release.yaml`'s (ref `${{ github.sha }}`, `just-args: --full --apps all`);
  job `promote` (`needs: sandbox`): App token; checkout with tags; `scripts/lab release promotable "$GITHUB_REF_NAME"`
  (stop with success when it refuses: a superseded candidate is not a failure — print why); create the final ref on
  `$GITHUB_SHA`; `gh release view "$GITHUB_REF_NAME" --json body -q .body > notes.md`;
  `gh release create "$FINAL" --verify-tag --latest --title "$FINAL" --notes-file notes.md`.
- GitHub keeps one pending run per concurrency group: a third candidate cut while one proves replaces the pending
  second, which it supersedes anyway (comment this in the workflow).

- [ ] **Step 1:** `scripts/ci-check workflows lint` → PASS; `go test ./test/offline/ -run TestSandboxWorkflowsAllApps` → PASS.
- [ ] **Step 2: Commit** `git commit -m "ci: cut, prove and promote release candidates"` (named paths).

The workflows first run in Task 10 (a tag on `master`); nothing triggers them before.

### Task 8: Documents

**Files:**
- Create: `docs/how-to-guides/releases.md` (cutting: `just release`, `--dry-run`; reading a red candidate: re-run
  failed jobs, or fix and cut `rc.N+1`; deploying: `git checkout vX.Y.Z`, `just infra deploy production --version`;
  upgrade notes and the `Upgrade:` footer, Renovate majors' empty commit; the order rule; creating the release App and
  its variable and secret; applying `protect-release-tags.json`)
- Modify: `mkdocs.yml` nav, `docs/how-to-guides/deploy-to-forgejo.md` (`--version`, the tag push, the tag
  protection), `docs/how-to-guides/ci.md` (`release`, `sandbox-rc`)
- Modify: `CLAUDE.md` roadmap line for this step (in progress, the spec and guide paths)

- [ ] **Step 1:** `mkdocs build --strict` → PASS.
- [ ] **Step 2: Commit** `git commit -m "docs: releases by tag"` (named paths).

### Task 9: Release 7 (old rules), with the App

- [ ] **Step 1 (user):** create GitHub App `duongle-lab-release` (Contents read/write, Metadata read; no webhook),
  install it on `homelab` only; set variable `RELEASE_APP_ID` and secret `RELEASE_APP_KEY` (Actions). Record the id in
  `protect-release-tags.json` (Task 7) through a pull request.
- [ ] **Step 2:** `scripts/ci-check all`, then `just dev --tests '<labels of the Forgejo deploy spec>'` for Task 4's
  e2e change.
- [ ] **Step 3:** Pull requests into `dev` as usual (review by a fresh reviewer: medium+); then the `dev` → `master`
  release pull request, asking the user before the merge, and the deploy without `--version` (old mode), tag
  `prod-YYYY.MM.DD`.

### Task 10: Changeover (after release 7 runs in production)

**Files:**
- Delete: `.github/rulesets/protect-master-sandbox.json`, `.github/workflows/sandbox-release.yaml`,
  `.github/workflows/sandbox-retarget.yaml`
- Rename: `.github/rulesets/protect-dev-master.json` → `protect-master.json` (name `protect-master`, include
  `refs/heads/master` only)
- Modify: `checks.yaml` (`branches: [master]` both events; comments), `sandbox-label.yaml` (pull requests into
  `master`), `sandbox.yaml`'s comments, `renovate.json5` (`baseBranchPatterns: ['master']`), `scripts/ci-check`
  (default `BASE` `origin/master`), `test/scopes.yaml`/`lab test scope`'s default base and `just dev`'s
  (`--base origin/dev` → `origin/master`: grep `origin/dev` across `justfile`, `scripts/`, `cli/`, `test/`, `docs/`),
  `test/offline/sandbox_apps_test.go` (drop the deleted workflows), `CLAUDE.md` Rules (branches, the sandbox before a
  pull request, no `dev`), `docs/how-to-guides/ci.md`
- [ ] **Step 1 (ask the user first):** delete ruleset `protect-master-sandbox` with `gh api` (so the changeover pull
  request into `master` does not wait 2.5 hours), apply `protect-release-tags.json` and, after the merge,
  `protect-master.json` (create, then delete `protect-dev-master`).
- [ ] **Step 2:** the pull request above into `master`; `scripts/ci-check all` first.
- [ ] **Step 3 (ask the user first):** delete branch `dev` on GitHub; update the local checkout (`git switch master`).
- [ ] **Step 4 (ask the user first):** `just release`; watch `sandbox-rc`; on promotion,
  `git checkout v0.8.0 && just infra deploy production --version v0.8.0`; check Forgejo holds `v0.8.0` and refuses a
  push of `v*` by `argocd`. Ruling (2026-12-15, the user): release 7 went out the old way, so the first tag is `v0.8.0`
  (`release.First`); the `v0.7.0` above and in Tasks 1–5 is the plan's version before that, kept as written.

### Task 11: Remove the old mode

**Files:**
- Modify: `cli/internal/guard/verify.go` (delete `Verify`, `releaseCommit`), `github.go` (delete `MergedPullHead`),
  their tests; `cli/internal/cli/infra_forgejo.go` (`--version` required in production unless `--force`; the proof
  candidates as with `--version`); `infra/justfile` (refuse a production deploy without `--version` unless `--force`;
  its comment); `docs/how-to-guides/deploy-to-forgejo.md`
- [ ] **Step 1:** `just cli::test cli::check` → PASS; `scripts/ci-check all` → PASS.
- [ ] **Step 2: Commit** `git commit -m "refactor(lab): drop the merged-pull-request deploy rule"`; a pull request
  into `master`, released as the next patch.
