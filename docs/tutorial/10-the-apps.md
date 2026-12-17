# 10. The apps

## What this layer does

The apps people use, each built on every layer before it. The repository is a **catalog**: every app is here, and
which ones a home runs is that home's own choice, kept out of the repository.

An app is one file, `apps/<name>.yaml`: values for the shared chart app-template, which the ApplicationSet `apps`
(chapter 2) turns into an Application in a namespace of the same name. The file holds everything the earlier chapters
asked for:

- its workload, with a security context Kyverno accepts or a `PolicyException` with its reason (chapter 6);
- its `HTTPRoute` on the LAN Gateway, or on the public one for the few public apps (chapter 3), and its `allow`;
- its Kanidm client (chapter 5); an app holding personal data admits only its **access group** (Actual Budget only
  `homelab-budget`);
- its volume's `homelab/backup` label (chapter 8): `manual` for the apps whose data a person pushes
  off-site (Actual Budget, paperless, OpenCloud), `daily` for most others;
- its secrets through External Secrets (chapter 4);
- a short description, from which `lab catalog generate` writes Backstage's catalog and Glance's bookmarks.

The sandbox always builds the core's sample app; any other app only when a spec needs it, when your branch changes
its file, or when you ask: `just dev --apps <name>` (or `all`).

## Where it lives

1. `apps/actualbudget.yaml`: an app with a volume, a Kanidm client and an access group; `apps/excalidraw.yaml`, the
   core's sample app.
2. `system/argocd/values.yaml`'s ApplicationSet `apps`: how a file becomes an Application.
3. `catalog/apps.yaml` and `apps/glance.yaml`'s `services.yml`: generated from the descriptions.
4. `test/scopes.yaml`'s `deployGroups`: which apps the sandbox builds, and when.
5. [Add an app](../how-to/extend/add-an-app.md): the list to work through for a new one.

## See it run

```sh
just dev --tests 'glance || actual-budget'
```

This chapter needs more than the core: the groups `actualbudget` and `glance`, about 2.7Gi of the sandbox's 8Gi.
Glance is at <https://home.127-0-0-1.nip.io> and Actual Budget at <https://budget.127-0-0-1.nip.io>; sign in as a
test account in `homelab-budget` ([the sandbox's identity](../how-to/install/sandbox.md#identity)). What each app is
for, and how to use it, is in [Use the apps](../apps/index.md).

## Check yourself

??? question "Why is most of an app one values file for a shared chart?"

    Every app gets the same security context, labels and route shape, and an app is a short file to read and review.
    See [Apps as app-template values](../reference/decisions/apps-as-app-template-values.md).

??? question "Why does an app with personal data admit only an access group?"

    Its client's scope map names only that group, so a person outside it never gets a token for the app, whatever
    their role. See
    [Kanidm for every app](../reference/decisions/kanidm-oidc.md).

??? question "Why are Backstage's catalog and Glance's bookmarks generated?"

    Written once beside the app, the description cannot drift between two lists (and `lab catalog check`, a basic
    check, fails when the generated files are stale). See [Backstage as the portal](../reference/decisions/backstage-portal.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/10-the-apps/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/10-the-apps/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/10-the-apps/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/10-the-apps/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/10-the-apps/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/10-the-apps/sandbox-3.sh"
```

## Next

[11. From sandbox to real nodes](11-from-sandbox-to-real-nodes.md): what changes on a testbed and on real hardware. Using the apps day to day is
[Use the apps](../apps/index.md); adding one is [Add an app](../how-to/extend/add-an-app.md).
