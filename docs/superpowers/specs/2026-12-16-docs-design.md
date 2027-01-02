# The docs, reorganised and checked (step 18a-1)

## Why

The docs grew one page per step: 64 pages (about 5,800 lines) beside 80 specs. They drifted from the code, and nothing
caught it. `installation/sandbox.md` still tells the reader to sign in with a password and TOTP, two weeks after
passkeys replaced both. The layout is upstream's (Installation, Getting started, Concepts, How-to guides, Reference),
but the content no longer fits it:

- **How-to guides** has 31 pages, mostly one per component. Each mixes what the component is, why it was chosen,
  tables to look things up in, and steps to follow.
- **Concepts** has 5 pages, some of them upstream's.
- **Decision records** is upstream's 2022 list. The real decisions are in the specs, which the site does not publish
  (`exclude_docs`). A spec is a snapshot that a later step may have replaced.
- **No tutorial.** Nothing takes someone with basic Kubernetes knowledge through the homelab in an order they can
  follow.
- **Nothing for admins and editors** on using the tools day to day (Argo CD, Grafana, Kargo, Argo Workflows, zot,
  Kiali, Forgejo, Backstage). Several of these are new to most people.

The docs are also the stepping stone to the teaching app (18b). Its exercises grow from the tutorial's "check
yourself" sections, and its answers are explained from the decision records. So 18b can only be as good as these docs.

## Goals

- Every page is reviewed against the code and states what the code does today.
- The site is organised by what the reader needs at that moment, not by component. The model is Diátaxis
  (tutorial, how-to, explanation, reference), plus two sections set apart by audience (below).
- A tutorial: a guided tour of the homelab on the reader's own sandbox, in dependency order. Each chapter ends in a
  "check yourself" section.
- A "Use the tools" section for admins and editors, beside "Use the apps" for the household.
- Decision records for the current state, consolidated from the specs.
- The reference pages whose source is already structured are generated from the code, and CI fails when they are
  stale.
- Docs paths named in code stay valid, and moved pages keep their old URLs working.
- Someone else can run the tutorial: a fork's sandbox works on any x86_64 Linux with Docker (below).

## Non-goals

- **Reference pages for every chart's and app's values (helm-docs style).** That is step 18a-2, before 18b (below).
- **The teaching app (18b).** No LabSession and no grading here.
- **A Vietnamese translation.** The repository and its code are English. A translation, if any, comes with 18b.
- **Rewriting the specs.** They stay in `docs/superpowers/` as history, off the site. Decision records point to them.
- **Copying upstream tools' manuals.** A "Use the tools" page covers this homelab's use of the tool and links to the
  tool's own docs for depth.

## Anti-goals

- **The same fact written in two places.** Each section has one job and links to the others: Tutorial explains how
  the parts fit; Use the tools gives the clicks; How-to gives the multi-step operations; Explanation gives the why;
  Reference holds lookups and decisions. A page that repeats another's table or steps fails review.
- **A tutorial path that differs from the real bootstrap.** The tutorial runs `just dev` exactly as development does
  (approach A, below, was rejected for this).
