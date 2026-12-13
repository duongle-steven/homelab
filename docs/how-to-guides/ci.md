# Continuous integration

Every pull request into `dev` or `master`, and every push to them, runs the basic checks on GitHub Actions
(`.github/workflows/checks.yaml`), in the same Nix dev shell as the workstation.

| Job | Command |
|---|---|
| `render`, `go`, `cli`, `infra`, `docs`, `mesh`, `backup-groups`, `rotation-catalog`, `env-config`, `secret-stores`, `lint`, `leaks`, `iac`, `images`, `workflows`, `code` | `scripts/ci-check <job>` |
| `checks` | succeeds only when every job above did: the one status the ruleset requires |

Run them all locally before a commit (the basic checks), in the dev shell:

```sh
scripts/ci-check all
```

`render` renders the charts the branch changes, uncommitted changes included (`cd cli && go run ./cmd/lab test charts` lists them).

`go` vets the whole suite and runs the offline tests: packages `test/offline` (renders, scripts, checks) and
`test/internal/*` (the helpers both sides use). `test/e2e` holds only the specs that need a cluster (Ginkgo, which
`just dev` runs by label): a test that needs none goes in `test/offline`, and runs in the basic checks by being there.
`TestE2EKeepsSelection` there checks that every scope group and recipe still selects the specs it selected before the
move to labels (`test/offline/fixtures/e2e-selection.json`).

## Detection (step 15a)

These jobs look for what a change brings that should not reach `dev`. Kubernetes manifests (privileged, root, RBAC)
are Kyverno's (step 15b), not these jobs'. `code` (Go SAST) is a later step, listed here with the other scanners.

