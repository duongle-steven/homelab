# Argo Workflows and Argo Events for the in-cluster CI

Repositories in Forgejo org `ci` are built by a golden-path `WorkflowTemplate` that Argo Events starts on pushes and
pull requests: Buildah in a user namespace, an SBOM, a signature with OpenBao's transit key. Replaces: Woodpecker.

## Context

Apps of our own (the blog first) need a build in the cluster, from Forgejo, signed with a key the cluster holds. The
builder runs others' Containerfiles, so it must be confined.

## Decision

- `platform/argo-workflows` (Argo Server at `ci.<domain>`, Kanidm sign-in, RBAC by `homelab_groups`,
  `templateReferencing: Strict`), `platform/argo-events`, and `platform/ci`: a JetStream EventBus, Forgejo's org
  webhook into an EventSource that checks a bearer secret, and a Sensor that starts the `pipeline` template.
- The golden path clones as `ci-bot`, reads an optional `.ci.yaml`, builds with Buildah under a narrow seccomp
  profile ([seccomp](seccomp-default.md)), and on the default branch pushes to zot, makes an SPDX SBOM with syft and
  signs and attests with cosign through OpenBao's `ci-signing`.
- Only the Sensor starts a run that publishes.
- A `Containerfile`'s cache mounts are carried between runs as one file in zot, written only by builds of the default
  branch, by steps that run none of the repository's commands.

## Alternatives considered

- **Woodpecker:** worked (it ran here first), but a smaller project; Argo's are CNCF graduated and widely used.
- **Tekton:** more CI built in, but less use and another set of CRDs.
- **Forgejo Actions:** GitHub Actions' model, but younger, and its runners start the jobs' containers themselves.
- **Image layers cached in zot, for slow builds:** on `vfs` each layer is a full copy (14 GB for one build), any change
  of the lock file starts from nothing, and the build step would need zot's credential.

## Consequences

- Each run gets its own volume; there is no artifact repository or layer cache.
- A signed image depends on the cache an earlier build left; deleting `cache/<repository>:latest` gives a clean build.
- A repository's image is published only under its own name.
- Forgejo shows the run as commit status `ci/pipeline`.

## What would change it

Pipelines that need artifacts across runs, which Argo supports with object storage.

## Sources

- [Woodpecker](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-21-woodpecker-design.md)
- [Argo CI](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-13-argo-ci-design.md)
- [A build cache](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-31-ci-build-cache-design.md)
