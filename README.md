# Family Expenses

A phone-first expense ledger for one Household. Parents and kids log a spend
in a few seconds on their own phones (even with no signal); the Admin sees the
month at a glance. Every Expense lands in a Google Sheet (the **Ledger**) and
every Receipt in a Drive folder tree (the **Receipt Store**), both inside the
Admin's own Google account. There is no database, no per-person Google sign-in
and nothing to pay for beyond a few paise of Gemini OCR per receipt.

It is an installable web app (PWA): a Vite + React front end and eight small Go
functions on Vercel that hold the Household's Google Connection. The vocabulary
used below (Member, Session, Pair Code, Offline Queue, ...) is defined in
[GLOSSARY.md](GLOSSARY.md).

## The two modes

**Simple Mode** (parents and kids). A greeting with the Member's name, two
giant buttons, **Scan Receipt** and **Quick Expense**, a mic button where the
browser can listen, and the Member's own last five Expenses with Receipt
thumbnails. Quick Expense is an amount keypad (digits, +50, +100, +500), a
Category grid filtered by the Member's Role, Payment Method chips, Today /
Yesterday / a date, a note and an "I paid from my own pocket" switch. Scan
Receipt takes a photo (or a gallery image or PDF), shrinks it on the phone,
uploads it straight to Drive and lets Gemini fill in the form, including the
Receipt Number printed on the Receipt; the Member only checks and taps Save. The same
Receipt added twice (the same file, or the same Receipt Number and amount) gets an
"already added … Add anyway" warning. Tapping an Expense opens it to fix or delete. With no
signal, a save waits on the phone ("Saved on phone") and Syncs by itself when
the phone is back online. Text is 18px or larger, every button at least 56px.

