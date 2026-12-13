/**
 * Typed client for the Go functions under /api.
 *
 * One function per endpoint so tests can hand in a fake `fetch` that returns
 * exactly one response shape. Every non-2xx body is the server's
 * `{ code, message }` envelope and is surfaced as an ApiError.
 *
 * Every call that touches money or a Receipt takes the Book it acts on as
 * its last argument (ADR-0005). Left out, it is the current Book. Family is
 * sent as no `book` parameter at all, so its requests are what they were
 * before Books.
 */
import { currentBook, withBook, type BookId } from './book'

/** Non-2xx response from a function. `code` is the server's machine-readable reason. */
export class ApiError extends Error {
  readonly code: string
  readonly status: number
  /** The whole error body, for envelopes that carry more than `{ code, message }` (409 DUPLICATE_RECEIPT). */
  readonly body: unknown

  constructor(status: number, code: string, message: string, body?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.body = body
  }
}

/** What the `pair` GET reports: whether this device holds a valid Session. */
export type SessionState = {
  paired: boolean
}

type ErrorEnvelope = { code?: unknown; message?: unknown }

export async function readJson<T>(res: Response): Promise<T> {
  if (res.ok) return (await res.json()) as T
  let envelope: ErrorEnvelope = {}
  try {
    envelope = (await res.json()) as ErrorEnvelope
  } catch {
    // Non-JSON error body (e.g. a platform 502 page): fall through to defaults.
  }
  throw new ApiError(
    res.status,
    typeof envelope.code === 'string' ? envelope.code : 'HTTP_ERROR',
    typeof envelope.message === 'string' ? envelope.message : `Request failed with status ${res.status}`,
    envelope,
  )
}

