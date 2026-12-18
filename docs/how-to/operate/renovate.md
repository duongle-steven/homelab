# Renovate

Renovate runs in the production cluster (`platform/renovate`, at 23:17, 02:17 and 05:17) and opens pull requests into `master` on
GitHub as the GitHub App `duongle-lab-renovate`. Its pull requests run `checks` and, labelled `sandbox`, the sandbox.
The App's private key goes through OpenTofu into OpenBao and External Secrets into the Secret `renovate-github-app`.
Each run mints its own installation token: the CronJob's initContainer `github-token` (the only container that mounts
the key; `platform/renovate/files/github-token.js`) signs a JWT and asks GitHub for a token with Renovate's
permissions, the Renovate container reads it from memory and revokes it when the run ends, failed or not. Passing
trouble (the network, GitHub's 5xx or 429) is retried three times; a refused token (a wrong key, client ID or permission)
fails the Job at once with GitHub's status and message (`kubectl -n renovate logs job/<job> -c github-token`). A
failed run is retried once, a run stops after 55 minutes (its token lives an hour), and a failed Job reaches ntfy
(`KubeJobFailed`). The pod runs as the image's user (uid 12021, gid 0) without privileges or a service account token.

## Create the App (once)

1. GitHub → Settings → Developer settings → GitHub Apps → New GitHub App: a name of your own (App names are global;
   this repository's is `duongle-lab-renovate`), homepage the repository's URL, **Webhook: off** (Renovate runs as a
   CronJob and polls; nothing listens for events).
2. Repository permissions: Contents, Pull requests, Workflows, Issues (Renovate's Dependency Dashboard): **Read and
   write**; Commit statuses, Checks: **Read-only**; Metadata: Read-only (always). No organization or account
   permissions. "Only on this account". The Dependency Dashboard is an issue, so the repository needs Issues on, which a
   fork has off: `gh repo edit --enable-issues`. Without it the dashboard never appears, and a k3s minor, which waits for
   approval there, never gets a pull request.
3. Create it, note the **Client ID** (the JWT's issuer) and the **App ID**, then **Generate a private key** (a `.pem` downloads once).
4. Install App → your account → **Only select repositories** → `homelab`. The installation's URL ends with its
   **installation ID** (`.../settings/installations/<id>`).
5. The bot's user id, for Renovate's commit author: `gh api '/users/<app-name>[bot]' --jq .id`.

Client ID, installation ID and bot id are not secrets: they live in `platform/renovate/values.yaml`.

## Give the key to production (once, and after a rotation)

Add the key file to 1Password as a document in the item `github-app-key` (named `private-key.pem`, referenced from
`~/.config/homelab/secrets.env`: [External resources](../install/production/external-resources.md)), delete the
downloaded file, and run `just infra deploy production`. OpenTofu keeps the key in its encrypted state
(`infra/production/secrets`). `HOMELAB_GITHUB_APP_KEY` holds the key itself, or the path of a file (relative to where
`just` runs, absolute or `~/`).
If the unit was applied before the key existed, apply once with the key and
`-replace=module.github_app_key.terraform_data.kept` in `infra/production/secrets`
(`scripts/with-secrets terragrunt apply -replace=...`); the plain run refuses rather than ignoring the key.

## Rotate the key

Generate a new key on the App's page, then in `infra/production/secrets`:

```sh
# after replacing the document in 1Password's item github-app-key
scripts/with-secrets terragrunt apply -replace=module.github_app_key.terraform_data.kept
```

Delete the old key on GitHub once Renovate ran with the new one.

## What it updates

`renovate.json5` adds to Renovate's defaults (charts, `values*.yaml` images, Go, OpenTofu providers, GitHub Actions):
the images in `apps/*.yaml`, the app-template pin in `system/argocd/values*.yaml` (a regex manager) and `flake.lock`
(the nix manager, every Monday's lock file maintenance; schedules use the time zone in the global config), and the
sandbox's k3s image and Gateway API CRDs (`infra/_modules/k3d`, regex managers). `TestRenovateManagers` checks what
Renovate finds, offline. A new commit from Renovate on its labelled pull request (a rebase, a newer version) runs
`sandbox-label` again.

The nodes' flake lock (`infra/_modules/metal/flake/flake.lock`) gets a pull request of its own,
`renovate/lock-file-maintenance-nodes`, without the `sandbox` label (G11,
`docs/superpowers/specs/2026-11-27-node-patches-design.md`): it brings the nodes' kernel and packages, and a bump that
breaks holds no other lock back. Merging it means a release: the testbed's proof (the node flake is a gated path), then
`just infra deploy production`, whose `lab cluster upgrade` rolls the nodes one at a time. `NodePackagesStale` fires when
a node's nixpkgs is over 14 days old. A NixOS release (`nixos-26.05` to the next) comes as its own major pull request
on `flake.nix`, never inside the lock's. Renovate's image has no Nix: with `binarySource: install` it installs it as the
pod's user; checked once with this image (2026-11-27: Nix 2.31.2, `nix flake update` moved nixpkgs from 2026-10-29 to
2026-11-22), and `renovate --platform=local` showed the two lock branches apart.

The sandbox's k3s (`rancher/k3s` in `infra/_modules/k3d/k3d.yaml`) gets a pull request of its own, `renovate/k3s`:
it moves the Kubernetes version every test runs on. When its containerd changed (the release notes' table), regenerate
the base of Buildah's seccomp profile as `infra/_modules/metal/flake/seccomp/README.md` says; either way the README names
the new image, or `TestBuildahSeccompProfile` fails. The nodes' k3s comes from nixpkgs (`k3s_1_37`) through the nodes'
lock, so the two can differ by a patch while nixpkgs catches up. A minor (a new Kubernetes) waits for approval on the
Dependency Dashboard: approve it only once Istio supports that Kubernetes, nixpkgs has `k3s_1_<minor>` for the nodes
(changed by hand in `profiles/k3s-server.nix`, in the same pull request) and the components' support matrices allow it
(`docs/reference/kubernetes-upgrades.md`).

A chart bump whose CRDs changed fails the basic check `crds` until someone regenerates `system/crds` on that pull
request: check it out, run `scripts/vendor-crds <component>` (the component's directory name) and push the result
(`docs/superpowers/specs/2026-11-20-sandbox-groups-design.md`).

## How many pull requests

Minors, patches and digests come grouped by area, one pull request each: `backstage` (its npm packages and chart),
`go-modules`, `opentofu` (providers and modules), `kyverno` (its policies judge every workload, so its bump carries the
workloads' fixes), `charts` (the rest of `system/` and `platform/`) and `all-minor-patch` (apps, workflows, the
rest), so a failure holds back only its area. Each major, the sandbox's k3s and the nodes' lock get their own; a major
opens only once its box is ticked in the Dependency Dashboard (it needs work by hand, and nothing merges
automatically), labelled `major` but not `sandbox`: its basic checks list what breaks, and after reading its changelog
and fixing it, run `just dev` and add `sandbox` only for what the local sandbox cannot prove. Each pull request runs a GitHub Actions sandbox (its `sandbox` label, about an hour), so
Renovate runs three times a night, three hours apart (23:17, 02:17 and 05:17), opens at most one pull request a run
(`prHourlyLimit: 1`) and keeps at most three open (`prConcurrentLimit: 3`): its sandboxes run at night, and together
only when a run updates several open branches (a new release of each within three hours, rare). Under the limit the
nodes' lock goes first, then the groups (`prPriority`); a major
waits in the Dependency Dashboard until its box is ticked, which opens it past the limit. A bump that breaks the group's sandbox holds the group back: hold that package with a
`packageRules` entry (or move it to its own pull request) in the same fix.

## When a run opens no pull request

A run that ends with `External host error causing abort - skipping` in its log stopped at one registry's error, and
Renovate drops the whole repository then: no pull request, the nodes' lock file's included. Production's first three
runs (2026-12-11 to 13) all stopped at ghcr.io's `429` on linuxserver's images. ghcr.io lists every page of an image's
tags, oldest first, thousands of them, all anonymous, counted against the home address; a 429 on a tag page only skips
that image, but one on an image's first request (Renovate's auth probe) aborts the run. So `renovate.json5` asks
ghcr.io two requests at a time and two a second (`hostRules`). Read a stopped run's log
(`kubectl -n renovate logs job/<job> -c renovate`) for the host and package, and wait for the next day's run before
changing anything.

Reading ghcr.io with the App's installation token (`RENOVATE_X_GITHUB_HOST_RULES`) would take the tag pages off the
home address's budget, but Renovate keeps it experimental because it fails with App tokens, and a refused token only
shows at debug level while every ghcr.io image silently gets no update. Only after proving it: mint a token with
Renovate's permissions and check that `https://ghcr.io/token?scope=repository:linuxserver/radarr:pull&service=ghcr.io`
with `USERNAME:<token>` answers 200 (print the status code only: the answer holds the token), then a run at
`LOG_LEVEL=debug` shows no `Failed to get authHeaders`.

## Add a repository

Install the App on it (App → Configure → Repository access) and add a `renovate.json5`; the next run finds it
(`autodiscover`, limited to `duongle-steven/*`). Renovate skips repositories without a config.
