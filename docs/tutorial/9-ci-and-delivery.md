# 9. CI and delivery

## What this layer does

How a change reaches production. Two kinds of change, two roads:

- **This repository** (the platform, every chart and app file): a pull request on GitHub, where GitHub Actions runs
  the basic checks; a release candidate runs the whole suite in a fresh sandbox, and production deploys only a tag
  that passed. You met this road in chapter 1.
- **Our own apps** (their images): their repositories live in Forgejo's org `ci`, and the in-cluster CI builds them.
  Argo Events receives Forgejo's webhook and starts the golden path, an Argo Workflows template: clone, build with
  Buildah unprivileged, and on the default branch push to zot, make an SBOM and sign with OpenBao's transit key, whose
  private half never leaves OpenBao.
- **Delivery:** Kargo sees the new image, checks its signature in a stage `verify`, and writes the release into
  Forgejo's `ops/releases`; Argo Rollouts then releases it as a canary or blue-green, judged at the Gateway, and rolls back on errors.

It needs chapter 4's OpenBao (the signing key, the webhook's secret), chapter 6's policies (the build's seccomp
profile) and Forgejo, which this chapter's groups bring.

## Where it lives

1. `.github/workflows/`: this repository's CI (`checks.yaml`, `sandbox-rc.yaml`, `release.yaml`).
2. `platform/ci/templates/`: `eventsource.yaml`, `sensor.yaml`, `pipeline.yaml` (the golden path), and its scripts in
   `platform/ci/files/` (`settings.sh` reads `.ci.yaml`, `sign.sh`, `publish.sh`).
3. `platform/openbao/values.yaml`: the policy `ci-signer`.
4. `platform/kargo` and `system/argo-rollouts`: the app road; `apps/blog.yaml`, an app on it.

## See it run

```sh
just dev --tests 'ci'
```

This chapter needs more than the core: the groups `ci` and `git` (Forgejo), and `backstage` (its spec `BackstageTemplate`, which
creates a repository from the template, carries the label `ci`); about 3.7Gi of the sandbox's 8Gi. Argo Workflows' UI is at
<https://ci.127-0-0-1.nip.io> ([Argo Workflows](../tools/argo-workflows.md)).

The app road is its own run: `just dev --tests 'delivery'` adds `delivery` and `metrics` (about 6.3Gi), and
`just dev --tests 'blog'` creates the blog from Backstage's template and releases it blue-green (`blog` too, with
`backstage`, about 6.3Gi).

## Check yourself

??? question "Why does this repository's CI run on GitHub Actions, while our apps build in the cluster?"

    The repository and its pull requests live on GitHub, and its checks run there in the same dev shell as on your
    machine; our apps' builds need a key the cluster holds and its registry, so they run at home. See
    [This repository's CI on GitHub Actions](../reference/decisions/ci-on-github-actions.md) and
    [Argo Workflows and Argo Events for the in-cluster CI](../reference/decisions/argo-workflows-ci.md).

??? question "Why is an image signed before it is tagged for release?"

    Kargo watches the release tags, so it never finds an image before its signature, and its stage `verify` refuses
    an unsigned one. Kyverno's `verify-ci-images` only records our apps' images for now, until it can read zot; it
    refuses unsigned images, in production, only for those GitHub Actions builds. See
    [CI and delivery](../explanation/ci-and-delivery.md#how-a-push-becomes-an-image),
    [Our apps promoted by Kargo and released by Argo Rollouts](../reference/decisions/kargo-and-rollouts.md) and
    [Our images signed and verified](../reference/decisions/signed-images.md).

??? question "Why two roads, instead of every change through a pull request?"

    A new version of our own app changes only an image tag, already built and signed; Kargo promotes it and
    Argo Rollouts limits the damage of a bad one, while the platform's changes keep the pull request and the sandbox.
    See [Our apps promoted by Kargo and released by Argo Rollouts](../reference/decisions/kargo-and-rollouts.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/9-ci-and-delivery/sandbox-3.sh"
```

## Next

The last chapters (the apps, and from the sandbox to real nodes) come with the tutorial's fourth part; until then,
the whole picture of this one is [CI and delivery](../explanation/ci-and-delivery.md), and the steps are in
[In-cluster CI](../how-to/operate/in-cluster-ci.md) and [App delivery](../how-to/operate/app-delivery.md).