| Job | Fails on | Scans |
|---|---|---|
| `leaks` | a secret gitleaks recognises (`.gitleaks.toml`: its default rules), printed redacted | the commits from the base (the pull request's, `origin/dev` locally) to HEAD |
| `iac` | a HIGH or CRITICAL Trivy finding | every Dockerfile and OpenTofu (`infra/`), from the root |
| `images` | a CRITICAL vulnerability that has a fix | the images new in the renders of the charts and app files the change touches |
| `workflows` | any weakness zizmor finds offline (template injection, dangerous triggers, unpinned actions, credentials left in the checkout) | `.github/` |
| `code` | a govulncheck vulnerability reached outside the Go standard library, or a gosec finding | govulncheck on `cli/` and `test/`; gosec on `cli/` |
| `upgrade-notes` | a breaking commit (`type!:`, `BREAKING CHANGE:`) without an `Upgrade:` footer, or a pull request labelled `major` (Renovate's major bumps) with no commit carrying `Upgrade:`; fix it with `git commit --allow-empty -m "chore: upgrade notes" -m "Upgrade: <what a running cluster must do, or none>"` on the branch ([releases](releases.md)) | the commits from the base to HEAD (`lab release check-pull`) |

GitHub's secret scanning and push protection are on as well (the repository is public): a push holding a known
provider's token is refused before any job runs.

What to do about a finding:

- **A leaked secret:** it is public once pushed. Rotate it (`lab secrets rotate <name>`, or the provider's console),
  then remove it from the branch. Rewriting history does not take it back.
- **An image:** bump it to a release that fixes the CVE (Renovate usually has one). If none exists and the risk is
  understood, add the CVE to `.trivyignore.yaml` under `vulnerabilities` with a `statement` naming the image and an
  `expired_at` at most 90 days away (an entry ignores the CVE in every image).
- **A workflow finding:** fix it (zizmor's `--fix` applies the safe ones), or add it to `.github/zizmor.yml` under
  its rule's `ignore` as `<file>:<line>` with the reason on the same line.
- **A Dockerfile or OpenTofu finding:** fix it, or add it to `.trivyignore.yaml` under `misconfigurations` with the
  file's path from the root and a `statement`.
- **A `code` finding:** for govulncheck, a reachable non-stdlib vulnerability is fixed by bumping the dependency
  (`go get <dep>@<fixed>` then `go mod tidy` in that module); a reported stdlib one is cleared by a newer Go
  toolchain (Renovate's weekly `flake.lock` bump), and is meanwhile covered by Trivy on the built images. For gosec,
  fix the code if the finding is real, or accept it at the site with `//#nosec G### -- <reason>` (gosec's tag carries
  the `#`); a rule that is noise by design across the CLI is excluded on the invocation in `scripts/ci-check`.

Trivy keeps its databases in `~/.cache/trivy` and downloads them again when they are older than its refresh period.
GitHub Actions restores them from a cache per job, keyed by day.

`scripts/render-chart` downloads a chart only when it is missing: a component's into its `charts/`, app-template into `~/.cache/homelab/charts`.
Each download is tried three times, 10 and then 30 seconds apart.
GitHub Actions restores these charts from a cache per job, keyed by every `Chart.yaml` and Argo CD's values, so an unchanged chart is never fetched again.

## A failed run

Open the failed job in the pull request's checks: its last step is the `scripts/ci-check` command, which reproduces
locally. A newer push cancels the older run of a pull request: its jobs show as cancelled and its `checks` as failed.

## Protected branches

The ruleset `protect-dev-master` (`.github/rulesets/protect-dev-master.json`): changes reach `dev` and `master` only
through pull requests whose `checks` passed (no approval needed), never by a direct push, a force-push or a deletion.
Repository admins may merge a pull request whose checks failed (`gh pr merge --admin`), for a GitHub Actions outage
only: run `scripts/ci-check all` first. Branch `sandbox` is not protected (`just dev` force-pushes it).

```sh
# Create it (once)
gh api --method POST 'repos/{owner}/{repo}/rulesets' --input .github/rulesets/protect-dev-master.json
# Its ID
id=$(gh api 'repos/{owner}/{repo}/rulesets' --jq '.[] | select(.name == "protect-dev-master") | .id')
# Update it after editing the file
gh api --method PUT "repos/{owner}/{repo}/rulesets/$id" --input .github/rulesets/protect-dev-master.json
# Show it, and the rules a branch gets
gh api "repos/{owner}/{repo}/rulesets/$id"
gh api 'repos/{owner}/{repo}/rules/branches/dev'
# Remove it
gh api --method DELETE "repos/{owner}/{repo}/rulesets/$id"
```

The ruleset `protect-master-sandbox` (`.github/rulesets/protect-master-sandbox.json`) adds the check `sandbox` to
`master`; the same commands apply with its file and name.

`gh` fills `{owner}/{repo}` from the repository you are in.

The tag ruleset `protect-release-tags` (`.github/rulesets/protect-release-tags.json`) lets only the release App create
`v*` tags, and nobody update or delete them; workflow `release` (`just release`) cuts a candidate with that App's
token ([Releases](releases.md)).

## Adding a check

Add a case to `scripts/ci-check` and its name to the `checks` list there and to the workflow's matrix.

## The sandbox

Five workflows build a fresh sandbox on a GitHub-hosted runner and run the suite with `just dev --revision <sha>`
(their steps are the composite action `.github/actions/sandbox`): Argo CD syncs that commit (the bootstrap writes it
as the `revision` of Argo CD's cluster Secret, `infra/_modules/argocd/cluster-secret.sh`), so nothing is pushed to branch `sandbox`
and a local sandbox is not disturbed. A run takes about 30 minutes; it needs no secret (the state passphrase is
random).

| Workflow | Trigger | Runs |
|---|---|---|
| `sandbox` | `workflow_dispatch` only (Actions tab, or `gh workflow run sandbox.yaml --ref <branch>`) | `scope` `full` or `auto`, or exactly `tests` (a label filter: `gh workflow run sandbox.yaml --ref dev -f tests='logs \|\| mesh'`); `revision` picks another commit |
| `sandbox-release` | A pull request into `master` (a release): opened, reopened or a new commit | The whole suite; its check `sandbox` is required by the ruleset `protect-master-sandbox` |
| `sandbox-retarget` | A pull request retargeted to `master` (its base changed) | The whole suite, reported as the check `sandbox` through the checks API |
| `sandbox-label` | The label `sandbox` on a pull request into anything but `master` | What `just dev` would run for the pull request (its base to its head) |
| `sandbox-rc` | A release candidate tag `v*-rc.*`, pushed by the release App (`release`, [Releases](releases.md)) | The whole suite on the candidate's commit (job `sandbox`), then `promote` tags and publishes `vX.Y.Z`; `lab infra forgejo verify --version` reads this run, never a check named `sandbox` |

Labels never trigger `sandbox-release`: a label event would replace the running check with a skipped one, which
GitHub counts as passing. For the same reason no other job is named `sandbox` (`sandbox`'s is `sandbox-dev`), except
`sandbox-rc`'s, which runs only on a candidate tag: a run that tests nothing would pass the required check on the same commit. A pull request retargeted to `master` from a fork
gets a read-only token, which cannot create the check: push to it (or close and reopen it).
Labelling needs Triage or more on the repository. A new commit on a labelled pull request does not rerun
`sandbox-label` (except Renovate's own commits on its labelled pull requests): remove the label and add it again (read the new code first: it runs on the runner); other labels never
cancel it. Pull requests from forks get a read-only token, which is all the run needs.

`sandbox`, `sandbox-release` and `sandbox-label` hand the sandbox's Backstage their job's token (`github-token`, read
only: `permissions: contents: read`), which it reads GitHub with: anonymously it gets 60 requests an hour per address,
and GitHub's runners share theirs with other people's jobs (release 2's run once failed `BackstageTemplate` on `403 rate
limit exceeded`). The token goes through `infra/sandbox/secrets` (`HOMELAB_SANDBOX_GITHUB_TOKEN`) and OpenBao to
`backstage-github`, and GitHub revokes it when the job ends. `sandbox-retarget` passes none: its token can write checks.
At home `just dev` writes it empty and Backstage reads anonymously.

Label your own pull requests only when they change what the local sandbox cannot prove (the first install, CI):
`just dev` already ran their scope. Renovate labels its pull requests itself (`renovate.json5`; its App has Issues and
Pull requests write, and a label added by an App triggers workflows), because nobody runs `just dev` for them.

A failed run uploads the artifact `sandbox-state`: the `just dev` output, the pods, the events, the Applications and
the logs and descriptions of the pods that are not ready, why each unhealthy Application is unhealthy
(`applications-unhealthy.yaml`), and whether the node restarted and why: its container's state
(`node-container.json`: restarts, `OOMKilled`, exit code), the runner's memory and kernel OOM kills (`memory.txt`,
`oom.txt`), k3s's own errors and starts (`k3s-errors.log`; only those lines, since the artifact is public), and every
rate-limit refusal found in the tests' output, the events and every pod's log (`rate-limits.txt`: matching lines only,
20 per source): look there first when a pull backs off or a spec fails on a 403 or 429.

```sh
gh run download <run-id> --name sandbox-state
```

Every run, passed or failed, also uploads `e2e-reports`: Ginkgo's JUnit and JSON reports of each run of the suite
(`test/reports/e2e/<env>-<filter>.xml|json`), with each spec's time and failure.

A push to `dev` (a merge) runs only the basic checks: `just dev` already ran the branch's scope locally, and the
whole suite runs on every `dev` → `master` pull request (and locally with `just dev-fresh`). Run `sandbox` by hand to
test `dev` in between. If `dev` breaks after a merge, fix it with a new pull request right away. A `dev` → `master`
pull request runs the whole suite on its head and cannot merge until it passes.

GitHub disables the workflows of a fork now and then to save compute: no run starts, and a manual run answers
`Actions has been disabled for this repository`, while Settings → Actions still shows them allowed. The Actions tab
then shows "Workflows on this fork have been disabled": re-enable them there.

## The documentation site

`.github/workflows/docs.yaml` publishes `docs/` (this site) to GitHub Pages at `https://homelab.<domain>` on every
push to `master` that changes `docs/`, `mkdocs.yml` or `flake.lock`, and on demand (`gh workflow run docs.yaml --ref
master`): from `master` only, so it describes what a release deployed. It builds with `mkdocs build --strict` in the
Nix dev shell, without the Nix cache (it publishes; zizmor's cache poisoning), and deploys with `actions/deploy-pages`
(no `pages` branch). `docs/superpowers/` (specs, plans, deferred minors) stays off the site (`exclude_docs`): pages link to a spec on GitHub.

The name is a DNS-only CNAME to `<owner>.github.io` in OpenTofu (`infra/_modules/cloudflare`, record `docs`), applied
by `just infra deploy production`. Once, by hand, the repository's Pages are set to build from Actions with the custom
domain and HTTPS enforced:

```sh
gh api -X POST repos/{owner}/{repo}/pages -f build_type=workflow
gh api -X PUT repos/{owner}/{repo}/pages -f cname=homelab.<domain>      # after the record exists
gh api -X PUT repos/{owner}/{repo}/pages -F https_enforced=true         # once Pages issued the certificate
gh repo edit --homepage https://homelab.<domain>
```
