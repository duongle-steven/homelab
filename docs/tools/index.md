# Use the tools

For the people who run the homelab: `homelab-admins` and `homelab-editors`, and `homelab-users` who look without
changing anything. These pages cover the tools you use day to day. Each page says what the tool is for here, how to
sign in, what your group may do in it, and the usual tasks step by step.

Household members only need [Use the apps](../apps/index.md).

## Which tool for what

| I want to… | Tool |
|---|---|
| see what runs, and why a change did not arrive | [Argo CD](argocd.md) |
| read an app's log, see CPU and memory, or what is alerting | [Grafana](grafana.md) |
| find out why one service cannot reach another | [Kiali](kiali.md) |
| see the code production runs, or push to one of our own repositories | [Forgejo](forgejo.md) |
| know why a build failed | [Argo Workflows](argo-workflows.md) |
| see which version of our own app is live, or go back to an earlier one | [Kargo](kargo.md) |
| look at an image, or get an API key to pull one | [zot](zot.md) |
| find what a component is, its pods and its docs, or start a new repository | [Backstage](backstage.md) |
| read or set a secret | [OpenBao](openbao.md) |

**Something is broken and you do not know where to start?** Argo CD first: is the app **Healthy** and **Synced**? Then
its log in Grafana. Then **When it breaks** on the tool's page here.

## Signing in

Every tool but OpenBao signs in through Kanidm (`https://auth.<domain>`) with your passkey, the same account as the
apps ([Your account](../apps/account.md)). The tools are on the LAN only: away from home, turn Tailscale on first.

Kanidm tells each tool your groups in the claim `homelab_groups`, and each tool maps them to its own roles. A change of
group takes effect at your next sign-in; API keys and tokens made earlier keep working until deleted
([offboarding](../how-to/extend/onboard-a-user.md)).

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
| [Forgejo](forgejo.md) | site admin; owners of org `ci` | an account; developers in org `ci` (the repositories they create) | an account | `SSOForgejo` |
| [zot](zot.md) | pull, push and delete images | pull | pull | `SSOZot` |
| [Argo Workflows](argo-workflows.md) | read, run and change workflows and their templates | read, run and rerun workflows, read their logs | read workflows and templates | `SSOArgoWorkflows` |
| [Kargo](kargo.md) | administer: promote, approve, change projects | read Freight and promotions | refused | `SSOKargo` |
| [Backstage](backstage.md) | everything, templates included | read and refresh the catalog | refused | `BackstageSignIn` |
| [OpenBao](openbao.md) | the admin role, through an admin kubeconfig | none | none | `SecretsAdmin` |

Each row names the spec that signs in to that tool as each group in the sandbox and checks its key rights: who gets
in, who administers, and the one right that separates editors from admins (zot's push, Argo CD's delete, Argo
Workflows' templates, Kargo's projects). The finer rights in a cell are read from the tool's configuration, not
checked by the spec. A change that breaks a checked right fails that spec, and the pull request that makes the change
updates the row.
