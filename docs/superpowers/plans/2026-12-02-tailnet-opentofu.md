# The tailnet through OpenTofu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Production's tailnet policy, settings and DNS come from an OpenTofu unit, and the router logs in once through its link as a tagged device, with no auth key anywhere.

**Architecture:** A module `infra/_modules/tailscale` (provider `tailscale/tailscale` 0.30.0) applied as `infra/production/tailscale`, reading `config.json`; its OAuth client comes from `~/.config/homelab/tailscale.env` through `.envrc`, and the unit refuses to plan or apply without it. `apps/tailscale.yaml` drops its auth key and advertises `tag:homelab-router`. Proof: `tofu test` on a mocked provider, an offline render test, and a production e2e spec.

**Tech Stack:** OpenTofu + Terragrunt, Tailscale provider, app-template values, Go offline tests (testify), Ginkgo e2e.

**Spec:** `docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md`

## Global Constraints

- Provider `tailscale/tailscale` pinned `0.30.0` exactly.
- No email, user name or `@` in the policy or anywhere in git.
- Addresses and the domain only from `infra/production/cluster/config.json` (`domain`, `service_vips.gateway`, `service_vips.dns`); the Mullvad fallback `194.242.2.4` is a module variable default.
- The OAuth client: `TAILSCALE_OAUTH_CLIENT_ID`, `TAILSCALE_OAUTH_CLIENT_SECRET`; never in state, logs or the cluster; scopes policy file, DNS, tailnet settings only.
- Tag `tag:homelab-router`; routes the Gateway's and Blocky's VIPs as `/32`.
- Production only: no sandbox or testbed unit.
- Stage files by name; commits end with the session's attribution lines.

## Review Focus

1. A fresh tailnet already holds Tailscale's default policy: the first apply must replace it (`overwrite_existing_content = true`), not fail asking for an import. Task 1's `tofu test` asserts it.
2. The OAuth client missing or half-set (only the id): plan/apply stop with a message naming `~/.config/homelab/tailscale.env`, printing no value. Task 1's hook, checked by hand with each variable unset.
3. An empty or malformed VIP or domain input renders a policy granting `/32` of nothing or a split DNS for `""`: variable validations refuse it. Task 1's `tofu test` with `expect_failures`.
4. The router pod with no node key (fresh install, or Secret `tailscale` deleted) must wait for the link, not crash-loop past it: the boot timeout. Task 2's render test asserts the variables.
5. The policy must let a member reach nothing but the two VIPs' ports and their own devices: no `*` destination, no `autogroup:member` to `autogroup:member`. Task 1's `tofu test` parses the rendered policy.

---

### Task 1: The unit

**Files:**
- Create: `infra/_modules/tailscale/{versions.tf,variables.tf,main.tf}`, `infra/_modules/tailscale/tests/tailnet.tftest.hcl`, `infra/production/tailscale/terragrunt.hcl`
- Modify: `.envrc` (load `~/.config/homelab/tailscale.env` when present)
- Test: `test/offline/tailscale_test.go`

**Interfaces:**
- Produces: variables `domain` (string), `gateway_vip` (string), `dns_vip` (string), `fallback_nameserver` (string, default `"194.242.2.4"`); resources `tailscale_acl.policy`, `tailscale_tailnet_settings.tailnet`, `tailscale_dns_configuration.dns`; tag `tag:homelab-router` (Task 2 advertises it).

- [ ] **Step 1: Failing tests.** `tests/tailnet.tftest.hcl` (`mock_provider "tailscale" {}`, variables `domain = "example.org"`, `gateway_vip = "10.0.0.2"`, `dns_vip = "10.0.0.4"`), `command = plan`, asserting on `jsondecode(tailscale_acl.policy.acl)` (render plain JSON, which is HuJSON):
  - `tagOwners["tag:homelab-router"] == ["autogroup:admin"]`;
  - `autoApprovers.routes` has exactly keys `10.0.0.2/32` and `10.0.0.4/32`, each `["tag:homelab-router"]`;
  - `grants` is exactly: `autogroup:member` → `10.0.0.2/32` with `ip = ["tcp:80","tcp:443"]`; `autogroup:member` → `10.0.0.4/32` with `["udp:53","tcp:53"]`; `autogroup:member` → `autogroup:self` with `["*"]`;
  - no `ssh` key; `strcontains(tailscale_acl.policy.acl, "@") == false`; `overwrite_existing_content == true`;
  - settings: `devices_approval_on`, `users_approval_on`, `acls_externally_managed_on`, `devices_auto_updates_on` true, `https_enabled` false;
  - DNS: `magic_dns` and `override_local_dns` true; `nameservers[*].address == ["10.0.0.4","194.242.2.4"]`; one `split_dns` with `domain = "example.org"` and nameserver `10.0.0.4`.
  - A second `run` with `gateway_vip = ""` and `expect_failures = [var.gateway_vip]`; a third with `domain = ""` and `expect_failures = [var.domain]`.

  `TestTailnetPolicy` in `test/offline/tailscale_test.go` copies the module to a temp dir and runs `tofu init` then `tofu test`, as `TestCloudflareEdgeRules` does (factor a shared helper `tofuTest(t, module)` out of it).
