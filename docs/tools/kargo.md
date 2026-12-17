# Kargo

## What it is for

Kargo moves our own apps' versions to production ([App delivery](../how-to/operate/app-delivery.md)). Each app is a
Kargo project: its Warehouse finds each new image the CI pushes to zot and makes it a **Freight**; stage `verify`
checks the CI's signature on it, and stage `production` writes the version to Forgejo's `ops/releases`, which Argo CD
then rolls out as a canary or blue-green release. Both stages promote by themselves; you use Kargo to see where each
version is, why one stopped, and to go back.

It is at `https://kargo.<domain>`, on the LAN Gateway only (the sandbox: `https://kargo.127-0-0-1.nip.io`). Sign in
with single sign-on; Kanidm signs you in.

## Who may do what

- `homelab-admins`: administer every project: promote, approve Freight, change projects.
- `homelab-editors`: read projects, Freight and promotions; change nothing.
- `homelab-users` and anyone else: refused at sign-in.

The rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Read Freight

1. Open the app's project (the blog's is `blog`). The top row is the Freight timeline: one card per image the
   Warehouse found, newest on the left, each with a short alias Kargo gives it.
2. The pipeline below shows the stages `verify` and `production`; each stage's card says which Freight it holds and
   whether its last promotion and verification passed.
3. Select a Freight to see its image, its digest and the stages it reached.

### Why `verify` held a version back

1. Open stage `verify`. A Freight whose verification failed is marked there and never reaches `production`.
2. Open its verification: the AnalysisRun `ci-signature` says why: no signature (an image pushed by hand, or a run
   that did not publish from the default branch), or a signature by another key.
3. Fix it by pushing to the repository's default branch so the CI builds and signs a new image.

### Promote to production (admins)

To go back to an earlier version, or forward after a rollback:

1. Select the Freight in the timeline.
2. Choose **Promote**, then stage `production`, and confirm.

Promoting an older Freight by hand puts `production` on hold: newer versions still pass `verify` but wait until
someone promotes one by hand ([App delivery](../how-to/operate/app-delivery.md#when-a-version-is-aborted)). Promoting
straight to `production` a Freight `verify` never passed skips the signature check: do not.

## When it breaks

- **`KargoPromotionFailed`:** open the failed Promotion; its failed step names the cause (Forgejo or Argo CD
  unreachable). Nothing changed in production.
- **No new Freight after a push:** the CI did not publish (see [Argo Workflows](argo-workflows.md)), or the Warehouse
  cannot read zot; its status shows the error.
- **Sign-in fails right after a Kanidm outage:** Kargo's API waits for Kanidm at start; it comes back with Kanidm.
- **Access Denied at sign-in:** you are in neither `homelab-admins` nor `homelab-editors`.

## More

- [Kargo's documentation](https://docs.kargo.io/)
- The road from a push to a canary: [CI and delivery](../explanation/ci-and-delivery.md#two-roads-to-production)
