# Step 16: portability, narrowed

Status: designed in chat 2026-12-17 with the user. It replaces the scope that `docs/superpowers/specs/2026-12-16-docs-design.md`
("Step 16, recorded with its scope") recorded. Decisions marked *(user)*.

## Why, and what changed

Step 16 was "someone else runs the repository by changing configuration": the outward features optional, a LAN-only
cluster, a staging that runs, the repository's name out of the files, and a setting for networks that block DNS over TLS.
Discussed again, most of it is code nobody here can run:

- **A staging is production on other hardware** *(user)*, as 12a-2 decided
  (`docs/superpowers/specs/2026-11-02-testbed-design.md`): its own domain, the same units, the same outward features.
  Nobody here has the hardware, so its path stays a guide, as 12a-2 left it, now with the choices it needs and example
  files to follow.
- **The outward features stay required** *(user)*. A staging needs them all, as production does. A LAN-only production
  (no public path, its own CA or another DNS01 provider) runs in no home here: the code would be proven only by renders
  and the sandbox, the trap the staging avoids. Both are dropped from step 16.
- **What still names this repository** and **the DoT setting** stay: both are small, and both are proven offline and in
  the sandbox.

So step 16 is: the staging guide and its example files, the repository's name read from configuration, a DoT setting,
and the docs that promised more.

## Goals

1. A reader with spare hardware can build a staging from the guide, knowing what each choice costs, which files to
   copy, what nobody has run and what to test the first time.
2. A fork that publishes its own images changes configuration, not policies or values, to have them signed, verified
   and found by Renovate.
3. A home whose network blocks TCP 853 can run the nodes, with strict DoT still the default.
4. No page says "step 16 makes it optional" any more.

## Non-goals

- `lab --env staging`, a staging deploy recipe, its CRD list, its state backend, its e2e suite: written by whoever has
  the hardware, from the guide.
- Optional Cloudflare, Tailscale, R2, B2 in `just infra deploy production`; a LAN-only cluster; another DNS01 provider.
- Incus for the testbed. Libvirt stays: three VMs on one machine, already measured; Incus fits several machines, which is
  a staging's case (below).

## Anti-goals

- Code that never ran presented as working. Anything written for a staging says it never ran, where it lives.
- Example files that the repository's own tooling picks up as a real environment (`infra/*/` is read by `lab`, the
  checks and Terragrunt).

## Approaches

**For a staging's domain**, both in the guide with their costs *(user: the guide states both)*:

| | `staging.<zone>` | A zone of its own |
|---|---|---|
| Costs | nothing | a second domain, a few USD a year |
| LAN apps | work: cert-manager issues `*.staging.<zone>` (the Gateway's certificate is `*.<baseDomain>`) | work |
| Public apps through the Tunnel | fail: the Free plan's edge certificate (Universal SSL) covers `<zone>` and `*.<zone>` only, so a browser gets no certificate at all and cannot continue (no warning to click through; `.dev` is HSTS-preloaded anyway). Advanced Certificate Manager (paid, monthly) covers it; otherwise the staging publishes no public app and proves no public path | work, on its own Universal SSL |
| Apart from production | no: the same zone's one Free rate-limit rule and WAF entry point, cookies on the parent domain, DNS tokens on the same zone | yes |

The guide recommends a zone of its own. Either way the Cloudflare and storage accounts can be production's, and the
guide warns what they share: R2's free tier and B2's daily caps are per account, and B2 here carries no payment method,
so a staging's mirror counts against production's caps (`403 transaction_cap_exceeded` stops production's mirror too).
Separate accounts avoid it. Two of production's things are whole-account and cannot be shared *(Claude's call)*:
the tailnet (`infra/_modules/tailscale` owns its policy, settings and split DNS, so a staging applying it on production's
tailnet would replace them: a staging gets a tailnet of its own) and Renovate (production-only, it opens the pull
requests; a staging runs none: it is proved by releases, not by its own updates).

**For a staging's machines:** bare metal, or VMs on one or more hypervisor hosts. The guide names Incus (LXD's community
fork: VMs and system containers behind one API, clustering across machines, an OpenTofu provider) as the option for VMs
over several machines (upstream's staging runs on Incus VMs it recreates often, created outside its repository; its
`infra/staging/metal` treats them as machines in `hosts.json`) and libvirt for one machine (the testbed's
`infra/_modules/testbed-vms`). Either way nixie installs them over PXE, as production.

**For the repository's name:**
1. Derive everything from `seed_repository`. Breaks the fork that runs this repository's published images unchanged
   (the cheapest fork): the signature's subject would then name the fork, whose workflows never signed them.
