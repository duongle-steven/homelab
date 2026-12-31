# CI and delivery

How a change reaches production: this repository's checks, the in-cluster CI that builds our apps, the two roads to
production, the portal, and the dependency updates. The steps are in [CI](../how-to/operate/ci.md),
[In-cluster CI](../how-to/operate/in-cluster-ci.md), [App delivery](../how-to/operate/app-delivery.md),
[Releases](../how-to/operate/releases.md), [Backstage](../how-to/operate/backstage.md) and
[Renovate](../how-to/operate/renovate.md).

## This repository's CI

Work happens on GitHub. Every pull request into `master` runs the basic checks on GitHub Actions, in the same Nix dev
shell as the workstation, so a check that passes locally passes there. One status, `checks`, gathers them, and the
ruleset lets only a pull request whose `checks` passed reach `master`. A fresh sandbox runs the end-to-end suite on a
pull request labelled `sandbox` and on every release candidate; a release is a tag that passed it, and production
deploys only such a tag.
Why: [This repository's CI on GitHub Actions](../reference/decisions/ci-on-github-actions.md).

## How a push becomes an image

Our apps' own repositories live in Forgejo's org `ci`. Argo Events receives Forgejo's webhook and starts the golden
path, an Argo Workflows template, for each push and pull request. The build runs with Buildah, unprivileged in a user
namespace under a narrow seccomp profile. On the default branch the image is pushed, described by an SBOM, and signed
with a key that never leaves OpenBao.
Why: [Argo Workflows and Argo Events for the in-cluster CI](../reference/decisions/argo-workflows-ci.md).


```mermaid
flowchart LR
  push[push or pull request in org ci] -->|webhook, Bearer secret| es[EventSource forgejo]
  es --> bus[EventBus JetStream] --> sensor[Sensor forgejo]
  sensor -->|Workflow from template pipeline| wf[Workflow in namespace ci]
  wf --> clone --> settings --> build
  build -->|default branch only| sbom --> sign --> publish
  wf -->|commit status ci/pipeline| forgejo[Forgejo]
```

- `lab infra forgejo sync` keeps org `ci`'s webhook (push and pull request events) pointing at the EventSource, with
  `Authorization: Bearer` and the secret at `secret/ci/generated/webhook`; the EventSource refuses anything else, and
  only Forgejo's pods may reach it (namespace `ci`'s `allow`).
- The Sensor starts the template `pipeline` on a push to the default branch (not its deletion) and on a pull request
  opened, updated or reopened. A push to another branch builds through its pull request only (once, under one status);
  tags and other events start nothing.
- Each run has its own volume, deleted with it. Steps: clone the commit as `ci-bot`, read `.ci.yaml`, build with
  Buildah, whose container holds no credential since the repository's own commands run there. On a push to the default
  branch, further steps push the image to zot with Skopeo (under the tag `pending-signature`), make an SPDX SBOM, sign
  the image and attest the SBOM and an SLSA provenance with OpenBao's transit key `ci-signing` (role `ci-signer`; the
  key never leaves OpenBao), and only then tag the signed digest `registry.<domain>/<image>:<commit>`
  (`files/publish.sh`). Kargo's Warehouses watch the commit tags, so they never find an image before its signature:
  one found earlier failed `verify` and its Freight stayed there. Pull requests and other branches build only.
