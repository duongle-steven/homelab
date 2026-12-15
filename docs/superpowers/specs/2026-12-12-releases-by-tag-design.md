# Releases by tag

A release is a version tag that the whole sandbox proved. Production deploys only such a tag. Work happens on one
branch, `master`; `dev` goes.

## Why

- Every `dev` → `master` pull request re-ran the whole sandbox (about 2.5 hours) on a tree its pieces had mostly
  proved, and `lab infra forgejo verify` then waited for `checks` again on the merge commit, whose tree was the pull
  request's head (2026-12-11).
- A merge into `dev` while a release's sandbox ran replaced that run (2026-12-12: merging #191 cancelled release 5's
  run). A long proof needs a snapshot nothing can move.
- Deploys are named by hand-made `prod-YYYY.MM.DD` tags; nothing says what changed, what a running cluster must do by
  hand, or which deploy may follow which.
- The early-use level needs releases *(user, 2026-12-10)*.

## Goals

- `master` works as `dev` does today: every pull request runs `checks`; the sandbox runs on a pull request labelled
  `sandbox` and locally through `just dev`'s scope.
- Cutting a release is one deliberate act; proving and promoting it are automatic.
- The tree the sandbox proved is exactly the tree production deploys, with no second run of anything.
- Semantic versions with notes and upgrade notes, so a running cluster knows what a release asks of it.
- Forgejo's `ops/homelab` holds the release tags it deployed, and nobody but the deploy moves them.

## Non-goals

- Choosing which apps run in production. That is the step's second spec (the household's choices out of the public
  repository: a kept OpenTofu value written as the cluster Secret's `homelab/app-<name>` labels).
- Continuous deployment. A release is deployed by hand, as today, through `just infra deploy production`.
- Releasing the images (`lab`, Backstage) by tag. They keep building and signing on `master` (`lab-image.yaml`,
  `backstage-image.yaml`); a release pins their digests in git like any other change.

## Anti-goals

- A release whose proof a later merge can change, cancel or invalidate.
- CI that holds credentials into the house (Forgejo, the cluster): Forgejo is LAN only, and 10c's model is that
  production receives only what is pushed from the workstation.
- A required 2.5-hour run on every ordinary pull request.

## Approaches considered

Research (2026-12-12) found one answer to "a long proof while trunk keeps moving": prove a fixed snapshot, then promote
that same commit without rebuilding or re-testing.

