# Argo CD

## What it is for

Argo CD applies the repository to the cluster: every component and app is an Application it keeps equal to git. You
use it to see what runs, whether it matches git, and why a sync failed. Production's Argo CD reads Forgejo's
`ops/homelab`, which a deploy pushes ([Deploy to Forgejo](../how-to/operate/deploy-to-forgejo.md)); the sandbox's
reads GitHub's branch `sandbox`.

It is at `https://argocd.<domain>` (the sandbox: `https://argocd.127-0-0-1.nip.io`). Choose **Log in via Kanidm**.
The local `admin` account is for when Kanidm is down ([Post-installation](../how-to/install/post-installation.md#admin-credentials)).

## Who may do what

- `homelab-admins`: view, sync, update and delete Applications, run their actions, read logs, open a terminal in any
  pod. They cannot override a sync with local changes, and cannot create Applications: those come from git.
- `homelab-editors`: view, sync and run actions, read logs, open a terminal in the pods of the apps listed for it in
  `system/argocd/values.yaml` (the `apps/*` Applications).
- `homelab-users`: view.

The rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### See whether production matches git

1. Open the Applications list. Each card shows two states: **sync** (Synced or OutOfSync with git) and **health**
   (Healthy, Progressing, Degraded, Missing).
2. Filter by **OutOfSync** or **Degraded** on the left to find what needs attention.
3. Open an Application and choose **App diff** to see what differs from git.

### Read why a sync failed

1. Open the Application. The banner at the top shows the last sync's result.
2. Choose **Sync status** (or **Last sync**) for the message of each resource that failed.
3. A resource that failed admission names the policy that refused it: read [Policy](../how-to/operate/policy.md).

### Sync an Application now (editors and admins)

Auto-sync applies every change within minutes. To apply one at once, open the Application and choose **Sync**, then
**Synchronize**. A sync never brings in what git does not hold.

### Read a pod's log or open a terminal (editors and admins)

1. Open the Application, select a pod in the resource tree.
2. **Logs** shows its containers' output; **Terminal** opens a shell in it (editors: the apps only).

Every terminal is recorded: the API server's audit log names Argo CD's server, which raises `AuditExecByPerson`, and
Argo CD's own log names you ([Security logs](../how-to/operate/security-logs.md)). Use it to look, and put any fix in
git.

### Pause one Application during an incident (admins)

Turn its auto-sync off, fix live, put the same fix in git, then turn auto-sync back on: [Policy: an
incident](../how-to/operate/policy.md#an-incident-pausing-one-application). `ArgoCDAutoSyncPaused` reminds you after a
day.

## When it breaks

- **Every Application shows `Unknown` or a comparison error:** Argo CD cannot read its repository. In production that
  is Forgejo, which does not start while Kanidm is unreachable: bring Kanidm back first.
- **An Application stays `Progressing`:** a workload is not ready. Open it, find the resource that is not healthy and
  read its events; a pod refused at admission shows as its controller's `FailedCreate` event.
- **A change made by hand disappears:** auto-sync puts git's state back. Pause the Application (above) or change git.
- **Sign-in fails:** check Kanidm (`https://auth.<domain>`) and that you are in a homelab group.

## More

- [Argo CD's documentation](https://argo-cd.readthedocs.io/en/stable/)
- How the bootstrap and the ApplicationSets fit together: [GitOps](../explanation/gitops.md)