- A `Containerfile` that mounts a cache directory finds in it what the last build of the default branch left. Two steps of
  their own carry it from and to zot, so the build still holds no credential, and a pull request never writes it: its
  code is not reviewed yet, and signed builds read that cache
  ([how to use it](../how-to/operate/in-cluster-ci.md#keep-a-builds-cache)).
- Renovate runs in the cluster every night for the repositories that ask for it, and its pull requests are built like
  anyone's; a person merges them
  ([why, and what its account cannot do](../reference/decisions/renovate-for-apps.md)).
- The commit status `ci/pipeline` goes `pending`, then `success`, `failure` or `error`, linking the run's page.
- Workflows stay a week; pods of steps that passed go at once, failed ones stay with their Workflow. Logs also reach
  Loki, like every pod's.

## Two roads to production

The platform and our apps change in different ways, so they reach production by different roads.
Why: [Our apps promoted by Kargo and released by Argo Rollouts](../reference/decisions/kargo-and-rollouts.md).

### What each road carries

| | The platform road | The app road |
| --- | --- | --- |
| What | charts, components, third-party apps and their upgrades, an app's configuration | a new version of one of our apps (only its image tag) |
| Who changes it | a pull request into `master`, Renovate's included | the app's CI, then Kargo |
| Tested by | the basic checks and the sandbox | the app's CI, then the canary's analysis in production |
| Deployed by | `just infra deploy production` (Forgejo's `ops/homelab`) | Kargo writing Forgejo's `ops/releases` |

Renovate leaves our images alone (`renovate.json5`: names starting `registry.{{`).

### How a version travels

1. A push to the app's default branch: the CI builds, pushes to zot, signs, and only then tags the image
   `registry.<domain>/<app>:<commit>` ([In-cluster CI](../how-to/operate/in-cluster-ci.md)). Only the CI (zot user `ci`) and `homelab-admins` push to zot.
2. Kargo's `Warehouse` for the app sees the newest build and makes Freight of it.
3. Stage `verify` runs `ClusterAnalysisTemplate` `ci-signature` (`platform/ci`): a Job in the app's namespace checks
   the image's signature against `ci-signing`'s public key. An unsigned image stops here.
4. Stage `production` (automatic for the blog; an app may leave it to a person) writes the whole file
   `ops/releases/<app>.yaml` (the image's repository and `tag@digest`), pushes it as Forgejo user `kargo`, and asks Argo
   CD to sync the app's Application.
5. The app's `Rollout` (Argo Rollouts, `system/argo-rollouts`) sends 20%, then 50% of the traffic to the new version
   through its `HTTPRoute` (the Gateway API plugin), while `gateway-success-rate` reads its share of 5xx and its p95
   latency at the Gateway, from 45 s after the canary takes traffic, four times 20 s apart. A failed analysis aborts it:
   every request is back on the stable version, `RolloutAborted` fires (ntfy, Telegram), and `ops/releases` still
   names the failed version. A canary that never becomes healthy is aborted at its progress deadline
   (`progressDeadlineAbort`) and alerts the same way. With no visitors the Gateway's metrics have nothing to judge
   and pass, so `canary-responds` also sends 20 requests to the canary Service itself, from a Job in the app's
   namespace, and fails on any 5xx or no answer: a quiet app is still judged, on its main page.

   A static site releases **blue-green** instead ([The blog](../how-to/operate/blog.md)): its hashed assets cannot be mixed
   across versions request by request. The new version comes up behind a `preview` Service, `static-site-responds`
   fetches its page and every same-origin asset it names before the switch, every visitor moves at once, and
   `gateway-success-rate` watches the live version after it, sending everyone back to the previous one (kept up by
   `scaleDownDelaySeconds`) if it fails.

## The portal

Backstage is the portal: a catalog of every app and component, these docs, read-only views of their pods and Argo CD
Applications, and templates for new repositories (admins only). The catalog is never written by hand. Each app and
component describes itself once, in its own files, and `lab catalog generate` writes Backstage's catalog and Glance's
bookmarks from those descriptions, so the two never disagree.
Why: [Backstage as the portal](../reference/decisions/backstage-portal.md).

## Dependency updates

Renovate runs from a GitHub Actions workflow up to three times a night (set for 23:17, 02:17 and 05:17; GitHub often starts
them hours late), by hand, and when a box in its
Dependency Dashboard is ticked, as our own GitHub App, and opens pull requests into `master`; for this repository
the cluster only watches that it runs (`RenovateStale`).
Minors and patches come grouped by area; majors, the sandbox's k3s and the nodes' packages each get their
own, so a bump that breaks holds nothing else back. Each pull request runs a sandbox, so only a few are open at once,
the nodes' packages first. A new Kubernetes minor waits for a person, who checks the components support it first.
Our own images are not Renovate's: Kargo moves them. What our own apps are built from is a second Renovate's, in the
cluster every night ([why](../reference/decisions/renovate-for-apps.md)).
Why: [Renovate on GitHub Actions, through a GitHub App](../reference/decisions/renovate-on-github-actions.md).
