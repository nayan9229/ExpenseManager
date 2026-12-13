/**
 * The read model: everything a device needs after pairing, loaded through
 * TanStack Query so every screen shares one cached copy and one refetch.
 *
 * There is one read model per Book (ADR-0005). Every cached query is keyed
 * by its Book, right after the root, so opening another Book never shows
 * one Book's data as another's. Every function here takes the Book it acts
 * on; left out, it is the current Book.
 *
 * Bootstrap (GLOSSARY) runs once per device and Book before the first
 * load; the flag lives in device memory so a reinstall runs it again,
 * which is harmless because Bootstrap is idempotent. Only an Admin
 * triggers the Bootstrap of a Book other than Family (spec): anyone else's
 * load only reads it.
 */
import { QueryClient, useQuery } from '@tanstack/react-query'
import {
  ApiError,
  getReadModel,
  runBootstrap,
  type CreateExpenseInput,
  type Expense,
  type ReadModel,
  type Role,
  type UpdateExpenseInput,
} from './api'
import { FAMILY_BOOK, currentBook, useCurrentBook, type BookId } from './book'
import { BookCannotOpen } from './bookCannotOpen'
import { appDb, type QueueItem, type QueuedReceipt } from './db'
import { forgetBootstrapped, isBootstrapped, markBootstrapped, type DeviceStore } from './device'
import { isGoogleDisconnected } from './googleConnection'
import { OfflineQueue, type QueueRequest, type Saved } from './offlineQueue'
import { byNewest } from './quickExpense'

/**
 * Whether a failed load is tried again: when the network dropped or Google
 * hiccupped, twice at most. Never for a definite answer such as NOT_PAIRED
 * or SERVER_MISCONFIGURED, nor for a dead Google Connection, which stays
 * dead until the Admin Reconnects, nor for a Book whose folder Google said
 * cannot be reached, which stays so until the Admin fixes it.
 */
export function retriesLoad(failureCount: number, error: unknown): boolean {
  if (isGoogleDisconnected(error)) return false
  if (error instanceof ApiError && error.code === 'BOOK_UNREACHABLE') return false
  return failureCount < 2 && (!(error instanceof ApiError) || error.status >= 502)
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      retry: retriesLoad,
    },
  },
})

/**
 * The root of every Book's cached read models. Invalidate it when something
 * may have changed in any Book: a Sync (it sends every Book's waiting
 * items) or a Reconnect.
 */
export const allReadModelsKey = ['readModel'] as const

/**
 * The cached read model of `book` (the default window). Every other cached
 * window of the Book (a month, the pending Reimbursements) sits under it,
 * so invalidating it refreshes all of that Book's and no other Book's.
 */
export const readModelKey = (book: BookId) => [...allReadModelsKey, book] as const

/**
 * The Offline Queue items of every Book, oldest first, for badges and the
 * "Needs attention" list. The one cached value not keyed by Book: Sync and
 * the waiting count cover every Book, and each item carries its own `book`.
 */
export const offlineQueueKey = ['offlineQueue'] as const

let shared: OfflineQueue | null = null

/** The app's Offline Queue on the device database. */
export function appQueue(): OfflineQueue {
  shared ??= new OfflineQueue({
    db: appDb(),
    onSynced: (report) => {
      void showQueue().catch(() => {})
      if (report.synced > 0) void queryClient.invalidateQueries({ queryKey: allReadModelsKey })
    },
  })
  return shared
}

type Deps = {
  fetchImpl?: typeof fetch
  /** Undefined means the device settings; null means no memory at all. */
  store?: DeviceStore | null
  /** Where the loaded read model is kept for a start with no network; null keeps nothing. */
  queue?: OfflineQueue | null
  /** The Book to load; the current Book when left out. */
  book?: BookId
  /**
   * The Role of the Member the load is for. Only `admin` Bootstraps a Book
   * other than Family; left out, the Member is not taken for the Admin.
   */
  role?: Role | null
}

/**
 * Whether a load of `book` for a Member with `role` may Bootstrap it: Family
 * for anyone, as before Books; any other Book for the Admin only.
 */
const mayBootstrap = (book: BookId, role: Role | null | undefined) => book === FAMILY_BOOK || role === 'admin'

