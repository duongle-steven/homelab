# Passkeys for every person

12b-3a, step 3 (after the nodes' egress to the family network). The threat model's G3
(`docs/superpowers/specs/2026-11-14-threat-model-design.md`) asks for passkeys only for every person: Kanidm is the door to every app,
and a password plus TOTP can be phished, a passkey cannot. Today no group sets a policy, so Kanidm's default (MFA for persons) lets a
password plus TOTP in.

## Decided *(user, 2026-12-02)*

- Every person signs in with a passkey: no password, no TOTP-only sign-in. *(user: "passkeys are faster than TOTP anyway")*
- The sandbox runs the same policy and its tests sign in with a passkey (approach 1 below).

## Approaches

1. **The sandbox requires passkeys too, the tests use a software passkey (chosen).** The sandbox runs production's policy, as it runs
   Kyverno Enforce; every SSO spec proves the passkey path. Costs a rewrite of the identity helpers every SSO spec shares.
2. **The sandbox stays at `mfa`, only production requires `passkey`.** Quick, but the first passkey sign-in ever checked is the family's,
   in production.
3. **A test-only group requires passkeys, the real groups stay at `mfa` in the sandbox.** One spec proves the mechanism, but the sandbox
   differs from production exactly where this step wants proof.

## Design

- **The policy.** `platform/kanidm/templates/groups.yaml` gives each of the six groups (`homelab-admins`, `homelab-editors`,
  `homelab-users`, `homelab-budget`, `homelab-documents`, `homelab-files`) `accountPolicy.credentialTypeMinimum: passkey`, in every
  environment, no values switch. Kanidm applies the strictest minimum across a person's groups, and a person in none of them reaches
  no app. `idm_all_persons` (built in, not kaniop's) keeps Kanidm's default. `admin` and `idm_admin` are service accounts with a
  password, untouched: they sign in wherever Kanidm answers (the LAN and the tailnet), so their passwords stay a way past the
  passkeys; their passwords live only in Secret `kanidm/kanidm-admin-passwords`, and closing that door is tracked in
  `docs/superpowers/deferred-minors.md` (before step 13 publishes Kanidm).
- **The tests' passkey.** `enrol` registers a passkey through Kanidm's credential update API (`passkeyinit`, then `passkeyfinish` with an
  attestation a Go software authenticator makes: `github.com/descope/virtualwebauthn` v1.0.5, which signs ES256 with packed
  self-attestation (Kanidm 1.11 accepts it), sets the user-verified flag and keeps its key as PKCS8, the form Chrome's `addCredential` takes). Should it fall short,
  a repository of our own for that authenticator is fine *(user, 2026-12-02)*. The stored credentials (Secret `kanidm/identity-test-credentials`) hold the
  credential id and its private key instead of a password and a TOTP secret.
- **The browser.** `kanidmLogin` adds a CDP virtual authenticator to the browser it signs in with (`WebAuthn.enable`,
  `addVirtualAuthenticator`: CTAP2, internal transport, resident keys, user verification on and verified), loads the account's key
  with `WebAuthn.addCredential` and follows Kanidm's passkey step instead of TOTP and password. The sign count given to `addCredential` grows across runs
  (the current Unix time), so a fresh browser never presents a lower counter than Kanidm saw.
- **Every account.** `dev-outsider` (in no group) gets a passkey too, so the helpers have one sign-in path.
- **A sandbox built before this step.** Stored credentials of the old shape are replaced: the helper asks Kanidm for a new reset token
  as `idm_admin` (its password from `kanidm-admin-passwords`) and enrols a passkey; no `just dev-fresh` needed.
- **The proof.** A spec in the identity family checks, for a member of each kind of group (`dev-admin`, `dev-viewer`), that Kanidm
  reports `credential_type_minimum` `passkey` on the groups and that a credential update session refuses a password, and every SSO
  spec signs in with the passkey. An offline test asserts the rendered groups carry the policy.
- **Recovery.** A lost device: an admin runs `scripts/onboard-user`'s reset step for that person and they enrol a new passkey from the
  link. A second passkey per person (another phone or a security key) is advised in the onboarding guide.
- **Docs.** `docs/getting-started/user-onboarding.md` (passkey only, the second-device advice), the threat model's G3, `CLAUDE.md`'s
  12b-3a line.

## Left to the builder

- Kanidm 1.11's exact login page for a passkey-only account (a button or a conditional prompt) and the selectors it needs.
- Whether Kanidm's credential update refuses the password at `password` or at `_commit`: the proof asserts whichever, with the reason.
- Whether `attested_passkey` is worth it later: it needs a list of accepted authenticator models; not now.

## Limits

- A person who loses every passkey is locked out until an admin issues a reset link: accepted, and the reason for the second-device advice.
- Admin tools signed in before the switch keep their sessions until they expire.
- kaniop sets the policy but does not remove it when `accountPolicy` leaves the `KanidmGroup` (seen on the sandbox): a rollback also
  deletes `credential_type_minimum` from each group as `idm_admin`.
