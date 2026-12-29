# App delivery

Our own apps (images the in-cluster CI builds from repositories in Forgejo's org `ci`: the blog, the teaching app
later, anything Backstage's template creates) reach production by a road of their own. The rest of the homelab keeps
the platform road. Design: `docs/superpowers/specs/2026-11-18-app-delivery-design.md`.

## The two roads, and how a version travels

The platform's road and our apps' road, and each stage a version passes from a push to a canary in production:
[CI and delivery](../../explanation/ci-and-delivery.md#two-roads-to-production).

## When a version is aborted

Fix it and push: the next good build goes through the same road and replaces it. To go back without a new build,
promote the previous Freight to `production` in Kargo (`homelab-admins` only: [Kargo](../../tools/kargo.md)); the Rollout returns to Healthy on it. Promoting an older Freight by hand puts `production`
on hold (Kargo's auto-promotion hold, shown on the Stage): later versions still pass `verify`, but production stays on
the one you chose until someone promotes a newer Freight by hand, which releases the hold. So after a rollback, the
fix goes out when you promote it.

`KargoPromotionFailed` means a Promotion ended Failed or Errored (Forgejo or Argo CD unreachable, a step failing): open
it in Kargo's UI for the failed step. Nothing changed in production.

## Adding an app to the road

In the app's file (`apps/<app>.yaml`, the platform road):

- the image as `registry.{{ .Values.global.baseDomain }}/<app>` with a base tag the app runs before its first
  promotion, and `defaultPodOptions.imagePullSecrets: [{name: zot-pull}]`;
- two Services (stable and canary), its `HTTPRoute` naming both, a `Rollout` with `workloadRef` to the Deployment
  (which runs no pods), `gateway-success-rate`'s analysis and `progressDeadlineAbort: true`, a ServiceAccount
  `ci-signature`;
- its Kargo `ProjectConfig` (which stages promote themselves), `Warehouse` (`allowTags` on commit hashes) and Stages
  `verify` and `production`, as `test/fixtures/apps/delivery-test.yaml` has them.

Then:

- its Kargo `Project` in `platform/kargo/values.yaml`'s `projects` (a Project has no spec, which an app file cannot
  render);
- the app in the list of `system/argocd/values.yaml`'s `apps` ApplicationSet (`releases` source and `templatePatch`,
  both `(list "blog" "delivery-test" "football-club")`): it reads `ops/releases`, syncs under AppProject `delivered`, Kargo may sync it,
  its namespace is a Kargo project's, and Argo CD leaves the Services' selectors alone; a canary (a Rollout with
  `trafficRouting`) also goes in the `templatePatch`'s weight list, `(list "delivery-test")`, so Argo CD leaves its
  route's weights alone too. That list costs the canary its route changes: Argo CD then keeps the route's rules as they
  run, so a change to them (a header, a path) needs the route patched by hand or deleted once for Argo CD to recreate, and only while no canary runs (either
  resets the plugin's weights mid-rollout).
  A blue-green app stays out of it (`TestCanaryAppsKeepTheirWeights`); and in
  `system/argocd-config/values.yaml`'s `deliveredApps`;
- its namespace in `system/secret-store/values.yaml`'s `zotPull`, a destination `<app>/generated/zot-puller` of
  `registry.puller` (`platform/generated-secrets`), its paths in the rotation catalog, OpenBao's policy `rotator` and
  `system/secret-store`'s `rotationReaders`;
- its namespace in `platform/ci/values.yaml`'s `publicKeyReaders`.

Two things a running cluster does not take from git: do them before the deploy, with OpenBao's admin role, and say so in
the commit's `Upgrade:` footer:

- write policy `rotator` again ([Secrets](../../explanation/secrets.md));
- copy the registry password to the new destination
  ([Adding a destination](secrets.md#adding-a-destination): from `zot/generated/puller` to `<app>/generated/zot-puller`,
  field `password`). Otherwise the push invents one zot does not accept, and the first release cannot pull its image.
  Already deployed: `lab secrets rotate registry.puller` writes one value everywhere.

## In the sandbox

Kargo and Argo Rollouts run there; the suite's setup runs `lab infra forgejo sync`, so `ops/releases` exists before
anything reads it. The spec `AppDelivery` (`just dev --tests delivery`) drives the whole road with `delivery-test`,
which runs only there: Backstage's template creates `ci/delivery-test`, and the spec checks a promotion, an unsigned
image stopped at `verify`, an aborted canary, a rollback by Freight, and the hold that follows it until the fix is
promoted by hand. The spec `Blog` (`just dev --tests blog`) drives the blog's blue-green release the same way.
`FootballClub` (`just dev --tests football`) checks [an app with a database](football-club.md) on the road, before any release.
At rest after those runs, Kargo took about 160Mi (four pods) and Argo Rollouts about 140Mi (2026-11-24, `kubectl top`).

A delivered app's namespace carries `kargo.akuity.io/keep-namespace: "true"` (the `apps` ApplicationSet's
`templatePatch`): deleting or renaming its Kargo Project otherwise deletes the namespace it adopted, volumes and all
(the sandbox, 2026-11-24).
