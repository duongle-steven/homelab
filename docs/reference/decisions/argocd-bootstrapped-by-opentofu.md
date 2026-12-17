# Argo CD bootstrapped by OpenTofu, reading what it knows from its cluster Secret

OpenTofu installs Argo CD and writes Argo CD's in-cluster cluster Secret; Argo CD does not manage itself.
Replaces: Argo CD syncing its own chart, and the yq patches of the rendered ApplicationSets.

## Context

Argo CD must exist before it can sync anything, and some of what the ApplicationSets need is not in git or is known
only when the cluster is built: the revision to sync, R2's endpoint (it holds the account id), the sandbox's deploy
groups, the stage a new cluster has reached. Argo CD managing its own chart also let one bad commit break the tool that would revert it.

## Decision

- `infra/_modules/argocd` (a Terragrunt unit per environment) applies, in order: Argo CD's cluster Secret
  `argocd/in-cluster` (`cluster-secret.sh`), the CRDs of `system/crds` (`apply-crds.sh`), Argo CD's own CRDs and then
  the rest of the rendered `system/argocd` chart, again whenever its files, the revision or the cluster change.
- The cluster Secret carries annotations (`repository`, `revision`, `backupS3Url`) and labels (`homelab/bootstrap`,
  which every ApplicationSet's `clusters` generator selects; `homelab/stage`, which gates what deploys an app; and the
  sandbox's `homelab/group-<name>`); the generators read them, with `missingkey=error` so a missing value fails instead of rendering empty. This is the GitOps Bridge
  pattern.
- `system/argocd-config` (Argo CD's Kanidm client, its repository Secret) is synced by Argo CD like any component.

## Alternatives considered

- **Argo CD managing itself** (an Application for `system/argocd`): the usual pattern,
  but a broken Argo CD cannot sync its own fix, and the bootstrap still has to install it once.
- **Patching the rendered ApplicationSets** with values OpenTofu knows (the scripts this replaced): it worked, but each
  new value was another patch, and the ApplicationSets in git were not what ran.

## Consequences

- Changing Argo CD itself is a `just dev` or `just infra deploy`, not a commit alone.
- No Application waits for a value: the cluster Secret exists before the ApplicationSets.
- An ApplicationSet whose generator matches no Secret would delete every Application it made, so nothing deletes the
  Secret, and renaming one of its labels takes three releases (add, switch the selectors, drop).

## What would change it

Argo CD gaining a supported way to take values from outside git without a cluster Secret, or a second cluster managed
from this one (the pattern then grows to one Secret per cluster, which it already supports).

## Sources

- [The sandbox in CI](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-19-ci-sandbox-design.md)
- [Argo CD's cluster Secret](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-09-argocd-cluster-secret-design.md)
