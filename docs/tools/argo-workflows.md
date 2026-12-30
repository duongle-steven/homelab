# Argo Workflows

## What it is for

Argo Workflows runs the homelab's in-cluster CI: each push or pull request to a repository in Forgejo's org `ci`
starts a run of the golden path (template `pipeline`), which clones, builds the image and, on a push to the default
branch, makes its SBOM, signs it and publishes it to zot. You use the UI to follow a run and read why it failed. How
a repository joins it: [In-cluster CI](../how-to/operate/in-cluster-ci.md).

It is at `https://ci.<domain>`, on the LAN Gateway only (the sandbox: `https://ci.127-0-0-1.nip.io`). Choose
**Login** under **single sign-on**; Kanidm signs you in.

## Who may do what

- `homelab-admins`: everything in namespace `ci`, the templates included.
- `homelab-editors`: read, submit and resubmit runs, read their steps' logs; read the templates.
- `homelab-users`: read runs and templates, not their logs.
- Anyone else: refused by Kanidm.

Whatever the UI is asked, only Forgejo's events publish: a run started or resubmitted by hand builds but never pushes
or signs ([In-cluster CI](../how-to/operate/in-cluster-ci.md#what-a-run-may-publish)). The rights of every tool side
by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Follow a pipeline

1. **Workflows** (the first icon), namespace `ci`. The newest run is at the top, named `ci-` and a random suffix;
   its parameters (`repo`, `sha`, `event`) say which repository, commit and event (`push` or `pull_request`) started
   it.
2. Open it: the graph shows the steps in order: `pending`, `clone`, `settings`, `build`, then on a push to the default
   branch `push`, `sbom`, `sign` and `publish`, and `status`, which reports back to Forgejo.
3. A green step passed, a red one failed; Forgejo's commit status `ci/pipeline` links the same run.

### Read a build step's log (editors and admins)

1. Open the run and select the step (for example `build`). Passed steps' pods are deleted at once, so **Logs**
   is there for a failed or running step.
2. **Logs** shows its output: Buildah's for `build`, with the failing `RUN` line near the end.
3. **Summary** on the same step shows its inputs and its exit message.

### Run a pull request's build again (editors and admins)

Open the run and choose **Resubmit**. A push's run cannot be resubmitted (it would publish): push again instead.

## When it breaks

- **No run starts after a push:** check the repository is in org `ci`, then the Sensor's log in Grafana
  (`{k8s_namespace_name="ci"} |= "sensor"`): Forgejo's webhook reaches it through the EventSource.
- **A run passes but builds nothing:** the repository has no `Containerfile` or `Dockerfile` at the context's root.
- **`push`, `sbom`, `sign` and `publish` are skipped:** the run was not a push to the default branch.
- **You see the run but no logs:** `homelab-users` cannot read pods' logs.
- **The UI still shows old rights after a group change:** sign out and in again.

## More

- [Argo Workflows' documentation](https://argo-workflows.readthedocs.io/en/stable/)
- Why Argo, and how a push becomes an image: [CI and delivery](../explanation/ci-and-delivery.md)
