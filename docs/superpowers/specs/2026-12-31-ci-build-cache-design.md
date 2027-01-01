# A build cache for the in-cluster CI

Status: approved in chat 2026-12-31 *(user)*. Decisions marked *(user)* or *(Claude's call)*.

## Why

The football club's site takes about 13 minutes in the golden path's step `build` (789 to 824 s; every other step at most
24 s). Each build compiles every library again, for a pull request and once more after its merge.

## Goals and limits

- A change to an app's own code builds in minutes; a changed library recompiles only itself and what uses it.
- The step that runs a repository's own commands still holds no credential.
- A pull request never writes what a signed build reads.
- Losing the cache costs time, never a build. Repositories that do not ask for it see no change.

Not here: caching base images, faster steps other than `build`, sharing a cache between repositories.

## Measured

The site's `Containerfile` in `quay.io/buildah/stable:v1.43.5` (chroot, `vfs`), limited to 2 GiB, two crates at a time, on
the workstation, with a change in the site's code. The nodes are slower: the same build takes them about 1.5 times as long.

| Build | Time | Disk |
|---|---|---|
| Today | 523 s | 3.9 GB |
| Layers cached in a registry, the libraries in a layer of their own | 410 s (743 s when empty) | 14 GB |
| Cargo's directories kept | 270 s (519 s when empty) | 3.9 GB and 1.9 GB of cache |
| The same, and the 14 test files as one program | 182 s (430 s when empty) | the same |
| The same, four crates at a time, limit 4 GiB | 134 s (289 s when empty) | the same |

The kept directories are 685 MB as one compressed file (22 s to pack, 8 s to unpack), and a build from a copy of it takes
the same 182 s. Four crates at a time peaked at 1314 MiB of anonymous memory, two at 1230 MiB.

## Approaches

- **Keep the build tool's own directories (chosen).** The `Containerfile` names them with
  `RUN --mount=type=cache,id=...`, the standard way, which Docker on a laptop understands too. The pipeline carries them
  between runs as one file. It works for Cargo, Go and npm alike.
- **Cache image layers in zot** (`--cache-from`, `--cache-to`), the first idea in
  [the CI's design](2026-11-13-argo-ci-design.md). Rejected on the numbers: `vfs` copies the whole image for every layer
  (14 GB), any change of `Cargo.lock` starts from nothing, and the build step would need zot's credential.
- **A volume per repository.** No copying, but `ReadWriteOnce` holds two runs back from each other, and a pull request's
  commands could write what a signed build then reads.
- **Only more CPU and memory.** Four crates at a time without a cache still compiles everything, on nodes that also run
  etcd and Ceph.

## Design

1. **Asking for it.** A repository opts in with `--mount=type=cache` in its `Containerfile`; there is no new key in
   `.ci.yaml`. The step `settings` looks for it, so other repositories do not run the cache steps at all.
2. **Fetch.** A new step before `build`, with zot's login and none of the repository's commands, downloads
   `cache/<repository>:latest` onto the run's volume. A missing or unreadable cache is a warning, and the build starts
   empty.
3. **Build.** Unpacks the file where Buildah keeps cache mounts, builds, and, only in a run that publishes, packs the
   directories again. It still holds no credential.
4. **Save.** A new last step, after `publish`, pushes the file to zot. Only a push to the default branch has it, under the
   same condition as `push` and `sign`. Its failure does not fail the run: the image is already signed and tagged. Both
   cache steps end after 10 minutes, since a step that hangs is not one that failed.
5. **Size.** Over 4 GiB unpacked or 1 GiB compressed, the run saves an empty cache instead, so the next build starts
   clean: Cargo never deletes what it no longer uses. Each save replaces the last one, which zot's own collection frees
   an hour or so later. zot's volume stays 10Gi, enough for the one repository that asks for a cache now: a third or
   fourth needs it larger first (its StatefulSet's claim, so by hand). The run's volume grows from 4Gi to 6Gi (the file
   stays compressed on it), and it is deleted with the run as today.
   Since 2027-01-01 Buildah's directories are on an `emptyDir` at `/var/tmp`: in the container's own layer, where v0.17.0
   had them, Falco raised `FalcoCriticalEvent` at every build of the site (670 events in two runs, all of them build
   scripts of crates in its `Cargo.lock`). Not a Falco exception, which would have to accept any program in that container.
6. **The site.** Its `Containerfile` mounts Cargo's registry and `target`, and its 14 test files become one program
   (`tests/site/`), so they are linked once. All 151 tests stay.
7. **Two crates at a time stay for now** *(Claude's call)*. With a warm cache four save about 45 s and would take every core
   of two of the three nodes. Decided again on production's own numbers.

## What it changes for trust

The signed image is then built from files an earlier build of the default branch made. Whoever can push there can already
change the image, so nobody gains a right; but a bad library's leftovers could outlive its removal. So deleting the tag
`cache/<repository>:latest` gives a clean build (once no run holds the old one), and the guide makes it a step after a suspected
compromise. Kargo never watches `cache/`, and zot's rules stay: only user `ci` and admins write.

## Proof

- Offline: the template's render (no credential in `build`, `save` only when publishing, its failure tolerated), and the
  scripts: a repository without cache mounts saves nothing, a broken or oversized cache starts the next build empty.
- Sandbox, spec `CI`: a second build on the default branch finds what the first one kept; a pull request reads it and its
  own change is not there afterwards; the build works under the CI's seccomp profile.
- Production, after the release: the site's step `build` before and after, in `docs/reference/measurements.md`.

## Order

The homelab first (a pull request, then a release), then the site. The site's cache mounts are harmless on the old
pipeline: they start empty and the build is as slow as today. Its single test program helps at once, so that part can go
first.
