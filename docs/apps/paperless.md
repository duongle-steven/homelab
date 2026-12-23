# paperless

Every paper in one place, and found again in seconds: bills, receipts, contracts, warranties, screenshots of bank
transfers. You take a picture, paperless **reads the text in it**, and months later you find it by typing a word that was
on it.

You need [an account](account.md) in the group `documents`. **What you upload is private to you**: other people do not
see it, except the admins.

## The first time

1. Open `paperless.<domain>` and press **Kanidm**, under "or sign in via". Leave the username and password fields empty.
2. Confirm with your passkey. The dashboard opens.
3. Press **Start the tour** if you want paperless to show you around.

## Put a paper in

1. **Scan it with your phone**, which straightens it and makes a PDF: on an iPhone, the Files or Notes app → **Scan
   Documents**; on Android, the Google Drive app → **Scan**. One paper, one PDF, even with several pages.
2. **Upload it**: open `paperless.<domain>` in the phone's browser and press **Upload** at the top. On a computer, drop
   the file anywhere on the page.
3. Wait half a minute. A message says it was added, with **Open document**.

A screenshot or a PDF you received by email goes in the same way.

## Tidy it (a minute, and worth it)

Open the document. The paper is on the right, what paperless knows about it on the left:

| Field | What to put in |
|---|---|
| **Title** | what you would call it: "Electricity, December 2026" |
| **Date created** | the date on the paper. paperless reads it from the text; check it |
| **Correspondent** | who it comes from: EVN, the bank, the landlord |
| **Document type** | bill, contract, receipt… |
| **Tags** | anything else you group by: *car*, *house*, *tax 2026* |

The **+** beside a field makes a new one. Press **Save** when done. Once you have filled in a good number of papers,
paperless starts to fill in the fields by itself, from what you chose before.

### A list of what is still to tidy

paperless can mark every new paper until you have looked at it:

1. Open **Tags** on the left, press **Create**, and name the tag *Inbox*.
2. Tick **Inbox tag**, and press **Save**.

Every paper you upload from then on gets that tag. When you have tidied one, take the tag off it.

## Find it again

Type in the search box at the top: a name, an amount, any word on the paper. You can leave out the accents: `dien` also
finds `điện`. Several words find the papers that have all of them.

For a list rather than one paper, open **Documents** and choose a tag, a correspondent, a type or dates above it. To keep
a list you often use, press **Views** and save it: it can then stay on your dashboard.

## Give it to someone

- **To anyone at home, for a while:** open the document, press **Send → Share Links**, choose how long it should work and
  press **Create**. Whoever has the link can open that one paper, without an account, but only at home or through
  Tailscale.
- **To someone outside:** press **Download** and send them the file.
- **To another person here, for good:** ask an admin. Only they can let someone else see your document in paperless.

## Delete, and get it back

Press **Delete** on the document, then **Move to trash**. It stays in **Trash**, on the left, for 30 days: press
**Restore** there to get it back.

## On a phone

It is a web page: open it in the phone's browser and choose **Add to Home Screen**. The paperless apps in the app stores
do not work here: they cannot sign in with a passkey.

## If something goes wrong

| What you see | What to do |
|---|---|
| The upload fails, or nothing appears after a few minutes | Press the bell at the top for the reason, or open **Tasks** on the left, and tell an admin |
| "It is a duplicate" | That same file is already in paperless: search for it, and look in **Trash** |
| A search does not find a paper you know is there | Open it and look at **Content**: a blurred photo gives wrong text. Scan it again, flatter and in better light |

Uploads are not checked for viruses yet.

## For admins

- Members of `admins` are paperless superusers: they see every document, and only they have the **Permissions** tab that
  shares one with somebody. Groups come from Kanidm at every sign-in, so a group set by hand in paperless does not last.
- **OCR** reads Vietnamese first, then English (`PAPERLESS_OCR_LANGUAGE: vie+eng`). The Vietnamese model comes from the
  signed image `homelab-tessdata-vie` ([supply chain](../how-to/operate/supply-chain.md)), copied beside the image's own
  models at every start. For documents added before it, use **Actions → Reprocess**.
- Papers waiting to be read are queued in the pod's Redis, which keeps nothing on disk: after a restart of paperless,
  upload again what had not been added yet. Papers already added are safe.
- Uploading by email is off: the cluster reaches no mail server.
- Backup class manual: hourly copies for two days, off-site only with `lab backup push`.