1. **Release branch** (Kubernetes, trunkbaseddevelopment.com's "branch for release"): cut `release-X.Y`, prove it,
   cherry-pick fixes from trunk. Sound, but branches and cherry-picks are a large project's tools.
2. **Release candidate tag, promoted on the same commit** (Apache Guacamole and Causeway; GitLab's "the tag pipeline
   only promotes"): tag `vX.Y.Z-rc.N`, prove the tag, put `vX.Y.Z` on the same commit. A tag cannot move, so later
   merges go to the next candidate.
3. **Release pull request** (release-please) or a merge queue: the release pull request is rewritten after every
   merge into `master`, so a 2.5-hour proof is cancelled and restarted; a merge queue runs the whole proof per entry.
4. **Release train** (GitLab.com's hourly auto-deploy): candidates on a schedule. Suits continuous deployment, not
   releases a few times a month.

**Chosen: 2, promoted automatically** *(user, 2026-12-12)*: cutting the candidate is already the deliberate act, so a
green proof promotes it with no second human step. The token that tags is a GitHub App of its own with the least
privilege, beside Renovate's. release-please is not used: its pull-request model is approach 3's weakness, and only its
version arithmetic is needed (*Claude's call*).

## Design

### Branches, rulesets, workflows

- `dev` is deleted after its last merge into `master`. Feature branches start from `master`; pull requests target
  `master`.
- `.github/rulesets/protect-dev-master.json` becomes `protect-master.json`: changes only through pull requests,
  `checks` required, no force-push or deletion.
- `.github/rulesets/protect-master-sandbox.json` is removed, and so are `sandbox-release.yaml` and
  `sandbox-retarget.yaml`. `sandbox-label.yaml` (a pull request labelled `sandbox`) and `sandbox.yaml` (on demand)
  stay.
- A new tag ruleset, `protect-release-tags`, on `refs/tags/v*`: only the release App may create them (its bypass); no
  one updates or deletes them.
- `checks.yaml` runs on pull requests into `master` and pushes to `master`.
- Renovate's `baseBranchPatterns` becomes `['master']`, its pull requests still labelled `sandbox`.

### Versions

- Semver from conventional commits since the last final tag: `fix`, `chore`, `docs`, `ci`, `test`, `refactor`,
  dependency bumps and the like make a patch; `feat` a minor; `!` or a `BREAKING CHANGE:` footer a major
  *(user's rules, 2026-12-10: patch fixes and bumps, minor new apps or features, major manual steps)*.
- While the version is 0.x, a breaking change (`!` or `BREAKING CHANGE:`) bumps the minor, as semver's 0.x and
  git-cliff's default do; from 1.0.0 it bumps the major. *(Claude's call: 1.0.0 stays for real production)*
- A commit that asks something of a running cluster carries an `Upgrade:` footer with what to do. A breaking change
  requires one (the cut refuses a breaking commit without it, whatever the version); any commit may have one.
  *(Claude's call: the notes must come from the commits, or they are written at the end from memory.)*
- Renovate's major bumps count as breaking. Their commits are `chore(deps)` or `fix(deps)` with no footer, and the
  merge commit keeps Renovate's message, so `checks` refuses a pull request that bumps a major (Renovate's
  `updateType`, read from its branch name or label) until a commit on it carries `Upgrade: <what to do>` or
  `Upgrade: none`: whoever merges reads the changelog and adds an empty commit to Renovate's branch. Renovate then
  stops rebasing that branch, which suits a pull request merged right away. *(user, 2026-12-12: option (a), over a
  generic footer from Renovate or none)*
- The first tag is `v0.8.0`: deploys 1–7 (`prod-2026.12.10` to `prod-2026.12.15`) count as 0.1–0.7, and 1.0.0 is
  kept for real production. The `prod-*` tags stay as history. *(Claude's call; `v0.7.0` until release 7 went out the
  old way, user, 2026-12-15)*
- The arithmetic is `lab`'s (`cli/internal/release`), with tests; git-cliff in the dev shell (`cliff.toml`) renders
  the changelog only, since it cannot count an `Upgrade:` footer other than `none` as breaking. *(Claude's call)*
- `v*` tags below `v0.8.0` (upstream's 2022 `v0.0.x`, present in a checkout that fetched upstream) and tags that are not
  `vX.Y.Z` or `vX.Y.Z-rc.N` are ignored.

### Cutting a candidate

- Workflow `release` (`workflow_dispatch`, no inputs) on `master`'s HEAD:
  1. computes the next version `vX.Y.Z` and `N` (one more than the existing `vX.Y.Z-rc.*` tags);
  2. refuses when nothing changed since the last final tag, or a major has no `Upgrade:` footer;
  3. tags `vX.Y.Z-rc.N` with the release App's token;
  4. creates a GitHub prerelease for it with the generated notes, upgrade notes first.
- The cut also refuses when `checks` did not succeed on HEAD, and when HEAD already carries a candidate of the same
  version (re-run that candidate's failed jobs instead). *(Claude's calls)*
- `just release` runs the workflow and prints its run (`gh workflow run release.yaml --ref master`); its dry run
  (`just release --dry-run`) prints the version and notes locally without tagging.

### Proving and promoting

- Workflow `sandbox-rc` on a pushed tag `v*-rc.*` (a tag the App pushes starts workflows, unlike `GITHUB_TOKEN`'s):
  the whole suite in a fresh sandbox with `--apps all`, as `sandbox-release.yaml` runs it today, its job named
  `sandbox`. One candidate proves at a time (a concurrency group without cancelling).
- On success, its job `promote`, with the App's token:
  - stops unless this candidate is the newest `-rc` of its version (a later candidate supersedes it);
  - stops if `vX.Y.Z` exists;
  - tags `vX.Y.Z` on the candidate's commit;
  - publishes a GitHub Release `vX.Y.Z` (not a prerelease) with the candidate's notes.
- Neither tag runs `checks` again: the commit is on `master`, whose push already ran them.
- A red candidate stays a prerelease. A flaky failure is re-run in place (GitHub's "re-run failed jobs"; `promote`
  runs after it). A real failure is fixed on `master`, and the next cut makes `rc.N+1` (or a new version if the
  commits changed it).

### The release App

If GitHub does not take an App as a ruleset bypass on this personal-account repository, the admin role bypasses too
(the owner could tag by hand), and verify's checks below carry the guarantee: a published Release whose `sandbox`
came from `sandbox-rc` on the candidate tag. *(Claude's call)*

- A second GitHub App, `duongle-lab-release`: Contents read and write (tags, releases), Metadata read; installed on
  `homelab` only; the tag ruleset's only bypass. Its id and key are repository secrets for the `release` and
  `sandbox-rc` workflows, which mint an installation token per job (`actions/create-github-app-token`, pinned).
- Renovate's App keeps its own permissions and gains nothing.

### Deploying

- `just infra deploy production --version vX.Y.Z`. Without `--version` it refuses, except `--force` (state
  migrations, deploys nothing).
- HEAD must be the tag's commit (`git checkout vX.Y.Z`); a dirty tree is refused as today.
- `lab infra forgejo verify --version vX.Y.Z` (replacing the merged-pull-request rule in `cli/internal/guard`):
  - the tag exists on GitHub and is a published Release, not a prerelease;
  - it points at HEAD;
  - `sandbox` succeeded on HEAD in a run of workflow `sandbox-rc` started by a `vX.Y.Z-rc.*` tag (no other workflow
    or event counts as a release's proof);
  - `checks` succeeded on HEAD, or on a commit with the same tree *(user, 2026-12-11)*.
  - The testbed proof is unchanged *(user, 2026-12-12, option a)*: `release_proof` and
    `infra/testbed/release-paths.yaml` still gate at deploy, so a release touching the nodes needs `just testbed` before
    its deploy. Its candidates stay as today: `ProofCandidates` walks from the release back to Forgejo's `master` (what
    production runs), merged branches included, and pull requests merge with merge commits, so a mark `just testbed`
    left on a feature branch's commit is found from the tag.
- One minor at a time: verify reads the newest `v*` tag on Forgejo's `ops/homelab` (the running version) and refuses a
  target more than one minor ahead within a major, any skipped major, or a lower version. A rollback is a new release.
  The first `--version` deploy (no `v*` on Forgejo) is allowed. *(Claude's call on the downgrade refusal)*
- `lab infra forgejo push` pushes HEAD to `ops/homelab`'s `master` as today and the tag `vX.Y.Z` beside it. Argo CD
  keeps reading `master`; the tag records what was deployed.
- Before it applies anything, the deploy prints the upgrade notes of every release from the running version
  (exclusive) to the target, from the commits' `Upgrade:` footers over that range locally, so it works under `--break-glass` too.
- `lab infra forgejo sync` adds a protected-tag rule `v*` on `ops/homelab` that only user `deploy` may push.
- `--break-glass <reason>` (GitHub down): no GitHub check is possible. It deploys a tag already fetched locally,
  pushes it, and records the reason as today; the version order still holds (Forgejo answers).

### Documents

- CLAUDE.md's Rules (branches, the sandbox before a pull request), `docs/how-to-guides/ci.md`, the deploy guides and
  `docs/installation/production/first-deploy.md`'s runbook move to `master` and tags. A new
  `docs/how-to-guides/releases.md` covers cutting, reading a red candidate, deploying and upgrade notes.
- The memory notes that name `dev` become history.

### Changing over

1. Create the release App and its secrets; land the workflows, rulesets as files, `cliff.toml` and the guard on
   `dev`, released the old way as release 7. Release 7's guard has both modes: without `--version` the old rule
   (origin/master, the merged pull request's `sandbox`), with it the new one, so release 7 itself deploys the old way.
2. Apply the rulesets with `gh api` (as `docs/how-to-guides/ci.md` does), retarget Renovate, delete `dev`.
3. Cut `v0.8.0-rc.1` from `master`; on promotion, deploy it with `--version v0.8.0`.
4. A last pull request removes the old mode (`MergedPullHead`, the `origin/master` rule, a deploy without
   `--version`).

## Left to the builder

- Each workflow's exact steps and pins.
- `cliff.toml`'s grouping.
- The GitHub API calls behind verify's new checks (tag, release, a tree comparison).
- How `just release` waits for the run.
- The offline tests (version arithmetic and refusals, verify's cases, the version order) and their fixtures.
