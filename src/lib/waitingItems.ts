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
 * open, so it is never stranded; but only to the Member who logged it and
 * to the Admin. Everyone else is shown nothing of it, so a kid never sees
 * (or Discards) a parent's construction payment (story 21); only the plain
 * count of changes waiting for signal, which names nothing, includes it.
 */
import type { Role } from './api'
import { FAMILY_BOOK, type BookId } from './book'
import type { QueueItem } from './db'

/** The Member on screen, whose view of the queue it is. */
export type Viewer = { memberId: string; role: Role }

/** The Book whose list shows `item`: its own Book when the Member can open it, otherwise Family. */
export function listedIn(item: Pick<QueueItem, 'book'>, openable: readonly BookId[]): BookId {
  return openable.includes(item.book) ? item.book : FAMILY_BOOK
}

/**
 * Whether `viewer` may be shown `item`: always when they can open its Book
 * (Family is open to all); otherwise only the Admin, or the Member who
 * logged it (a create's Logged By; an edit or delete names nobody, so it
 * is the Admin's alone).
 */
function shownTo(item: QueueItem, openable: readonly BookId[], viewer: Viewer): boolean {
  if (item.book === FAMILY_BOOK || openable.includes(item.book)) return true
  if (viewer.role === 'admin') return true
  return item.kind === 'create' && item.payload.loggedBy === viewer.memberId
}

export type WaitingView = {
  /** Changes still waiting for signal, in every Book. */
  pending: number
  /** The "Needs attention" items listed in the Book on screen and shown to the viewer, oldest first. */
  refused: QueueItem[]
  /** "Needs attention" items listed in other Books: how many in each, in queue order. */
  elsewhere: { book: BookId; count: number }[]
}

/**
 * What the Book `book` shows of the queue `items` (every Book's) to
 * `viewer`, a Member who can open the Books `openable` (Family is always
 * one of them).
 */
export function waitingView(items: readonly QueueItem[], book: BookId, openable: readonly BookId[], viewer: Viewer): WaitingView {
  const refused: QueueItem[] = []
  const elsewhere = new Map<BookId, number>()
  let pending = 0
  for (const item of items) {
    if (item.state !== 'needs-attention') {
      pending++
      continue
    }
    if (!shownTo(item, openable, viewer)) continue
    const where = listedIn(item, openable)
    if (where === book) refused.push(item)
    else elsewhere.set(where, (elsewhere.get(where) ?? 0) + 1)
  }
  return { pending, refused, elsewhere: [...elsewhere].map(([where, count]) => ({ book: where, count })) }
}
