# Matrix (chat)

Chat between the household's accounts: direct messages, group rooms, pictures and files. The server is tuwunel, the
web client FluffyChat at `chat.<domain>`.

- **Who:** everyone with a Kanidm account.
- **Where:** home LAN or tailnet only. Federation is off: you chat only with the homelab's accounts, not with other
  Matrix servers.

## First sign-in

Open `chat.<domain>` and sign in with Kanidm. **The first person ever to sign in becomes the server's admin**, so an
admin signs in before anyone else is told about it ([user onboarding](../getting-started/user-onboarding.md)).

## On a phone

Install [FluffyChat](https://fluffychat.im) (Android, iOS), set the server to `matrix.<domain>` and sign in with
Kanidm (SSO). Away from home, Tailscale must be on.

## Your data

Messages and media are copied off-site every night (backup class daily). FluffyChat keeps your encryption keys on
the device: set up its key backup (a recovery key) so a new phone can read old encrypted messages.

## Limits

- Files sent in a chat are not scanned for malware: open attachments from others with the usual care.
- There is no bridge to other messengers.
