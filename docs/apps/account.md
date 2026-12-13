# Your account

Every app signs you in with one account in Kanidm (`auth.<domain>`), the homelab's identity server, and that account
signs in with **passkeys only**: no password, no code from an app.

## Getting one

Ask an admin, giving your full name, a username and an email address. They send a link (or a QR code): open it on
your phone or laptop and create a passkey there. The passkey lives in your phone's keychain (iCloud Keychain, Google
Password Manager) or a password manager such as 1Password or Bitwarden.

**Add a second passkey** on another device, from the same link or later from Kanidm's profile page: with one, a lost
phone locks you out until an admin sends a new link.

## Signing in to an app

Open the app, choose to sign in with Kanidm (or SSO), and confirm with your passkey. The first time, Kanidm may ask
you to allow the app to see your name, email and groups.

## What you can open

What you can open depends on your groups, which only an admin changes:

- Everyone with an account: Matrix. Your role group (`admins`, `editors` or `users`) sets what you can do in the admin
  tools.
- `budget`: Actual Budget. `documents`: paperless. `files`: OpenCloud.

An app that sends you back with an error after Kanidm is usually one your groups do not include: ask an admin.

## Lost every passkey

An admin sends a new link (`scripts/onboard-user --reset`, in [user onboarding](../getting-started/user-onboarding.md)).
Your data in the apps stays: only the way you sign in changes.
