# Use the tools

For the people who run the homelab: `homelab-admins` and `homelab-editors`, and `homelab-users` who look without
changing anything. These pages cover the tools you use day to day. Each page says what the tool is for here, how to
sign in, what your group may do in it, and the usual tasks step by step.

Household members only need [Use the apps](../apps/index.md).

- [Argo CD](argocd.md): what runs, and whether it matches git
- [Grafana](grafana.md): metrics, logs and traces
- [Kiali](kiali.md): the mesh's graph and Istio's configuration
- [Forgejo](forgejo.md): the homelab's git server
- [zot](zot.md): the container registry
- [Argo Workflows](argo-workflows.md): the in-cluster CI's runs
- [Kargo](kargo.md): our apps' versions on their way to production
- [Backstage](backstage.md): the catalog, the docs and the repository template
- [OpenBao](openbao.md): the secrets

## Signing in

Every tool but OpenBao signs in through Kanidm (`https://auth.<domain>`) with your passkey, the same account as the
apps ([Your account](../apps/account.md)). The tools are on the LAN only: away from home, turn Tailscale on first.

Kanidm tells each tool your groups in the claim `homelab_groups`, and each tool maps them to its own roles. A change of
group takes effect at your next sign-in.

## The groups

An admin puts each person in one role group ([User onboarding](../how-to/extend/onboard-a-user.md)):

- `homelab-admins` administer the tools and approve what reaches production.
- `homelab-editors` follow and act on what runs (sync an app, rerun a build) but change no configuration.
- `homelab-users` read.

The apps holding personal data have access groups of their own, independent of these
([Identity](../explanation/identity.md#groups)).

## What each group may do

| Tool | `homelab-admins` | `homelab-editors` | `homelab-users` | Proved by |
|---|---|---|---|---|
| [Argo CD](argocd.md) | administer: sync, update and delete Applications | view, sync, run actions, read logs, open a terminal in the apps' pods (`apps/*`) | view | `SSOArgoCD` |
| [Grafana](grafana.md) | Grafana Admin: every organisation, user and setting | Editor: edit dashboards, explore | Viewer: read dashboards | `SSOGrafana` |
| [Kiali](kiali.md) | read the mesh's graph and configuration | refused | refused | `SSOKiali` |
| [Forgejo](forgejo.md) | site admin; owners of org `ci` | an account; developers in org `ci` | an account | `SSOForgejo` |
| [zot](zot.md) | pull, push and delete images | pull | pull | `SSOZot` |
| [Argo Workflows](argo-workflows.md) | read, run and change workflows and their templates | read, run and rerun workflows, read their logs | read workflows and templates | `SSOArgoWorkflows` |
| [Kargo](kargo.md) | administer: promote, approve, change projects | read Freight and promotions | refused | `SSOKargo` |
| [Backstage](backstage.md) | everything, templates included | read and refresh the catalog | refused | `BackstageSignIn` |
| [OpenBao](openbao.md) | the admin role, through an admin kubeconfig | none | none | `SecretsAdmin` |

Each row is checked by the spec it names, signing in as each group in the sandbox. A change that breaks a row fails
that spec, and the pull request that makes the change updates the row.
