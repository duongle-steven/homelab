# Add a component

A component is a wrapper chart under `system/` (what the cluster needs to run) or `platform/` (the tools on top of
it), synced by the ApplicationSet `root` into a namespace of the same name. Work through the list in order on a
feature branch; each item links the page that holds its details, and names the check that fails when it is missed.
Run `scripts/ci-check all` before every commit.

1. **The wrapper chart.** `Chart.yaml` names the upstream chart as a dependency, pinned to its latest stable version;
   `values.yaml` sets it. Charts hold no domain or address: they read `global.baseDomain`, `global.timezone` and
   `global.addresses.*`, and a value the upstream chart does not template comes from a template of the wrapper (check
   `env-config`). Render it with `scripts/render-chart <dir>`. Each value that is a choice says why in a comment, and
   `lab docs generate` writes its page ([Explaining a value](write-the-docs.md#explaining-a-value); check
   `docs-generated`).
2. **Its sandbox values.** What must differ in the sandbox goes in `values-dev.yaml` beside `values.yaml`; what the
   sandbox and the testbed share, in `values-local.yaml`. To drop a key, override it with an inert value: a map merges, so `{}` removes nothing, and
   a `null` removes some keys and leaves others `null`.
3. **Its CRDs.** The component installs none: turn its chart's CRD switch off, run `scripts/vendor-crds <component>`
   to add them to `system/crds`, and `lab crds generate` for each environment's list (check `crds`). Never order syncs
   around a CRD (`TestNoCRDOrderWorkarounds`).
4. **The mesh.** Its namespace joins the ambient mesh: add an `AuthorizationPolicy` `allow` naming who may call it
   (its Gateway, Prometheus, named callers). A pod the API server calls (a webhook) carries
   `istio.io/dataplane-mode: none` and a NetworkPolicy opening only its ports; a chart's own NetworkPolicies let TCP
   15008 in (check `mesh`, [Network and mesh](../../explanation/network-and-mesh.md)). A chart that makes its webhook's
   certificate with its own cert-manager `Issuer` puts that `Issuer` a sync wave before the `Certificate`
   (`argocd.argoproj.io/sync-wave: "-1"`): in one wave, an `Issuer` refused while cert-manager starts leaves the sync
   waiting for the `Certificate` forever (`TestIssuersBeforeTheirCertificates`).
5. **Egress.** Add the namespace and its ports to `system/egress/values.yaml` if it calls the internet
   ([Networking: egress](../../reference/architecture/networking.md#egress); check `env-config`).
6. **Secrets.** `ExternalSecret`s read the `SecretStore` `openbao` under the component's own namespace; generated ones
   come from `platform/generated-secrets` ([Secrets](../operate/secrets.md); check `secret-stores`), and every secret
   it makes gets its entry in `cli/internal/rotate/catalog.yaml` (check `rotation-catalog`).
7. **Policy.** Every workload sets its securityContext or carries a `PolicyException` with its reason and sync wave;
   a workload breaking Pod Security baseline needs its namespace `privileged` in Argo CD's `templatePatch`
   ([Policy](../operate/policy.md#a-new-workload); check `policy`).
8. **Volumes.** Every claim carries `homelab/backup` ([Backup and restore: adding a
   volume](../operate/backup-and-restore.md#adding-a-volume); check `backup-groups`).
9. **Its description.** `homelab/*` annotations in `Chart.yaml` describe it, and name its page of these docs (`homelab/docs`), for Backstage's
   catalog and Glance; run
   `lab catalog generate` (check `catalog`).
10. **Its tests.** The component goes in the sandbox's core or in a group of `test/scopes.yaml`, with its directory in
    that group's generator in `system/argocd/values-dev.yaml` ([Sandbox tests: adding a component or a
    spec](../operate/sandbox-tests.md#adding-a-component-or-a-spec); check `cli`, `TestArgoCDSandboxGroups`). A rule
    no existing check holds gets a check of its own ([CI: adding a check](../operate/ci.md#adding-a-check)).
11. **A decision.** A component that makes or replaces a decision updates its record in `docs/reference/decisions/`
    ([Write the docs](write-the-docs.md)).
12. **The sandbox.** Commit and run `just dev`: it deploys the component's group and runs the specs it selects. Then
    open the pull request into `master`.
