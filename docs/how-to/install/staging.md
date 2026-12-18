# Staging (optional)

A staging is production on other hardware: its own machines, its own domain, the same OpenTofu units and the same
features that reach outside the home. It proves a release as production will run it, which the
[testbed](testbed.md) cannot, and whoever has one needs no testbed.

Nobody has built one yet. **This page is a guide, not a record**: nothing on it has run. The example files below are
checked against the schema and production's units by an offline test (`TestStagingExample`), and that is all.

## Choices

### Its domain

The Gateway's certificate is `*.<domain>`, so any domain works for the LAN apps. The public apps go through
Cloudflare's Tunnel, and there the choice matters:

| | `staging.<zone>` (production's zone) | A zone of its own (recommended) |
|---|---|---|
| Costs | nothing | a second domain, a few USD a year |
| LAN apps | work: cert-manager issues `*.staging.<zone>` | work |
| Public apps | fail: Cloudflare's free edge certificate covers `<zone>` and `*.<zone>` only, so a browser gets no certificate for `www.staging.<zone>` and cannot continue (no warning to click through). Advanced Certificate Manager (paid, monthly) covers it; without it, a staging publishes no public app and proves no public path | work, on its own free edge certificate |
| Apart from production | no: the zone's one free rate-limit rule and WAF are shared, cookies set on the parent domain reach both, the DNS tokens act on the same zone | yes |

### Its accounts

The Cloudflare, Tailscale and storage accounts can be production's, with three limits:

- **The tailnet:** `infra/<env>/tailscale` owns the whole tailnet's policy, settings and split DNS. A staging needs a
  tailnet of its own: applied on production's, it would replace them.
- **R2 and B2:** R2's free tier is per account, and B2's daily caps too. Production's B2 account carries no payment
  method, so a staging's mirror on it can reach the cap (`403 transaction_cap_exceeded`) and stop production's mirror
  for the day. Separate accounts avoid both.
- **Renovate** runs on GitHub Actions for the repository, not per environment. A staging's cluster runs its watch
  (`platform/renovate`) like production's.

### Its machines

- **Bare metal**, like production: nixie installs them over PXE (`infra/<env>/metal`).
- **VMs over several machines:** [Incus](https://linuxcontainers.org/incus/) (LXD's community fork: VMs and system
  containers behind one API, clustering across machines, an OpenTofu provider). Upstream's staging runs on Incus VMs
  created outside its repository; its `metal` unit treats them as machines in `hosts.json`, which works here too.
- **VMs on one machine:** libvirt, as the testbed does (`infra/_modules/testbed-vms`).

## The example files

Copy `docs/how-to/install/staging-example/` to `infra/staging/`, then change the addresses, the domain, the machines and
the SSH key. Each unit is production's with `production` renamed `staging`; the `# staging:` comments say what else
differs.

`cluster/config.json` (documentation addresses, a zone of its own, no `release_proof`: a staging proves, nothing proves
it; `image_source` stays this repository's while you run its published images):

```json
--8<-- "docs/how-to/install/staging-example/cluster/config.json"
```

`metal/hosts.json` and `metal/authorized_keys`:

```json
--8<-- "docs/how-to/install/staging-example/metal/hosts.json"
```

```text
--8<-- "docs/how-to/install/staging-example/metal/authorized_keys"
```

The units:

??? example "metal/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/metal/terragrunt.hcl"
    ```

??? example "openbao/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/openbao/terragrunt.hcl"
    ```

??? example "cloudflare/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/cloudflare/terragrunt.hcl"
    ```

??? example "tailscale/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/tailscale/terragrunt.hcl"
    ```

??? example "backup/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/backup/terragrunt.hcl"
    ```

??? example "secrets/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/secrets/terragrunt.hcl"
    ```

??? example "argocd/terragrunt.hcl"

    ```hcl
    --8<-- "docs/how-to/install/staging-example/argocd/terragrunt.hcl"
    ```

Then set `"release_proof": "staging"` in `infra/production/cluster/config.json`, and add a `values-staging.yaml` next
to a component's `values.yaml` only where it must differ. A staging never loads `values-local.yaml`, which means
"runs on the workstation".

## What is built

`lab infra forgejo verify` reads the environment `release_proof` names, and the commit status of that name is its mark.
For `staging` it reads `infra/staging/release-paths.yaml` and `values-staging.yaml`; with an empty exclusion list every
release needs the mark. This gate is unit-tested, never run.

## What the first staging must add

Each item names the file to change and the test that proves it. Whoever runs a staging first writes these, and this
page then becomes a record.

| What | Where | Proved by |
|---|---|---|
| `lab`'s environments: `--env staging` is refused today | `cli/internal/env` (`Load`) | its unit tests, then `lab cluster kubeconfig --environment staging` |
| Its CRD list: `apply-crds.sh` refuses an environment without one | `staging` in `Environments` (`cli/internal/crds`), then `lab crds generate` | the basic check `crds` |
| Its state's backend: only production's is on R2 | `infra/root.hcl` | `terragrunt plan` in each unit |
| A deploy recipe: `just infra deploy` runs `verify`, `sync` and `push` for production only | `infra/justfile` | the first deploy |
| The mark when its run passes | a step calling `scripts/mark-proof staging <commit>` | `lab infra forgejo verify` accepting a release |
| A test suite: the sandbox's fixtures (Kanidm's `smoke` client, `dev-admin`, the local CA) live in `values-local.yaml`, so most sandbox specs cannot run there | specs labelled `staging` in `test/e2e`, built from what production's own specs do (`just test e2e --env production`) | a run on the staging |

## What a fork changes by hand

A staging, or a fork's production, keeps this repository's published images unless it builds its own. One that does
sets `image_source` in `config.json` (the signed-image policies and the images' names follow it) and repins by hand
what is content, not configuration:

- the images pinned by digest: `platform/secrets-rotation/values.yaml`, `platform/backstage/values.yaml`,
  `apps/paperless.yaml`;
- Renovate's GitHub App: its client id in `.github/workflows/renovate.yaml` and `gitAuthor` in
  `.github/renovate-global.json5`, from the fork's own App ([Renovate](../operate/renovate.md)).
