# OpenBao

## What it is for

OpenBao holds every secret the homelab uses: what OpenTofu makes (Cloudflare's tokens, the WireGuard key), what the
cluster generates (passwords, keys) and the few written by hand. The apps never read it themselves: External Secrets
copies each value into a Secret in the app's namespace. You use OpenBao directly only to read or set a value, and to
check its state. How it is laid out: [Secrets](../explanation/secrets.md).

It has no web page and no Kanidm sign-in: you reach it through its pod with `kubectl` and its `bao` CLI.

## Who may do what

- `homelab-admins` who hold the cluster's admin kubeconfig: the admin role, which reads and writes every secret and
  policy. There is no root token.
- Everyone else: nothing. The apps read only their own namespace's branch, through External Secrets.

The admin role is reached by creating a token for service account `openbao/openbao-admin`, which only a cluster admin
can do. The rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Log in with the admin role

```sh
# The bao CLI in OpenBao's pod, logged in with the admin role for an hour; no token reaches an argument or your
# shell history
kubectl -n openbao create token openbao-admin --audience=openbao --duration=1h |
  kubectl -n openbao exec -i openbao-0 -c openbao -- \
    sh -c 'bao write -field=token auth/kubernetes/login role=admin jwt=- | bao login -no-print -'
kubectl -n openbao exec -it openbao-0 -c openbao -- sh
```

When you are done, inside the pod: `bao token revoke -self && rm ~/.vault-token`
([Emergency access](../how-to/operate/secrets.md#emergency-access)).

### Read a value

Inside the pod, logged in:

```sh
bao kv list secret/<namespace>                         # what a namespace holds
bao kv get -field=<property> secret/<namespace>/<name> # one value
```

Generated values are under `secret/<namespace>/generated/`, for example
`bao kv get -field=password secret/ntfy/generated/phone-password`. To read one without opening a shell:
[Reading a generated value](../how-to/operate/secrets.md#reading-a-generated-value).

### Set a value written by hand

```sh
bao kv put secret/<namespace>/<name> <property>=-     # a new secret, or replace all its properties (value from stdin)
bao kv patch secret/<namespace>/<name> <property>=-   # change one property of an existing secret
```

Then make External Secrets copy it now instead of at its next refresh:

```sh
kubectl -n <namespace> annotate externalsecret <name> force-sync="$(date +%s)" --overwrite
```

A value OpenTofu or the generators own is replaced at their next run: change those at their source
([Secrets](../how-to/operate/secrets.md)), and rotate with `lab secrets rotate <name>`
([Secrets rotation](../how-to/operate/secrets-rotation.md)).

### Check its state

```sh
kubectl -n openbao exec openbao-0 -c openbao -- bao status
```

`Sealed: false` is healthy. OpenBao runs one pod, `openbao-0`.

## When it breaks

- **`Sealed: true`:** OpenBao unseals itself with the key from OpenTofu's state; a pod that stays sealed did not get its
  Secret. Check Argo CD's `openbao` Application and the pod's log.
- **An app's Secret is missing or stale:** read its `ExternalSecret`'s status (`kubectl -n <namespace> describe
  externalsecret <name>`): a wrong key, or OpenBao unreachable.
- **`permission denied` at login:** the token was made without `--audience=openbao`, or for another service account.

## More

- [OpenBao's documentation](https://openbao.org/docs/)
- Backups of its data (hourly raft snapshots): [Backup and restore](../how-to/operate/backup-and-restore.md)
