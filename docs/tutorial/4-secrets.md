# 4. Secrets

## What this layer does

Every password, token and key the cluster uses lives in OpenBao, and nowhere in git, with one exception: Kanidm's
OAuth2 client secrets (chapter 5). A component never talks to OpenBao itself: External Secrets (ESO) reads the value and writes the Secret the component mounts.

- **OpenBao** (`platform/openbao`) keeps the values in its KV store `secret/`, each namespace in its own branch,
  `secret/<namespace>/`. It unseals itself with a key that OpenTofu made (`infra/<env>/openbao`), and configures its
  policies and roles from its values on first start.
- **A `SecretStore` `openbao` in every namespace** (`system/secret-store`) signs in to OpenBao as that namespace's
  service account, with OpenBao's role `apps`: it reads its own branch and nothing else.
- **`ExternalSecret`s** name the keys to read and the Secret to write.
- **Values come from two places:** random ones are generated in the cluster (`platform/generated-secrets`: a
  generator and a `PushSecret` per value, written once into the OpenBao branch of every namespace that reads it), and
  OpenTofu's (Cloudflare's tokens, the backup credentials) are pushed by `platform/infra-secrets`. Kanidm's client
  secrets never pass through OpenBao: kaniop writes them straight into each client's namespace (chapter 5).

It needs chapter 2's Argo CD and chapter 3's mesh (ESO reaches OpenBao through it). Every later chapter's credentials
come through it.

## Where it lives

1. `platform/openbao/values.yaml`: the `initialize` stanzas (the KV store, Kubernetes sign-in, the policies and roles).
2. `system/secret-store/templates/secret-store.yaml`: the store every namespace gets.
3. `platform/generated-secrets/values.yaml`: every generated value and the namespaces it goes to.
4. An `ExternalSecret`: `system/argocd-config/templates/backstage-account.yaml`.
5. `cli/internal/rotate/catalog.yaml`: every secret the repository makes, how it is replaced and how often.
6. `scripts/check-secret-stores`: the basic check on stores and keys.

## See it run

```sh
just dev --tests 'smoke'
```

OpenBao, External Secrets and the generated secrets are in the core. The chapter's own specs, `just dev --tests
'secrets'`, also check that the values reach their readers in other groups, so that run adds the groups
`metrics`, `observability`, `git` and `ci` (about 6.9Gi of the sandbox's 8Gi): run it on a machine with room to spare.

The wall between namespaces is the spec `SecretsNamespaceBranches` (`test/e2e/secrets_test.go`): it signs in as one
namespace and is refused another's branch. It runs commands inside OpenBao's pod, so it is named here rather than
copied as a command.

## Check yourself

??? question "Why do components read secrets through External Secrets instead of talking to OpenBao?"

    A component then needs no OpenBao client and no token: it mounts an ordinary Secret, and only ESO holds the
    sign-in. Each namespace's store reaches only its own branch, so one compromised namespace cannot read another's.
    See [OpenBao behind External Secrets](../reference/decisions/openbao-behind-eso.md).

??? question "Why does every secret need an entry in the rotation catalog?"

    A secret nobody listed is a secret nobody replaces: the catalog says where each lives, who reads it and how it is
    rotated, and `lab secrets check` fails a new one without an entry. See
    [Every secret in a rotation catalog](../reference/decisions/rotation-catalog.md).

??? question "What happens if OpenBao's unseal key is lost?"

    Everything OpenBao holds is lost with it: besides the cluster's own Secret `openbao/openbao-unseal`, its only copy
    is OpenTofu's encrypted state, and no root token or recovery key exists
    ([Unsealing and configuration](../explanation/secrets.md#unsealing-and-configuration)). See
    [OpenBao behind External Secrets](../reference/decisions/openbao-behind-eso.md) and
    [OpenTofu and Terragrunt](../reference/decisions/opentofu-and-terragrunt.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/4-secrets/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/4-secrets/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/4-secrets/offline-3.sh"
```

On your sandbox (statuses only: the tutorial never prints a secret's value):

```sh
--8<-- "docs/tutorial/checks/4-secrets/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/4-secrets/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/4-secrets/sandbox-3.sh"
```

## Next

[5. Identity](5-identity.md): who a person is and how each app learns it. The whole picture of this chapter is
[Secrets](../explanation/secrets.md); reading a value, emergency access and adding a secret are in
[Secrets: read, add, recover](../how-to/operate/secrets.md).
