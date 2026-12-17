# Step 16 (portability, narrowed) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The staging guide with example files, the repository's name read from `config.json`, a DoT setting for the
nodes and Blocky, and the docs that promised more brought in line.

**Architecture:** Two new `config.json` fields (`image_source`, `network.dns_over_tls` with `network.dns_servers`)
reach charts as globals through the ApplicationSets' `valuesObject` (and `scripts/env-values`, which reads plain
`{{ .field }}` references) and reach the nodes through the metal flake's `config.json`. The staging examples live
under `docs/`, never `infra/`, and are tied to production by offline tests.

**Tech Stack:** Helm (wrapper charts, Renovate's `configEnableHelmTpl`), Kyverno `ImageValidatingPolicy`, NixOS
(systemd-resolved), Go tests (testify) in `test/offline`, mkdocs snippets.

**Spec:** `docs/superpowers/specs/2026-12-17-portability-design.md`

## Global Constraints

- Environment settings live only in `infra/<env>/cluster/config.json`; never name a global `domain` or `network`.
- ApplicationSets read the cluster generator with `missingkey=error`: every field they reference must be present in
  every environment's `config.json` (sandbox, testbed, production), and both ApplicationSets are restated in
  `system/argocd/values-dev.yaml` (`scripts/check-env-config` checks the restatement).
- Production's behaviour does not change: `image_source` `duongle-steven/homelab`, `dns_over_tls` `strict`, the same
  resolvers, the same rendered Kyverno policies and Renovate config (byte for byte, but the config's templated values).
- No example file under `infra/`.
- Commits end with the session's attribution lines; stage named paths only.

## Review Focus

1. A render of production that changes: compare `scripts/render-chart system/kyverno` and `platform/renovate` before
   and after (Task 2 pins it with an equality test against today's strings).
2. `dns_over_tls: off` or `opportunistic` without `dns_servers`: the nodes keep today's resolvers (DoT servers with
   TLS off still answer on 53 from outside, unless intercepted); the schema accepts it, the page says so.
3. A `dns_servers` with `strict`: refused by the schema (a list of plain resolvers under strict DoT never resolves).
4. A fork whose `image_source` owner differs from `seed_repository`'s: Renovate scopes to the seed's owner, Kyverno to
   the source's (Task 2's test renders both with different owners).
5. A unit added to `infra/production` without the staging example following: Task 4's test fails.

---

### Task 1: The DoT setting (nodes and Blocky)

**Files:**
- Modify: `infra/config.schema.json` (`network.dns_over_tls`: enum `strict|opportunistic|off`; `network.dns_servers`:
  array of strings, allowed only when `dns_over_tls` is not `strict`, by an `if/then`)
- Modify: `infra/{sandbox,testbed,production}/cluster/config.json` (`"dns_over_tls": "strict"`, explicit: Global
  Constraints)
- Modify: `infra/_modules/metal/flake/profiles/network.nix` (`DNSOverTLS`: `true` for strict, `"opportunistic"`,
  `false` for off; `dns` from `network.dns_servers` when set, else today's list; absent field means strict)
- Modify: `system/argocd/values.yaml` and `values-dev.yaml` (`global.dnsOverTls: '{{ .network.dns_over_tls }}'` in
  both ApplicationSets)
- Modify: `system/blocky/values.yaml` / its config template (with `global.dnsOverTls` other than `strict`: upstreams
  without `tcp-tls:` entries, `bootstrapDns` over `https://` (DoH on 443) to the same two providers)
- Test: `test/offline/metal_test.go`, `test/offline/blocky_test.go`, the schema test that already validates every
  `config.json`

- [ ] **Step 1: Write the failing tests**
  - `TestMetalDNSOverTLSModes`: evaluating the flake with the fixture's `network` plus each of
    `{"dns_over_tls":"strict"}`, `{"dns_over_tls":"opportunistic"}`, `{"dns_over_tls":"off","dns_servers":["10.0.0.1"]}`
    gives resolved's `DNSOverTLS` `true`, `"opportunistic"`, `false`, and the uplink's `dns` today's four servers,
    today's four, `["10.0.0.1"]`. Add `metalEvalWith(t, cluster string) map[string]metalNode` (uncached) beside
    `metalEval`; evaluate only the two attributes if a whole evaluation is slow.
  - `TestBlockyDNSOverTLS`: `scripts/render-chart system/blocky prod --set global.dnsOverTls=off` has no `tcp-tls:` in
    its upstreams or bootstrap and its bootstrap starts `https://`; the default render equals today's lists.
  - The schema refuses `{"dns_over_tls":"strict","dns_servers":["10.0.0.1"]}` and `"dns_over_tls":"plain"`.
- [ ] **Step 2: Run** `go -C test test ./offline -run 'TestMetalDNSOverTLS|TestBlockyDNSOverTLS|<schema test>'`;
  Expected: FAIL (unknown field, same lists).
- [ ] **Step 3: Implement** the files above; the `network.nix` comment says what opportunistic gives up (anyone who
  drops 853 downgrades it to plain DNS).
- [ ] **Step 4: Run** the same tests and `scripts/ci-check env-config docs`; Expected: PASS.
- [ ] **Step 5: Commit** `feat(nodes): a DoT mode for networks that block 853, Blocky following`

### Task 2: The repository's name from config.json

**Files:**
- Modify: `infra/config.schema.json` (`image_source`: required, pattern `^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
- Modify: the three `config.json` (`"image_source": "duongle-steven/homelab"`)
- Modify: both ApplicationSets in `system/argocd/values.yaml` and `values-dev.yaml` (`global.imageSource:
  '{{ .image_source }}'`)
- Modify: `system/kyverno/values.yaml` (`signedImages.images.*.image` becomes `name: homelab-lab` etc.) and
  `templates/signed-image-policies.yaml` (image `ghcr.io/<owner of imageSource>/<name>*`; subject
  `https://github.com/<imageSource>/.github/workflows/<workflow>@refs/heads/master`)
- Modify: `platform/renovate/values.yaml` (`configEnableHelmTpl: true`; `autodiscoverFilter` from the fourth `/`-field
  of `global.seedRepository`; `timezone` from `global.timezone`)
- Modify: `scripts/check-env-config` (refuses `duongle-steven` in charts' `values*.yaml`/`templates/` and `apps/*.yaml`
  except a line pinning an image by digest (`@sha256:`) or the `repository:` line under an image whose `tag`/`digest`
  is pinned beside it, and comments)
- Modify (untracked): `/home/nixos/homelab/CLAUDE.local.md`'s "One setting stays outside it: `platform/renovate/values.yaml`
  names the time zone": Renovate now reads `global.timezone`
- Test: `test/offline/supply_chain_test.go`, `test/offline/renovate_test.go`, `scripts/check-env-config`'s own test if
  it has one

- [ ] **Step 1: Write the failing tests**
  - `TestSignedImagesFollowImageSource`: rendering `system/kyverno` with `--set global.imageSource=fork/lab` gives each
    policy image `ghcr.io/fork/homelab-<name>*` and subject `https://github.com/fork/lab/.github/workflows/...`; the
    default render's policies equal today's strings (`ghcr.io/duongle-steven/homelab-lab*`,
    `https://github.com/duongle-steven/homelab/.github/workflows/lab-image.yaml@refs/heads/master`).
  - `TestRenovateScopeFromSeed`: with `--set global.seedRepository=https://github.com/other/homelab
    --set global.imageSource=fork/lab --set global.timezone=Europe/Paris`, the rendered `config.json` has
    `autodiscoverFilter ["other/*"]` and `timezone "Europe/Paris"`; the default render equals today's config.
  - `scripts/check-env-config` fails on a fixture chart with `subject: https://github.com/duongle-steven/x` and passes
    on today's tree.
- [ ] **Step 2: Run** them; Expected: FAIL.
- [ ] **Step 3: Implement**; Renovate's `{{ }}` inside its JSON config must not clash with Renovate's own `{{ }}`
  templates (today's config has none; keep it so, or escape).
- [ ] **Step 4: Run** the tests, `scripts/ci-check render env-config policy`; Expected: PASS, and
  `scripts/render-chart system/kyverno prod | diff` against the pre-change render empty.
- [ ] **Step 5: Commit** `feat(config): the images' source and Renovate's scope from config.json`

### Task 3: The staging guide and its examples

**Files:**
- Create: `docs/how-to/install/staging-example/cluster/config.json`, `.../metal/hosts.json` (RFC 5737 addresses,
  documentation MACs), `.../<unit>/terragrunt.hcl` for every directory in `infra/production` (production's file with
  `# staging:` comments marking what differs)
- Modify: `docs/how-to/install/staging.md` (the spec's "The staging guide": choices table, shared accounts with the
  tailnet and Renovate, machines (bare metal, Incus, libvirt), the example files by `--8<--`, "Never run" with file and
  test per item, what the offline tests prove; what a fork changes by hand: pinned digests, Renovate's App identity)
- Test: `test/offline/staging_example_test.go`

- [ ] **Step 1: Write the failing test** `TestStagingExample`: the example `config.json` validates against
  `infra/config.schema.json`, has no `release_proof`, its `domain` differs from production's and ends with its own
  `zone`; the example's unit directories equal `infra/production`'s (names only); `staging.md` includes every file
  under `staging-example/`.
- [ ] **Step 2: Run** it; Expected: FAIL (no directory).
- [ ] **Step 3: Write** the examples and the page.
- [ ] **Step 4: Run** it and `mkdocs build --strict`; Expected: PASS, no warning.
- [ ] **Step 5: Commit** `docs(staging): the choices, example files and what never ran`

### Task 4: Docs that promised step 16, the records, the roadmap

**Files:**
- Modify: `docs/tutorial/11-from-sandbox-to-real-nodes.md` (roles: a testbed or staging is optional, the proof rule
  without "step 16 makes it optional"; the features table's "Today" column becomes "required" with the reason in a
  sentence below: a staging is production on other hardware, a LAN-only cluster runs nowhere here; the LAN-only
  paragraph names `external-resources.md#alternatives` as what a fork changes by hand)
- Modify: `docs/how-to/install/production/external-resources.md` (first paragraph; the alternatives' "step 16 makes it
  a setting"), `prerequisites.md` ("is step 16's")
- Modify: `docs/reference/decisions/three-environments.md` (staging: own zone recommended; Incus weighed),
  a record `outward-features-required.md` (chosen, rejected: optional features, LAN-only; why; what would change it),
  the decisions index
- Modify: `docs/superpowers/specs/2026-12-16-docs-design.md` ("Step 16, recorded with its scope": one line pointing to
  the new spec), `CLAUDE.md` (roadmap 16 rewritten to the spec's scope, marked done), the DoT setting in
  `docs/how-to/operate/lan-dns.md`
- Test: `TestDecisionRecordsFormat`, a grep in the test that `step 16 makes` appears in no page

- [ ] **Step 1: Write the failing test** `TestNoPromiseOfStep16`: no file under `docs/` outside `docs/superpowers/`
  contains `step 16 makes`.
- [ ] **Step 2: Run** it; Expected: FAIL (chapter 11, external-resources).
- [ ] **Step 3: Edit** the pages, records and roadmap.
- [ ] **Step 4: Run** `scripts/ci-check all`; Expected: exit 0.
- [ ] **Step 5: Commit** `docs: the outward features stay required; step 16 done`

### Task 5: Proof

- [ ] `just dev --tests 'dns || policy'` from the main checkout (Blocky and Kyverno with the new globals in the
  sandbox), then `just dev-stop`.
- [ ] Final whole-branch review; PR; merge when green.
