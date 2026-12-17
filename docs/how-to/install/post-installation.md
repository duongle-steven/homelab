# Post-installation

## Backup secrets

Save the following to a safe place such as the password manager (the sandbox needs none of it):

- production's SSH key, `~/.ssh/homelab-production` and its `.pub` ([deployment](production/deployment.md))
- `./infra/production/kubeconfig.yaml`
- 1Password's `Homelab` vault, `state-passphrase` above all (without it production's state on R2, which holds OpenBao's
  unseal key, the Cloudflare tokens and the WireGuard key, cannot be read)

## Admin credentials

- ArgoCD:
    - Username: `admin`
    - Password: run `ENV=production ./scripts/argocd-admin-password`
- Forgejo (people log in with Kanidm; `forgejo_admin` works only while the Forgejo pod keeps running: it does not start while Kanidm is unreachable, so bring Kanidm back first after an outage):
    - Username: `forgejo_admin`
    - Password: OpenBao `secret/forgejo/generated/admin` (`password`), read with [the admin role](../operate/secrets.md#reading-a-generated-value)
- Kanidm:
    - Usernames: `admin` and `idm_admin`
    - Password: kept by the kaniop operator, `kubectl -n kanidm get secret kanidm-admin-passwords -o jsonpath='{.data.IDM_ADMIN_PASSWORD}' | base64 -d` (`ADMIN_PASSWORD` for `admin`)
- Jellyfin and other applications in the \*arr stack: see the [dedicated guide for media management](../operate/media-management.md)
- zot: people log in with Kanidm; the `ci` account (htpasswd, password in OpenBao `secret/zot/generated/ci`) is for automation
- Other apps:
    - Username: `admin`
    - Password: OpenBao `secret/<app>/generated/admin` (the property is the entry's `key` in
      `platform/generated-secrets/values.yaml`), read with [the admin role](../operate/secrets.md#reading-a-generated-value)

## Backup

Every new cluster starts with backups read-only, so nothing can prune the backups it might need. Once the first
deploy is checked, turn them on with `lab backup enable` ([Backup and restore](../operate/backup-and-restore.md));
`VeleroNoRecentBackup` fires until then.

## Run the full test suite

After the homelab has been stabilized, you can run the specs that run against production (those labelled
`production`: the smoke checks and Argo CD's) to ensure that everything is working properly:

```sh
just test e2e --env production
```

