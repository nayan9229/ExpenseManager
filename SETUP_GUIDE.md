# Setup & Deployment Guide: Google Cloud Console + Vercel

This guide walks through connecting your **Expense Manager** Google Drive folder to your Vercel deployment using a permanent, non-expiring OAuth 2.0 Refresh Token. That is the Household's first **Google Connection**. [Step 8](#step-8-reconnect-the-google-connection) covers **Reconnect**: how the Admin grants it again from the app if it ever dies. [Step 9](#step-9-add-a-book) covers adding a second **Book**, such as Home Build, later.

> **Faster:** `bash scripts/setup-wizard.sh` walks you through these same steps one screen at a time, writes `.env`, creates the store for the Google Connection and pushes every variable to Vercel. It is safe to re-run on a Household that is already set up: Enter keeps every saved value. This page is the same procedure by hand. The full deploy, pairing and Ledger guide is [README.md](README.md).
>
> **Upgrading a Household set up before Reconnect existed:** check 2.2 (consent screen published), then do 2.4 (return addresses) and the store in Step 6, and redeploy. Or re-run the wizard, which walks through exactly those.

---

## Step 1: Get Your Google Drive Folder ID

1. Open [Google Drive](https://drive.google.com/) in your browser and open your **`Expense Manager`** folder.
2. Look at the URL in your browser address bar:
   ```text
   https://drive.google.com/drive/folders/1AbCdEfGhIjKlMnOpQrStUvWxYz123456
   ```
3. Copy the string after `/folders/` — this is your **`GOOGLE_DRIVE_FOLDER_ID`**.

---

## Step 2: Configure Google Cloud Console

### 2.1 Create Project & Enable APIs
1. Go to the [Google Cloud Console](https://console.cloud.google.com/).
2. Click the project dropdown in the top bar -> **New Project** -> Name it `Family-Expense-Manager` -> Click **Create**.
3. Go to **APIs & Services -> Library** in the left sidebar.
4. Search for and **Enable** these two APIs:
   - **Google Drive API**
   - **Google Sheets API**

### 2.2 Configure OAuth Consent Screen & Publish to Production
> **Why this matters:** Google Cloud projects left in "Testing" mode automatically revoke refresh tokens every **7 days**, so the Google Connection would die every week, whether it came from Step 3 or from a Reconnect. Publishing the app to "Production" makes it permanent. Because only you will ever use this OAuth screen, you do **not** need to submit for Google verification. **Do not go on to Step 3 until the publishing status reads "In production"**; the wizard stops at this point until you confirm it.

1. Go to **APIs & Services -> OAuth consent screen** (or **Google Auth Platform -> Audience**).
2. Select **External** and click **Create**.
3. Fill in the required fields:
   - **App name:** `Family Expense Manager`
   - **User support email:** Your Gmail address
   - **Developer contact information:** Your Gmail address
4. Click **Save and Continue** through the **Scopes** and **Test users** steps.
5. On the **OAuth consent screen / Audience** overview page, under **Publishing status**, click **Publish App** -> Confirm **Push to production**.

### 2.3 Create OAuth 2.0 Credentials
1. Go to **APIs & Services -> Credentials**.
2. Click **+ Create Credentials -> OAuth client ID**.
3. Select **Application type:** `Web application`.
4. Name it `Expense Manager Web Client`.
5. Under **Authorized redirect URIs**, click **+ Add URI** and paste:
   ```text
   https://developers.google.com/oauthplayground
   ```
   This one is for Step 3. The app's own two return addresses go on the same list (2.4); add them now if you already know your production domain.
6. Click **Create**.
7. Copy your **Client ID** (`GOOGLE_CLIENT_ID`) and **Client Secret** (`GOOGLE_CLIENT_SECRET`).

### 2.4 Add the app's return addresses (for Reconnect)
> **Why this matters:** during a Reconnect the Admin approves on Google's own screen and Google sends them back to the app. Google only sends anyone to an address listed on the OAuth client, so the app's two addresses must be on it: Production and localhost. Preview deployments get none on purpose; Reconnect is not offered there.

1. Find your production domain: it is the address the Household opens the app at, and `vercel project ls` lists it as the **Latest Production URL**. A new project has none until its first deploy (Step 6); come back here after it.
2. Go to **APIs & Services -> Credentials** (or **Google Auth Platform -> Clients**) and click the client **`Expense Manager Web Client`**.
3. Under **Authorized redirect URIs**, leave `https://developers.google.com/oauthplayground` in place, click **+ Add URI** and paste the Production address, with your own domain and no trailing slash:
   ```text
   https://<your production domain>/api/google-connection
   ```
4. Click **+ Add URI** again and paste the localhost address exactly:
   ```text
   http://localhost:3000/api/google-connection
   ```
5. Click **Save**. Google can take from a few minutes to a few hours to apply the change.

---

## Step 3: Generate Your Permanent `GOOGLE_REFRESH_TOKEN`

1. Open the [Google OAuth 2.0 Playground](https://developers.google.com/oauthplayground).
2. Click the **Gear icon (OAuth 2.0 Configuration)** in the top-right corner:
   - Check **"Use your own OAuth credentials"**.
   - Paste your **OAuth Client ID** and **OAuth Client Secret**.
   - Click **Close**.
3. On the left panel under **Step 1 (Select & authorize APIs)**, scroll to the bottom box (*"Input your own scopes"*) and paste:
   ```text
   https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/spreadsheets
   ```
4. Click **Authorize APIs**:
   - Sign in with the Google account that owns the `Expense Manager` folder.
   - When prompted with *"Google hasn't verified this app"*, click **Advanced** -> **Go to Family Expense Manager (unsafe)** -> **Continue**.
5. In **Step 2 (Exchange authorization code for tokens)**, click **Exchange authorization code for tokens**.
6. Copy the **`refresh_token`** value (starts with `1//0...`). This is your **`GOOGLE_REFRESH_TOKEN`**.

---

## Step 4: Get a Gemini API Key (For Receipt & PDF OCR), with billing on

1. Go to [Google AI Studio](https://aistudio.google.com/app/apikey).
2. Click **Create API Key** and select your `Family-Expense-Manager` Google Cloud project.
3. Copy the key (starts with `AIza`): this is your **`GEMINI_API_KEY`**.
4. **Enable billing on that project before scanning real receipts** (Tier 1, $5 prepay; see the [billing page](https://ai.google.dev/gemini-api/docs/billing)). On the free tier Google may use prompts and answers to improve its products and human reviewers may read them; on the paid tier it does not. A receipt costs well under $0.01.
5. Optional: `GEMINI_MODEL` (default `gemini-3.5-flash-lite`; `gemini-3.8-flash` reads more accurately and costs more).

---

## Step 5: Local Development & Bootstrap

1. Copy `.env.example` to `.env` in the root of the project (never committed to Git; `vercel dev` reads `.env`, not `.env.local`) and fill in every value:
   ```ini
   # Google OAuth2 Credentials
   GOOGLE_CLIENT_ID="your-client-id.apps.googleusercontent.com"
   GOOGLE_CLIENT_SECRET="GOCSPX-your-client-secret"
   GOOGLE_REFRESH_TOKEN="1//0g-your-permanent-refresh-token"

   # Google Drive & Sheets IDs (use a separate folder for development)
   GOOGLE_DRIVE_FOLDER_ID="your-expense-manager-folder-id"
   GOOGLE_SHEET_ID=""

   # Gemini Vision OCR
   GEMINI_API_KEY="AIzaSy-your-gemini-api-key"

   # Family Security & Device Pairing
   FAMILY_ACCESS_CODE="choose-a-secret-family-passphrase"
   JWT_SECRET="generate-a-random-32-char-secret-string"
   ```
   Leave `BLOB_STORE_ID` out of `.env` (or blank): it belongs to the deployed app. On localhost a Reconnect is saved to `.google-connection.local.json` in the project root (git-ignored), so a Reconnect on localhost does not affect Production. Under `vercel dev` that file is used automatically, whatever `.env` holds. If the local app shows no Reconnect action, add `VERCEL_ENV=development` to `.env`: it is the manual switch for a machine where `vercel dev` does not mark its functions as local.
2. Run `vercel dev --listen 3000`, open http://localhost:3000 and pair with the Access Code. The first paired device runs Bootstrap by itself: it creates the `Receipts` folder and the `Expenses_Database` Ledger (five tabs: `Expenses`, `Members`, `Categories`, `Recurring_Rules` and an empty `Books`; headers, eight Categories and an `admin` Member) inside your folder. There is nothing to run by hand, and running it again changes nothing. To watch it directly: `curl -c jar -X POST -H 'Content-Type: application/json' -d '{"accessCode":"..."}' http://localhost:3000/api/pair && curl -b jar -X POST http://localhost:3000/api/bootstrap`.
3. Open the Ledger (the app links to it from the Member picker) and set the Admin's PIN: Members tab, `PIN_Code` cell of the `admin` row, four digits. Optionally copy the Ledger's ID from its URL into `GOOGLE_SHEET_ID` so the functions skip the folder lookup.

---

## Step 6: Deploy to Vercel

Follow [README.md, "Deploy to Vercel"](README.md#deploy-to-vercel). In short: `vercel link --yes --project family-expenses`, add **every** variable of [README.md, "Environment variables"](README.md#environment-variables) (`FAMILY_ACCESS_CODE`, `JWT_SECRET`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REFRESH_TOKEN`, `GOOGLE_DRIVE_FOLDER_ID`, `GOOGLE_SHEET_ID` if used, `GEMINI_API_KEY`, `GEMINI_MODEL`; not `BLOB_STORE_ID`, which Vercel sets) to **both Production and Preview**, create the store for the Google Connection (below), then `vercel deploy --prod`. A variable added after a deploy needs a new deploy.

**The store for the Google Connection.** A Reconnect saves the new Google Connection in a private Vercel Blob store connected to the project. Create and connect it once, from the linked project folder, with Vercel CLI 68.6.0 or newer (`npx vercel@68.6.0` in place of `vercel` works; that is the version these commands were confirmed on, and the one the wizard fetches when the installed CLI is older):

```sh
vercel storage status    # a google-connection row already? Then skip the next two lines.
vercel storage create google-connection --type blob --access private --region bom1
vercel storage connect google-connection --environment production --environment preview --yes
vercel storage status
```

Check the last command's row for `google-connection`. It must show `production, preview`, read `oidc (no static credentials)` and list `BLOB_STORE_ID`. If it does not, run `vercel storage update google-connection --auth oidc --environment production --environment preview --yes` and check again.

- Do **not** use `vercel blob create-store ... --yes`. It connects the store with a long-lived static credential (`BLOB_READ_WRITE_TOKEN`) and sets no `BLOB_STORE_ID`.
- Pass `--region bom1` (the region the functions run in). It defaults to `iad1` and cannot be changed later.
- Vercel sets `BLOB_STORE_ID` on Production and Preview by itself. It is the store's identifier, **not a secret**, and you never type it anywhere. Vercel also adds `BLOB_WEBHOOK_PUBLIC_KEY`; the app does not use it.
- Without the store the app still works on `GOOGLE_REFRESH_TOKEN` and simply offers no Reconnect.

After the first deploy, add the Production return address (2.4) if you could not do it earlier.

---

## Step 7: Onboard Family Devices (Parents & Kids)

Follow [README.md, "First pairing"](README.md#first-pairing). In short:

1. Pair your own phone with the `FAMILY_ACCESS_CODE` (on an iPhone: Add to Home Screen first, then pair inside the installed app). This first pairing runs Bootstrap.
2. Set your Admin PIN in the Ledger (Members tab, `PIN_Code` of the `admin` row), then tap the Admin avatar and type it.
3. In Admin Mode tap **Pair a device**: a QR code and a Pair Code.
   - **Android (Chrome):** scan the QR (it pairs at once); then tap **Install the app** when the app offers it, or Chrome's menu `⋮` -> **Install app / Add to Home screen**.
   - **iPhone/iPad:** in Safari tap **Share** -> **Add to Home Screen** -> **Add**, open **Expenses** from the Home Screen and **type the Pair Code** there (a QR scanned with the camera pairs Safari only, not the Home Screen app).

---

## Step 8: Reconnect the Google Connection

The **Google Connection** is the Household's standing permission to act as your Google account. It can die even when everything above was done right: you remove the app's access in your Google account, change your Google password, or it goes unused for six months. Admin Mode then says in one plain sentence that Google is disconnected. Parents and kids see one line asking them to tell you, and keep logging; their Expenses and Receipts wait on the phone and Sync by themselves afterwards.

### 8.1 Reconnect from the app
1. Open **Admin Mode**. Tap **Reconnect Google** on the disconnected message, or **Reconnect** on the **Google Connection** row beside the Ledger link. That row is always there and shows the connected account's email, so you can rehearse this while everything works.
2. On Google's own account chooser, pick the Google account that **owns the `Expense Manager` folder**.
3. Google shows **"Google hasn't verified this app"**. This is expected: the app is your own Google Cloud project, published without Google's verification because only you ever approve it (2.2). Tap **Advanced** -> **Go to Family Expense Manager (unsafe)** -> allow both permissions.
4. Google sends you back to the app, which names the account now connected. Every paired device works again within seconds. No computer, no pasting, no redeploy.

If Google's screen finished in a separate browser window (an iPhone Home Screen app may do this), that window says Google is reconnected; go back to the app.

### 8.2 Who can Reconnect: the folder's owner, in My Drive
- Only the Google account that **owns** the Household's folder can Reconnect. Any other account is refused and nothing changes, including a Member on a paired phone and someone you shared the folder with as an editor. Cancelling on Google's screen also changes nothing.
- The folder must be in your own **My Drive**. A folder inside a **Shared Drive is not supported**: it has no owner, so Reconnect is always refused. Such a Household keeps working on `GOOGLE_REFRESH_TOKEN` (Step 3).

### 8.3 Which Google Connection the app uses
1. The **stored Google Connection**, saved by the last Reconnect, first.
2. The **`GOOGLE_REFRESH_TOKEN` environment variable** (Step 3) as the fallback: when nothing is stored yet, the store cannot be read, or Google rejects the stored one.

The app works while either is alive. Where Reconnect is offered:

| Where | Reconnect | Stored in |
|---|---|---|
| Production | yes | the private Blob store (Step 6), shared with Preview |
| localhost (`vercel dev --listen 3000`) | yes | `.google-connection.local.json`; **does not affect Production** |
| Preview deployments | **not offered** (their addresses are not registered at Google, 2.4) | reads the one stored from Production |
| A deployment without the store (`BLOB_STORE_ID` absent) | not offered | nothing stored; the environment variable only |

### 8.4 The way out when the button cannot be reached
Reconnect is in Admin Mode, and Admin Mode needs the Members saved on your phone. If the Google Connection is dead **and** your phone has no saved Members (newly paired, or its app data was cleared), the app stops at "Could not load the Household" and there is no button to tap. Then:

1. **Re-run the wizard:** `bash scripts/setup-wizard.sh`. Press Enter to keep every saved value, mint a new `GOOGLE_REFRESH_TOKEN` at that stage (Step 3 by hand) and let the last stage push it to Vercel Production and Preview.
2. **Redeploy:** `vercel deploy --prod`.

The app is then back on the environment variable, the Members load, and Reconnect is available in Admin Mode again.

---

## Step 9: Add a Book

A **Book** is a separate set of Expenses, Categories and Receipts with its own Drive folder and its own Ledger. Everything you set up in Steps 1 to 8 is the **Family** Book. Add another Book, such as **Home Build**, when you want to track some spending completely apart from Family. You need no computer, no new variable in Vercel and no redeploy: only Google Drive and the Family Ledger. The full reference, with every message the app can show, is [README.md, "Add a Book"](README.md#add-a-book).

### 9.1 Once only: give the Family Ledger its `Books` tab
A Household set up before Books existed has no `Books` tab yet. Open **Admin Mode** and tap **Repair the Ledger and Drive folder** once. It says **"Added the Books tab."** A Household set up after Books existed already has the tab, and Repair changes nothing.

### 9.2 Make the Book's folder
1. In [Google Drive](https://drive.google.com/), signed in as the Admin, make a **new, empty folder** in **My Drive**, for example `Home Build`. Not in a **Shared Drive**: the app cannot use a folder there.
2. Open the folder and copy its ID from the address bar: the part after `/folders/`, the same way as [Step 1](#step-1-get-your-google-drive-folder-id). Copy only the ID, not the whole address.

### 9.3 Add one row to the `Books` tab
Open the Family Ledger (**Open the Ledger** in Admin Mode, while Family is open), go to the `Books` tab and fill in one row under the header:

| Book_Name | Kind | Drive_Folder_ID | Accent_Color | Visible_To_Roles |
|---|---|---|---|---|
| `Home Build` | `whole` | the ID from 9.2 | `brass` | `admin, parent` |

- **Book_Name:** the name shown in the app's header and switch.
- **Kind:** `whole` for a **Whole Book** (one Budget per Category for the Book's whole life, like a home build) or `monthly` for a **Monthly Book** (monthly Budgets, like Family). **The kind is fixed the first time the Book is opened.**
- **Drive_Folder_ID:** the folder ID from 9.2. A different folder ID is a different Book.
- **Accent_Color:** `brass` or `mocha`. Blank or anything else means `brass`.
- **Visible_To_Roles:** which Roles may open the Book, separated by commas: `admin`, `parent`, `kid`. **A blank cell means all Roles, kids included.** That is why Home Build's row says `admin, parent`.

### 9.4 Open the Book once as the Admin
1. Wait about a minute, then open **Admin Mode** (or close and reopen the app). A switch appears in the header.
2. Tap the switch and pick your Book. The first time, the app makes a `Receipts` folder and an `Expenses_Database` Ledger inside the Book's folder. A Whole Book starts with fourteen building Categories at Budget 0.
3. Tap **Open the Ledger** while the Book is open: that opens the Book's own Ledger. Set its Budgets in the `Categories` tab whenever you have them.

Parents can open the Book only after you have done this once; until then the app asks them to ask the Admin to open it once.

### 9.5 Good to know
- **Fix a skipped row.** A row the app cannot use is skipped and Admin Mode, under **Household tools**, says which row and why, for example "Row 3 of Books was skipped: no folder ID". Family keeps working whatever is in the `Books` tab.
- **Rename freely.** You can change a Book's name, colour or Roles at any time. Do not change its folder ID or its kind.
- **Do not rename a Book's Ledger** (`Expenses_Database`) in Drive. The app finds it by that name inside the Book's folder; renamed, the app makes a new, empty Ledger beside it.
- **Hide a finished Book** by deleting its row. Nothing in Drive is removed. **Bring it back** by adding the same row again, with the same folder ID and kind.
- **Shared by every Book:** the Members and their PINs, the Access Code, Pairing and the Google Connection. If the Google Connection dies, every Book stops until you Reconnect ([Step 8](#step-8-reconnect-the-google-connection)); one Reconnect brings every Book back.
