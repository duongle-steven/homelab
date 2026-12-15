# Actual Budget

Envelope budgeting: each month you give every amount of money a job, and record what you spend against it. Actual
works in the browser and keeps a copy on the server, so several devices see the same budget.

- **Who:** the Kanidm group `budget`.
- **Where:** `budget.<domain>`, home LAN or tailnet.

## First sign-in

Sign in with OpenID (Kanidm). **The first person to sign in becomes the server owner**, who manages the other users
and every budget file: an admin claims it before anyone else ([user onboarding](../getting-started/user-onboarding.md)).
Then create a budget, or open the one you were given access to.

## Getting transactions in

Banks in Vietnam offer no bank sync with Actual. Download your statement from the bank's website or app (CSV, or OFX
where offered) and import it into the account (**Import** at the top of the account's transactions); Actual matches
columns on the first import and remembers them. Enter cash by hand.

Keep the receipt or transfer screenshot in [paperless](paperless.md) and paste the document's link into the
transaction's note: the budget says what, paperless proves it.

## On a phone

A web page: open it in the browser and choose "Add to Home Screen". It works offline and syncs when it is back.

## Your data

Backup class manual: snapshotted hourly for two days, off-site only when an admin runs a backup. Ask for one after a
big import. You can also export a budget yourself (**Settings → Export**), a zip you can keep anywhere.
