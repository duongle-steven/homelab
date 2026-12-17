# GitOps

Everything the cluster runs is declared in this repository, and Argo CD makes the cluster match it. Nobody applies a
manifest by hand: a change is a pull request, a release is a tag, and production takes a release only through a
verified deploy. This page explains how the parts fit; the steps are in [Releases](../how-to/operate/releases.md) and
[Deploy to Forgejo](../how-to/operate/deploy-to-forgejo.md).

## What runs where

**Components** are small Helm charts. `system/` holds what the cluster needs (the mesh, certificates, policy,
monitoring) and `platform/` what the apps lean on (OpenBao, Kanidm, Forgejo, the CI). Each chart depends on its
upstream chart at an exact version and adds our own templates beside it. CI renders and checks the charts offline,
Renovate bumps them, and the ApplicationSet `root` in `system/argocd/values.yaml` makes one Argo CD Application per
directory.
Why: [Wrapper charts synced by ApplicationSets](../reference/decisions/wrapper-charts-and-applicationsets.md).

**Apps** are values files for one chart, app-template: `apps/<name>.yaml`, deployed by the ApplicationSet `apps`. The
ApplicationSet passes the globals every app needs, so an app file holds no domain or address.
Why: [Each app is one app-template values file](../reference/decisions/apps-as-app-template-values.md).

A value that differs between environments lives in a second file beside `values.yaml`, never in a branch or another
directory: `values-local.yaml` holds what the sandbox and the testbed share, and `values-dev.yaml` holds the sandbox's
own settings.

## How Argo CD starts

Argo CD does not manage itself. OpenTofu's unit `argocd` (`infra/_modules/argocd`) installs it and applies these, in
order:

1. Argo CD's cluster Secret `argocd/in-cluster`. Its annotations carry what git cannot hold (the repository, the
   revision, the backup endpoint) and its labels carry which stage and which of the sandbox's groups deploy.
2. Every CRD, from `system/crds`.
3. Argo CD and its two ApplicationSets.

Every ApplicationSet reads the cluster Secret through its `clusters` generator, with `missingkey=error`, so a value
OpenTofu did not write fails the render rather than rendering empty.
Why: [Argo CD bootstrapped by OpenTofu](../reference/decisions/argocd-bootstrapped-by-opentofu.md).

The CRDs come before anything that uses them, and no component installs its own: no Application waits on another's
CRD, and pruning an Application never deletes a CRD with every object of its kind.
Why: [Every CRD from system/crds](../reference/decisions/crds-outside-the-components.md).

## Where the settings come from

What depends on where the homelab runs (the domain, the time zone, the addresses, the seed repository) is in one file
per environment, `infra/<env>/cluster/config.json`. The nodes, OpenTofu and Argo CD all read it. Argo CD passes it to
every chart as `global.*`, and `scripts/env-values` does the same offline for the checks.
Why: [Where the homelab runs lives only in config.json](../reference/decisions/settings-in-config-json.md).

What exists before or outside the cluster (the nodes, the sandbox's k3d, OpenBao's unseal key, Argo CD's bootstrap,
Cloudflare, Tailscale, the backup buckets) is OpenTofu, one Terragrunt unit per concern. Every state is encrypted;
production's state is on R2, behind a lock.
Why: [OpenTofu with Terragrunt](../reference/decisions/opentofu-and-terragrunt.md).

## From a pull request to production

Work happens on GitHub. Pull requests go into `master`, and only a pull request whose `checks` passed can reach it. A
release is a tag:

1. `just release` cuts a candidate `vX.Y.Z-rc.N`.
2. `sandbox-rc` runs the whole suite on the candidate in a fresh sandbox.
3. If the suite passes, `sandbox-rc` tags the same commit `vX.Y.Z`.

The version comes from the commits, and a commit that asks something of a running cluster says what in an
`Upgrade:` footer.
Why: [Releases are proven tags](../reference/decisions/releases-by-tag.md).

Production's Argo CD does not read GitHub. It syncs `ops/homelab` on its own Forgejo with a read-only token. Only user
`deploy` pushes there, and only after `lab infra forgejo verify` accepted a promoted release. So production keeps
running while GitHub is down, and it changes only when someone deploys. A new cluster syncs the seed repository on
GitHub until Argo CD's token reads `ops/homelab`; it then switches, once and for good.
Why: [Production syncs Forgejo](../reference/decisions/production-reads-forgejo.md).

## The tools

The commands are `just` recipes (`just dev`, `just release`, `just infra deploy production`). What has state and
decisions worth tests is in the Go CLI `lab`: rotation, backups, the deploy's guards, shutdown and upgrade, the test
scope and the generators. Glue stays a script or a recipe.
Why: [`just` for recipes, `lab` only for commands with state and decisions](../reference/decisions/just-and-lab.md).

Every tool comes from the flake's dev shell (`direnv` loads it), and CI runs the same shell, so a check behaves the
same on the workstation and on GitHub.
Why: [Every tool from the flake's dev shell](../reference/decisions/nix-dev-shell.md).