2. **A field for the images' source (chosen).** `config.json` gains `image_source`, the GitHub `owner/repo` whose
   workflows build and sign `homelab-*`. The workflows push `ghcr.io/<owner>/homelab-*` (`github.repository_owner`),
   so the images' names use its owner and the signature's subject the whole `owner/repo` *(Claude's call: the
   workflows and production's image names do not change; renaming them would repin every digest for no gain)*. A fork that keeps this repository's images leaves it; a fork that builds its own
   sets it to itself. Renovate's scope is the owner of `seed_repository`.
3. A global Helm value set by hand. Rejected: environment settings live only in `config.json` (`CLAUDE.md`'s rules).

**For the DoT setting:** a mode in `config.json` (chosen) against a whole resolver list. A list alone does not say
whether a blocked 853 should fall back; the mode does, and a list is only needed with it.

## Design

### The staging guide

`docs/how-to/install/staging.md` keeps 12a-2's frame (own hardware, production's units, `values-staging.yaml`,
`release_proof: staging`, never `values-local.yaml`), and gains:

- **Choices:** the domain table and its recommendation; the accounts it shares and what that costs; bare metal, Incus
  or libvirt for the machines.
- **Example files** under `docs/how-to/install/staging-example/` (never under `infra/`, the anti-goal), shown on the page
  by snippets: `cluster/config.json`, `metal/hosts.json` with documentation addresses, and each unit's `terragrunt.hcl`
  as production's with the differences marked. A reader copies the directory to `infra/staging/`.
- **Never run, and what the first run must add:** the list that is there today ("What you still write"), each with the
  file to change and the test that proves it: `lab`'s environments (`env.Load`), the CRD list (`Environments`), the
  state backend (`infra/root.hcl`), the deploy recipe, `scripts/mark-proof staging`, the suite (which specs need the
  sandbox's fixtures `smoke`, `dev-admin` and the local CA, and what replaces them).
- **What the offline tests already prove about the examples** (below), so the reader knows which parts are checked.

Offline tests (`test/offline`), run by `scripts/ci-check` like every offline test:
- the example `config.json` validates against `infra/config.schema.json`, and `release_proof` there is refused
  (a staging proves; it is proved by nothing);
- its domain is not production's, and its zone is the one it names (the recommended case);
- the example units name the same unit directories as `infra/production`, so a unit production gains reaches the
  example or fails the test (`tailscale` among them, with the page's note that it needs a tailnet of its own);
- the page includes every example file.

### The repository's name

- `infra/config.schema.json` gains `image_source` (`owner/repo`, required in every environment); each `config.json`
  sets `duongle-steven/homelab`.
- Argo CD passes `global.imageSource` and `global.repositoryOwner` (from `seed_repository`), through the ApplicationSets'
  `helm.valuesObject` and `scripts/env-values`, as it passes `global.baseDomain`.
- `system/kyverno`: the signature's subject and the image patterns come from `global.imageSource`;
  `platform/renovate`'s `autodiscoverFilter` from `global.repositoryOwner`. Values that cannot be templated (an image
  reference pinned by digest: `platform/secrets-rotation`, `platform/backstage`, `apps/paperless.yaml`) stay as they are:
  they are content, a fork that builds its own repins them, as Renovate or a person bumps any digest. The guide says so.
- `scripts/check-env-config` refuses `duongle-steven` in a chart or app file outside those pinned references and
  comments, so a new one cannot creep back.
- Not changed: Go module paths (code identity, not configuration), `mkdocs.yml`'s `repo_url`, the docs, the image
  workflows. Renovate's App identity (`platform/renovate/values.yaml`'s App, client and installation ids and
  `gitAuthor`) stays in values too *(Claude's call)*: a fork running Renovate makes its own GitHub App, as
  `docs/how-to/operate/renovate.md` says, and edits those lines; the guide lists them with the pinned digests as what
  a fork changes by hand, so Goal 2 covers the images' source and Renovate's scope, not the App.

### The DoT setting

- `config.json`'s `network` gains `dns_over_tls`: `strict` (today's behaviour; the field is required, since the ApplicationSets read it under `missingkey=error`), `opportunistic`
  (systemd-resolved's mode: TLS when port 853 answers, plain DNS otherwise) or `off`. With `opportunistic` or `off`, an
  optional `network.dns_servers` replaces the resolvers (a network that blocks 853 may also intercept 53 to outside
  resolvers, as this home's ISP modem does; then the router is the resolver).
- `infra/_modules/metal`'s `network.nix` reads both; the comment says what each mode gives up (opportunistic DoT is
  downgraded by anyone who drops 853).
- Blocky follows it *(Claude's call: goal 3 means the homelab works, not only that the nodes boot)*: Argo CD passes
  `global.dnsOverTls`, and with `opportunistic` or `off` `system/blocky` drops its DoT upstreams (`tcp-tls:...:853`)
  and resolves its bootstrap over DoH (443) instead; `strict` renders today's lists. Proven by an offline render test
  for each mode.
- Proven offline: the flake's evaluation for each mode (as `TestMetalFamilyEgress` evaluates `blocked_egress`), and the
  schema refusing another value. Production keeps `strict` and does not change.

### Docs that promised step 16

Chapter 11's features table and its LAN-only paragraph, `external-resources.md` (its first paragraph and the
alternatives' "step 16 makes it a setting"), and `prerequisites.md`'s "is step 16's": each says the features are
required and why (a staging is production on other hardware; a LAN-only cluster runs nowhere here), and names the
alternatives section as what a fork changes by hand. `CLAUDE.md`'s roadmap line 16 is rewritten to this scope, and the
docs spec's "Step 16" section points here.

### Decision records

- `three-environments`: a staging is production on other hardware with its own zone recommended; Incus weighed for the
  testbed and set aside (one machine, libvirt measured).
- A record for the outward features staying required (or a section of the public-path record): what a LAN-only cluster
  would need, and why it is not built.

## Left to the builder

- Field names' exact spelling, and whether `global.repositoryOwner` is computed by the ApplicationSet or `scripts/env-values` reads it the same way.
- The split of the work into pull requests (the docs alone, then the name, then DoT, is the natural order).
- The example units' exact shape, as long as the test ties them to production's unit list.
