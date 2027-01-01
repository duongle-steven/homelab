# In-cluster CI: Argo Workflows and Argo Events

Repositories in Forgejo's org `ci` build their images in the cluster: a push runs the golden path, a template in this
repository (`platform/ci/templates/pipeline.yaml`), never a pipeline the repository writes. This repository itself
is not one of them: its CI is GitHub Actions ([CI](ci.md)), and `ops/homelab` only receives deploys
([Deploy to Forgejo](deploy-to-forgejo.md)). The design and its reasons:
`docs/superpowers/specs/2026-11-13-argo-ci-design.md`.

## How a push becomes an image

From the webhook to a signed image, and why the image is tagged only after its signature:
[CI and delivery](../../explanation/ci-and-delivery.md#how-a-push-becomes-an-image).

## Bring a repository

1. Create it in Forgejo's org `ci` (or a pull mirror of a GitHub repository, owner `ci`). Org `ci`'s webhook covers
   every repository: nothing to enable.
2. Give it a `Containerfile` (or `Dockerfile`) at its root. A repository with neither builds nothing (the run passes).
3. Optionally, `.ci.yaml` at its root, with only these keys (anything else fails the run):

    ```yaml
    context: web                       # the build context, inside the repository (default: .)
    containerfile: web/Containerfile   # default: <context>/Containerfile, else <context>/Dockerfile
    image: site                        # zot repository name: on a push to the default branch only the repository's own
    ```
4. Optionally, a `renovate.json5`, and Renovate bumps its dependencies, and fixes known holes the same night
   ([Our own apps](renovate.md#our-own-apps)).

Builds run with Buildah in their own user namespace under the seccomp profile `homelab/buildah.json`
(`infra/_modules/metal/flake/seccomp`), unprivileged; `vfs` storage, so no layer cache between runs. Slow builds keep
their build tool's directories instead ([below](#keep-a-builds-cache)).

## Keep a build's cache

A `Containerfile` that mounts a cache directory finds in it, on the next run, what the last build of the default branch
left. Nothing else to configure, and Docker on a laptop understands the same line:

```dockerfile
RUN --mount=type=cache,id=cargo-registry,target=/usr/local/cargo/registry \
    --mount=type=cache,id=cargo-target,target=/src/target \
    cargo build --release --locked && cp target/release/app /out/app
```

Copy the result out of the mount: the image never holds the cached directories. The run fetches them from zot before the
build (step `cache-fetch`) and, only on a push to the default branch, puts the new ones back as its last step
(`cache-save`), as one file at `cache/<repository>:latest`. A pull request reads the cache and never writes it. Losing
it, or a failed cache step, costs time and never fails a run; past 4 GiB (1 GiB compressed) the next build starts empty.
During the build the directories are on a volume of the pod's own (`build-tmp`, at `/var/tmp`), not in the container's
layer: there Falco reported every program a build compiled and ran, such as Cargo's build scripts
([Runtime detection](runtime-detection.md)).
zot keeps the replaced cache for an hour or so, beside the images on its 10Gi volume: grow that volume before a third or
fourth repository asks for a cache.

A signed image is built from what an earlier build of the default branch left. So after a library or a commit you no
longer trust was built there, or when a build fails only with its cache, delete the cache and push again. First wait for
the repository's running builds, or stop them: one that already fetched the cache would save it again. A repository you
delete or rename leaves its cache behind too: delete it, or a new one of that name inherits it. In zot's UI open
`cache/<repository>` and delete the tag as an admin, or with an admin's API key:

```sh
skopeo login registry.<domain>    # your user name and an API key from zot's UI
skopeo delete docker://registry.<domain>/cache/<repository>:latest
```

## What a run may publish

Who signs in to Argo's UI and what each group may do there: [Argo Workflows](../../tools/argo-workflows.md). Forgejo's
Kanidm login source also makes `homelab-admins` the owners of org `ci` and `homelab-editors` its team `developers`
(create and push repositories). Whatever the UI or the API is asked, the controller runs only Workflows that reference
the golden path's templates (`templateReferencing: Strict`).

Only Forgejo's events publish. A run started from the UI or the API (Submit on the template `pipeline`) builds and
reports its status but never pushes or signs: the admission policy `ci-workflow-arguments` refuses `event=push` from
anyone but the Sensor, any entrypoint but `main`, and any change to a run's arguments afterwards, so resubmitting a
push's run is refused too (push again instead). A signature therefore always means "built by the golden path from the
default branch".

## Verify an image

The public key is the ConfigMap `ci/ci-signing-public-key`, copied from OpenBao after every sync of `platform/ci`.
Kyverno's `verify-ci-images` (Audit until 12b-3c; it reads zot as the read-only user `puller`) checks every pod's `registry.<domain>/*` image with it:

```sh
kubectl -n ci get configmap ci-signing-public-key -o jsonpath='{.data.cosign\.pub}' > cosign.pub
cosign verify --key cosign.pub --insecure-ignore-tlog=true registry.<domain>/<image>@<digest>
cosign verify-attestation --key cosign.pub --insecure-ignore-tlog=true --type slsaprovenance1 registry.<domain>/<image>@<digest>
cosign verify-attestation --key cosign.pub --insecure-ignore-tlog=true --type spdxjson registry.<domain>/<image>@<digest>
```

No signature goes to a public transparency log: the registry and its image names are the homelab's.

## Secrets

All in OpenBao and the rotation catalog ([Secrets rotation](secrets-rotation.md)):

| Secret | Path | Rotation |
|--------|------|----------|
| the webhook's secret | `ci/generated/webhook` | `ci.webhook`, manual: a new value, `lab infra forgejo sync`, the EventSource restarted |
| `ci-bot`'s Forgejo token | `ci/forgejo-token` | `forgejo.ci-bot-token`, with overlap, from the workstation |
| zot's `ci` password | `zot/generated/ci`, `ci/generated/registry` | `registry.ci`, once no run is unfinished |
| Kanidm client `argo-workflows` | kaniop's Secret | `kanidm-client.argo-workflows` |
| the signing key | OpenBao transit `ci-signing` | `ci.signing-key`, manual (Kyverno needs the new public key) |

A signed image of one of our apps reaches production through Kargo and Argo Rollouts: [app delivery](app-delivery.md).

## When the EventSource or Sensor crash-loops

After a deploy that restarts Argo Events, `ci`'s EventSource and Sensor can crash-loop: their pods were made just before
the EventBus reported its TLS settings, and Argo Events' controller does not watch the EventBus, so it never corrects
them. Restart the controller, which makes both again:

```sh
kubectl -n argo-events rollout restart deployment argo-events-controller-manager
kubectl -n ci get pods   # the EventSource's and the Sensor's: Running, not restarting
```
