# OpenCloud (files)

Your own drive, like Google Drive or OneDrive, on the homelab: keep files and folders, open them from any device, and
share them.

You need [an account](account.md) in the group `files`. Your files are private until you share them.

## The first time

1. Open `drive.<domain>` and sign in with your passkey.
2. Kanidm asks once whether OpenCloud may see your name and groups: allow it.

Your empty **Personal** folder opens.

## Everyday tasks

**Put files in.** Drag them onto the page, or press **+ New** at the top left and choose **Files Upload** or **Folder
Upload**.

**Make a folder.** **+ New → Folder**, type a name.

**Open, rename, move, delete.** Press the **three dots** on a file: everything you can do with it is there. PDFs,
pictures and text open in the browser. Word, Excel and PowerPoint files do not: use **Download**, change them on your
computer, and upload them again.

**Find a file.** Type part of its name in the search box at the top.

## Share

### With someone who has an account

1. Press the **three dots** on the file or folder, then **Share**.
2. Type their name in the box and choose them.
3. Choose **Can view** (look and download) or **Can edit** (change it too).
4. Press **Share**.

They find it under **Shares**, on the left, after signing in to OpenCloud at least once. To stop sharing, open **Share**
again and use the three dots beside their name.

### With a link

For someone at home without an account:

1. **Three dots → Share → Add link**.
2. OpenCloud makes a **password**. Copy it now, then press **Copy link**.
3. Send the link and the password separately.

The link works only at home or through Tailscale. For someone outside, send the file itself.

## Get something back

- **Deleted:** open **Deleted files** on the left, and choose **Restore** on the file. It goes back where it was.
- **Changed by mistake:** press the three dots → **Details → Versions**: OpenCloud keeps the older versions of a file.

## On a phone and on a computer

Use the web page. On a phone, choose **Add to Home Screen** in the browser's menu. OpenCloud's own apps for phones and
computers **cannot sign in here yet**, so files do not sync to a folder on your computer, and photos do not upload by
themselves.

## If something goes wrong

| What you see | What to do |
|---|---|
| The person you want to share with does not appear | They have not signed in to OpenCloud yet, or are not in the group `files` |
| An upload stops halfway | Check the Wi-Fi or Tailscale, and upload it again |
| You cannot make a space | Only an admin can: ask them for one when a group needs a shared folder nobody owns |

Uploads are not checked for viruses yet.

## For admins

- Members of `admins` get OpenCloud's Admin role, everyone else User; the role follows the groups at every sign-in.
- The apps need Kanidm clients of their own, planned but not done.
- Files are stored in OpenCloud's own layout, not as plain files: get them out through OpenCloud itself.
- When someone leaves, their files stay until you delete their account in OpenCloud.
- Backup class manual: hourly copies for two days, off-site only with `lab backup push`.
