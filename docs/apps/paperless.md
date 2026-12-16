# paperless

The record of every paper: receipts, bills, contracts, transfer screenshots. paperless reads the text (OCR), keeps
the original and an archived PDF, and makes everything searchable by text, date, tag, correspondent and type.

- **Who:** the Kanidm group `documents`. Members of `admins` are also paperless superusers.
- **Where:** `paperless.<domain>`, home LAN or tailnet.

## First sign-in

Sign in with Kanidm: your paperless account is created then, with the permissions of the paperless group
`documents`. Groups are taken from Kanidm at every sign-in, so a group set by hand in paperless does not last.

## Getting a paper in

There is no scanner: a phone is the scanner.

1. Photograph the paper with the phone's own document scanner (iOS: Notes or Files → Scan Documents; Android: Google
   Drive's scan or the camera's document mode), which straightens and crops it into a PDF.
2. Upload it: on `paperless.<domain>`, drag the file onto the dashboard or use **Upload**, from the phone's browser
   or a computer.
3. paperless OCRs it, guesses its date, correspondent and tags, and it appears in the inbox. Check the guesses, fix
   them, and remove the inbox tag. The guesses improve as you correct them.

A screenshot (a bank transfer) uploads the same way.

## Finding it again

Search with the box at the top (the text inside documents included), or filter the documents list by tag,
correspondent, type and date. Save a filter you use often as a view on the dashboard.

## On a phone

A web page: "Add to Home Screen". The community apps (Paperless Mobile, Swift Paperless) cannot sign in through
Kanidm; they would need an API token from your paperless profile, which has not been tried here.

## Your data

Backup class manual: snapshotted hourly for two days, off-site only when an admin runs a backup. Ask for one after
uploading something important.

## OCR

paperless reads Vietnamese first, then English (`PAPERLESS_OCR_LANGUAGE: vie+eng`). Tesseract's Vietnamese model is
not in paperless's image: it comes from the signed image `homelab-tessdata-vie` ([supply chain](../how-to/operate/supply-chain.md)),
mounted as an image volume, and an initContainer copies it beside the image's own models at every start. Documents
added before this read English only: run paperless's "Redo OCR" on them to search their Vietnamese text.

## Limits

- No email inbox yet: mail rules need the cluster to reach a mail server, which it does not.
- Uploads are not scanned for malware yet.
