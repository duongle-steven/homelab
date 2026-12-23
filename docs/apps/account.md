# Your account

One account opens every app. It lives in Kanidm (`auth.<domain>`) and has **no password**: you sign in with a
**passkey**, which is your phone or computer recognising your fingerprint, your face or its PIN.

## The first time

1. Give an admin your full name, a username and an email address.
2. The admin sends you a link or a QR code. Open it on the device you use most, usually your phone. It works for a
   limited time, so do it soon.
3. Press **Add Passkey**, give it a name you will recognise ("Lan's phone"), and confirm with your fingerprint, face or
   PIN.
4. Press **Save Changes**. Without it, nothing is kept.

Your phone stores the passkey with its other passwords (iCloud Keychain, Google Password Manager) or in a password
manager such as 1Password or Bitwarden, so it follows you to your next phone.

### Add a second passkey

Do it the same day: with only one, losing it locks you out until an admin helps.

1. On a device where you are signed in, open `auth.<domain>`.
2. Choose **Profile**, then **Credentials**. Confirm with your passkey if it asks.
3. Press **Add Passkey**. To put it on another device, choose the option to use a phone or tablet, and scan the QR code
   with that device.
4. Press **Save Changes**.

## Signing in to an app

1. Open the app and press its sign-in button (**Kanidm**, **OpenID** or **Homelab**, depending on the app).
2. The first time, enter your username and press **Begin**, then confirm with your passkey. Tick **Remember My Username**
   to skip typing it next time.
3. The first time in each app, Kanidm asks whether the app may see your name, email and groups: allow it.

After that, the other apps usually let you in without asking again, for as long as you stay signed in to Kanidm.
`auth.<domain>` also lists the apps your account can open, under **Applications**.

**On a computer without your passkey**, choose the option to use a phone, scan the QR code with your phone and confirm
there. Both need Bluetooth on.

## If something goes wrong

| What you see | What to do |
|---|---|
| "Access Denied" | The app needs a group you are not in: ask an admin |
| The browser says it has no passkey for this site | You are on another device or browser: use your phone through the QR code |
| You lost your phone, and your passkey was only there | Ask an admin for a new link. Everything you have in the apps is still there |
| A device with your passkey was stolen | **Profile → Credentials**, **Remove** that passkey, **Save Changes**. Tell an admin too |

## For admins

- Creating a person, and a new link after a lost passkey (`scripts/onboard-user --reset`):
  [user onboarding](../how-to/extend/onboard-a-user.md).
- What a person can open depends on their groups: everyone gets Matrix; `budget` opens Actual Budget, `documents`
  paperless, `files` OpenCloud. The role groups `admins`, `editors` and `users` set what someone may do in the admin
  tools.
