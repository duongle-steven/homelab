# Requirements

What a machine needs to run the sandbox. `just dev` checks most of it first (`scripts/sandbox-preflight`) and stops
with what to change. The testbed and production have their own pages.

## Where it runs

| Environment | Status | Notes |
|---|---|---|
| WSL 2 on Windows | runs (the maintainer's workstation) | set Docker's memory with `memory=` in `.wslconfig`, mirrored or NAT networking, keep 30 GB free on `C:` |
| x86_64 Linux with Docker | runs (GitHub Actions' Ubuntu runner, every release candidate) | other distributions are expected to work, untested |
| macOS | only inside a Linux VM (OrbStack, Lima, UTM), untested | Docker Desktop directly cannot work: the tests dial the node's address on the Docker network, which macOS cannot reach, and Falco needs a Linux kernel |
| ARM (Apple Silicon, Raspberry Pi) | not supported | the repository's images, Nix and builds are x86_64 |
| A machine large enough for everything | runs | `just dev --full` or `just dev-fresh`; raise `HOMELAB_E2E_PROCS` to run the specs over more processes |

## Software

- Nix with flakes: the [development shell](../../explanation/development-shell.md) brings every other tool.
- Docker.

## Memory and disk

- **Memory:** Docker may use at least **8 GiB**. The core alone (Argo CD, the mesh, OpenBao, Kanidm, Kyverno and
  their neighbours) takes about 6 GiB on the node, page cache included. Below **12 GiB**, run a few groups at a time:
  `just dev --tests '<label filter>'` deploys only what those specs need. Each group's estimate is `memory` in
  [`test/scopes.yaml`](https://github.com/duongle-steven/homelab/blob/master/test/scopes.yaml), and `just dev`
  warns when a selection goes past the budget.
- **Disk:** **30 GiB** free where Docker keeps its data. On the workstation (2026-12-16) the sandbox's volumes, the
  image caches included, took 10.5 GB, and Docker's images and build cache 20 GB more, about half of it unused.

## Network

- Outbound HTTPS only: the sandbox pulls its images from the internet. Nothing reaches in, so CGNAT or a double NAT
  does not matter here.
- DNS comes from the host. If your network intercepts or breaks DNS (some ISP modems do), fix the host's resolver,
  for example with DNS over HTTPS. Check with `getent hosts ghcr.io` and `dig +short ghcr.io`.
- The sandbox's Docker network is `172.28.0.0/16`: no other Docker network may hold it.
- Ports `80`, `443` and `22` free on `127.0.0.1` for the localhost proxy (the browser and SSH).

## What the preflight says

| Message | What to do |
|---|---|
| this CPU is … | use an x86_64 machine or VM |
| Docker does not answer | install Docker and start it |
| Docker may use N GiB of memory | give Docker more memory (on WSL: `memory=` in `.wslconfig`, then `wsl --shutdown`) |
| N GiB free under … | free disk space (`docker system prune` removes unused images and build cache) |
| Docker network … holds 172.28.0.0/16 | remove that network (`docker network rm <name>`) |
| origin is … but seed_repository is … | set `seed_repository` in `infra/sandbox/cluster/config.json` to your fork and commit it ([sandbox](sandbox.md#from-a-fork)) |
| DNS cannot resolve ghcr.io | fix the host's resolver |
| no HTTPS to ghcr.io | check the host's internet access and proxy |
