# 12b-3b: the first production deploys, at the test level

The homelab is deployed to its three HP EliteDesk nodes for the first time. The level is "test" *(user, 2026-11-29)*:
no real data, and anything may be wiped and reinstalled. The goal is to measure, and to fix what only the hardware,
the real accounts and the internet can show. Early use follows only once the exit criteria below hold.

## Why

Everything above the nodes has run only in the sandbox (one node, k3d) or the testbed (VMs, layers 1–2).
CLAUDE.md's "Before the first production deploy" lists dozens of paths that were only rendered or planned: Ceph on
real disks, the mesh across three nodes, OpenBao's first start, the public path through Cloudflare, Argo CD's switch to
Forgejo, backups to R2 and the B2 mirror, the power cut with data, Kyverno Enforce on production's own pods. This step
turns each one into a fact, or into a finding with a fix.

The user did not set criteria for "done" in advance and wants the results to decide what comes next *(user,
2026-12-05)*. The exit criteria below are Claude's proposal, which the user accepted as a starting point. They may
change once results come in.

## State on 2026-12-05

- `homelab-1..3` are Ready. They run k3s `v1.37.1` from 12b-1 and G12's reinstall; the deploy's metal unit rolls them
  to nixpkgs' `v1.37.2`. Nothing else runs: only the default namespaces exist.
- 12b-2 (the platform through Argo CD) never ran on production, so this step covers it too.
- `just infra deploy production` accepts only `origin/master` whose `checks` and pull-request `sandbox` passed. `master`
  is far behind `dev`, so the step starts with a release.
- The workstation holds `~/.config/homelab/state.env` and `b2.env`. `tailscale.env`, a Cloudflare login, Renovate's
  GitHub App key and the weather's city are still to be given.

## Goals: the exit criteria (Claude's proposal, accepted as a starting point)

1. Every Application is Synced and Healthy. Kyverno is in Enforce, and no pod is refused without a recorded fix or
   exception.
2. `just test e2e --env production` passes. So does `--labels hardware-proof`'s `ProductionPowerCut` with data: the
   user cuts the power by hand.
3. The public path works: `www.`, `draw.` and `ntfy.` answer from the internet through Cloudflare, and no admin host
   does. The weekly public scan runs once and its log has been read.
4. One full backup cycle: R2's daily copy, the B2 mirror, and one app restored with `lab backup restore`.
5. 24 hours settled: no k3s restart or etcd leader change, and no alert outside the accepted ones. Recorded: each
   node's memory and CPU, etcd's fsync p99 on `homelab-1`'s disk, Falco's load and dropped events, and istio-cni's
   per-pod add time and meshed pods per node.
6. Every item of CLAUDE.md's "Before the first production deploy" ends **proven** (the list item is shortened or
   removed) or as a **finding** with its own fix or step.

## Non-goals

- Real data.
- 12b-3c's preflight gate (passkeys checked by API, BIOS acknowledgement, zot OIDC). That gate comes before real
  production.
- Right-sizing with KRR. It needs weeks of early use.
- The UPS, the NAS and G5's router.

## Anti-goals

- A fix applied by hand that never reaches git. Every change goes through a pull request and a release; the only
  manual steps are the documented ones (the city, Telegram's bot, Tailscale's login link, the power cut).
- Lowering the stage from `all` to `platform`. `resolve-stage.sh` refuses it, because it would delete every app and
  its volumes.
- Real data before the exit criteria hold.

## Decisions on the builder check *(user, 2026-12-05, Claude's proposals accepted)*

- **Backups are enabled for the test level.** `lab backup enable` runs after phase 1, so R2's daily copy, the B2
  mirror and a restore can be measured (criterion 4). Before early use: `lab backup disable`, then clear R2's
  repository of the test copies. Otherwise a later fresh install's `lab backup restore` could pick a test copy. B2's
  locked versions age out on their own (14-day lock, about 45-day lifecycle).
- **`release_proof: "testbed"`.** The first release runs `just testbed` on its commit; its k3s bump and node flake
  change the gated paths. Later fix releases reuse that proof while their gated paths match a proven commit
  (`lab infra forgejo verify`). One that changes them runs the testbed again. `--skip-proof=<reason>` is used only
  with a stated reason (the testbed cannot prove the path), never to save time.
