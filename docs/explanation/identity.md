# Identity

Who a person is, which groups they are in, and how each app learns it. The steps (adding a person, granting a group,
a lost passkey, offboarding) are in [User onboarding](../how-to/extend/onboard-a-user.md).

## One identity provider

Kanidm (`platform/kanidm`) is the only place a person signs in. Every app that can trusts it through OpenID Connect,
with its own OAuth2 client. The kaniop operator manages Kanidm from git:

- Groups are `KanidmGroup` resources.
- Clients are `KanidmOAuth2Client` resources, each in its app's own namespace.
- kaniop writes each client's secret into a Secret in that namespace (`<client>-kanidm-oauth2-credentials`), where the
  app reads it.

Kanidm requires PKCE, so every client sends one.

kaniop starts only once the mesh serves its namespace (`platform/kanidm`'s hook `wait-for-mesh`, before each sync, ten
minutes at most). It waits for the API server's answers without a timeout, so one lost on the way, as when the mesh
takes over a running pod, leaves that group or client stuck until kaniop restarts. A cut in the network of a running
cluster can still do it: [User onboarding](../how-to/extend/onboard-a-user.md#everyone-gets-access-denied) says what to
do.

People are not in git. An admin creates each one with `scripts/onboard-user`, as Kanidm's `idm_admin`. A production
group declares no `members`, because a declared list would replace the whole membership at each reconcile.
Why: [Kanidm for every app](../reference/decisions/kanidm-oidc.md).

## Groups

Two kinds of group decide what a person reaches.

The **role groups** are `homelab-admins`, `homelab-editors` and `homelab-users`. The admin tools (Grafana, Argo CD,
Argo Workflows, Kargo, Forgejo, zot, Backstage) read them from the claim `homelab_groups`. Each client's `claimMap`
sends the groups' short names, without Kanidm's `@<domain>` suffix (`homelab-admins`,
`homelab-editors`, `homelab-users`), and each tool maps them to its own roles. Kiali admits
`homelab-admins` only, through its client's `scopeMap`.

The **access groups** are `homelab-budget`, `homelab-documents` and `homelab-files`. An app holding personal data
(Actual Budget, paperless, OpenCloud) admits only its access group, through its client's `scopeMap`. A person outside
that group never gets a token for the app, whatever their role.

Some apps of the catalog keep accounts of their own instead of Kanidm's. Their pages say how to sign in.

## Passkeys only

Every homelab group requires a passkey (`credentialTypeMinimum: passkey`): no password, no TOTP. The sandbox has the
same rule. Its tests enrol a software passkey through Kanidm's credential update API and sign in through Chrome's
virtual authenticator, so every run proves the policy. A person who loses their passkeys gets a new reset link.
Why: [Passkeys only](../reference/decisions/passkeys-only.md).

## Kanidm's own accounts

Kanidm has two built-in accounts beside the people:

- `idm_admin` manages identities: people, groups and reset links.
- `admin` manages the server itself: clients, the domain, the account policy.

Splitting the two means a script that adds people cannot change how sign-in works, and the reverse. Neither account is
in a homelab group, so no app lets them in. A person in `homelab-admins` administers the apps, not Kanidm.
