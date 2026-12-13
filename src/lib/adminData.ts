/**
 * Admin Mode's data: one read model per selected month in a Monthly Book,
 * the Book's whole Ledger in a Whole Book, cached beside the default window
 * under the same key prefix, so every save or edit that invalidates the
 * read model refreshes what is on screen too.
 *
 * All of it belongs to one Book (ADR-0005): the keys sit under that Book's
 * read model key, and every function takes the Book it acts on (the
 * current Book when left out).
 */
import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import { getReadModel, isActive, type BookKind, type Expense, type ExpenseWindow, type ReadModel } from './api'
import { currentBook, useCurrentBook, type BookId } from './book'
import { monthWindow, type Month } from './month'
import { isTransient, type OfflineQueue } from './offlineQueue'
import { appQueue, queryClient, readModelKey, saveEdit } from './readModel'

/** One month of `book`, under the Book's read model key so every save in the Book refreshes it. */
export const monthModelKey = (book: BookId, month: Month) => [...readModelKey(book), 'month', month] as const

/** Every pending Reimbursement of `book`, under the Book's read model key so every save in the Book refreshes it. */
export const pendingModelKey = (book: BookId) => [...readModelKey(book), 'reimbursement', 'pending'] as const

/** The whole Ledger of `book`, under the Book's read model key so every save in the Book refreshes it. */
export const wholeModelKey = (book: BookId) => [...readModelKey(book), 'whole'] as const

/**
 * A window covering every date an Expense can carry, so the read model
 * holds the Book's whole Ledger (the server's default is 90 days). The
 * server still leaves out soft-deleted Expenses.
 */
const WHOLE_LEDGER: Required<Pick<ExpenseWindow, 'from' | 'to'>> = { from: '0001-01-01', to: '9999-12-31' }

const isPending = (e: Expense) => isActive(e) && e.reimbursementStatus === 'pending'

/**
 * The Reimbursable Queue's data for `book`: every active Expense still
 * owed, however old, with the Book's part of the Offline Queue laid over
 * it. With no network (or a Google hiccup) it falls back to the pending
 * ones in the Book's kept read model, which covers the default window
 * only: best effort. A definite refusal (401) is passed on.
 */
export async function loadPendingReimbursements({
  fetchImpl = fetch,
  queue = appQueue(),
  book = currentBook(),
}: { fetchImpl?: typeof fetch; queue?: OfflineQueue; book?: BookId } = {}): Promise<ReadModel> {
  try {
    const model = await getReadModel(fetchImpl, { reimbursement: 'pending' }, book)
    try {
      return await queue.layOver(model, book)
    } catch {
      return model
    }
  } catch (err) {
    if (!isTransient(err)) throw err
    const kept = await queue.readModel(book).catch(() => null)
    if (!kept) throw err
    return { ...kept, expenses: kept.expenses.filter(isPending) }
  }
}

/** The current Book's Reimbursable Queue query. */
export function usePendingReimbursements() {
  const book = useCurrentBook()
  return useQuery({ queryKey: pendingModelKey(book), queryFn: () => loadPendingReimbursements({ book }) })
}

/** The read model of `book` for exactly the days of `month` (IST). */
export function loadMonth(month: Month, fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<ReadModel> {
  return getReadModel(fetchImpl, monthWindow(month), book)
}

/** The query for one month of `book`: what Admin Mode reads in a Monthly Book. */
export function monthModelQuery(book: BookId, month: Month) {
  return adminModelQuery(book, 'monthly', month)
}

/** The read model of `book` for every Expense it has ever had: a Whole Book's Admin Mode. */
export function loadWholeBook(fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<ReadModel> {
  return getReadModel(fetchImpl, WHOLE_LEDGER, book)
}

/**
 * What Admin Mode reads for `book` of `kind`: the month on screen in a
 * Monthly Book; the whole Ledger in a Whole Book, read once whatever month
 * the Admin browses to (the month is picked out of it on the device). What
 * is on screen stays there while the next month of the same Book loads; it
 * is never carried over into another Book, where it would show as that
 * Book's.
 */
export function adminModelQuery(book: BookId, kind: BookKind, month: Month, fetchImpl: typeof fetch = fetch) {
  const whole = kind === 'whole'
  return queryOptions<ReadModel, Error, ReadModel, readonly unknown[]>({
    queryKey: whole ? wholeModelKey(book) : monthModelKey(book, month),
    queryFn: () => (whole ? loadWholeBook(fetchImpl, book) : loadMonth(month, fetchImpl, book)),
    placeholderData: (previous, previousQuery) => (previousQuery?.queryKey[1] === book ? previous : undefined),
  })
}

/** Admin Mode's read model for the current Book, which is of `kind`. */
export function useAdminModel(kind: BookKind, month: Month) {
  return useQuery(adminModelQuery(useCurrentBook(), kind, month))
}

type Deps = { client?: QueryClient; queue?: OfflineQueue; refetch?: boolean; book?: BookId }

/**
 * "Mark done" on the Reimbursable Queue: an edit that sends only the ID and
 * Reimbursement `done`, through the Offline Queue (ticket 09). Every cached
 * window of the Expense's Book (the Book open as the Admin taps) holding
 * the Expense shows it done at once, also with no signal; no other Book's
 * cached data is touched. A refusal changes nothing and is passed on.
 */
export async function markPaidBack(expense: Expense, deps: Deps = {}): Promise<Expense> {
  const client = deps.client ?? queryClient
  const book = deps.book ?? currentBook()
  const stored = await saveEdit({ id: expense.id, reimbursementStatus: 'done' }, { ...deps, client, book, base: expense })
  client.setQueriesData<ReadModel>({ queryKey: readModelKey(book) }, (old) =>
    old && old.expenses.some((e) => e.id === stored.id)
      ? { ...old, expenses: old.expenses.map((e) => (e.id === stored.id ? stored : e)) }
      : old,
  )
  return stored
}
