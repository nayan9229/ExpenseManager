/**
 * The switch between Books in the header (ADR-0005): which Books it lists,
 * what the header calls the open Book, and opening one.
 *
 * `switchableBooks` is the one place that decides which Books a Member can
 * switch to; the switch shows only when it lists more than one.
 */
import type { QueryClient } from '@tanstack/react-query'
import type { Book, ReadModel, Role } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook, type BookId } from './book'
import { booksOf } from './bookList'
import type { DeviceStore } from './device'
import type { OfflineQueue } from './offlineQueue'
import { appQueue, loadReadModel, queryClient, readModelKey, showKeptReadModel } from './readModel'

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
}

/**
 * Opens `book`. Its read model is put in the query cache first and only then
 * does it become the current Book, so the screen never shows one Book's
 * data under another's name: the copy already cached, else the one this
 * phone kept (no network needed), else a first load, which Bootstraps the
 * Book if this phone never has and keeps what it loads.
 *
 * When the Book cannot be loaded this rejects and the current Book stays
 * open.
 */
export async function openBook(book: BookId, { client = queryClient, queue = appQueue(), fetchImpl, store }: OpenDeps = {}): Promise<void> {
  if (book === currentBook()) return
  const ready = client.getQueryData(readModelKey(book)) !== undefined || (await showKeptReadModel(client, queue, book))
  if (!ready) {
    await client.fetchQuery({ queryKey: readModelKey(book), queryFn: () => loadReadModel({ fetchImpl, store, queue, book }) })
  }
  setCurrentBook(book)
}
