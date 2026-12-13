/**
 * How the Offline Queue's waiting items are counted and listed across
 * Books (spec "Offline and Sync"). The queue holds every Book's items, each
 * carrying its Book; a screen shows:
 *
 * - one count of every change still waiting for signal, in every Book, so
 *   the Member can always tell whether anything on the phone is unsent;
 * - the "Needs attention" items of the Book on screen, with Retry and
 *   Discard;
 * - how many "Needs attention" items other Books list, and where.
 *
 * An item whose Book this Member cannot open (its row was deleted, or
 * their Role may not open it) is listed in Family, which every Member can
 * open, so it is never stranded.
 */
import { FAMILY_BOOK, type BookId } from './book'
import type { QueueItem } from './db'

/** The Book whose list shows `item`: its own Book when the Member can open it, otherwise Family. */
export function listedIn(item: Pick<QueueItem, 'book'>, openable: readonly BookId[]): BookId {
  return openable.includes(item.book) ? item.book : FAMILY_BOOK
}

export type WaitingView = {
  /** Changes still waiting for signal, in every Book. */
  pending: number
  /** The "Needs attention" items listed in the Book on screen, oldest first. */
  refused: QueueItem[]
  /** "Needs attention" items listed in other Books: how many in each, in queue order. */
  elsewhere: { book: BookId; count: number }[]
}

/**
 * What the Book `book` shows of the queue `items` (every Book's), for a
 * Member who can open the Books `openable` (Family is always one of them).
 */
export function waitingView(items: readonly QueueItem[], book: BookId, openable: readonly BookId[]): WaitingView {
  const refused: QueueItem[] = []
  const elsewhere = new Map<BookId, number>()
  let pending = 0
  for (const item of items) {
    if (item.state !== 'needs-attention') {
      pending++
      continue
    }
    const where = listedIn(item, openable)
    if (where === book) refused.push(item)
    else elsewhere.set(where, (elsewhere.get(where) ?? 0) + 1)
  }
  return { pending, refused, elsewhere: [...elsewhere].map(([where, count]) => ({ book: where, count })) }
}
