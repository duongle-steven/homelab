# Renovate

Two Renovates, one version: this repository's runs from GitHub Actions, and [our own apps'](#our-own-apps), in
Forgejo's org `ci`, runs in the cluster every night. One run works on one platform, so they stay two
([why](../../reference/decisions/renovate-for-apps.md)).

This repository's runs from GitHub Actions (`.github/workflows/renovate.yaml`) and opens pull requests into `master` as the
GitHub App `duongle-lab-renovate`. Its pull requests run `checks` and, labelled `sandbox`, the sandbox. A run starts:

- at 23:17, 02:17 and 05:17 in the homelab's time zone (the cron is UTC, `17 16,19,22 * * *`), at the
  earliest: GitHub starts scheduled runs late when it is busy and drops some. In the five nights from 2026-12-18, 8 of
  15 ran, between 02:50 and 09:30;
- by hand: `gh workflow run renovate.yaml`;
- when someone with write access ticks a box in the Dependency Dashboard (an issue): a major to work on, a rate-limited
  group, the nodes' lock early. Renovate's own edits of the dashboard start nothing.

A gate job (`.github/scripts/renovate-gate`) decides which dashboard edits start a run. One run at a time: a run started meanwhile waits, and
GitHub keeps one waiting run. Each run mints an installation token for this repository only with Renovate's permissions
(`actions/create-github-app-token`), revoked when the job ends, from the App's key, a secret of environment `renovate`
that only `master` may use. Renovate's global settings are `.github/renovate-global.json5` (the time zone comes from
`infra/production/cluster/config.json`); its rules are `renovate.json5`. A run's log is the job's log on GitHub.

The cluster only watches it: CronJob `renovate-watch` (`platform/renovate`) runs `lab renovate watch` every four hours,
asking GitHub's public API, with no token, whether the workflow is enabled and a scheduled run's `renovate` job
succeeded in the last 26 hours (a run whose gate said no succeeds with that job skipped: it does not count, nor does a
run by hand).
`RenovateStale` fires after 9 hours without a successful watch: the Job's log says why (the workflow disabled: GitHub
does it to a fork's scheduled workflows without a word, re-enable it in the Actions tab; or no success for a day: read
its runs).

## Our own apps

CronJob `renovate-apps` (`platform/renovate`) runs every night at 22:00 as Forgejo's local user `renovate`, on every
repository of org `ci` given to its team `updates`. It opens pull requests; the golden path builds them and reports
`ci/pipeline`; a person merges, and the change goes down [the app road](app-delivery.md) like any other.

To bring an app:

1. Put a `renovate.json5` with its rules on the default branch. The least that is useful:

    ```json5
    {
      extends: ['config:recommended'],
      // ordinary updates on Sundays; a run comes every night
      schedule: ['* * * * 0'],
      // an open pull request waits for Sunday too, instead of a new build every night
      updateNotScheduled: false,
      // a direct dependency with a known hole gets its pull request the same night, whatever the schedule and the age
      osvVulnerabilityAlerts: true,
      // a compromised release is usually pulled within days
      minimumReleaseAge: '7 days',
      packageRules: [
        { matchUpdateTypes: ['minor', 'patch', 'digest'], groupName: 'minors and patches' },
        { matchUpdateTypes: ['major'], dependencyDashboardApproval: true },
        // Docker Hub says when an image was released, most other registries do not: those would wait forever
        { matchDatasources: ['docker'], minimumReleaseAgeBehaviour: 'timestamp-optional' },
      ],
    }
    ```

2. Run `lab infra forgejo sync` (every `just infra deploy production` does too). It protects the default branch first
   (only team `Owners` pushes to it or merges into it, and team `developers` where it has the repository; a merge only
   once `ci/pipeline` passed), then gives the repository to `updates`, so Renovate's token cannot write the default
   branch. An editor who should push or merge there needs the repository in team `developers` first (Forgejo → org
   `ci` → Teams), then `sync` again: being its collaborator is no longer enough. Removing the file takes the repository
   back at the next `sync`; its protection stays. A repository's admin can remove the protection, and the next `sync`
   restores it; a repository `sync` cannot protect is taken back and fails the command.
