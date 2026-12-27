# Matrix (chat)

Private chat for the household: one to one, or in groups, with pictures and files. Messages stay on the homelab. In an
encrypted chat (a padlock marks it) only the people in it can read them, not even an admin. You use it through an app
called **FluffyChat**.

You need [an account](account.md), nothing else. You can chat only with people who have one here.

## The first time

1. Open `chat.<domain>` and press **Sign in**.
2. The homelab's own server, `matrix.<domain>`, is already chosen in the list. Press **Continue**, and **Continue** again
   when it asks to use that address.
3. Choose **Homelab**. A window opens: sign in with your passkey, then press **Continue** on "Continue sign-in".
4. FluffyChat asks for a **new passphrase** ("Set Up Crypto Identity"). Do not skip it, see below.
5. It then shows a **recovery key**. Copy it, or tick **Save as file**, and press **Continue**.

!!! warning "Keep the passphrase and the recovery key"

    Your encrypted messages are locked with keys that only your devices have. On a new phone, the passphrase or the recovery key
    is the only way to read your old messages: nobody can reset it, not even an admin. Put both in your password manager
    now.

## Start a chat

1. Press the **pencil button** at the bottom left.
2. In **Search for @users…**, type the person's **whole ID**: `@` + their username + `:matrix.<domain>`, for example
   `@lan:matrix.<domain>`. The username alone finds nobody you have not chatted with yet.
3. Choose them and write. They must have signed in to the chat once.

Your own ID is under the search box, and beside it a **QR code** the other person can scan instead: the easiest way when
you sit together.

For a group: the pencil button, then **Create group**, and invite people by their ID. Leave encryption on: it cannot be
turned off later, and without it the server can read the messages.

## On a phone

1. Install **FluffyChat** from the App Store or Google Play. F-Droid's version has no Google services, so it gets no
   notifications here.
2. Press **Sign in**, type `matrix.<domain>` in the search box at the top and choose it. The list shows public servers
   you do not want.
3. Choose **Homelab** and sign in with your passkey.
4. Enter your passphrase or recovery key when it asks, to read your older messages.
5. Allow notifications when it asks.

Away from home, Tailscale must be on, or messages wait until it is: without it a notification says only that there is a
new message, not who wrote or what.

## If something goes wrong

| What you see | What to do |
|---|---|
| "No user could be found" | Type the whole ID, with `:matrix.<domain>`, and check they have signed in once |
| No notification on the phone | Allow FluffyChat's notifications in the phone's settings, then open the app once |
| Old messages cannot be read on a new device | Enter your passphrase or recovery key in the app's settings, under chat backup |
| You lost both the passphrase and the recovery key | Read or save what you need on a device that still shows the messages, then set up a new backup there |

Files sent in a chat are not checked for viruses: open them with the usual care.

## For admins

- **The first person ever to sign in becomes the server's admin**: sign in before you tell anyone about it
  ([user onboarding](../how-to/extend/onboard-a-user.md)).
- The server is tuwunel. Federation is off, so nobody outside the homelab can be reached, and there is no bridge to other
  messengers.
- Notifications go through FluffyChat's push server (`push.fluffychat.im`), then Google's or Apple's: the reason the
  namespace may call the internet (`system/egress/values.yaml`). They see the device's token, the room's and the message's
  ids, the unread count and when, never the text or the sender: the phone fetches the message itself from here.
- Backup class daily: messages and media are copied off-site every night. Encrypted chats stay encrypted there.