- [ ] **Step 2: Run, watch it fail.** `direnv exec . go -C test test ./offline -count=1 -run 'TestTailnetPolicy'`. Expected: FAIL (the module does not exist).
- [ ] **Step 3: Implement the module.** `versions.tf` (`required_version >= 1.13`, provider pinned; `provider "tailscale" {}` with a comment that the OAuth client comes from the environment). Variables validated with `cidrhost("${v}/32", 0) == v` for the VIPs and a non-empty `domain`. The policy built with `jsonencode`, with the policy's own `tests` if Tailscale accepts a non-person source (else none; ledger it). `tailscale_tailnet_settings`: also `users_role_allowed_to_join_external_tailnet` at the most restrictive value the docs list. Comments in the cloudflare module's voice, citing the spec.
- [ ] **Step 4: Run, watch it pass.** Same command. Expected: PASS. Then `TestCloudflareEdgeRules` still passes with the shared helper.
- [ ] **Step 5: The unit and the credential.** `infra/production/tailscale/terragrunt.hcl` includes root, sources the module, inputs from `config.json` (`domain`, `service_vips.gateway`, `service_vips.dns`), and a `before_hook` on `plan`, `apply`, `destroy`, `import`, `refresh` that exits 1 with `TAILSCALE_OAUTH_CLIENT_ID and TAILSCALE_OAUTH_CLIENT_SECRET are not set: see docs/installation/production/external-resources.md (~/.config/homelab/tailscale.env)` when either is empty, printing neither. `.envrc`: `source_env_if_exists ~/.config/homelab/tailscale.env` with a comment. Check: `direnv exec . just infra check` exits 0; `cd infra/production/tailscale && env -u TAILSCALE_OAUTH_CLIENT_SECRET TAILSCALE_OAUTH_CLIENT_ID=x terragrunt plan` stops at the hook with that message before any state access (Review Focus 2; it may first need the state passphrase and `cf` login from root.hcl: if those fail first, ledger that the hook is checked by `terragrunt render`/reading and run it on the first deploy).
- [ ] **Step 6: Commit** `feat(tailscale): the tailnet's policy, settings and DNS through OpenTofu`.

### Task 2: The router logs in by its link

**Files:**
- Modify: `apps/tailscale.yaml`
- Test: `test/offline/tailscale_test.go` (`TestTailscaleRouterNoKey`), Create: `test/e2e/tailnet_test.go`

**Interfaces:**
- Consumes: `tag:homelab-router` from Task 1.
- Produces: Ginkgo spec `TailnetRouter`, `Label("production")`.

