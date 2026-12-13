/**
 * The switch between Books in the header (ADR-0005): which Books it lists,
 * what the header calls the open Book, and opening one.
 *
 * `switchableBooks` is the one place that decides which Books a Member can
 * switch to; the switch shows only when it lists more than one.
 */
import type { QueryClient } from '@tanstack/react-query'
import { ApiError, type Book, type ReadModel, type Role } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook, type BookId } from './book'
import { BookCannotOpen, bookRefused } from './bookCannotOpen'
import { booksOf } from './bookList'
import type { DeviceStore } from './device'
import type { OfflineQueue } from './offlineQueue'
import { allReadModelsKey, appQueue, loadReadModel, queryClient, readModelKey, showKeptReadModel } from './readModel'

/** One entry of the switch. */
export type BookChoice = { id: BookId; name: string }

/** Family's entry in the switch. */
export const FAMILY_CHOICE: BookChoice = { id: FAMILY_BOOK, name: 'Family' }

/**
 * Whether a Member with `role` may open `book`: its Roles are `all` or name
 * that Role, read as a Category's are. Family is open to every Role.
 */
function mayOpen(book: Pick<Book, 'roles'>, role: Role): boolean {
  return book.roles.includes('all') || book.roles.includes(role)
}

/**
 * The Books the switch lists for a Member with `role`: Family first, then
 * every Book whose Roles include `role`, in `Books` tab order.
 */
export function switchableBooks(model: Pick<ReadModel, 'books'>, role: Role): BookChoice[] {
  return [FAMILY_CHOICE, ...booksOf(model).filter((b) => mayOpen(b, role)).map(({ id, name }) => ({ id, name }))]
}

/** Whether the header shows the switch: only when `role` may open another Book. */
export function showsBookSwitch(model: Pick<ReadModel, 'books'>, role: Role): boolean {
  return switchableBooks(model, role).length > 1
}

/**
 * The name the header shows for `book`, the open Book; null for Family,
 * whose header stays as it always was.
 */
export function bookTitle(model: Pick<ReadModel, 'books'>, book: BookId): string | null {
  if (book === FAMILY_BOOK) return null
  return booksOf(model).find((b) => b.id === book)?.name ?? 'Book'
}

type OpenDeps = {
  client?: QueryClient
  queue?: OfflineQueue
  fetchImpl?: typeof fetch
  /** Undefined means the device settings (the Bootstrapped marker). */
  store?: DeviceStore | null
  /**
   * The Role of the Member opening the Book. Only an Admin's open may
   * Bootstrap a Book other than Family; left out, the Member is not taken
   * for an Admin.
   */
  role?: Role
  /** Whether the phone has a network; the browser's own idea when left out. */
  online?: () => boolean
}

const browserOnline = () => typeof navigator === 'undefined' || navigator.onLine !== false

/**
 * Opens `book`. Its read model is put in the query cache first and only then
 * does it become the current Book, so the screen never shows one Book's
 * data under another's name: the copy already cached, else the one this
 * phone kept (no network needed), else a first load. The first load
 * Bootstraps a Book this phone never has only when the Member is the Admin;
 * anyone else just reads it.
 *
 * When the Book cannot be loaded this rejects and the current Book stays
 * open. A Book other than Family rejects with a BookCannotOpen whose message
 * is what the Member is told: a Book never opened here while offline, one
 * with no Ledger yet opened by a Member who is not the Admin, and the
 * server's refusals (UNKNOWN_BOOK, BOOK_KIND_MISMATCH, BOOK_UNREACHABLE).
 * Any other failure, and every failure of Family, rejects as it came.
 */
export async function openBook(
  book: BookId,
  { client = queryClient, queue = appQueue(), fetchImpl, store, role, online = browserOnline }: OpenDeps = {},
): Promise<void> {
  if (book === currentBook()) return
  const ready = client.getQueryData(readModelKey(book)) !== undefined || (await showKeptReadModel(client, queue, book))
  if (!ready) {
    const family = book === FAMILY_BOOK
    if (!family && !online()) throw new BookCannotOpen('offline', book, nameOf(client, book))
    const bootstrap = family || role === 'admin'
    try {
      await client.fetchQuery({ queryKey: readModelKey(book), queryFn: () => loadReadModel({ fetchImpl, store, queue, book, bootstrap }) })
    } catch (err) {
      if (family) throw err
      throw whyNotOpened(err, book, nameOf(client, book), bootstrap)
    }
  }
  setCurrentBook(book)
}

/** The failure a first load of `book` (not Family) rejects with. */
function whyNotOpened(err: unknown, book: BookId, name: string, bootstrap: boolean): unknown {
  const refused = bookRefused(err, book)
  if (refused) return new BookCannotOpen(refused, book, name, { cause: err })
  if (!bootstrap && err instanceof ApiError && err.code === 'LEDGER_NOT_FOUND') return new BookCannotOpen('ask-admin', book, name, { cause: err })
  if (!(err instanceof ApiError)) return new BookCannotOpen('offline', book, name, { cause: err })
  return err
}

/** `book`'s name, from any Book's read model in the cache (each lists every Book). */
function nameOf(client: QueryClient, book: BookId): string {
  for (const [, model] of client.getQueriesData<ReadModel>({ queryKey: allReadModelsKey })) {
    const found = model && booksOf(model).find((b) => b.id === book)
    if (found) return found.name
  }
  return 'this Book'
}
