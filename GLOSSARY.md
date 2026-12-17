# Family Expense Manager

A household expense ledger used daily by a multi-generational family, stored entirely in the Admin's Google Drive.

## Language

### People

**Household**:
The family unit whose spending the app tracks. One Household per deployment; it keeps one or more Books.
_Avoid_: family, group, team

**Book**:
A separate set of Expenses, Categories and Receipts the Household keeps, with its own Ledger and Receipt Store. Members are shared across Books; nothing about money is. The first Book is Family; Home Build is the second.
_Avoid_: project, space, workspace, account

**Monthly Book**:
A Book whose Budgets are per calendar month. Family is one.

**Whole Book**:
A Book whose Budgets cover its whole life, and whose Expenses carry a Payee. Home Build is one. A Book is Monthly or Whole for good.
_Avoid_: project book, one-off book

**Member**:
A person in the Household who logs Expenses. Every Member has a Role.
_Avoid_: profile, user, family member, account

**Role**:
A Member's permission tier: `admin`, `parent`, or `kid`.

**Admin**:
The Role that owns the Google account and the Ledger and can enter Admin Mode.
_Avoid_: owner, superuser, parent (when meaning the admin)

**PIN**:
A 4-digit code a Member types to select themselves on a shared device. Required for Admins, optional for others.
_Avoid_: password, passcode

### Money

**Expense**:
One spend event recorded in the Ledger.
_Avoid_: transaction, entry, record, item

**Quick Expense**:
An Expense logged by hand without a Receipt.

**Category**:
One of a Book's spending buckets. Each has a Budget and a list of Roles that can see it.

**Budget**:
The spending limit on a Category: per calendar month in a Monthly Book, for the Book's whole life in a Whole Book.

**Burn Rate**:
Spend so far as a fraction of Budget: this calendar month's in a Monthly Book, all of it in a Whole Book.

**Payment Method**:
How an Expense was paid: UPI, Cash, Card, or Bank Transfer.

**Logged By**:
The Member who recorded the Expense.

**Paid By**:
The Member whose money paid for the Expense. Defaults to Logged By.

**Payee**:
The person or business an Expense's money went to. Recorded only in a Whole Book.
_Avoid_: vendor, contractor, supplier, merchant (when meaning who was paid)

**Reimbursement**:
Money the Household owes a Member who paid from their own pocket. Each Expense's Reimbursement is `none`, `pending`, or `done`.
_Avoid_: refund, settlement, payback

**Reimbursable Queue**:
The Admin's list of Expenses whose Reimbursement is `pending`.

**Recurring Rule**:
A known monthly expense (rent, school fee) the Admin expects to see logged each month. Only a Monthly Book has them.
_Avoid_: subscription, scheduled expense

### Receipts

**Receipt**:
The image or PDF attached to an Expense as proof.
_Avoid_: bill, invoice, attachment, scan (as a noun)

**Receipt Number**:
The number the merchant prints on a Receipt to identify it.
_Avoid_: bill number, invoice number, SR number, serial number

**Receipt Store**:
The `Receipts/YYYY/MM-Month` folder tree in a Book's Google Drive folder.

**Scan**:
Capturing or picking a Receipt and running it through OCR.

**OCR**:
Extracting structured fields (merchant, date, amount, category, payment method) from a Receipt via the Gemini API. A Receipt whose OCR failed for a passing reason stays attached and can be read again.
_Avoid_: AI parse, extraction, recognition

### Data

**Ledger**:
The Google Sheet holding one Book's Expenses plus its Categories and Recurring Rules tabs. The Family Book's Ledger also holds the Household's Members and its list of Books.
_Avoid_: database, spreadsheet, sheet (in code and docs)

**Bootstrap**:
Ensuring a Book's Receipt Store and Ledger exist with the expected tabs, headers, and seed rows.

**Google Connection**:
The Household's standing permission to act as the Admin's Google account, through which the Ledger and Receipt Store are reached. One per Household; every paired device shares it.
_Avoid_: login, sign in with Google, token, credential

**Reconnect**:
The Admin granting the Google Connection again after it has died. Only the Google account that owns the Family Book's Drive folder can Reconnect.
_Avoid_: re-login, re-auth, refresh

**Connection Store**:
Where the one Google Connection a Reconnect saves is kept and loaded from: a private Vercel Blob on Production and Preview, a git-ignored file in local development.
_Avoid_: token store, credential store, secret store

**Soft Delete**:
Marking an Expense `deleted` in the Ledger rather than removing its row.

### Devices and access

**Pairing**:
Granting a device a long-lived Session so it can use the app.
_Avoid_: login, sign-in, authentication

**Access Code**:
The shared Household secret typed on a device to pair it.
_Avoid_: passcode, password, family code

**Pair Token**:
A short-lived secret minted by an Admin that pairs a device without typing the Access Code. Shown both as a QR code link and as a Pair Code.

**Pair Code**:
The 8-character typeable form of a Pair Token, for devices where a QR link cannot pair the installed app.

**Session**:
The year-long cookie a paired device holds. It identifies the device, never a Member.

**Gatekeeper**:
The screen an unpaired device sees. It accepts an Access Code or a Pair Token.

### Modes

**Simple Mode**:
The parent and kid view: greeting, Scan, Quick Expense, mic, and the Member's last five Expenses.

**Admin Mode**:
The Admin view: Burn Rate bars, Category breakdown, Member filter, Reimbursable Queue, pairing QR, and a link to the Ledger.

### Offline

**Offline Queue**:
Expenses, edits, deletes, and Receipts saved on the device while offline, waiting to Sync.
_Avoid_: outbox, pending list, cache

**Sync**:
Replaying the Offline Queue to the server once the device is online.