- **The household's app choices or the real home's open weaknesses on a public page** (`CLAUDE.md`, "Open weaknesses
  stay private"). The Ideas line "for each app ... whether to keep it" is the household's decision: the public pages
  describe each app as part of a catalog, and say nothing about which ones run.

## Who can run the tutorial (decided)

*(user, 2026-12-16: option b)* Anyone who forks the repository, not only people who can push to this one.

**A fork's sandbox.**
- `just dev` force-pushes the commit to branch `sandbox` of the repository that `infra/sandbox/cluster/config.json`'s
  `seed_repository` names, and Argo CD syncs from it. A fork changes that one line. This keeps the rule that
  environment settings live only in `config.json`.
- The preflight (below) fails when `git remote get-url origin` does not match `seed_repository`, saying which line to
  change.
- What else names this repository is production's: the signed images' names and the Kyverno policy's subject. That is
  step 16's.

**Where it runs.** Measured facts, not hopes:

| Environment | Status | Notes |
|---|---|---|
| WSL2 on Windows | runs (the maintainer's workstation) | its own settings: memory in `.wslconfig`, mirrored networking, free space on `C:` |
| x86_64 Linux with Docker | runs (GitHub Actions' Ubuntu runner, every release candidate) | other distributions: expected to work, untested |
| macOS | only inside a Linux VM (OrbStack, Lima, UTM), untested | Docker Desktop directly cannot work: the tests dial the node's address on the Docker network, which macOS cannot reach, and Falco needs a Linux kernel |
| ARM (Apple Silicon, Raspberry Pi) | not supported | the repository's images, Nix and builds are x86_64 |
| A machine large enough for everything | runs | `just dev --full` or `just dev-fresh`; raise `HOMELAB_E2E_PROCS` |

The WSL-specific code on the sandbox path (the localhost proxy, no published ports, the registry caches' addressing)
is a workaround that also works on plain Linux. GitHub's runner proves it.

**Network.**
- The sandbox needs only outbound internet to pull images. CGNAT and double NAT affect production's remote access
  (step 13), never the sandbox.
- The sandbox resolves through the host. A network that intercepts DNS, like the maintainer's ISP modem, is fixed
  on the host: Requirements says how to check it.

**A Requirements page** (Install → sandbox) holds:
- the table above;
- Nix and Docker;
- the memory and disk the core needs, and what each group adds. These are measured, starting from
  `test/scopes.yaml`'s `memory`.

**A preflight in `just dev`** fails fast, with a message saying what to fix. It checks:
- an x86_64 CPU;
- Docker running, and the memory it may use;
- free disk;
- `172.28.0.0/16` free on Docker;
- outbound HTTPS and DNS;
- `origin` against `seed_repository`.

Today a missing piece fails late, with an unclear error.

## Approaches to the tutorial (decided)

- **A. Build it layer by layer from nothing** (bare k3s, then Argo CD by hand, then the mesh, ...). Rejected *(user,
  2026-12-16)*: it needs an install path per layer that the real bootstrap never uses, which would drift from the code.
  It is also most of what 18b's LabSessions will build anyway.
- **B. A guided tour on the reader's own sandbox**, in dependency order. Chosen *(user, 2026-12-16)*.
  - The reader runs `just dev` on their own machine. Nobody keeps a shared sandbox running.
  - Each chapter builds only what it needs, with `just dev --tests '<the chapter's label filter>'`: the core plus the
    groups its specs need, and that run is also the chapter's first check. The sandbox does not accumulate
    *(Claude's call, after the builder check)*: `just dev` removes the groups a run does not select, and every group
    at once overloads the 12 GB sandbox, so a chapter never relies on an earlier chapter's groups (the core chapters
    1 to 6 share the core). A plain `just dev` on an unchanged `master` builds nothing (it tests a change), so chapter
    0 uses `--tests`.
  - The reader runs `just dev-stop` when done.
  - Each "check yourself" has offline checks (no cluster: `scripts/render-chart`, `scripts/ci-check policy`, the
    offline tests) and sandbox checks (`kubectl`, a UI, the chapter's own specs through
    `just test e2e --env sandbox --focus ...`). A reader without the machine can still do the offline ones.

## Structure (decided)

Order *(user, 2026-12-16)*: the two "use" sections first, then the four for understanding and running the homelab.

```
Home
1. Use the apps      the household: sign in with a passkey, then each app
2. Use the tools     admins and editors: sign-in and each group's rights, then one page per tool
3. Tutorial          a tour on your own sandbox, one chapter per layer
4. How-to guides     operations: install, operate, extend, troubleshoot
5. Explanation       one page per area: what it does, why, trade-offs
6. Reference         decision records, generated reference, architecture, roadmap, releases, FAQ
```

### 1. Use the apps

This section exists today. It stays separate from the rest *(user, 2026-12-16)*: the household needs sign-in and
their apps, not 30 operations pages. It is reviewed like every other page.

### 2. Use the tools

**Pages:**
- One shared page: signing in through Kanidm, the groups (`homelab-admins`, `homelab-editors`, `homelab-users`), and
  one table of what each group may do in each tool. The table is written by hand *(Claude's call)*: generating it
  would parse nine tools' RBAC formats. Each row names the spec that proves it (the `sso` specs sign in as each
  group), so a change that breaks a row fails a spec, and the review of that pull request updates the row.
- One page per tool: Argo CD; Grafana (metrics, logs, traces); Kiali; Forgejo; zot; Argo Workflows; Kargo; Backstage;
  and OpenBao's admin role.

**Each tool page follows the same outline:**
1. What the tool is for here, where it is (`<host>.<domain>`), and how to sign in.
2. What each group may do.
3. Common tasks, step by step. For example:
   - Kargo: read Freight, promote to production, read why `verify` held one back.
   - Argo Workflows: follow a pipeline, read a build step's log.
   - zot: make an API key, `docker login`, pull and push.
   - Kiali: read the graph, find a call refused by an AuthorizationPolicy.
   - Grafana: find a pod's logs in Loki, open a trace from the Gateway.
4. When it breaks: the usual symptoms, linking to Troubleshoot.
5. A link to the tool's own docs for depth.

The steps are written as text. Screenshots are left out: they go stale with each bump and nothing would check them.

### 3. Tutorial: a tour of the homelab

**Chapters, in dependency order:**
- 0 Build your sandbox
- 1 The toolbox *(user, 2026-12-17)*: the dev shell, `just`, `lab`, `scripts/`, the basic checks, the offline and
  sandbox tests with their scope, and writing the docs: what every later chapter uses
- 2 GitOps: Argo CD, the ApplicationSets, the cluster Secret, app files
- 3 Network and mesh: Gateway API, Istio ambient, default deny, egress
- 4 Secrets: OpenBao, ESO, generated secrets
- 5 Identity: Kanidm, kaniop, OIDC clients, passkeys
- 6 Policy and security: Kyverno, Pod Security, Falco, supply chain
- 7 Observability: metrics, logs, traces, alerts
- 8 Storage and backups: CSI, Velero, restore, power cut
- 9 CI and delivery: Argo Workflows, signing, Kargo, Argo Rollouts, the blog
- 10 The apps
- 11 From sandbox to real nodes. This chapter is a read-through: the testbed needs libvirt and nixie through
  Hyper-V (WSL only today), and production needs hardware and real accounts. Its "check yourself" runs no cluster:
  "why" questions and offline commands (`scripts/env-values production`, rendering `infra/production`).

  It is written by **roles and features**, not by this homelab's own path *(user, 2026-12-16)*, so that step 16
  changes its marks without a rewrite:
  - **Roles:** where an environment runs. The sandbox (k3d) is required. The testbed (VMs) or a staging (its own
    hardware) is optional, and either can prove a release. Production is real hardware.
  - **Features:** what reaches outside, each with what it costs and what it gives. The public path (Cloudflare
    Tunnel), remote access (Tailscale), off-site backups (R2, B2) and alerts outside (Telegram).

  A LAN-only cluster on real hardware is real hardware with those features off. Where the code still requires a
  feature, the chapter says "required today; step 16 makes it optional".

**Each chapter's parts:**
1. What this layer does and what it needs from the layers before it.
2. Where it lives in the repository: the files to open, in the order to read them.
3. Seeing it run in the sandbox.
4. **Check yourself.** Two kinds of item:
   - "Why" questions, each with a collapsed answer (mkdocs-material's `??? question`) that links to the decision
     record.
   - Commands to run, each with its expected result: offline first, then on the sandbox. Sandbox commands only
     read *(Claude's call)*: what disturbs the sandbox (a restore, a power cut, a rotation) is shown by naming the
     existing `alone` spec and its log, so the snippet specs stay in the parallel main run.

   These items are what 18b's exercises grow from.
5. Links onward: Use the tools for the clicks, Explanation for the depth.

**A chapter's commands are proved by a test.** Every command in a "check yourself" lives in a snippet file under
`docs/tutorial/checks/`, included into the page with `pymdownx.snippets`. Proving them works as follows:
- An offline test runs the offline snippets.
- A Ginkgo spec runs the sandbox snippets. The spec is labelled with its chapter's scope, so `just dev` runs it when
  that chapter's code changes.

### 4. How-to guides

The 31 pages are split by what they hold:
- **Steps** stay here, grouped as Install (sandbox, testbed, staging, production), Operate (release, deploy, backup and
  restore, rotate, upgrade Kubernetes, power, nodes), Extend (add an app, add a component, onboard a user, write the
  docs) and Troubleshoot.
- **What a component is and why** moves to Explanation.
- **Tables to look things up in** move to Reference, generated where a generator exists.
- **Tool clicks** move to Use the tools.

### 5. Explanation

One page per area, matching the tutorial's chapters (GitOps, network and mesh, secrets, identity, policy and
security, observability, storage and backups, CI and delivery, nodes and power, testing). Each page covers what the
area does and how its parts fit, and links each choice to its decision record. The five pages in `concepts/` are
folded in.

### 6. Reference

**Decision records.**
- One record per decision that holds today, in one format: context, decision, alternatives considered, consequences,
  what would change it, and the specs it comes from.
- They replace upstream's `decision-records.md`. A decision a later step replaced gets one record, for the decision
  that holds now, and that record names what it replaced.
- They are consolidated from the 80 specs and the roadmap in `CLAUDE.md`.

**Generated reference.** Each page is written by a generator, and the basic check `docs-generated` (in
`scripts/ci-check`) fails when the checked-in page differs from a fresh run:

| Page | Source |
|---|---|
| Alerts: name, expression, `for`, severity, environment, what to do | our own `PrometheusRule`s and Loki's rules in the renders (not kube-prometheus-stack's defaults, which link their upstream runbooks) |
| The `lab` CLI | cobra's own doc generator |
| `just` recipes | `just --list` and `just --show`'s doc attributes |
| Secrets: where each lives, its readers, method, class, period | `cli/internal/rotate/catalog.yaml` |
| `config.json` | a new JSON schema, which `scripts/check-env-config` also validates every environment's file against |

Every rule of ours already carries a `summary` and a `description` (what it means, what to do first), which
Alertmanager's Telegram and ntfy messages show; the generator requires both *(corrected in delivery PR 3: the builder
check had read them as missing)*.

**Also kept:** Architecture (overview, networking's flow table), Kubernetes upgrades, Roadmap, Releases (the
changelog's place), FAQ, License, Contributing.

## Paths and links

- Moved pages keep their old URLs through redirects, using `mkdocs-redirects` (added to the dev shell, pinned).
- Code, `CLAUDE.md` and `test/scopes.yaml` name docs paths: today about ten Go files in `cli/` (in user-facing
  messages) and `catalog.yaml`. A new offline test fails on a `docs/...md` path in them that does not exist.
  - The specs are history. Their links are left as they are and the test skips them.
  - `CLAUDE.md`'s paths are updated in the same pull request that moves a page.
- Backstage's TechDocs builds from the same `mkdocs.yml` (`catalog-info.yaml`) inside its pod, which has only
  `mkdocs-techdocs-core` *(builder check)*: PR 1 adds `mkdocs-redirects`, pinned, to `backstage/Dockerfile` as well
  *(Claude's call)*. The sandbox builds that image itself, so `BackstageTechDocs` proves it there; production gets it
  with the next release's Backstage image, and until then its TechDocs fails to build on the plugin, which nobody
  but admins reads.

## Corrections known before the review

- `installation/sandbox.md`, the identity section:
  - The tests keep a software passkey in `identity-test-credentials`, which no browser can use.
  - To sign in by hand: `ENV=sandbox scripts/onboard-user --reset dev-admin`, then enrol your own passkey from the
    link. The tests re-enrol on their next run.
  - This is to be proved on the sandbox before it is written.
- `reference/architecture/decision-records.md` is replaced (above).
- Whatever the page-by-page review finds, each item checked against the code it describes.

## Delivery

Several pull requests, in this order, each one leaving the site building with `mkdocs build --strict`:
1. The skeleton: the new nav, redirects, the docs-path test, the known corrections, and the roadmap lines for 16
   and 18a-2. Pages move without rewriting.
2. The fork's sandbox: the preflight, the Requirements page, `seed_repository` checked against `origin`.
3. Reference: the generators and `docs-generated`, then the decision records.
4. Explanation and How-to: the split of the 31 pages.
5. Use the tools.
6. The tutorial, chapter by chapter, with its snippet tests. With its first part *(user, 2026-12-17)*: a generated
   reference of `scripts/` (each script's header comment, `lab docs generate`), `write-the-docs.md` covering the Use
   the tools outline and a tutorial chapter's snippets, and a how-to for adding a `lab` command.

Steps 3 to 6 each include the page-by-page review of the pages they touch.

## Step 16, recorded with its scope

Narrowed on 2026-12-17 by `docs/superpowers/specs/2026-12-17-portability-design.md`: the staging a guide, the outward
features required, the repository's name and the DoT setting in `config.json`. The scope first recorded here was:
- **The outward features become optional in `config.json`:** public path, tailnet, off-site backups, outside
  alerts. Today `just infra deploy production` requires Cloudflare, Tailscale, R2 and B2.
- **A LAN-only cluster** issues its certificates from its own CA, as the sandbox does, or through another DNS
  provider's DNS01.
- **A staging that runs:**
  - `lab --env staging`;
  - a deploy recipe;
  - its CRD list and state backend;
  - a suite that does not need the sandbox's fixtures (`docs/installation/staging.md`'s list).
- **What still names this repository:** image names, the signing policy's subject.
- **Each node resolving over strict DoT** stays the default for everyone. A network that blocks 853 gets a setting.

Order *(user, 2026-12-16)*: 18a-1 → 16 (chapter 11 becomes hands-on) → 18a-2 → 18b.

## Step 18a-2 (recorded, not built here)

Its design: `docs/superpowers/specs/2027-01-02-values-reference-design.md`.

Comment every chart's and app's values, generate a reference page per chart from them (helm-docs style), and add a
check that fails when the comments or pages are stale. It comes before 18b: 18b's exercises edit values, and each one
needs its explanation. The roadmap in `CLAUDE.md` gets this line in delivery step 1.

## Left to the builder

- The exact page names and the split of each how-to page.
- The generators' language. Prefer a `lab` subcommand where it reads repository data the CLI already parses (the
  catalog, the renders); otherwise a script.
- Which decision records to write. The rule: one per decision that a reader of the tutorial or explanation would ask
  "why?" about.
