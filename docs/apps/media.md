# Films and shows

Watch the homelab's films and shows on a TV, a phone or a computer with **Jellyfin**, and ask for new ones with
**Seerr**. Both are optional: they are not on your start page if they are not installed.

They have **accounts of their own**, not the one of the other apps: ask an admin for a username and password.

## Watch

1. Open `jellyfin.<domain>` in a browser and sign in.
2. Choose a film or an episode and press play. While it plays, the buttons at the bottom change the subtitles, the sound
   track and the quality.

**On a phone or a TV**, install the **Jellyfin** app. When it asks for a server, enter `https://jellyfin.<domain>`. The
device must be at home, or have Tailscale on.

## Ask for something new

1. Open `jellyseerr.<domain>` and sign in with your **Jellyfin** account.
2. Search for the title and press **Request**.
3. An admin may have to approve it. Once it is there, it appears in Jellyfin.

## If something goes wrong

| What you see | What to do |
|---|---|
| It stops to load again and again | Lower the quality in the player, or move closer to the Wi-Fi |
| The TV app cannot find the server | Type the address in full, with `https://`, and check the TV is on the home network |
| A subtitle is missing or wrong | Try another one in the player, then tell an admin |

## For admins

Setting them up, and the accounts: [media management](../how-to/operate/media-management.md). Nothing here is backed up.
