# Add an app

An app is an app-template values file, `apps/<name>.yaml`, which the ApplicationSet `apps` deploys into a namespace of
the same name. Work through the list in order on a feature branch; each item links the page that holds its details, and
names the check that fails when it is missed. Run `scripts/ci-check all` before every commit.

1. **The app file.** Copy a similar app's file (`apps/excalidraw.yaml` for a stateless app, `apps/actualbudget.yaml`
   for one with a volume and Kanidm). Pin the image by version, or by digest when it has no version tag. Write hosts as
   `<host>.{{ .Values.global.baseDomain }}`: no domain or address in the file (`env-config`). Render it the way Argo
   CD does with `scripts/render-chart apps/<name>.yaml` (and `... dev` for the sandbox). Each value that is a choice
   says why in a comment, and `lab docs generate` writes the app's page ([Explaining a
   value](write-the-docs.md#explaining-a-value); check `docs-generated`).
2. **Its securityContext.** RuntimeDefault seccomp, no privilege escalation, non-root when the image allows, or a
   `PolicyException` with its reason and its sync wave ([Policy: a new workload](../operate/policy.md#a-new-workload),
   [an exception](../operate/policy.md#an-exception); check `policy`).
3. **Its volumes.** Every claim carries `homelab/backup: daily|manual|none`, and `scripts/check-backup-groups` lists it
   ([Backup and restore: adding a volume](../operate/backup-and-restore.md#adding-a-volume); check `backup-groups`).
4. **Sign-in.** If the app speaks OpenID Connect, give it a `KanidmOAuth2Client` in its own namespace
   (`rawResources.kanidm-client`, as `apps/actualbudget.yaml` does), add the namespace to `oauth2ClientNamespaces` in
   `platform/kanidm/values.yaml`, and read the client's secret from the Secret `<client>-kanidm-oauth2-credentials`.
   An app holding personal data admits only an access group, through the client's `scopeMap`
   ([Identity](../../explanation/identity.md#groups)).
5. **Secrets.** A generated password is a `Password` generator and `PushSecret` in
   `platform/generated-secrets/values.yaml`, read back by an `ExternalSecret` ([Secrets: generated
   secrets](../operate/secrets.md#generated-secrets)); every secret the repository makes gets its entry in
   `cli/internal/rotate/catalog.yaml` (check `rotation-catalog`, [Secrets rotation](../operate/secrets-rotation.md)).
6. **Reaching the internet.** Egress is denied by default: add the namespace and its ports to
   `system/egress/values.yaml` ([Networking: egress](../../reference/architecture/networking.md#egress); check
   `env-config`).
7. **Its route on the LAN.** An `HTTPRoute` on `istio-system/gateway`, and its host in Blocky's LAN names
   ([LAN DNS: adding a LAN app](../operate/lan-dns.md#adding-a-lan-app); `TestBlockyLANHosts`).
8. **A public route**, only for an app meant for the internet: [Public surface: publishing an
   app](../operate/public-surface.md#publishing-an-app) (`TestPublicRoutes`).
9. **The delivery road**, only for an app of our own built by the in-cluster CI: [App delivery: adding an app to the
   road](../operate/app-delivery.md#adding-an-app-to-the-road).
10. **Its description.** A `homelab:` list in the app file names it, its group, its icon and its page of these docs (`docs:`) for Backstage's catalog and
    Glance; run `lab catalog generate` ([Backstage: what the catalog shows](../operate/backstage.md#what-the-catalog-shows);
    check `catalog`).
11. **Its tests.** The app file goes in a group of `test/scopes.yaml`, with that group's generator in
    `system/argocd/values-dev.yaml` ([Sandbox tests: adding a component or a
    spec](../operate/sandbox-tests.md#adding-a-component-or-a-spec); check `cli`). An app too large for every run is an
    optional app, deployed only when asked (`just dev --apps <name>`).
12. **The sandbox.** Commit and run `just dev`: it deploys the app's group and runs the specs it selects. Then open the
    pull request into `master`.
