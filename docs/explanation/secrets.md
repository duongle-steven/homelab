# Secrets

Where the cluster's secrets live, who may read which, where each value comes from, and what keeps OpenBao itself
alive. The steps (reading a value, emergency access, adding a secret) are in
[Secrets: read, add, recover](../how-to/operate/secrets.md); rotation in [Rotating secrets](../how-to/operate/secrets-rotation.md).

## Where they live

- [OpenBao](https://openbao.org) (`platform/openbao`) holds the cluster's secrets in its KV store `secret/`.
- Every namespace reads its own branch, `secret/<namespace>/<name>`, through its `SecretStore` `openbao`
  (`system/secret-store`, rendered by every Application) and [External Secrets](https://external-secrets.io)
  `ExternalSecret`s. OpenBao refuses a read of another namespace's branch.
- Values come from three places:
  - generated secrets: `platform/generated-secrets` pushes each one to its readers' branches, under
    `secret/<namespace>/generated/`, the only paths its role `writer` reaches;
  - OpenTofu's secrets (Cloudflare's tokens and Tunnel credentials, WireGuard's key, the backup bucket's credentials
    file and Kopia's repository password from `infra/<env>/backup`): the unit `infra/<env>/secrets`
    writes them as Secrets into namespace `infra-secrets`, and `platform/infra-secrets` pushes them anywhere except
    `generated/` (role `infra`);
  - Kanidm's OAuth2 client secrets: the kaniop operator, directly in each client's namespace.

```mermaid
flowchart TD
  subgraph generated-secrets[generated-secrets namespace]
    generators[Password generators] -- PushSecret generatorRef, IfNotExists --> writer[SecretStore openbao-writer]
  end
  writer -- role writer: generated/ --> openbao[(OpenBao secret/)]
  subgraph infra-secrets[infra-secrets namespace]
    tofu[OpenTofu infra/env/secrets] -- server-side apply --> tofusecrets[Secrets]
    tofusecrets -- PushSecret, Replace --> infra[SecretStore openbao-infra]
  end
  infra -- role infra: all but generated/ --> openbao
  subgraph app[application namespace]
    store[SecretStore openbao] -- role apps: secret/&lt;namespace&gt;/ --> openbao
    ExternalSecret --- store
    ExternalSecret -- create --> Secret
    App -- read --> Secret
  end
```

Each `ExternalSecret` reads only its own namespace's branch, through its namespace's store. `scripts/check-secret-stores`
refuses, before merge, an `ExternalSecret` that reads another store or another namespace's branch, and a generated
secret that nobody reads or that is read but never pushed.
Why: [OpenBao behind External Secrets](../reference/decisions/openbao-behind-eso.md).

## Unsealing and configuration

- OpenBao unseals itself (`seal "static"`) with a 32-byte key that the OpenTofu unit `infra/<env>/openbao` creates,
  keeps in its state (`.state/`, readable only by you; Cloudflare R2 with state encryption from step 8c) and writes into
  Secret `openbao/openbao-unseal`. Losing the key loses everything OpenBao holds.
- On first start OpenBao configures itself from `platform/openbao/values.yaml` (`initialize` stanzas):
  - the KV v2 store `secret/` and Kubernetes auth;
  - the policies `apps` (read `secret/<namespace>/`), `writer` (push: `create`, `read`, `update` on
    `secret/<namespace>/generated/` only, because External Secrets reads before it writes; no `delete`), `infra` (the
    same everywhere except `generated/`), `snapshot` (read `sys/storage/raft/snapshot`), `rotator` (the scheduled
    rotation's paths), `ci-signer` and `ci-signing-publisher` (the CI's transit key) and `admin`;
  - the transit engine and its key `ci-signing`, with which the in-cluster CI signs images;
  - their roles: `apps` for every namespace's `default` service account, `writer` for `generated-secrets`', `infra` for
    `infra-secrets/openbao-infra`, `snapshot` for `openbao/openbao-snapshot` (the hourly raft snapshot), `rotator`
    for `secrets-rotation/secrets-rotation`, `ci-signer` for `ci/ci-signer`, `ci-signing-publisher` for
    `ci/ci-signing-public-key`, and `admin` for `openbao/openbao-admin`. They accept only service account tokens issued for audience `openbao` (the
    `SecretStore`s ask for it), so a token sent to OpenBao never works against the API server.
- These stanzas run only on an empty storage: editing them later changes nothing on a running OpenBao by
  itself. `lab secrets reconcile`, part of `just infra deploy production`, writes the policies and roles that differ
  ([in step with git](../how-to/operate/secrets.md#in-step-with-git)); in the sandbox run it with `--env sandbox`.
- No root token and no recovery keys exist.
- OpenBao's data is backed up as its hourly raft snapshot (CronJob `openbao/openbao-snapshot`, volume
  `openbao-snapshots`), copied off-site daily ([Backup and restore](../how-to/operate/backup-and-restore.md)). The snapshot
  is useless without the unseal key, and the Kopia password that encrypts the copies lives in OpenTofu's state, never
  only in OpenBao.

## Generated secrets

Random secrets (admin passwords and other random app secrets; kaniop generates the OAuth2 client secrets) are listed
in `platform/generated-secrets/values.yaml`. Each one is an external-secrets `Password` generator and a `PushSecret`
that runs it (`selector.generatorRef`) and writes the value to each of its `destinations` in OpenBao (`updatePolicy:
IfNotExists`): every reconcile (hourly, a force-sync, an ESO restart) generates a value and writes it only where none
exists, so an existing value never changes and a missing one (an OpenBao that lost its data, a rotation) is written
within the hour. The destinations of a first push all get the same value. Namespace `generated-secrets` holds no
Secret: OpenBao's value is the only one. (Until step 8e a Secret in `global-secrets` held a copy: ESO's
`refreshPolicy: CreatedOnce` regenerates under a stale cache, so the copy could differ from what every app reads.)


A value two namespaces need is pushed to both branches (`destinations`), so no namespace reads another's.

Every secret the repository makes, generated or not, has an entry in a catalog (`cli/internal/rotate/catalog.yaml`):
where it lives, who reads it, how it is replaced and how often. `lab secrets rotate` and the daily CronJob work from
it, and `lab secrets check` fails a secret that has no entry.
Why: [Every secret in a rotation catalog](../reference/decisions/rotation-catalog.md).