/**
 * Runs Bootstrap of `book` if this device never has and the Member may
 * (mayBootstrap), then loads the Book's read model, keeps it on the device,
 * and returns it with the Book's part of the Offline Queue laid over it. A
 * successful load proves the network works, so Sync is started too.
 *
 * A Member who may not Bootstrap only reads the Book; a read that succeeds
 * marks it as set up, so later loads do not Bootstrap it either. When that
 * read finds no Ledger, it rejects with a BookCannotOpen `ask-admin` ("Ask
 * the Admin to open <Book> once."): the Member never makes a Book's Ledger.
 */
export async function loadReadModel({ fetchImpl = fetch, store, queue = appQueue(), book = currentBook(), role }: Deps = {}): Promise<ReadModel> {
  const setUp = isBootstrapped(store, book)
  const bootstrap = mayBootstrap(book, role)
  if (!setUp && bootstrap) {
    await runBootstrap(fetchImpl, book)
    markBootstrapped(store, book)
  }
  let model: ReadModel
  try {
    model = await getReadModel(fetchImpl, {}, book)
    if (!setUp && !bootstrap) markBootstrapped(store, book)
  } catch (err) {
    if (err instanceof ApiError && err.code === 'LEDGER_NOT_FOUND') {
      // The Ledger went missing after this device bootstrapped (deleted by
      // hand, or the folder changed): Bootstrap again on the next load, if
      // the Member may; anyone else is told to ask the Admin.
      forgetBootstrapped(store, book)
      if (!bootstrap) throw new BookCannotOpen('ask-admin', book, 'this Book', { cause: err })
    }
    throw err
  }
  if (!queue) return model
  try {
    await queue.remember(model, book)
    const shown = (await queue.readModel(book)) ?? model
    void queue.sync()
    return shown
  } catch {
    // IndexedDB refused: show the server copy, keep nothing.
    return model
  }
}

/**
 * Puts `book`'s kept read model (with the queue over it) into the query
 * cache before a screen renders it, so the app opens, and a Book opens,
 * with no network. It keeps the time it was loaded, so it is refetched as
 * soon as it is stale. Resolves true when there was something to show.
 */
export async function showKeptReadModel(client: QueryClient = queryClient, queue: OfflineQueue = appQueue(), book: BookId = currentBook()): Promise<boolean> {
  try {
    const [model, items, savedAt] = await Promise.all([queue.readModel(book), queue.items(), queue.rememberedAt(book)])
    client.setQueryData(offlineQueueKey, items)
    if (!model) return false
    client.setQueryData(readModelKey(book), model, { updatedAt: savedAt ?? 0 })
    return true
  } catch {
    return false
  }
}

/** Copies the queue and the read model of `book` that it changes into the query cache, keeping the read model's load time. */
export async function showQueue(client: QueryClient = queryClient, queue: OfflineQueue = appQueue(), book: BookId = currentBook()): Promise<void> {
  const [model, items] = await Promise.all([queue.readModel(book), queue.items()])
  client.setQueryData(offlineQueueKey, items)
  const key = readModelKey(book)
  if (model) client.setQueryData(key, model, { updatedAt: client.getQueryState(key)?.dataUpdatedAt ?? 0 })
}

let roleOnScreen: Role | null = null

/**
 * Sets the Role of the Member on screen (null on the Member picker): the
 * Role every load of the shared read model is made for, so a refetch
 * Bootstraps a Book other than Family only while the Admin is on screen.
 */
export function setRoleOnScreen(role: Role | null): void {
  roleOnScreen = role
}

/**
 * The shared read model query of `book`: its key, and a load for the Member
 * on screen at the moment it runs.
 */
export function readModelQuery(book: BookId, deps: Omit<Deps, 'book' | 'role'> = {}) {
  return { queryKey: readModelKey(book), queryFn: () => loadReadModel({ ...deps, book, role: roleOnScreen }) }
}

/** The current Book's read model query, shared by every screen. */
export function useReadModel() {
  return useQuery(readModelQuery(useCurrentBook()))
}

/** The Offline Queue as the screens see it (filled by `showQueue`, never fetched). */
export function useOfflineQueue(): QueueItem[] {
  const { data } = useQuery({
    queryKey: offlineQueueKey,
    queryFn: () => appQueue().items(),
    staleTime: Infinity,
    networkMode: 'always',
  })
  return data ?? []
}

