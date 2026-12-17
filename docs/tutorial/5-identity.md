# 5. Identity

## What this layer does

One account per person, in Kanidm, and every app signs that person in through it with OpenID Connect. People sign in
with passkeys only.

- **Kanidm** (`platform/kanidm`) is the identity server, at `auth.<domain>`.
- **kaniop**, its operator, manages it from git: groups are `KanidmGroup`s, and every app's OAuth2 client is a
  `KanidmOAuth2Client` in the app's own namespace. kaniop writes the client's secret into that namespace, as Secret
  `<client>-kanidm-oauth2-credentials`, where the app reads it.
- **Groups decide what a person reaches.** The role groups `homelab-admins`, `homelab-editors` and `homelab-users`
  reach the admin tools, which read them from the claim `homelab_groups`. The access groups `homelab-budget`,
  `homelab-documents` and `homelab-files` are the only way into the apps holding personal data.
- **People are not in git.** An admin creates each one with `scripts/onboard-user`, which prints a link where the
  person adds a passkey.

It needs chapter 3's Gateway (sign-in is a page at `auth.<domain>`) and cert-manager's certificate; kaniop generates
Kanidm's own admin credentials, so it reads nothing from OpenBao. Every
admin tool of the later chapters signs in through it.

## Where it lives

1. `platform/kanidm/templates/groups.yaml`: the six groups and their passkey policy.
2. `platform/kanidm/values.yaml`: `oauth2ClientNamespaces`, the namespaces whose clients kaniop accepts.
3. A client: `system/argocd-config/templates/kanidm-client.yaml` (its redirect, `claimMap` and `scopeMap`), and
   where Argo CD reads the secret (`system/argocd/values.yaml`, `$argocd-kanidm-oauth2-credentials:CLIENT_SECRET`).
4. `scripts/onboard-user`: adding a person, granting a group, a reset link.

## See it run

```sh
just dev --tests 'identity'
```

Kanidm is at <https://auth.127-0-0-1.nip.io>. The sandbox has test accounts, one per role, whose passkeys only the
tests hold; to sign in as one yourself, give it a passkey of your own
([the sandbox's identity](../how-to/install/sandbox.md#identity)), then open Argo CD and choose **Log in via Kanidm**.

The specs show the rest: `IdentityLogin` signs each test account in and checks its groups, `IdentityDenied` sees an
account in no homelab group refused, and `IdentityPasskeyPolicy` checks every group requires a passkey
(`test/e2e/identity_test.go`).

## Check yourself

??? question "Why does every app sign in through Kanidm, each with its own client?"

    One place to add, change and remove a person, and one sign-in to protect. A client per app means each app gets
    only the groups and scopes it needs, and one app's secret opens no other. See
    [Kanidm for every app](../reference/decisions/kanidm-oidc.md).

??? question "Why passkeys only, with no password fallback?"

    A passkey cannot be phished or reused on another site, and a fallback password would be the weak path an
    attacker takes. See [Passkeys only](../reference/decisions/passkeys-only.md).

??? question "Why does a production group declare no members in git?"

    A declared list replaces the whole membership at every reconcile: anyone added by hand would be removed. People
    and their groups stay out of the public repository and are managed with `scripts/onboard-user`. See
    [Kanidm for every app](../reference/decisions/kanidm-oidc.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/5-identity/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/5-identity/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/5-identity/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/5-identity/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/5-identity/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/5-identity/sandbox-3.sh"
```

## Next

[6. Policy and security](6-policy-and-security.md): what a workload may be, and what watches it. The whole picture of this chapter is
[Identity](../explanation/identity.md); adding a person and a lost passkey are in
[User onboarding](../how-to/extend/onboard-a-user.md), and what a person sees is [Your account](../apps/account.md).