- [ ] **Step 1: Failing render test.** `TestTailscaleRouterNoKey` renders `apps/tailscale.yaml` for production (`render.Yq`, as `blocky_test.go` does) and asserts: no `ExternalSecret`; the container env has no `TS_AUTHKEY`; `TS_AUTH_ONCE == "true"`; `TS_EXTRA_ARGS` contains `--advertise-tags=tag:homelab-router`; `TS_BOOT_TIMEOUT == "24h"` (or containerboot's equivalent; check its source for v1.102.5); `TS_ROUTES` unchanged (`TestBlockyLANHosts`' route check still passes).
- [ ] **Step 2: Run, watch it fail.** `direnv exec . go -C test test ./offline -count=1 -run 'TestTailscaleRouterNoKey|TestBlocky'`. Expected: FAIL on the new test only.
- [ ] **Step 3: Implement.** In `apps/tailscale.yaml`: remove `TS_AUTHKEY` and `externalSecrets.auth`; add the three variables with a comment (the admin opens the link printed in the log once; the tag makes a device whose key does not expire and whose routes the policy approves; spec path). Keep the RBAC (it still writes Secret `tailscale`).
- [ ] **Step 4: Run, watch it pass** (same command). Then `direnv exec . scripts/ci-check policy` and `scripts/check-secret-stores` exit 0.
- [ ] **Step 5: The e2e spec.** `TailnetRouter`, `Label("production")`, one `It` with a `SpecTimeout(2*time.Minute)`: `kube.Kubectl(ctx, "tailscale", "exec", "deploy/tailscale", "--", "tailscale", "status", "--json")`, decode `Self.Tags` and `Self.PrimaryRoutes`; expect tags to contain `tag:homelab-router` and primary routes to equal the `/32` of `service_vips.gateway` and `service_vips.dns` from production's `config.json` (reuse the config reader `NodeEgressFamily` uses, generalised if needed). `direnv exec . go -C test vet ./e2e` and `just cli check` (scopes) pass; its first run is 12b-3b's deploy, record that in the PR.
- [ ] **Step 6: Commit** `feat(tailscale): the router logs in once by its link, tagged; TailnetRouter`.

### Task 3: Docs and the catalog

**Files:**
- Modify: `cli/internal/rotate/catalog.yaml`, `docs/installation/production/external-resources.md`, `docs/getting-started/vpn-setup.md`, `docs/how-to-guides/lan-dns.md`, `docs/superpowers/specs/2026-11-14-threat-model-design.md`, `CLAUDE.md`

- [ ] **Step 1: Catalog.** Entry `tailscale.oauth-client`: `envs: [production]`, `kind: manual`, `class: 0`, `workstation: true`, reason (a second client works beside the old), steps (create a client with the same scopes in the admin console, replace `tailscale.env`, run `just infra deploy production`, delete the old client). `direnv exec . scripts/ci-check rotation-catalog` exits 0.
- [ ] **Step 2: Docs.**
  - `external-resources.md`: create the tailnet (owner signs in with an account that has a passkey), the OAuth client's scopes (the exact names Task 1 used), `tailscale.env` (mode 600, the two variables), the first apply replacing the default policy.
  - `vpn-setup.md`: no key in OpenBao; after an install `kubectl -n tailscale logs deploy/tailscale` shows the link, the admin opens it; remove the old offline `homelab-router`; invite a person, approve their user and device in the admin console.
  - `lan-dns.md`: the tailnet section says the unit sets it; drop the hand steps and the route approval.
  - Threat model: G3's "Tailscale with an ACL" and G5 name the policy (members to the two VIPs and their own devices), approvals, and no auth key.
  - `CLAUDE.md`: the 12b-3a item marked done with the spec path and a summary; the checklist bullet that says tailscale waits for `secret/tailscale/auth-key` now says it waits for its login link; "Remote access before step 13" in Ideas likewise.
  - `CLAUDE.md`'s roadmap, decided by the user on 2026-12-02 after reviewing upstream since PR 197: after 12b-3a and before 12b-3b, a deferred-minors triage step (each row owned by "any": fix it, give it a step, or drop it with the reason) and Glance replacing Homepage (non-root, no PolicyException; `lab catalog generate` writes Glance's bookmarks); in 12b-3c, zot accepting short-lived OIDC tokens from the CI instead of the `ci` password (upstream 43b0613c: CEL conditions on repository and event; the issuer, Kubernetes service account tokens or OpenBao identity tokens, decided in its spec); in step 17, Hister (asciimoo/hister: an access group, a backup class, LAN only: it holds what people read). `deferred-minors.md`'s G3 "admin passwords" row adds Forgejo's browser password login off (`ENABLE_INTERNAL_SIGNIN=false`, `ALLOW_ONLY_EXTERNAL_REGISTRATION=true`, upstream c5b6bac2), checking `lab infra forgejo sync` and users `deploy`/`argocd` still work.
- [ ] **Step 3: Basic checks.** `direnv exec . scripts/ci-check all`. Expected: exit 0. Then `go -C cli run ./cmd/lab test scope --base origin/dev`: the sandbox does not run tailscale, so a run is needed only if it selects specs (run them if it does).
- [ ] **Step 4: Commit** `docs: the tailnet through OpenTofu`.