/** The read model with `expense` added (or replacing the copy with its ID), newest first. */
export function withExpense(model: ReadModel, expense: Expense): ReadModel {
  const expenses = [expense, ...model.expenses.filter((e) => e.id !== expense.id)].sort(byNewest)
  return { ...model, expenses }
}

/** The read model without the Expense whose ID is `id`. */
export function withoutExpense(model: ReadModel, id: string): ReadModel {
  return { ...model, expenses: model.expenses.filter((e) => e.id !== id) }
}

type SaveDeps = {
  client?: QueryClient
  queue?: OfflineQueue
  /** Refetch the server copy once the change reached it (default). Tests turn it off. */
  refetch?: boolean
  /** The Book the change belongs to: the Book that is open as the Member saves, when left out. */
  book?: BookId
}

/**
 * Runs one save through the Offline Queue: the change is on the phone (and
 * on screen) before any network, stamped with its Book, then Sync sends
 * it. That Book's part of the query cache is brought up to date whatever
 * happened; a refusal is passed on.
 */
async function throughQueue(request: QueueRequest, { client = queryClient, queue = appQueue(), refetch = true, book = currentBook() }: SaveDeps): Promise<Saved> {
  let saved: Saved | undefined
  try {
    saved = await queue.save(request, book)
    return saved
  } finally {
    await showQueue(client, queue, book).catch(() => {})
    if (saved && !saved.queued) void client.invalidateQueries({ queryKey: readModelKey(book), refetchType: refetch ? 'active' : 'none' })
  }
}

/** A saved create: the Expense to show, and whether it is still waiting on the phone. */
export type SavedExpense = { expense: Expense; queued: boolean }

/**
 * Saves a new Expense (with a Receipt kept on the phone, when the upload
 * could not happen). With signal it waits for the server; with none it
 * resolves at once with `queued: true` ("Saved on phone, will sync when
 * online"). A definite refusal rejects with the ApiError and leaves
 * nothing queued, so the screen keeps the draft and its ID.
 */
export async function saveExpense(
  input: CreateExpenseInput,
  { receipt, ...deps }: SaveDeps & { receipt?: QueuedReceipt } = {},
): Promise<SavedExpense> {
  const saved = await throughQueue({ kind: 'create', payload: input, ...(receipt ? { receipt } : {}) }, deps)
  return { expense: saved.expense ?? (input as unknown as Expense), queued: saved.queued }
}

/**
 * Edits an Expense through the Offline Queue and returns it as it now
 * looks. An Expense deleted on another device (404) is dropped from the
 * list before the error is passed on; any other refusal leaves the list
 * as it was. `base` is the Expense being edited, for one outside the window.
 */
export async function saveEdit(input: UpdateExpenseInput, { base, ...deps }: SaveDeps & { base?: Expense } = {}): Promise<Expense> {
  const saved = await throughQueue({ kind: 'update', payload: input }, deps)
  return saved.expense ?? ({ ...base, ...input } as Expense)
}

/**
 * Deletes an Expense (Soft Delete) through the Offline Queue; it leaves
 * the list at once. One already gone from the Ledger counts as deleted.
 */
export async function removeExpense(id: string, deps: SaveDeps = {}): Promise<void> {
  await throughQueue({ kind: 'delete', id }, deps)
}

/**
 * Retry for a "Needs attention" item; `force` is "Add anyway" for a
 * duplicate Receipt. The item goes to the Book it carries; `book` is the
 * Book on screen, whose list is refreshed.
 */
export async function retryQueued(seq: number, { force = false, client = queryClient, queue = appQueue(), book = currentBook() }: { force?: boolean } & SaveDeps = {}): Promise<void> {
  const run = queue.retry(seq, { force })
  await showQueue(client, queue, book).catch(() => {})
  const report = await run
  await showQueue(client, queue, book).catch(() => {})
  if (report.synced > 0) void client.invalidateQueries({ queryKey: allReadModelsKey })
}

/** Discard for a "Needs attention" item: its change leaves the list of `book`, the Book on screen. */
export async function discardQueued(seq: number, { client = queryClient, queue = appQueue(), book = currentBook() }: SaveDeps = {}): Promise<void> {
  await queue.discard(seq)
  await showQueue(client, queue, book).catch(() => {})
}
