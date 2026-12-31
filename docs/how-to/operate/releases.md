# Releases

A release is a tag `vX.Y.Z` on `master` that the whole sandbox proved. Production deploys only such a tag
(`docs/superpowers/specs/2026-12-12-releases-by-tag-design.md`). Releases 1 to 7 deployed the old way: a `dev` →
`master` pull request and `just infra deploy production` without `--version`, tagged `prod-YYYY.MM.DD`.

## Versions

The version comes from the conventional commits since the last release (`lab release plan`, `cli/internal/release`):

| Commit | Bump |
|---|---|
| `fix`, `chore`, `docs`, `ci`, `test`, `refactor`, dependency bumps, anything else | patch |
| `feat` | minor |
| `type!:`, a `BREAKING CHANGE:` footer, or an `Upgrade:` footer other than `none` | major (minor while the version is 0.x) |

Merge commits do not count; their branches' commits do. The first release is `v0.8.0` (deploys 1–7 were the
`prod-YYYY.MM.DD` tags). `v1.0.0` is kept for real production. `v*` tags below `v0.8.0` (upstream's 2022 `v0.0.x`) are
ignored.

## Upgrade notes

A commit that asks something of a running cluster says what in an `Upgrade:` footer; continuation lines are indented:

```text
refactor(blog)!: rename the Deployment

Upgrade: delete Deployment blog/blog once before the sync
  (its selector changed)
```

A breaking commit needs one, or the check `upgrade-notes` fails its pull request and the cut refuses it. Renovate
labels its major bumps `major`; their pull request fails `upgrade-notes` until a commit on it carries a footer. Read the
changelog, then add one to Renovate's branch:

```sh
git commit --allow-empty -m "chore: upgrade notes" -m "Upgrade: <what a running cluster must do>"  # or: Upgrade: none
```

`Upgrade: none` keeps a major bump a patch. Renovate then stops rebasing the branch, which suits a pull request merged
right away.

## Cutting a release

Our own images first: `master` builds and signs lab's image when `cli/` changes, Backstage's when `backstage/` does.
If either changed since the last release, wait for its last build, verify it
([lab's](supply-chain.md#labs-image-signature-and-sbom), [Backstage's](backstage.md#the-image)) and merge its new
digest before the candidate; otherwise production runs the previous one until the release after. The sandbox tests the
images it builds from the checkout, not the pinned ones.

```sh
just release --dry-run   # the version, the candidate and the notes for HEAD, locally (run it on master)
just release             # workflow release on master's HEAD, then waits for it
```

Workflow `release` (`.github/workflows/release.yaml`) refuses nothing new since the last release, a breaking commit
without `Upgrade:`, a HEAD whose `checks` did not succeed, and a HEAD already carrying a candidate of the same version.
It creates the tag `vX.Y.Z-rc.N` and its prerelease in one call, with the notes (upgrade notes first, then git-cliff's changelog from
`cliff.toml`).

The candidate tag starts `sandbox-rc` (`.github/workflows/sandbox-rc.yaml`): the whole suite in a fresh sandbox with
every optional app (about 1h40m to 2h30m in December 2026), one candidate at a time. On success its job `promote` tags `vX.Y.Z` on the same
commit and publishes the GitHub Release, unless a newer candidate of the same version exists (it promotes itself) or
the release does already.

### A red candidate

- A flaky failure: re-run the failed jobs (Actions tab, or `gh run rerun <id> --failed`); `promote` follows.
- A failed `promote` (an API error between the tag and the Release): re-run it; it finishes what is missing. A
  superseded candidate's `promote` ends green with nothing tagged, by design.
- A real one: fix it on `master` through a pull request, then `just release` again: `rc.N+1` (or a new version if the
  commits changed it). The red candidate stays a prerelease.

## Deploying

```sh
git fetch --tags origin
git checkout v0.8.0
just infra deploy production --version v0.8.0
```

`lab infra forgejo verify --version` refuses unless:

- the checkout is clean and HEAD is the tag, locally and on GitHub;
- the tag's GitHub Release is published (not a draft or a prerelease);
- a `sandbox-rc` run started by one of the release's candidate tags succeeded on HEAD, its job `sandbox` too (a re-run
  counts; no other workflow does);
- `checks` succeeded on HEAD, or on a merge's second parent with the same tree;
- the release is at most one minor after the running one, the highest `v*` tag on Forgejo's `ops/homelab`, in the same
  major, or the next major's `.0`; never lower (a rollback is a new release; the same version re-runs). The first
  `--version` deploy takes any;
- the testbed's proof holds as before ([Deploy to Forgejo](deploy-to-forgejo.md#what-proved-the-release)).

It then prints the upgrade notes from the running release to this one: do what they say when the deploy is through,
or before it when a note says so. The push sends `master` and the tag to `ops/homelab`, where only user `deploy` may
push `v*` tags.

The alerts that rolling the nodes causes are silenced until the cluster has settled
([Alerts](alerts.md#during-an-upgrade)).

`--break-glass <reason>` (GitHub down) takes a tag already fetched: the local tag at HEAD, the order against Forgejo,
no GitHub check.

### What can stop the nodes' upgrade

The deploy drains and upgrades the nodes **before** Argo CD syncs the release, so the drain meets what runs now:

- A pod its PodDisruptionBudget does not let go stops the drain after 10 minutes, and the node is uncordoned. A
  one-instance CloudNativePG cluster has such a budget unless it sets `enablePDB: false` (`backstage-db` does): set it on
  every new one.
- Ceph must be `HEALTH_OK` before each node: `kubectl -n rook-ceph get cephcluster` says why it is not.
- Every node's load must stay at or under twice its CPUs for three minutes before each drain, for up to 30 minutes: a node that
  has just rebooted is Ready before it can take the next one's pods. The error names the busy node.
- A fix in the release for either is not there yet: patch the running object by hand first, with the same change as the
  commit, and say so in its `Upgrade:` footer.

Fix the cause and run the same command again: a node already upgraded is skipped.

## The release App

A GitHub App of its own, `duongle-lab-release`, holds the only right to create `v*` tags (the ruleset
`protect-release-tags`), and a tag it pushes starts workflows (one pushed with `GITHUB_TOKEN` would not).

1. Create it in the account's settings (Developer settings, GitHub Apps, New GitHub App): no webhook; repository
   permissions Contents read and write, Metadata read; only this account may install it.
2. Install it on `homelab` only.
3. Generate a private key. In the repository's Actions settings set the variable `RELEASE_APP_CLIENT_ID` (the App's
   Client ID), set the secret from the downloaded file, which keeps its line breaks (a key pasted into the web form
   can lose them, and the release then fails with `Invalid keyData`), and delete the file:

    ```sh
    gh secret set RELEASE_APP_KEY < ~/Downloads/<app>.<date>.private-key.pem
    ```

4. Put the App's numeric id (App ID) as `actor_id` in `.github/rulesets/protect-release-tags.json` through a pull
   request, then apply the ruleset:

```sh
gh api --method POST 'repos/{owner}/{repo}/rulesets' --input .github/rulesets/protect-release-tags.json
```

If GitHub refuses an App as a bypass on this personal repository, add `{"actor_id": 5, "actor_type":
"RepositoryRole", "bypass_mode": "always"}` (the admin role) as well: verify's checks above still require a release
that `sandbox-rc` proved.