- **The second release is part of this step.** After the first release builds lab's and Backstage's images from
  `master`, one PR:
  - pins both digests (Backstage leaves production's exclusions, and the rotation CronJob stops being suspended);
  - switches `verify-lab-image`, `verify-backstage-image` and `verify-ci-images` to `Deny` with
    `failurePolicy: Fail`, after `cosign verify` and a clean policy report.

  A second release then carries it.
- **Renovate runs during the test level, throttled.** The first release adds `prConcurrentLimit: 3` and
  `prHourlyLimit: 1` to `renovate.json5`. Each Renovate PR is labelled `sandbox` and runs a GitHub Actions sandbox,
  and GitHub disabled this fork's workflows once before.
- **Reinstalls are rationed (Claude's call).** A full reinstall requests the wildcard certificate again, and Let's
  Encrypt allows five duplicates a week. Use at most three reinstalls a week; past that, point cert-manager at Let's
  Encrypt's staging issuer for the test level.

## Approaches

- **A. In stages** — chosen *(user, 2026-12-05)*. Release first, then `platform`, which is 12b-2's content. Measure
  and cut the power with data. Then `all`: the apps and the public path. Measure, then fix. Each failure belongs to
  one layer, and the stage label `homelab/stage` (`HOMELAB_PRODUCTION_STAGE`) already exists for this.
- **B. Everything at once** (`all` from the start). Faster, but a failure mixes the platform and the apps, and the
  first power cut would carry the whole cluster.
- **C. The platform only**, with the apps as later steps. Rejected: the public path and Forgejo are this step's own
  goals.

## Design

### Phase 0: the release and the prerequisites

- **The release.** A `dev` → `master` pull request runs the whole suite in a fresh GitHub Actions sandbox
  (`sandbox-release`, `--full --apps all`), and `protect-master-sandbox` requires it. Before the merge, as CLAUDE.md
  requires: if production ever ran from the seed before `system/crds` or native nftables, run `just infra deploy
  production --force` from that commit. Production runs nothing today, so the plain deploy applies both.
- **The user provides:**
  - `~/.config/homelab/tailscale.env`, the OAuth client (`docs/installation/production/external-resources.md`);
  - `cf auth login`, with Account API Tokens enabled;
  - `HOMELAB_GITHUB_APP_KEY`, Renovate's key, on the first deploy;
  - `HOMELAB_WEATHER_LOCATION`, the city, on the first deploy;
  - the Telegram bot and chat id, written to OpenBao after the platform is up (`docs/how-to-guides/alerts.md`).
- **Irreversible or external effects**, which the user confirms before the first apply:
  - Cloudflare: DNS records, the Tunnel, the rulesets and the apex redirect;
  - R2 and B2: buckets, and the B2 lock (compliance mode, 14 days: a version cannot be deleted for 14 days);
  - Tailscale: the policy file and DNS;
  - Forgejo: `ops/homelab` gets the commit;
  - Cloudflare's public DNS will answer for `www.`, `draw.` and `ntfy.`.

### Phase 1: `platform`

- `HOMELAB_PRODUCTION_STAGE=platform just infra deploy production`. It verifies, applies `infra/production` (the
  metal unit rolls the nodes first), syncs Forgejo's org `ops`, pushes, and bootstraps again. Argo CD switches from
  the seed to `ops/homelab` here.
- Watch until every Application is Synced and Healthy. Each refused pod (Kyverno's `FailedCreate`), crash or stuck
  sync becomes a finding (below).
- Then `just test e2e --env production`, and the measurements of criterion 5 for this layer.
- Then the power cut with data: write data to OpenBao and Forgejo, then cut the nodes and the router together.
  `ProductionPowerCut` checks the recovery, along with Ceph's health and istio-cni's add times. The user is at home to
  cut and restore the power.

### Phase 2: `all`

- `HOMELAB_PRODUCTION_STAGE=all just infra deploy production`.
- **Public path:**
  - check `www.` ("coming soon"), `draw.` and `ntfy.` from outside the LAN (a phone off Wi-Fi);
  - check that an admin host does not resolve publicly;
  - read the first public scan.
- **Tailscale:** the router logs in through the link in its log, and the user approves the device.
- **Backups:** the daily R2 backup and the B2 mirror run once; one app is restored.
- **24 hours settled**, then the full measurement record.

### Findings and fixes

- Each finding is written down when found, with what was seen.
- It is fixed in a pull request into `dev` that follows the usual rules: scope checked, sandbox, and a release before
  it reaches production. A finding that waits gets a row in `docs/superpowers/deferred-minors.md` naming its step.
- Because the phase is wipe-able, a reinstall (`docs/installation/production/deployment.md`, "Reinstalling every
  node") is an acceptable fix when state goes bad.
- The step's record is `docs/installation/production/first-deploy.md`: phases, timings, measurements, findings and
  their PRs. CLAUDE.md's "Before the first production deploy" is updated at the end (criterion 6).

## Left to the builder

- The order of checks inside a phase, and how long to wait for the first syncs.
- The data written before the power cut, as long as `ProductionPowerCut` checks it.
- Which app the restore test uses (Claude's call: ntfy, small and `daily`).
- The record's exact layout.
