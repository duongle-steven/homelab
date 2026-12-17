# 2. GitOps

## What this layer does

Everything in the cluster comes from git through Argo CD. Nobody runs `helm install` or `kubectl apply` on a
component: a change is a commit, and Argo CD makes the cluster equal to it.

It needs the sandbox of chapter 0 and starts in three steps:

1. The bootstrap (OpenTofu's unit `argocd`, `infra/_modules/argocd`) writes Argo CD's **cluster Secret** `in-cluster`:
   its annotations carry what only OpenTofu knows (the repository, the revision, the backup endpoint), and its
   labels select it (`homelab/bootstrap`), the stage and the sandbox's groups (`homelab/group-<name>`).
2. It applies `system/crds` (every CustomResourceDefinition) and then `system/argocd`: Argo CD and its two
   **ApplicationSets**.
3. The ApplicationSets read the cluster Secret and the repository, and make one **Application** each: `root` for every
   directory under `system/` and `platform/` (a wrapper chart), `apps` for every file `apps/<name>.yaml` (values for
   the shared chart app-template). Argo CD syncs each Application from git from then on.

Argo CD does not manage itself: the bootstrap applies it again whenever it changes. Every later chapter is one or
more of these Applications.

## Where it lives

1. `infra/_modules/argocd/cluster-secret.sh`: the cluster Secret and what each annotation means.
2. `system/argocd/values.yaml`, under `applicationsets:`: `root` and `apps`, their `clusters` generators (the cluster
   Secret) crossed with `git` generators (the directories and the app files), and the template of an Application.
3. `system/argocd/values-dev.yaml`: what the sandbox changes (its groups select which Applications exist).
4. `apps/excalidraw.yaml`: an app file, the smallest one the core deploys.
5. `scripts/render-chart`: renders a component or an app file exactly as Argo CD does, offline.

## See it run

```sh
just dev --tests 'argocd'
```

Then open Argo CD at <https://argocd.127-0-0-1.nip.io> (sign-in: [Argo CD](../tools/argocd.md)): each card is an
Application, and opening one shows the objects it made from git. Change nothing there: auto-sync puts git's state back.

## Check yourself

??? question "Why does OpenTofu apply Argo CD, instead of Argo CD managing itself?"

    An Argo CD that syncs itself can break the thing that would repair it, and its first install needs a bootstrap
    anyway. OpenTofu applies it whenever it changes, with the same code in every environment. See
    [Argo CD bootstrapped by OpenTofu](../reference/decisions/argocd-bootstrapped-by-opentofu.md).

??? question "Why are most apps a values file for one shared chart?"

    Most apps are one container, a route and a volume: one chart (app-template) covers them, so an app is a short
    file and every app gets the same security context and labels. See
    [Apps as app-template values](../reference/decisions/apps-as-app-template-values.md).

??? question "Why does Argo CD read the revision and the repository from a Secret, not from git?"

    They are what OpenTofu knows only when it runs (which commit to sync, where backups go); written on the cluster
    Secret, every ApplicationSet reads them, and a missing one fails instead of rendering empty. See
    [Argo CD bootstrapped by OpenTofu](../reference/decisions/argocd-bootstrapped-by-opentofu.md), and for the
    ApplicationSets themselves [Wrapper charts and ApplicationSets](../reference/decisions/wrapper-charts-and-applicationsets.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/2-gitops/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/2-gitops/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/2-gitops/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/2-gitops/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/2-gitops/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/2-gitops/sandbox-3.sh"
```

## Next

[3. Network and mesh](3-network-and-mesh.md): how a request reaches an app, and what may talk to what. The whole picture, with production's
path from a pull request to Forgejo: [GitOps](../explanation/gitops.md); the UI: [Argo CD](../tools/argocd.md).