3. Run it now instead of waiting for the night (outside the repository's `schedule` it opens security fixes only;
   a ticked box in the Dependency Dashboard opens its pull request on any day):

    ```sh
    kubectl -n renovate create job --from=cronjob/renovate-apps renovate-apps-now
    kubectl -n renovate logs -f job/renovate-apps-now
    ```

The security fixes come from the OSV database, which Renovate downloads each run, for the dependencies a repository
names itself; a run that could not read it succeeds without them, and `RenovateAppsNoVulnerabilityData` says so.
What those dependencies bring in turn is the Trivy Operator's, on the running image
([`OwnImageHighVulnerability`](supply-chain.md#alerts), and what it does not see), and a weekly
`lockFileMaintenance` updates it. That one takes the newest versions the manifest allows: Renovate cannot hold them to
`minimumReleaseAge`.

A ticked box in an app's Dependency Dashboard (an issue in its repository) is read at the next run. The token is
`secret/renovate/forgejo-token`, rotated as `forgejo.renovate-token`. No GitHub token is configured: a changelog that
only GitHub holds may be missing from a pull request.

One repository's error (a registry that refuses, a `renovate.json5` that is not valid) fails the run, after the others
were done. `RenovateAppsStale` fires when no run succeeded for 3 days: the last Job's log says why.

## Create the App (once)

1. GitHub → Settings → Developer settings → GitHub Apps → New GitHub App: a name of your own (App names are global;
   this repository's is `duongle-lab-renovate`), homepage the repository's URL, **Webhook: off** (the workflow's own
   triggers start Renovate).
2. Repository permissions: Contents, Pull requests, Workflows, Issues (Renovate's Dependency Dashboard): **Read and
   write**; Commit statuses, Checks: **Read-only**; Metadata: Read-only (always). No organization or account
   permissions. "Only on this account". The Dependency Dashboard is an issue, so the repository needs Issues on, which a
   fork has off: `gh repo edit --enable-issues`. Without it the dashboard never appears, and a k3s minor, which waits for
   approval there, never gets a pull request.
3. Create it, note the **Client ID** (in the workflow's `client-id`), then **Generate a private key** (a `.pem`
   downloads once).
4. Install App → your account → **Only select repositories** → `homelab`.
5. The bot's user id, for Renovate's commit author (`gitAuthor` in `.github/renovate-global.json5`):
   `gh api '/users/<app-name>[bot]' --jq .id`.

## Give the key to the workflow (once, and after a rotation)

```sh
# the environment, usable from master only
gh api -X PUT repos/<owner>/homelab/environments/renovate \
  -F 'deployment_branch_policy[protected_branches]=false' -F 'deployment_branch_policy[custom_branch_policies]=true'
gh api -X POST repos/<owner>/homelab/environments/renovate/deployment-branch-policies -f name=master -f type=branch
# the key, from the downloaded file or 1Password's document github-app-key
gh secret set RENOVATE_APP_PRIVATE_KEY --env renovate < private-key.pem
gh workflow run renovate.yaml
```

Keep the key in 1Password's item `github-app-key` and delete the downloaded file. To give the key straight from
1Password, without a file: `op read op://Homelab/github-app-key/private-key.pem | gh secret set
RENOVATE_APP_PRIVATE_KEY --env renovate` (`op.exe` from WSL).

## Rotate the key

Generate a new key on the App's page, replace 1Password's document, `gh secret set RENOVATE_APP_PRIVATE_KEY --env
renovate`, run the workflow by hand, then delete the old key on GitHub (`lab secrets rotate renovate.github-app-key`
gives these steps).

## Upgrade a major

Tick its box in the Dependency Dashboard: the run it starts opens the pull request within minutes, labelled `major`.
Read the changelog in its description, fix what it breaks on its branch (its basic checks list it), run `just dev`, and
add `sandbox` only for what the local sandbox cannot prove.

Tick between runs: Renovate rewrites the dashboard at the end of a run, so a box ticked while one runs may be
undone. A tick starts a whole run, not one for that box: Renovate always works on the whole repository (Mend's hosted app
does the same on the same edit). Besides the ticked pull request, the run rebases or updates the open ones that have a
newer version or a moved `master`, and may open another under the limits. A push to an open pull request labelled
`sandbox` runs its GitHub Actions sandbox again (`sandbox-label`), so a tick in the day can start a sandbox in the day.

## The changeover from the cluster (once, 2026-12)

Renovate ran as a CronJob in production until the release that brought this workflow, at the same 23:17, 02:17 and
05:17. So the two never ran together, the workflow's schedule and dashboard waited behind a repository variable,
`RENOVATE_ON_ACTIONS`, removed once the deploy had replaced the CronJob:

1. The environment and its secret (above), then a run by hand, away from the CronJob's times. Until the deploy, the
   CronJob read the new `renovate.json5` without its `allowedCommands`: a `system/` or `platform/` pull request it
   opened noted an artifact update problem, which the workflow's next run on that branch cleared.
2. Release and deploy: the CronJob gave way to the watch, and OpenTofu dropped the key it kept.
3. The change removing the variable merged: the schedule and the dashboard ran from then on.
4. Delete OpenBao's old copy with the admin role: `bao kv metadata delete secret/renovate/github-app`.
5. Rotate the App's key (above): the copy that sat in the cluster stops working.

## What it updates

`renovate.json5` adds to Renovate's defaults (charts, `values*.yaml` images, Go, OpenTofu providers, GitHub Actions):
the images in `apps/*.yaml`, the app-template pin in `system/argocd/values*.yaml` (a regex manager) and `flake.lock`
(the nix manager, every Monday's lock file maintenance; schedules use the time zone the workflow passes), and the
sandbox's k3s image and Gateway API CRDs (`infra/_modules/k3d`, regex managers). `TestRenovateManagers` checks what
Renovate finds, offline. A new commit from Renovate on its labelled pull request (a rebase, a newer version) runs
`sandbox-label` again.

The nodes' flake lock (`infra/_modules/metal/flake/flake.lock`) gets a pull request of its own,
`renovate/lock-file-maintenance-nodes`, without the `sandbox` label (G11,
`docs/superpowers/specs/2026-11-27-node-patches-design.md`): it brings the nodes' kernel and packages, and a bump that
breaks holds no other lock back. Merging it means a release: the testbed's proof (the node flake is a gated path), then
`just infra deploy production`, whose `lab cluster upgrade` rolls the nodes one at a time. `NodePackagesStale` fires when
a node's nixpkgs is over 14 days old. A NixOS release (`nixos-26.11` to the next) comes as its own major pull request
on `flake.nix`, never inside the lock's. Nor does the lock move the kernel to a new series: `configuration.nix` names it
(`linuxPackages_7_3`), so change it there once the next has point releases. Renovate's image has no Nix: with `binarySource: install` it installs it at run time; checked once with this image (2026-11-27: Nix 2.31.2, `nix flake update` moved nixpkgs from 2026-10-29 to
2026-11-22), and `renovate --platform=local` showed the two lock branches apart.

The sandbox's k3s (`rancher/k3s` in `infra/_modules/k3d/k3d.yaml`) gets a pull request of its own, `renovate/k3s`:
it moves the Kubernetes version every test runs on. When its containerd changed (the release notes' table), regenerate
the base of Buildah's seccomp profile as `infra/_modules/metal/flake/seccomp/README.md` says; either way the README names
the new image, or `TestBuildahSeccompProfile` fails. The nodes' k3s comes from nixpkgs (`k3s_1_37`) through the nodes'
lock, so the two can differ by a patch while nixpkgs catches up. A minor (a new Kubernetes) waits for approval on the
Dependency Dashboard: approve it only once Istio supports that Kubernetes, nixpkgs has `k3s_1_<minor>` for the nodes
(changed by hand in `profiles/k3s-server.nix`, in the same pull request) and the components' support matrices allow it
(`docs/reference/kubernetes-upgrades.md`).

Lab's own image moves by hand ([secrets rotation](secrets-rotation.md)), so Renovate skips it: pinned by digest with no
tag, it was looked up as `latest`, which does not exist, and the dashboard warned at every run.

The dashboard may offer a NixOS release the nodes' `flake.nix` already names: the old one it shows is nixie's own nixpkgs
in the same lock file. Leave its box unticked.

A bump under `system/` or `platform/` arrives with what it changes elsewhere: its CRDs (`scripts/vendor-crds`), each
environment's list of them (`lab crds generate`), the Trivy Operator's config hash (`scripts/trivy-config-hash`) and the
pages read from the charts (`lab docs generate --only values,alerts`). Renovate runs `scripts/renovate-post-upgrade` on
its branch and commits what it changed (`postUpgradeTasks`; the only command `.github/renovate-global.json5` allows). The
script installs the Helm, Go and yq the dev shell pins (`TestRenovatePostUpgradeTasks` keeps them equal).

## How many pull requests

Minors, patches and digests come grouped by area, one pull request each, so a failure holds back only its area:

| Group | Holds |
|---|---|
| `backstage` | its npm packages and chart |
| `go-modules` | the Go modules (`cli/` and `test/`) |
| `opentofu` | providers and modules; run `scripts/lock-providers` on its branch and commit it: Renovate leaves each unit's `.terraform.lock.hcl` at the old version |
| `kyverno` | its policies judge every workload, so its bump carries the workloads' fixes |
| `charts` | the rest of `system/` and `platform/` |
| `renovate` | Renovate itself, the workflow's and [our own apps'](#our-own-apps); Mondays only, it releases almost daily |
| `all-minor-patch` | apps, workflows, the rest |

The sandbox's k3s and the nodes' lock each get a pull request of their own. So does each major, the safe default for a
data migration or a rewrite (`TestRenovateGroupsMajors`), except four groups one proof covers:

- `ci-majors`: GitHub Actions' actions and runners;
- `backstage-tooling-majors`: Backstage's build and test tools, but not `typescript`;
- `backstage-runtime-majors`: what Backstage pins (its packages, React, MUI, React Router, the tests' jsdom and Node),
  ticked once a Backstage release supports them;
- `renovate-major`: Renovate itself, in both places.

A major opens only once its box is ticked in the Dependency Dashboard, past the limit below, because it needs work by
hand. It is labelled `major` but not `sandbox`: its basic checks list what breaks. Read its changelog, fix it, run
`just dev`, and add `sandbox` only for what the local sandbox cannot prove.

Each other pull request runs a GitHub Actions sandbox of about an hour, so few are open at once:

- three runs a night, three hours apart (23:17, 02:17 and 05:17, when GitHub starts them on time);
- at most one new pull request a run (`prHourlyLimit: 1`) and three open (`prConcurrentLimit: 3`);
- under the limit the nodes' lock goes first, then the groups (`prPriority`).

Two sandboxes run together only when one run updates several open branches, which is rare.

A bump that breaks the group's sandbox holds the group back: hold that package with a `packageRules` entry (or move it
to its own pull request) in the same fix.

## When a run opens no pull request

A run that ends with `External host error causing abort - skipping` in its log stopped at one registry's error, and
Renovate drops the whole repository then: no pull request, the nodes' lock file's included. Production's first three
runs (2026-12-11 to 13) all stopped at ghcr.io's `429` on linuxserver's images. ghcr.io lists every page of an image's
tags, oldest first, thousands of them, all anonymous, counted against the caller's address; a 429 on a tag page only skips
that image, but one on an image's first request (Renovate's auth probe) aborts the run. So `renovate.json5` asks
ghcr.io two requests at a time and two a second (`hostRules`). Read a stopped run's log
(the run's job log on GitHub) for the host and package, and wait for the next day's run before
changing anything.

Reading ghcr.io with the App's installation token (`RENOVATE_X_GITHUB_HOST_RULES`) would take the tag pages off the
runners' budget, but Renovate keeps it experimental because it fails with App tokens, and a refused token only
shows at debug level while every ghcr.io image silently gets no update. Only after proving it: mint a token with
Renovate's permissions and check that `https://ghcr.io/token?scope=repository:linuxserver/radarr:pull&service=ghcr.io`
with `USERNAME:<token>` answers 200 (print the status code only: the answer holds the token), then a run at
`LOG_LEVEL=debug` shows no `Failed to get authHeaders`.

## Add a repository

One of our own apps in Forgejo's org `ci` joins as [above](#our-own-apps). On GitHub, Renovate's workflow runs on its own
repository only (`RENOVATE_REPOSITORIES` is the workflow's repository). Another repository there gets its own copy of the workflow, the App installed on it and a `renovate.json5`.
