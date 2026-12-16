# Passkeys are the only credential for people

Kanidm's six homelab groups set `credentialTypeMinimum: passkey` in every environment, so a person signs in only with
a passkey. Replaces: passwords with TOTP.

## Context

A password with TOTP can be phished: a fake sign-in page relays both. Passkeys are bound to the site's origin, so a
phishing page cannot use them, and they need nothing to remember.

## Decision

- `credentialTypeMinimum: passkey` on the homelab groups (`platform/kanidm/templates/groups.yaml`), the sandbox
  included.
- A lost passkey is replaced with a reset link: `scripts/onboard-user --reset`.
- The tests enrol a software passkey through Kanidm's credential update API and sign in through Chrome's virtual
  authenticator, so the sandbox proves the same policy.

## Alternatives considered

- **Password with TOTP:** phishable, and two things to keep.
- **Passkeys optional:** the weakest credential a person keeps decides.

## Consequences

- Every person needs a device or a password manager that holds passkeys.
- Removing the setting later needs a manual step: kaniop does not remove a policy whose field disappears.

## What would change it

Nothing expected; a device class people need that cannot hold passkeys.

## Sources

- [Kanidm passkeys](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md)
