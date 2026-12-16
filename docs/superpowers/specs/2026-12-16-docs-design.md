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

## Approaches to the tutorial (decided)

- **A. Build it layer by layer from nothing** (bare k3s, then Argo CD by hand, then the mesh, ...). Rejected *(user,
  2026-12-16)*: it needs an install path per layer that the real bootstrap never uses, which would drift from the code.
  It is also most of what 18b's LabSessions will build anyway.
- **B. A guided tour on the reader's own sandbox**, in dependency order. Chosen *(user, 2026-12-16)*.
  - The reader runs `just dev` on their own machine. Nobody keeps a shared sandbox running.
  - Chapters on the core (Argo CD, mesh, OpenBao, Kanidm, Kyverno) need only the core. Later chapters add their
    group (`just dev --apps paperless`, `just dev --tests ci`), so the sandbox grows chapter by chapter.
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
  one table of what each group may do in each tool. The table is read from the RBAC in code, like
  `installation/sandbox.md`'s table today.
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
- 1 GitOps: Argo CD, the ApplicationSets, the cluster Secret, app files
- 2 Network and mesh: Gateway API, Istio ambient, default deny, egress
- 3 Secrets: OpenBao, ESO, generated secrets
- 4 Identity: Kanidm, kaniop, OIDC clients, passkeys
- 5 Policy and security: Kyverno, Pod Security, Falco, supply chain
- 6 Observability: metrics, logs, traces, alerts
- 7 Storage and backups: CSI, Velero, restore, power cut
- 8 CI and delivery: Argo Workflows, signing, Kargo, Argo Rollouts, the blog
- 9 The apps
- 10 From sandbox to real nodes: the testbed and production. This chapter is a read-through, since it needs hardware.

**Each chapter's parts:**
1. What this layer does and what it needs from the layers before it.
2. Where it lives in the repository: the files to open, in the order to read them.
3. Seeing it run in the sandbox.
4. **Check yourself.** Two kinds of item:
   - "Why" questions, each with a collapsed answer (mkdocs-material's `??? question`) that links to the decision
     record.
   - Commands to run, each with its expected result: offline first, then on the sandbox.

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
| Alerts: name, expression, `for`, severity, environment, what to do | the `PrometheusRule`s and Loki's rules in the renders |
| The `lab` CLI | cobra's own doc generator |
| `just` recipes | `just --list` and `just --show`'s doc attributes |
| Secrets: where each lives, its readers, method, class, period | `cli/internal/rotate/catalog.yaml` |
| `config.json` | a new JSON schema, which `scripts/check-env-config` also validates every environment's file against |

**Also kept:** Architecture (overview, networking's flow table), Kubernetes upgrades, Roadmap, Releases (the
changelog's place), FAQ, License, Contributing.

## Paths and links

- Moved pages keep their old URLs through redirects, using `mkdocs-redirects` (added to the dev shell, pinned).
- Code, `CLAUDE.md` and `test/scopes.yaml` name docs paths: today about ten Go files in `cli/` (in user-facing
  messages) and `catalog.yaml`. A new offline test fails on a `docs/...md` path in them that does not exist.
  - The specs are history. Their links are left as they are and the test skips them.
  - `CLAUDE.md`'s paths are updated in the same pull request that moves a page.
- Backstage's TechDocs builds from the same `mkdocs.yml` (`catalog-info.yaml`), so the new nav must also build there.
  The Backstage spec's check, which renders TechDocs, covers it.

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
1. The skeleton: the new nav, redirects, the docs-path test, and the known corrections. Pages move without rewriting.
2. Reference: the generators and `docs-generated`, then the decision records.
3. Explanation and How-to: the split of the 31 pages.
4. Use the tools.
5. The tutorial, chapter by chapter, with its snippet tests.

Steps 2 to 5 each include the page-by-page review of the pages they touch.

## Step 18a-2 (recorded, not built here)

Comment every chart's and app's values, generate a reference page per chart from them (helm-docs style), and add a
check that fails when the comments or pages are stale. It comes before 18b: 18b's exercises edit values, and each one
needs its explanation. The roadmap in `CLAUDE.md` gets this line in delivery step 1.

## Left to the builder

- The exact page names and the split of each how-to page.
- The generators' language. Prefer a `lab` subcommand where it reads repository data the CLI already parses (the
  catalog, the renders); otherwise a script.
- Which decision records to write. The rule: one per decision that a reader of the tutorial or explanation would ask
  "why?" about.