**Admin Mode** (the Admin, behind a 4-digit PIN). Burn Rate bars per Category
for the month (terracotta when over Budget) and a Household total, a Category
breakdown, a Member filter, each Expense's Receipt Number under its note, month-to-month navigation, the Reimbursable Queue
grouped by Member with "Mark done", a "Due this month, not logged" card from
the Recurring Rules with one-tap prefill, and buttons to open the Ledger,
Repair (re-run Bootstrap), Pair a device (QR + Pair Code), Scan Receipt, Quick
Expense and Switch Member. Beside the Ledger link a quiet **Google
Connection** row shows which Google account the Household is connected as,
with a **Reconnect** action ([below](#the-google-connection-and-reconnect)).
Admin Mode closes after five minutes in the background and asks for the PIN
on every entry.

**Books.** Everything above happens in one **Book**, a separate set of
Expenses, Categories and Receipts with its own Drive folder and Ledger. The
first Book is **Family**. When the Admin adds another, such as **Home Build**,
a switch in the header of both modes moves between them, for the Members
whose Role may open it ([Add a Book](#add-a-book)).

## What a new Admin does, in order

1. Google Cloud setup: Drive folder, OAuth client, refresh token, Gemini key
   with billing ([below](#google-cloud-setup)).
2. Deploy to Vercel with the environment variables and the store for the
   Google Connection ([below](#deploy-to-vercel)).
3. Pair your own phone, set your Admin PIN, then pair the family
   ([below](#first-pairing)).
4. Adjust Members, Categories, Budgets and Recurring Rules in the Ledger
   ([below](#managing-the-ledger)).
5. Later, if you want spending tracked completely apart from Family (a home
   build), add a Book ([below](#add-a-book)).

## Google Cloud setup

Run the setup wizard from the repository root. It opens each console page,
tells you what to click, checks what you paste, writes `.env` (mode 0600),
generates the Access Code and JWT secret, links the Vercel project, creates
the private Blob store for the Google Connection, walks you through adding
the app's two return addresses to the OAuth client and pushes every variable
to Vercel Production and Preview. It is safe to re-run: Enter keeps every
saved value, and a store that is already connected is left alone. It stops at
the consent-screen stage until you confirm the screen is published.

```sh
bash scripts/setup-wizard.sh
# another Vercel project or team:
VERCEL_PROJECT=my-expenses VERCEL_SCOPE=my-team bash scripts/setup-wizard.sh
```

The same procedure by hand is [SETUP_GUIDE.md](SETUP_GUIDE.md). In short:

1. A Drive folder (e.g. `Expense Manager`) whose ID becomes
   `GOOGLE_DRIVE_FOLDER_ID`. Use a **separate** folder for local development.
2. A Google Cloud project with the **Google Drive API** and **Google Sheets
   API** enabled.
3. The OAuth consent screen **published to production**. A project left in
   "Testing" kills the Google Connection every 7 days, so the wizard goes no
   further until this is done.
4. A Web-application OAuth client with three authorised redirect URIs:
   `https://developers.google.com/oauthplayground` (for step 5) and the app's
   two return addresses for Reconnect,
   `https://<your production domain>/api/google-connection` and
   `http://localhost:3000/api/google-connection`.
5. A refresh token from the OAuth Playground for the folder owner's account
   with exactly the scopes `https://www.googleapis.com/auth/drive` and
   `https://www.googleapis.com/auth/spreadsheets` (`drive.file` cannot write
   into a folder you made yourself).
6. A Gemini API key created in the same project, with billing on (next
   section).

### Gemini billing and privacy

Receipt OCR sends the Receipt image or PDF to the Gemini API. **Enable billing
on the key's Google Cloud project before scanning real receipts** (Tier 1, a
$5 prepay). On the free tier Google may use prompts and answers to improve its
products and human reviewers may read them; on the paid tier it does not
([Gemini API terms](https://ai.google.dev/gemini-api/terms)). Every request also sends `"store": false`, so Gemini API request
logging is off. A receipt costs well under $0.01. Gemini's terms describe the
API as not for consumer use and not for apps aimed at under-18s; this is a
personal family tool run by the Admin, and the Admin accepts that.

Without `GEMINI_API_KEY` everything else works: OCR answers
`SERVER_MISCONFIGURED` and the phone shows an empty form to fill by hand.

## Environment variables

Every variable is read by the Go functions on each request. Set them for
**Production and Preview** in Vercel, and in `.env` for local development
(`BLOB_STORE_ID` is the exception: Vercel sets it, and `.env` leaves it
blank).
[.env.example](.env.example) holds the same list with longer notes; a test
(`scripts/envDocs.test.ts`, part of `npm test` and CI) keeps this table,
`.env.example` and the Go code in step.

| Variable | Required | What it is |
|---|---|---|
| `FAMILY_ACCESS_CODE` | yes | The Household secret typed on a device to pair it. **At least 10 characters** (`pair` refuses to pair with a shorter one); it is the only thing between a stranger and the Ledger. Changing it does not unpair anyone. |
| `JWT_SECRET` | yes | Signs Session cookies and Pair Codes. At least 32 characters (`openssl rand -base64 32`). **Rotating it unpairs every device**, which is how a lost phone is cut off. |
| `GOOGLE_CLIENT_ID` | yes | The OAuth client ID (`...apps.googleusercontent.com`). |
| `GOOGLE_CLIENT_SECRET` | yes | The OAuth client secret. |
| `GOOGLE_REFRESH_TOKEN` | yes | Long-lived refresh token (starts `1//`) for the Admin's account with the `drive` and `spreadsheets` scopes. The Household's first Google Connection, and the fallback once a Reconnect has stored another ([below](#the-google-connection-and-reconnect)). |
| `BLOB_STORE_ID` | no | ID of the private Vercel Blob store that holds the stored Google Connection. **Not a secret**, and never typed by hand: Vercel sets it on Production and Preview when the store is connected to the project (the wizard does that), together with a `BLOB_WEBHOOK_PUBLIC_KEY` the app does not use. Absent: the app runs on `GOOGLE_REFRESH_TOKEN` alone and offers no Reconnect. |
| `GOOGLE_DRIVE_FOLDER_ID` | yes | The Drive folder that holds the Ledger and the Receipt Store. |
| `GOOGLE_SHEET_ID` | no | ID of an existing Ledger (the ID in its Google Sheets URL). Blank: Bootstrap finds or creates `Expenses_Database` inside the folder. |
| `GEMINI_API_KEY` | for OCR | Gemini API key for Receipt OCR, on a project with billing enabled. |
| `GEMINI_MODEL` | no | Gemini model ID; blank means `gemini-3.5-flash-lite`. `gemini-3.8-flash` is the higher-accuracy option; `gemini-2.5-*` is only served to projects that used it before. |

A missing required variable never crashes anything: the function that needs
it answers 500 `SERVER_MISCONFIGURED` naming what is missing, and the app shows
"The server is not set up yet".

## Deploy to Vercel

The app runs on the free **Hobby** plan: eight functions (Hobby allows twelve),
one region, **`bom1` (Mumbai)**, set in [vercel.json](vercel.json) together
with a 60 s max duration for the Go functions and the SPA rewrite. Do not add
a `builds` section.

1. Install the CLI and log in: `npm i -g vercel`, `vercel login`.
2. In the repository root, link (or create) the project:
   `vercel link --yes --project family-expenses` (add `--scope <team>` if the
   CLI asks for a team; non-interactive runs always need it).
   `vercel link` may append `.env*` to `.gitignore`; undo that
   (`git checkout .gitignore`), the existing rules already cover `.env` and
   `.env*` would hide `.env.example`.
3. Add every variable to **both** Production and Preview. The wizard does it;
   by hand, for each name in the table:
   `printf '%s' "$VALUE" | vercel env add NAME production` and again with
   `preview`. Check with `vercel env ls`.
   **The current production deployment has no variables at all**, so until
   this step `/api/pair` there answers `SERVER_MISCONFIGURED` and no phone can
   pair.
4. Create the private Blob store for the Google Connection and connect it to
   the project for Production and Preview. The wizard does it, and leaves a
   store that is already connected alone. By hand, with Vercel CLI 68.6.0 or
   newer (`npx vercel@68.6.0` in place of `vercel` works; that is the version
   these commands were confirmed on, and the one the wizard fetches when the
   installed CLI is older):

   ```sh
   vercel storage status   # a google-connection row already? skip the next two lines
   vercel storage create google-connection --type blob --access private --region bom1
   vercel storage connect google-connection --environment production --environment preview --yes
   vercel storage status
   ```

   The row must show `production, preview`, read
   `oidc (no static credentials)` and list `BLOB_STORE_ID`. If it does not:
   `vercel storage update google-connection --auth oidc --environment production --environment preview --yes`,
   then check again. Do not use `vercel blob create-store ... --yes`: it
   connects the store with a long-lived static credential
   (`BLOB_READ_WRITE_TOKEN`) and sets no `BLOB_STORE_ID`. Pass the region:
   it defaults to `iad1` and cannot be changed later. Vercel sets
   `BLOB_STORE_ID` on both environments by itself, together with
   `BLOB_WEBHOOK_PUBLIC_KEY`, which the app does not use. Skipping this step
   is safe; the app then offers no Reconnect.
5. Deploy: `vercel deploy --prod`. A variable added later only reaches a new
   deployment, so redeploy after every change. (Connecting the GitHub
   repository in the Vercel dashboard makes every push to `master` a
   production deploy and every other branch a preview.)
6. Check it: open `https://<your production domain>/api/pair`; it must answer
   `{"paired":false}`. `vercel project ls` shows the domain as the Latest
   Production URL.
7. Add the Production return address,
   `https://<your production domain>/api/google-connection`, to the OAuth
   client's authorised redirect URIs if it is not there yet (re-run the
   wizard, or [SETUP_GUIDE.md](SETUP_GUIDE.md), step 2.4). Google sends the
   Admin back to the app only at an address on that list.

Preview URLs (`<project>-<hash>-<team>.vercel.app`) sit behind Vercel
Authentication: they open only in a browser logged in to Vercel, so a QR code
from a preview shows a Vercel login page on a family phone. Pair real devices
against the production URL.

CI ([.github/workflows/ci.yml](.github/workflows/ci.yml)) runs `go vet`,
`go test`, the type-check, Vitest and the production build on every push and
pull request.

## First pairing

A device is paired once and stays paired for a year (an httpOnly `fem_session`
cookie). Pairing proves only that the device belongs to the Household; who is
using it is picked on the device.

1. **Your own phone first.** Open the production URL, type the
   `FAMILY_ACCESS_CODE` under "Or the Household Access Code" and tap "Pair
   with the Access Code". The first paired device runs **Bootstrap**: it
   creates the `Receipts` folder and the `Expenses_Database` Ledger (five
   tabs with headers, `Books` among them and empty, eight Categories, one
   `admin` Member) in your Drive folder. Bootstrap is safe to run again ("Repair" in Admin Mode does): it
   recreates a missing tab, freezes row 1, writes the headers into a tab
   whose row 1 is empty, adds headers missing only from the end of row 1 (a
   Ledger made by an older version gets its new columns this way), and never
   overwrites a row 1 that differs otherwise; Repair names that tab and the
   headers it expects.
2. **On an iPhone, install first, then pair inside the installed app.** iOS
   keeps the Home Screen app's storage apart from Safari, so a pairing done in
   Safari does not carry over. In Safari: Share, Add to Home Screen, Add; open
   **Expenses** from the Home Screen and pair there. The app shows these steps
   in Safari before pairing, and again in Simple Mode on a phone that was
   paired in Safari (until dismissed). On Android, Chrome's installed app
   shares Chrome's cookies, so pairing in either is enough; the pairing screen
   and Simple Mode offer an "Install the app" button when Chrome allows it
   (after a tap and about 30 s on the page), otherwise use Chrome's menu,
   Install app.
3. **Set your Admin PIN** (next section), then tap the Admin avatar and type it.
4. **Pair the family** from Admin Mode, "Pair a device": a QR code and an
   8-character Pair Code (`XXXX-XXXX`, valid 10 to 20 minutes, Refresh for a
   new one). On Android, scanning the QR pairs the phone at once. On an
   iPhone, the camera opens the QR link in Safari (which pairs Safari, not the
   Home Screen app): install first as above, then **type the Pair Code** in
   the installed app. The Access Code still works everywhere as a fallback.
5. On each phone, tap the Member's avatar once; the phone remembers it.

## The Google Connection and Reconnect

The **Google Connection** is the Household's standing permission to act as
the Admin's Google account; the Ledger and the Receipt Store are reached
through it, and every paired device shares the one. It can die for reasons no
setup prevents: the Admin removes the app's access in their Google account,
changes their Google password, or it goes unused for six months. (A consent
screen left in "Testing" kills it every 7 days; publishing the screen, which
the wizard insists on, removes that cause.)

**Reconnect** is the Admin granting the Google Connection again, from the
app, without a computer and without a redeploy.

- **Where it is.** In Admin Mode, the quiet **Google Connection** row beside
  the Ledger link shows the connected account's email and a **Reconnect**
  action, so it can be rehearsed while everything works. When the Google
  Connection is dead, the month fails to load with one plain sentence and a
  **Reconnect Google** button, and the row reads "Disconnected".
- **What happens.** The button opens Google's own account chooser. Pick the
  account that owns the Household's folder and approve; Google sends you back
  to the app, which names the account now connected and reloads the month.
  Every other paired device works again within seconds, with nobody touching
  it.
- **Meanwhile.** Parents and kids see one line telling them to ask the Admin
  and that their expenses are safe on the phone. They keep logging; Expenses
  and Receipts wait in the Offline Queue and Sync by themselves after the
  Reconnect.

### Google's "this app isn't verified" screen

During a Reconnect, Google shows a warning headed "Google hasn't verified
this app". It is expected. The OAuth client belongs to your own Google Cloud
project, was published without being submitted for Google's verification
(only the Admin ever approves it), and asks for full Drive and Sheets access.
To continue: tap **Advanced**, then **Go to Family Expense Manager
(unsafe)**, then allow both permissions. Check that the screen names your own
app before continuing.

### Only the folder's owner can Reconnect

The server accepts a Reconnect only from the Google account that **owns** the
Household's Drive folder (`GOOGLE_DRIVE_FOLDER_ID`). Any other account is
refused, with a message that it does not own the Household's folder, and
nothing changes: that covers a parent or kid holding a paired phone, and
someone the folder was shared with as an editor. Cancelling on Google's
screen changes nothing either.

The folder must therefore sit in the Admin's own **My Drive**. A folder
inside a **Shared Drive** is not supported: it has no owner, so every
Reconnect would be refused. Such a Household still runs on
`GOOGLE_REFRESH_TOKEN`, set with the wizard.

### Which Google Connection the app uses

1. The **stored Google Connection** (the one saved by the last Reconnect)
   first.
2. The **`GOOGLE_REFRESH_TOKEN` environment variable** as the fallback, when
   the stored one is absent (nobody has Reconnected yet), cannot be read, or
   is rejected by Google.

The app works while either is alive. First-time setup is unchanged: the
wizard sets the environment variable, and nothing is stored until the first
Reconnect. A newer value in the environment variable does not replace a
stored Google Connection that still works.

Where the stored one lives:

- **Production and Preview** share one object in a private Vercel Blob store
  connected to the project and named by `BLOB_STORE_ID`
  ([Deploy to Vercel](#deploy-to-vercel), step 4). It holds the Google
  Connection and nothing else; Household data stays in Sheets and Drive. The
  functions reach it with their own short-lived Vercel identity (OIDC), so
  the store adds no secret to the project.
- **localhost** keeps its own in `.google-connection.local.json`
  (git-ignored) and never touches the Blob store. A Reconnect on localhost
  does not affect Production.
- **No store connected** (`BLOB_STORE_ID` absent): the app runs on the
  environment variable alone, as before, and no Reconnect action is offered.

The Hobby plan includes 10,000 simple Blob operations a month and locks the
store for 30 days when that is exceeded. A locked store cannot be read (the
fallback covers that) and cannot be saved to, so Reconnect fails until it
unlocks.

- **While the Google Connection works**, the store is read once per function
  cold start, far inside the quota for one Household.
- **While it is dead**, a function looks in the store for a Reconnect when a
  request arrives, at most once every ten seconds: about one read per failed
  request. A phone left open with an Expense waiting retries every five
  minutes, which is about 290 reads a day. Reconnect within days, not weeks.

### Where Reconnect is offered

- **Production:** yes.
- **localhost:** yes, against the local file
  ([Local development](#local-development)).
- **Preview deployments:** no. Google sends the Admin back only to an address
  registered on the OAuth client, and Preview addresses are never registered,
  so no Reconnect action is shown there. Preview uses the Google Connection
  stored from Production.

### When the button cannot be reached

Reconnect lives in Admin Mode, and Admin Mode needs the Members saved on the
phone. If the Google Connection is dead **and** the Admin's phone has no
saved Members (a newly paired phone, or one whose app data was cleared), the
app stops at "Could not load the Household" and the button cannot be reached.
The way out:

1. Re-run the wizard: `bash scripts/setup-wizard.sh`. Enter keeps every saved
   value; at the stage that asks for `GOOGLE_REFRESH_TOKEN`, mint a new one,
   and let the last stage push it to Vercel.
2. Redeploy: `vercel deploy --prod`.

The app then runs on the environment variable again, the Members load, and
Admin Mode's Reconnect is back within reach.

## Managing the Ledger

v1 has no admin forms: the Admin edits the Ledger in Google Sheets ("Open the
Ledger" in Admin Mode or on the Member picker). Column order is the
contract: never reorder or rename columns, only append new ones on the right.
Blank or malformed cells are tolerated (the row is skipped or defaulted). The
app picks up edits on its next refresh (within a minute, or on reopening).

**Members** tab: `Member_ID`, `Name`, `Role`, `Default_Payment_Method`,
`PIN_Code`, `Avatar_Color`.

- `Member_ID` is a short slug you choose (`mom`, `papa`, `riya`); Expenses
  store it in `Logged_By` and `Paid_By`, so do not change it once used (an
  unknown ID shows as "Unknown").
- `Role` is `admin`, `parent` or `kid` (anything else reads as `kid`).
- `Default_Payment_Method` is `UPI`, `Cash`, `Card` or `Bank Transfer`.
- `Avatar_Color` is `#RRGGBB`.
- **Setting the Admin PIN:** type four digits in the `PIN_Code` cell of the
  `admin` row (the column is plain text, so a leading `0` is kept). An Admin
  with a blank PIN cannot enter Admin Mode; the app says so. A PIN is optional
  for other Members (with one, their avatar asks for it). The PIN never leaves
  the server, only a hash of it. Anyone who can open the Ledger can read it,
  so share the Ledger with nobody.

**Categories** tab: `Category_Name`, `Icon_Emoji`, `Color_Hex`,
`Monthly_Budget_Limit`, `Visible_To_Roles`.

- `Monthly_Budget_Limit` is the **Budget** in rupees; `0` means no Burn Rate
  bar. The Household total bar is the sum of the Budgets.
- `Visible_To_Roles` is `all` or a comma-separated list of roles
  (`parent,admin`); a kid never sees a Category not visible to `kid`.
- Renaming a Category does not rename it on past Expenses (they keep the old
  name in the `Category` column).
- Receipt OCR picks from exactly the Categories in this tab, read on every
  Scan. When none fits it uses `Other` if the tab has it; otherwise it leaves
  the Category empty and the form asks the Member to pick one.
- A new Ledger starts with eight Categories (Budget `0`, visible to `all`):

  | Category_Name | Icon_Emoji | Color_Hex |
  | --- | --- | --- |
  | Groceries & Vegetables | 🥬 | `#6E7250` |
  | Medical & Pharmacy | 💊 | `#A9603F` |
  | Utilities & Bills | 💡 | `#A98545` |
  | School & Kids | 🎒 | `#4A3728` |
  | Household & Help | 🧹 | `#D8C9AE` |
  | Dining & Outings | 🍽️ | `#A9603F` |
  | Petrol & Transport | 🚗 | `#A98545` |
  | Other | 📦 | `#6E7250` |

- **Adding Petrol & Transport to an existing Ledger.** Bootstrap seeds
  Categories only into an empty tab, so a Ledger made before this Category
  existed does not get it by itself. Add a row by hand: `Petrol & Transport`,
  `🚗`, `#A98545`, `0`, `all` (put it above `Other` to keep that last). Voice
  entry then maps petrol, diesel, CNG, fuel, parking, toll, auto, rickshaw,
  cab, taxi, Uber, Ola and Rapido to it, and Receipt OCR can pick it.

**Recurring_Rules** tab: `Rule_ID`, `Title`, `Amount`, `Category`,
`Due_Day_Of_Month` (1 to 31; monthly only). Each rule appears in Admin Mode's
"Due this month, not logged" card until it is logged for the month: an
Expense in that Category whose note contains the Title (any case) or whose
Amount equals the rule's. Other spend in the Category does not count. One tap
prefills Quick Expense with its Amount, Category and the Title as the note, so
saving it as prefilled always counts. There are no reminders or push
notifications.

**Expenses** tab: `ID`, `Created_At`, `Updated_At`, `Expense_Date`,
`Logged_By`, `Paid_By`, `Amount`, `Currency`, `Category`, `Merchant_Note`,
`Payment_Method`, `Drive_File_ID`, `Drive_View_URL`, `File_Hash`,
`Reimbursement_Status`, `Status`, `Receipt_Number`, `Payee`. Written by the app; edit it
by hand only to fix data. A delete in the app sets `Status` to `deleted` (the
row stays). `Reimbursement_Status` is `none`, `pending` or `done`.
`Receipt_Number` (column Q) is the number the merchant printed on the Receipt,
at most 40 characters, always stored as text (`004521` keeps its zeros); blank
means none. It is set from the Scan form and the Edit screen, never by Quick
Expense or voice. A Ledger made by an older version has no column Q: run
**Repair** in Admin Mode once and it adds the `Receipt_Number` header; older
rows read as having no Receipt Number.
`Payee` (column R) is who was paid, at most 80 characters, always stored as
text; blank means none. Only a Whole Book records it (Quick Expense, Scan and
Edit show the field there); every Monthly Book, Family included, keeps the
column empty. A Ledger made before Payee has no column R: **Repair** adds the
`Payee` header, and older rows read as having no Payee.

**Books** tab: `Book_Name`, `Kind`, `Drive_Folder_ID`, `Accent_Color`,
`Visible_To_Roles`. The Household's list of Books other than Family; empty
until you add one. Only the Family Ledger has it. See
[Add a Book](#add-a-book).

## Add a Book

A **Book** is a separate set of Expenses, Categories and Receipts with its
own Drive folder, its own Ledger and its own Receipt Store. The Household's
first Book is **Family**: the folder `GOOGLE_DRIVE_FOLDER_ID` names and the
Ledger described above. Add a second Book, such as **Home Build**, to track
spending completely apart from Family: nothing logged in one Book ever shows
in the other. There is nothing to change in Vercel, no new variable and no
redeploy; you need Google Drive and the Family Ledger only.

### The steps

1. **Once only: give the Family Ledger its `Books` tab.** A Household set up
   before Books existed does not have it yet. Open Admin Mode and tap
   **Repair the Ledger and Drive folder** once; it says "Added the Books
   tab." (A Household set up later already has the tab, and Repair changes
   nothing.) Do this before you add the first row.
2. **Make the Book's folder.** In Google Drive, signed in as the Admin, make
   a **new, empty folder in your own My Drive**, for example `Home Build`.
   Not in a **Shared Drive**: a folder there is not supported, as for Family.
   The folder must belong to the same Google account as the Family folder,
   because the app reaches every Book through the one Google Connection.
3. **Copy its ID.** Open the folder and copy the part of the address after
   `/folders/`:
   ```text
   https://drive.google.com/drive/folders/1AbCdEfGhIjKlMnOpQrStUvWxYz123456
   ```
   Copy only the ID (`1AbC...`), never the whole address.
4. **Add one row to the `Books` tab** of the Family Ledger ("Open the Ledger"
   in Admin Mode while Family is open):

   | Book_Name | Kind | Drive_Folder_ID | Accent_Color | Visible_To_Roles |
   |---|---|---|---|---|
   | `Home Build` | `whole` | `1AbCdEfGhIjKlMnOpQrStUvWxYz123456` | `brass` | `admin, parent` |

5. **Open the Book once as the Admin.** Within about a minute (or on
   reopening the app) a switch appears in the header. In Admin Mode, tap it
   and pick the Book. The first time, the app sets the Book up inside its
   folder: a `Receipts` folder and an `Expenses_Database` Ledger (below).
6. **Set the Book's Budgets.** With the Book open, "Open the Ledger" opens
   the Book's own Ledger. Its Categories and Budgets are edited there, never
   in Family's.

Until step 5 is done, a parent who picks the Book is told "Ask the Admin to
open Home Build once." A phone that has never opened the Book cannot open it
offline: it says "Connect to the internet once to open Home Build." and stays
in the Book it is in. After one open with signal, the Book opens offline too.

### The columns of the `Books` tab

- **`Book_Name`**: the name shown in the header and in the switch. Change it
  whenever you like.
- **`Kind`**: `whole` or `monthly` (capitals and spaces do not matter).
  - A **Whole Book** has one Budget per Category for the Book's whole life.
    Admin Mode shows all the Book's spending so far against those Budgets,
    per Category and in total, and has no "Due this month, not logged" card.
    Month-by-month browsing, the Member filter and the Reimbursable Queue
    work as in Family. Use it for a home build.
  - A **Monthly Book** works exactly as Family does: monthly Budgets and
    Recurring Rules.
  - **The kind is fixed the first time the Book is opened**, because the two
    kinds lay out their Ledgers differently. To change it, make a new, empty
    folder and put its ID in the row: that is a new Book, and the old one's
    Expenses stay in the old folder.
- **`Drive_Folder_ID`**: the folder's ID. It is what makes a Book that Book:
  **a different folder ID is a different Book**, with none of the first
  one's Expenses or Receipts. Never use the Family folder's ID.
- **`Accent_Color`**: `brass` or `mocha`, the colour of the Book's name in
  the header and of its main buttons. Blank or anything else means `mocha`.
  Olive stays Family's; terracotta still means only alerts and over Budget.
- **`Visible_To_Roles`**: the Roles that may open the Book, separated by
  commas: `admin`, `parent`, `kid`. It reads like a Category's
  `Visible_To_Roles`: **a blank cell (or `all`) means every Role, kids
  included**, so Home Build's row says `admin, parent`. A Member whose Role
  may open only Family sees no switch at all. This is checked on the phone,
  as Category visibility is: on a shared phone a kid can tap a parent's name
  if that parent has no PIN, so give parents a PIN if that matters.

Changes to a name, colour or Roles reach every phone at its next refresh,
with nothing lost. Each phone reopens in the Book its Member used last, if
their Role may still open it, and otherwise in Family.

### What the app creates in the Book's folder

The first open makes a `Receipts` folder (the Book's Receipt Store) and a
Ledger named `Expenses_Database`, the same name as Family's. The two are
told apart by the folder they sit in.

- **A Whole Book's Ledger** has two tabs: `Expenses` (the same columns as
  Family's) and `Categories`, whose Budget column is headed `Budget_Limit`
  (rupees for the Book's whole life; `0` means no bar). Its Categories tab
  starts with fourteen Categories, all at Budget `0` and visible to all
  Roles: Cement & Concrete, Steel, Bricks & Blocks, Sand & Aggregate,
  Labour, Plumbing, Electrical, Tiles & Flooring, Wood & Carpentry, Paint,
  Fixtures & Fittings, Architect & Engineer, Approvals & Fees, Other. Edit,
  add or remove them as you like.
- **A Monthly Book's Ledger** has `Expenses`, `Categories` (headed as
  Family's) and `Recurring_Rules`, and starts with Family's eight
  Categories.
- **Neither has a Members tab.** Members and PINs live only in the Family
  Ledger and are the same in every Book.

**Do not rename a Book's Ledger by hand.** The app finds it by its name
inside the Book's folder; renamed, it is not found, and the next open makes
a new, empty Ledger beside it. Do not move it out of the folder either.

### When a row is skipped

A row the app cannot use is skipped, and Admin Mode lists it under
**Household tools** in plain words. The other rows, and Family, keep working
whatever is in the tab. A completely empty row is ignored without a message.

| Admin Mode says | What it means | Fix |
|---|---|---|
| Row N of Books was skipped: no name | `Book_Name` is blank. | Type a name. |
| Row N of Books was skipped: no folder ID | `Drive_Folder_ID` is blank. | Paste the folder's ID. |
| Row N of Books was skipped: the kind must be monthly or whole | `Kind` is something else. | Type `monthly` or `whole`. |
| Row N of Books was skipped: this is the Family folder | The row names the Family Book's own folder. | Make a new folder for the Book and use its ID. |
| Row N of Books was skipped: an earlier row already uses this folder ID | Two rows name one folder. | Keep one row per folder; delete or correct the later row. |

`N` is the row number Google Sheets shows (the header is row 1).

### When a Book does not open

A Book that cannot open fails on its own, with a message naming it; Family
and every other Book keep working.

- **The kind was changed after setup.** The row's `Kind` no longer matches
  the Ledger the Book was set up with, so the Book refuses to open rather
  than read its Budgets wrongly. Put the `Kind` back.
- **The app cannot reach the Book's folder.** The folder ID is mistyped, the
  folder is in the trash or a Shared Drive, or it belongs to another Google
  account. Check the ID and that the folder is in your own My Drive.
- **The Book is no longer in the list.** Its row was deleted or became a
  skipped row. A phone that was in it goes back to Family and says so.

### Hiding a finished Book, and bringing it back

To hide a Book (the build is done), **delete its row** from the `Books` tab.
The switch no longer offers it, within about a minute. **Nothing in Drive is
removed**: the Book's folder, Ledger and Receipts stay as they are, and you
can still open its Ledger in Google Sheets. (Delete the whole row; a row
with only some cells cleared is a skipped row.)

To bring it back, **add the row again with the same folder ID and kind**.
Everything is there as before.

If a phone still has Expenses waiting to Sync into a Book you hid, it marks
them "needs attention" with "This Book is no longer in the list", and
offers Retry and Discard. They are never sent to another Book. Put the row
back and tap Retry, and they go into that Book.

### What every Book shares

The Members and their PINs, the Access Code, Pairing (each phone is paired
once for all Books) and the **Google Connection**. Books keep their data
apart, not their failures: **if the Google Connection dies, every Book stops
loading** until you Reconnect, and one Reconnect brings every Book back.
Reconnect still checks only the owner of the Family folder.

There is no moving an Expense between Books. An Expense logged in the wrong
Book is deleted there and logged again in the right one. An Expense logged
offline remembers the Book it was logged in and Syncs into that Book,
whichever Book is open when the signal returns.

## Local development

Requirements: Node 24 / npm 11, Go 1.26, the Vercel CLI. Use a separate
development Drive folder; there are no mocked Google services outside the
tests.

```sh
npm ci
bash scripts/setup-wizard.sh   # or copy .env.example to .env and fill it
vercel dev --listen 3000       # Vite + the Go functions on one origin
```

Open http://localhost:3000 and pair with the Access Code. `npm run dev` on
its own (port 5173) proxies `/api` to a running `vercel dev`.

Reconnect works on localhost, on port 3000 only (the return address
registered at Google is `http://localhost:3000/api/google-connection`). It
saves the Google Connection to `.google-connection.local.json` in the
repository root (git-ignored) and never reads or writes the Blob store, so a
Reconnect on localhost does not affect Production. Delete the file and the
local server is back on `GOOGLE_REFRESH_TOKEN` from `.env`.

Under `vercel dev` this is automatic: the functions it starts use the local
file whatever `.env` holds, including a `BLOB_STORE_ID` or a
`VERCEL_ENV=production` line copied from `vercel env pull`. Where the local
server offers no Reconnect (a machine on which the Go dev server cannot hand
its functions `VERCEL_DEV_PORT_FILE`, the sign the app looks for), add
`VERCEL_ENV=development` to `.env`: that line is the manual switch.

Four traps, all already handled in the repository; keep them that way:

1. **Vite must listen on `$PORT`.** `vercel dev` starts `npm run dev` and waits
   on the port it passes in `PORT`; `vite.config.ts` sets `server.port` from it.
   Without that: "Failed to detect a server running on port ...".
2. **Keep Vite's watcher out of `.vercel/`.** `vercel dev` downloads a whole
   Go toolchain into `.vercel/cache/golang` on first start (a few minutes);
   `server.watch.ignored` keeps Vite from reloading on (and reading a
   `tsconfig.json` inside) it.
3. **`package handler` is line 1 of every file in `api/`.** The dev server
   rewrites the first `package <word>` it finds in the file to `package main`;
   a doc comment above the package clause that contains "Package handler"
   gets rewritten instead and every `/api/*` call answers 502
   `NO_RESPONSE_FROM_FUNCTION`. Comments go below the package clause.
4. **`vercel dev` reads `.env`, not `.env.local`.** `vercel env pull` and
   `vercel link` write `.env.local`, which the Go functions never see. Keep
   the values in `.env` (git-ignored).

The local pipeline, the same as CI:

```sh
go vet ./... && go test ./... && npm run typecheck && npm test && npm run build
```

Backend tests drive the HTTP handlers against in-memory fakes of the three
seams (`Ledger`, `ReceiptStore`, `OCR`); frontend tests drive library
functions and the Dexie layer (fake-indexeddb). There are no component tests;
the UI is checked by hand on a real Android phone and a real iPhone.

### The one-time upload proof

Receipts are uploaded by the browser straight to a Drive resumable session.
That this cross-origin PUT works on the deployed origin has not been checked
live yet (no credentials existed while building). The throwaway page
`scripts/receipt-upload-proof.html` checks it. It is **not** in a normal
build; it ships only when the build is asked for it:

1. With the Google variables set for Preview, deploy a preview that includes
   it: `vercel deploy --yes --build-env INCLUDE_RECEIPT_PROOF=1`.
2. Open `https://<that preview>/receipt-upload-proof.html` in a browser logged
   in to Vercel (Chrome, and Safari on an iPhone if you can). If the browser is
   not paired, type the Access Code and tap "Pair this browser". Tap "Run the
   proof" (optionally pick a real receipt first).
3. Pass: the log ends with `PASS: browser PUT succeeded cross-origin, Drive
   file id ...`. Fail: `PUT threw TypeError ...`; DevTools > Network shows
   whether the preflight or the PUT lacked `Access-Control-Allow-Origin`, and
   the fallback (proxying files under 4 MB through `upload-url`) must be
   built.
4. Record the result in ticket 06, delete the test file from Drive, and
   delete `scripts/receipt-upload-proof.html` and the `receiptUploadProof`
   plugin in `vite.config.ts`.

## Offline and updates

The service worker precaches the app shell (HTML, JS, CSS, icons, manifest)
so the app opens with no signal; it never caches `/api/*`. Offline data comes
from the phone's IndexedDB: the last loaded Expenses and the Offline Queue,
which Syncs when the phone is back online or the app returns to the
foreground. The 3 MB HEIC converter is not precached; it is cached the first
time an iPhone HEIC photo is converted online.

A new deploy is picked up when the app is opened or brought back to the
foreground (and hourly while open). The new version takes over at once; the
page reloads the next time the app goes to the background with no form open,
and the home screens show "A new version of the app is ready" with "Reload
now" in the meantime. Nobody is left on an old version, and a half-typed
Expense is never lost to an update. (An Admin in Admin Mode who backgrounds
the app right after a deploy is asked for the PIN again.)

## Known limitations

- **No voice entry in an iPhone Home Screen app.** iOS does not expose speech
  recognition to Home Screen web apps (WebKit bug 225298), so the mic is not
  shown there. It works in iPhone Safari (with Siri & Dictation on) and in
  Chrome on Android, in English (India) or Hindi (India); Hindi number words
  are not understood.
- **Receipt preview capped at 4 MB.** Receipts are shown through the app's
  own `receipt` function, which serves files up to 4 MB (Vercel's response
  limit). A larger file (usually a big PDF) shows its thumbnail and
  an "Open in Google Drive" link. Photos taken in the app are shrunk to about
  300 KB, so this only affects large PDFs.
- **OCR file-size edge.** OCR refuses files over 20 MB. Base64 makes the
  request about 4/3 of the file, so a PDF between about 15 and 20 MB may go
  over Gemini's inline limit; the phone then says "Could not read the
  receipt. Please fill in the details." and the form is filled by hand.
- **No push reminders.** Recurring Rules appear only in Admin Mode's "Due this
  month, not logged" card; nothing is scheduled or sent.
- **Trust is per device, not per person.**
  Any paired phone can act as any Member, and the Admin PIN is checked on the
  phone only. Do not pair a device outside the family; rotate `JWT_SECRET` to
  unpair every device (a lost phone), then pair the others again. Reconnect
  is the one action the server checks for itself: only the Google account
  that owns the Household's folder can Reconnect.
- **Reconnect needs a folder in the Admin's own My Drive.** A folder inside a
  Shared Drive has no owner, so Reconnect is not supported there. Reconnect is
  not offered on Preview deployments, and it is reached from Admin Mode only:
  when the Google Connection is dead and the Admin's phone has no saved
  Members, the way out is the wizard
  ([above](#when-the-button-cannot-be-reached)).
- An iPhone paired by scanning the QR in Safari is paired in Safari only; the
  Home Screen app needs the typed Pair Code (above). Safari also clears a
  site's offline data after 7 days without use, which the Home Screen app does
  not.
- One Household per deployment, rupees only, IST only, English UI.
- Receipts of abandoned scans stay in Drive under their temporary
  `<ID>.jpg` name; nothing cleans them up.

## Repository layout

- `api/` one file per Vercel function (`pair`, `pair-token`, `bootstrap`,
  `expenses`, `upload-url`, `ocr`, `receipt`, `google-connection`), each a
  thin wrapper.
- `pkg/` the Go code and its tests.
- `src/` the React app; `src/lib/` holds the tested logic.
- `scripts/` the setup wizard, the env-list check, the upload proof page.

## License

[LICENSE](LICENSE).