/** Asks the `pair` function whether this device is paired. */
export async function getSessionState(fetchImpl: typeof fetch = fetch): Promise<SessionState> {
  const res = await fetchImpl('/api/pair', {
    method: 'GET',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  const body = await readJson<{ paired?: unknown }>(res)
  return { paired: body.paired === true }
}

/**
 * Pairs this device with the Household by sending the Access Code to the
 * `pair` function. A wrong code rejects with an ApiError whose `code` is
 * `WRONG_ACCESS_CODE` (after the server's deliberate delay). On success the
 * server has set the httpOnly Session cookie; nothing is stored client-side.
 */
export async function pairDevice(accessCode: string, fetchImpl: typeof fetch = fetch): Promise<SessionState> {
  const res = await fetchImpl('/api/pair', {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify({ accessCode }),
  })
  const body = await readJson<{ paired?: unknown }>(res)
  return { paired: body.paired === true }
}

/**
 * Pairs this device with a Pair Code (typed in the Gatekeeper, or the
 * `pairToken` from the Admin's QR link). Same Session as the Access Code; a
 * stale or wrong code rejects with `WRONG_PAIR_CODE` after the delay.
 */
export async function pairWithCode(pairCode: string, fetchImpl: typeof fetch = fetch): Promise<SessionState> {
  const res = await fetchImpl('/api/pair', {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify({ pairCode }),
  })
  const body = await readJson<{ paired?: unknown }>(res)
  return { paired: body.paired === true }
}

/** What `pair-token` returns: the current Pair Code, the QR link carrying it, and when it stops working (RFC 3339). */
export type PairToken = { pairCode: string; url: string; expiresAt: string }

/** Asks `pair-token` for the code the Admin's pairing modal shows. */
export async function getPairToken(fetchImpl: typeof fetch = fetch): Promise<PairToken> {
  const res = await fetchImpl('/api/pair-token', {
    method: 'GET',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  const body = await readJson<Partial<Record<keyof PairToken, unknown>>>(res)
  if (typeof body.pairCode !== 'string' || typeof body.url !== 'string' || typeof body.expiresAt !== 'string' || !body.pairCode) {
    throw new ApiError(res.status, 'BAD_RESPONSE', 'The server sent no Pair Code', body)
  }
  return { pairCode: body.pairCode, url: body.url, expiresAt: body.expiresAt }
}

/** A Member's permission tier (GLOSSARY: Role). */
export type Role = 'admin' | 'parent' | 'kid'

/**
 * The one Role-visibility rule, for a Category's `visibleToRoles` and a
 * Book's `roles` alike: a Member with `role` may see it when the list says
 * `all` or names that Role. (The server reads a blank cell as `all`.)
 */
export function visibleTo(roles: readonly string[], role: Role): boolean {
  return roles.includes('all') || roles.includes(role)
}

/** Every Payment Method, in the order the form shows them. */
export const PAYMENT_METHODS = ['UPI', 'Cash', 'Card', 'Bank Transfer'] as const

/** How an Expense was paid (GLOSSARY: Payment Method). */
export type PaymentMethod = (typeof PAYMENT_METHODS)[number]

/** A Members row as the server returns it: a hash of the PIN, never the PIN. */
export type Member = {
  memberId: string
  name: string
  role: Role
  defaultPaymentMethod: PaymentMethod
  /** Hex SHA-256 of `${memberId}:${pin}`, or null when no PIN is set. */
  pinHash: string | null
  avatarColor: string
}

export type Category = {
  name: string
  emoji: string
  colorHex: string
  /** 0 means no Burn Rate bar. */
  monthlyBudgetLimit: number
  /** `['all']` or a subset of the roles. */
  visibleToRoles: string[]
}

export type RecurringRule = {
  ruleId: string
  title: string
  amount: number
  category: string
  dueDayOfMonth: number
}

/** What the Household owes a Member who paid from their own pocket. */
export type ReimbursementStatus = 'none' | 'pending' | 'done'

/** One Expenses row as the server returns it. */
export type Expense = {
  /** UUID generated on the device before the first send. */
  id: string
  /** ISO-8601 in IST, set by the server. */
  createdAt: string
  updatedAt: string
  /** `YYYY-MM-DD` (IST calendar date). */
  expenseDate: string
  /** Member IDs; an unknown one renders as "Unknown". */
  loggedBy: string
  paidBy: string
  /** Rupees, at most two decimals. */
  amount: number
  currency: 'INR'
  category: string
  merchantNote: string
  paymentMethod: PaymentMethod
  driveFileId: string
  driveViewUrl: string
  fileHash: string
  reimbursementStatus: ReimbursementStatus
  status: ExpenseStatus
  /**
   * The number the merchant printed on the Receipt (GLOSSARY: Receipt
   * Number), as text; blank means none. Absent from an older server or an
   * older copy kept on the phone.
   */
  receiptNumber?: string
  /**
   * Who was paid (GLOSSARY: Payee), as text; blank means none. Recorded in
   * a Whole Book only: always blank in a Monthly Book. Absent from an older
   * server or an older copy kept on the phone.
   */
  payee?: string
}

/** An Expense's lifecycle; a deleted one stays in the Ledger (GLOSSARY: Soft Delete). */
export type ExpenseStatus = 'active' | 'deleted'

/** Whether an Expense counts: not Soft Deleted. */
export function isActive(expense: Pick<Expense, 'status'>): boolean {
  return expense.status === 'active'
}

/** What a create sends: the Expense minus everything the server sets. */
export type CreateExpenseInput = Pick<
  Expense,
  'id' | 'expenseDate' | 'loggedBy' | 'paidBy' | 'amount' | 'category' | 'merchantNote' | 'paymentMethod' | 'reimbursementStatus'
> &
  Partial<Pick<Expense, 'payee'>> &
  ReceiptFields

/**
 * The Receipt half of a create (ticket 06): the uploaded file under its
 * temporary name, the SHA-256 of the original, the Receipt Number the
 * Member confirmed on the Scan form, and `force` to save past a
 * DUPLICATE_RECEIPT ("Add anyway"). The server finds a duplicate by the
 * file's hash, or by the same Receipt Number and Amount.
 */
export type ReceiptFields = {
  driveFileId?: string
  fileHash?: string
  receiptNumber?: string
  force?: boolean
}

/** The longest Receipt Number the Ledger takes (pkg/ledger MaxReceiptNumberLength). */
export const MAX_RECEIPT_NUMBER = 40

/** A Receipt Number as the Ledger keeps it: trimmed, and undefined when blank or absent (none). */
export function normaliseReceiptNumber(value: string | null | undefined): string | undefined {
  const number = (value ?? '').trim()
  return number === '' ? undefined : number
}

/** The longest Payee the Ledger takes, in characters (pkg/ledger MaxPayeeLength). */
export const MAX_PAYEE = 80

/**
 * A Payee as the server keeps it: trimmed, with the spaces inside it
 * collapsed to one; undefined when blank or absent (none).
 */
export function normalisePayee(value: string | null | undefined): string | undefined {
  const payee = (value ?? '').trim().split(/\s+/).join(' ')
  return payee === '' ? undefined : payee
}

/** The Expense that already holds this Receipt, when `err` is a 409 DUPLICATE_RECEIPT; otherwise null. */
export function duplicateReceiptOf(err: unknown): Expense | null {
  if (!(err instanceof ApiError) || err.status !== 409 || err.code !== 'DUPLICATE_RECEIPT') return null
  const expense = (err.body as { expense?: unknown } | undefined)?.expense
  return expense && typeof expense === 'object' ? (expense as Expense) : null
}

/** The answer to a create: the stored Expense, and whether it was already there. */
export type CreateExpenseResult = {
  expense: Expense
  /** True when the server already held this ID (a retried create): nothing was appended. */
  replayed: boolean
}

/** What period a Book's Budgets cover (GLOSSARY: Monthly Book, Whole Book). */
export type BookKind = 'monthly' | 'whole'

/** The colour a Book other than Family shows its name and main buttons in. */
export type BookAccent = 'brass' | 'mocha'

/** A Book other than Family, as a valid row of the `Books` tab lists it (GLOSSARY: Book). */
export type Book = {
  /** The Book's Drive folder ID: its identity, and what `book` carries to the server. */
  id: string
  name: string
  kind: BookKind
  accent: BookAccent
  /** `['all']` or the Roles that may open the Book, as a Category's `visibleToRoles`. */
  roles: string[]
}

/** Why a row of the `Books` tab is not a Book. */
export type BookSkipReason = 'NO_NAME' | 'NO_FOLDER_ID' | 'UNKNOWN_KIND' | 'DUPLICATE_FOLDER' | 'FAMILY_FOLDER'

/** A row of the `Books` tab the Admin has to fix; `row` is the row number the Family Ledger's `Books` tab shows. */
export type SkippedBookRow = { row: number; reason: BookSkipReason }

/** What the `expenses` GET returns: everything a device needs to start. */
export type ReadModel = {
  /** Active Expenses in the window (default 90 days back to tomorrow, IST), newest first. */
  expenses: Expense[]
  members: Member[]
  categories: Category[]
  recurringRules: RecurringRule[]
  ledgerUrl: string
  /** RFC 3339 in IST. */
  serverTime: string
  /**
   * The Household's Books other than Family, in `Books` tab order. Absent
   * from an older server or an older copy kept on the phone: read it with
   * `booksOf` (bookList.ts).
   */
  books?: Book[]
  /** The `Books` rows that are not Books, in tab order. Absent as `books` is. */
  booksSkipped?: SkippedBookRow[]
}

/** One thing Bootstrap ensured. */
export type BootstrapItem = { id?: string; url?: string; created: boolean }

/** What the `bootstrap` POST returns: what was found versus created. */
export type BootstrapReport = {
  receiptsFolder: BootstrapItem
  ledger: BootstrapItem
  tabs: Record<string, BootstrapItem>
  seeded: Record<string, number>
  /** Found tabs whose empty row 1 got the headers. Absent from an older server. */
  headersWritten?: string[]
  /** Found tabs whose row 1 lacked only trailing headers, and the ones Bootstrap added at the end. */
  headersExtended?: HeaderExtension[]
  /** Found tabs whose row 1 is not the headers; Bootstrap left them alone. */
  headerMismatches?: HeaderMismatch[]
}

/** A tab whose row 1 Bootstrap finished, e.g. Receipt_Number added to an older Ledger's Expenses tab. */
export type HeaderExtension = { tab: string; added: string[] }

/** A tab whose row 1 is not what the app reads; `message` is for the Admin. */
export type HeaderMismatch = { tab: string; found: string[]; expected: string[]; message: string }

/**
 * Runs Bootstrap of `book`: ensures its Receipt Store and Ledger exist with
 * their tabs, headers and seed rows. Idempotent, so calling it again is harmless.
 */
export async function runBootstrap(fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<BootstrapReport> {
  const res = await fetchImpl(withBook('/api/bootstrap', book), {
    method: 'POST',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  return readJson<BootstrapReport>(res)
}

/**
 * An inclusive `YYYY-MM-DD` window; a missing end takes the server default.
 * `reimbursement: 'pending'` asks instead for every active Expense still
 * owed, whatever its date (the Reimbursable Queue).
 */
export type ExpenseWindow = { from?: string; to?: string; reimbursement?: 'pending' }

/**
 * Loads the read model from the `expenses` function, optionally for a wider
 * or narrower date window than the default (Admin Mode's month view), or
 * for every pending Reimbursement. `book` is the Book to read.
 */
export async function getReadModel(fetchImpl: typeof fetch = fetch, window: ExpenseWindow = {}, book: BookId = currentBook()): Promise<ReadModel> {
  const query = new URLSearchParams()
  if (window.reimbursement) query.set('reimbursement', window.reimbursement)
  if (window.from) query.set('from', window.from)
  if (window.to) query.set('to', window.to)
  const qs = query.toString()
  const res = await fetchImpl(withBook(qs ? `/api/expenses?${qs}` : '/api/expenses', book), {
    method: 'GET',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  const body = await readJson<Partial<ReadModel>>(res)
  return {
    expenses: Array.isArray(body.expenses) ? body.expenses : [],
    members: Array.isArray(body.members) ? body.members : [],
    categories: Array.isArray(body.categories) ? body.categories : [],
    recurringRules: Array.isArray(body.recurringRules) ? body.recurringRules : [],
    ledgerUrl: typeof body.ledgerUrl === 'string' ? body.ledgerUrl : '',
    serverTime: typeof body.serverTime === 'string' ? body.serverTime : '',
    ...(Array.isArray(body.books) ? { books: body.books } : {}),
    ...(Array.isArray(body.booksSkipped) ? { booksSkipped: body.booksSkipped } : {}),
  }
}

/**
 * Creates an Expense in `book`. The `id` is generated once on the device, so sending
 * the same input again after a lost response is answered with the stored
 * row (200) instead of a second row.
 */
export async function createExpense(input: CreateExpenseInput, fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<CreateExpenseResult> {
  const res = await fetchImpl(withBook('/api/expenses', book), {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify(input),
  })
  const expense = await readJson<Expense>(res)
  return { expense, replayed: res.status === 200 }
}

/**
 * What an edit sends: the ID plus the editable fields. A field left out
 * keeps its stored value, so "Mark done" can send only the Reimbursement.
 */
export type UpdateExpenseInput = Pick<Expense, 'id'> &
  Partial<Pick<Expense, 'expenseDate' | 'paidBy' | 'amount' | 'category' | 'merchantNote' | 'paymentMethod' | 'reimbursementStatus' | 'receiptNumber' | 'payee'>>

/**
 * Edits an Expense of `book` in place and returns it as stored (`updatedAt` stamped).
 * An Expense deleted meanwhile rejects with `EXPENSE_NOT_FOUND` (404).
 */
export async function updateExpense(input: UpdateExpenseInput, fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<Expense> {
  const res = await fetchImpl(withBook('/api/expenses', book), {
    method: 'PUT',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify(input),
  })
  return readJson<Expense>(res)
}

/**
 * Deletes an Expense of `book` (Soft Delete: the row stays in the Ledger marked
 * deleted) and returns it with `status: 'deleted'`. Deleting twice is
 * harmless; an unknown ID rejects with `EXPENSE_NOT_FOUND` (404).
 */
export async function deleteExpense(id: string, fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<Expense> {
  const res = await fetchImpl(withBook(`/api/expenses?${new URLSearchParams({ id })}`, book), {
    method: 'DELETE',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  return readJson<Expense>(res)
}

/**
 * What the `google-connection` function reports (GLOSSARY: Google
 * Connection): whether the Household's Google Connection is alive, the
 * Google account it acts as, and whether this deployment can Reconnect
 * (not a Preview deployment, and one given somewhere to store it).
 */
export type GoogleConnectionStatus = {
  connected: boolean
  /** The connected Google account; null when disconnected or not known. */
  email: string | null
  canReconnect: boolean
}

/** Asks `google-connection` for the status of the Household's Google Connection. */
export async function getGoogleConnection(fetchImpl: typeof fetch = fetch): Promise<GoogleConnectionStatus> {
  const res = await fetchImpl('/api/google-connection', {
    method: 'GET',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  const body = await readJson<Partial<Record<keyof GoogleConnectionStatus, unknown>>>(res)
  // A half answer must not read as "disconnected": that would send the Admin to Reconnect for nothing.
  if (typeof body.connected !== 'boolean' || typeof body.canReconnect !== 'boolean') {
    throw new ApiError(res.status, 'BAD_RESPONSE', 'The server did not say whether Google is connected', body)
  }
  return {
    connected: body.connected,
    email: typeof body.email === 'string' && body.email !== '' ? body.email : null,
    canReconnect: body.canReconnect,
  }
}

/**
 * Starts a Reconnect: asks `google-connection` for the address of Google's
 * consent screen, for the whole window to navigate to. A deployment that
 * cannot Reconnect rejects with `RECONNECT_UNAVAILABLE` (409).
 */
export async function startReconnect(fetchImpl: typeof fetch = fetch): Promise<string> {
  const res = await fetchImpl('/api/google-connection', {
    method: 'POST',
    headers: { Accept: 'application/json' },
    credentials: 'same-origin',
  })
  const body = await readJson<{ url?: unknown }>(res)
  if (typeof body.url !== 'string' || !isWebAddress(body.url)) {
    throw new ApiError(res.status, 'BAD_RESPONSE', 'The server sent no address for Google', body)
  }
  return body.url
}

/** A whole `http(s)` address: the only thing the window is ever sent to. */
function isWebAddress(value: string): boolean {
  try {
    return ['https:', 'http:'].includes(new URL(value).protocol)
  } catch {
    return false
  }
}
