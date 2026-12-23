# Actual Budget

Know where the money goes, and decide where it should go. You tell Actual how much money you have, share it out over
categories (food, rent, savings) at the start of the month, and record what you spend. At any moment it shows what is
**left** in each category.

It works like envelopes with cash in them: you can only share out money you already have.

You need [an account](account.md) in the group `budget`. Actual can also be shared: a couple can keep one budget.

## The first time

1. Open `budget.<domain>` and press **Sign in with OpenID**. Confirm with your passkey.
2. Press **Start budgeting**. A budget called *My Finances* opens, with a few categories ready. To open one that somebody
   shared with you instead, choose it in the list of files.
3. Set the numbers up in **Settings** (left side): under **Formatting**, choose the date format, and turn on
   **Hide decimal places** if you count in đồng.

### Add your accounts

An account is a place where money is: a bank account, an e-wallet, the cash in your purse.

1. Press **+ Add account** at the bottom left, then **Create a local account**.
2. Give it a name (*Vietcombank*, *Cash*) and, as **Balance**, what is in it today.
3. Tick **Off budget** only for money you do not spend from, such as a long-term deposit.
4. Press **Create**.

The money you entered now shows at the top of **Budget** as **To Budget**: it is waiting for you to give it a job.

## Every month: share the money out

1. Open **Budget**.
2. Click the number in the **Budgeted** column beside a category, type an amount and press Enter.
3. Carry on until **To Budget** is **0**. If it turns to **Overbudgeted**, you shared out more than you have: lower
   something.

What is left at the end of the month stays in its category for the next one. Rename a category by clicking its name;
**Add group** makes a new group, and the **+** on a group adds a category to it.

**Spent too much in one category?** Click its **Balance** and move money from another. If you leave it, Actual takes the
overspending out of next month.

## Record what you spend

### By hand

1. Click the account on the left, then **Add New**.
2. Fill in the date, the payee (who you paid), the category, and the amount under **Payment**, or under **Deposit** for
   money coming in.
3. Press **Add**.

For your salary, choose the category **Income**: it then appears in **To Budget**, ready to share out.

### From your bank's statement

Banks in Vietnam do not connect to Actual, but most let you download a statement.

1. On the bank's website, download the statement as **CSV** (or OFX, QFX or QIF). If it only offers Excel, open it and
   save it as CSV.
2. In Actual, open the account and press **Import**, then choose the file.
3. Check the preview. Under **CSV fields**, say which column is the date, the payee and the amount. Under
   **Date format**, choose `DD/MM/YYYY` if days and months are swapped.
4. If money you spent shows as positive, tick **Flip amount**. If the bank has one column for money in and one for money
   out, tick **Split amount into separate inflow/outflow columns**.
5. Press **Import … transactions**.
6. Click **Categorize** beside each new line and choose its category.

Importing a statement that overlaps the last one is fine: Actual recognises what it already has.

### Moving money between your own accounts

It is not spending. Add a transaction, and as payee choose the **other account**: Actual writes both sides.

### Check it against the bank

Now and then, open the account, press the **padlock** above the list and type the balance your bank shows. Actual tells
you the difference: usually a payment you forgot.

**Keep the proof:** put the receipt or the transfer's screenshot in [paperless](paperless.md), and paste its link into
the transaction's **Notes**.

## Share a budget

1. The other person signs in to `budget.<domain>` once, so Actual knows them.
2. Open your budget, click **Server online** at the top right and choose **User Access Management**.
3. Tick **Access** beside their name.

They then see the budget in their list of files, and both of you can change it.

## On a phone

Open `budget.<domain>` in the phone's browser and choose **Add to Home Screen**. The **Transaction** button at the bottom
records a payment in a few seconds, right at the till. It works without a connection too, and catches up when it is back.

## If something goes wrong

| What you see | What to do |
|---|---|
| "Too many requests, please try again later" | You tried to sign in several times in a row: wait a few minutes |
| Your phone and computer show different numbers | Press the two round arrows at the top (sync), and check the phone is at home or on Tailscale |
| You changed something by mistake | Press Ctrl+Z (Cmd+Z on a Mac) |
| You want a copy of your own | **Settings → Export data** gives a zip that any Actual can open |

## For admins

- **The first person to sign in becomes the server's owner**, who manages every user and budget file: claim it before
  anyone else signs in ([user onboarding](../how-to/extend/onboard-a-user.md)).
- Backup class manual: hourly copies for two days, off-site only with `lab backup push`.
