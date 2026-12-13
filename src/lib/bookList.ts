/**
 * The Household's list of Books as the read model carries it: the valid rows
 * of the `Books` tab the Admin keeps in the Family Book's Ledger, and the
 * rows the server skipped. A read model from before Books has neither, which
 * is a Household with only the Family Book.
 */
import type { Book, BookKind, BookSkipReason, ReadModel } from './api'
import type { BookId } from './book'

/** The Books other than Family, in `Books` tab order; none when the read model does not list any. */
export function booksOf(model: Pick<ReadModel, 'books'>): Book[] {
  return model.books ?? []
}

/** The listed Book whose id is `book`; undefined for Family and for a Book the list does not name. */
export function bookOf(model: Pick<ReadModel, 'books'>, book: BookId): Book | undefined {
  return booksOf(model).find((b) => b.id === book)
}

/** What a Book the list does not name (yet, or any more) is called on screen. */
export const UNNAMED_BOOK = 'this Book'

/** `book`'s name from the list, or UNNAMED_BOOK when the list does not name it. */
export function bookName(model: Pick<ReadModel, 'books'>, book: BookId): string {
  return bookOf(model, book)?.name ?? UNNAMED_BOOK
}

/**
 * Whether `book` is a Monthly or a Whole Book. Family is Monthly; so is a
 * Book the list no longer has, which keeps the shape Admin Mode always had.
 */
export function bookKind(model: Pick<ReadModel, 'books'>, book: BookId): BookKind {
  return bookOf(model, book)?.kind === 'whole' ? 'whole' : 'monthly'
}

const SKIP_REASONS: Record<BookSkipReason, string> = {
  NO_NAME: 'no name',
  NO_FOLDER_ID: 'no folder ID',
  UNKNOWN_KIND: 'the kind must be monthly or whole',
  DUPLICATE_FOLDER: 'an earlier row already uses this folder ID',
  FAMILY_FOLDER: 'this is the Family folder',
}

/**
 * One plain line for the Admin per skipped row of the `Books` tab, in tab
 * order, e.g. "Row 3 of Books was skipped: no folder ID". Nothing when no
 * row was skipped.
 */
export function skippedBookLines(model: Pick<ReadModel, 'booksSkipped'>): string[] {
  return (model.booksSkipped ?? []).map(({ row, reason }) => {
    const why = (SKIP_REASONS as Record<string, string | undefined>)[reason]
    return why ? `Row ${row} of Books was skipped: ${why}` : `Row ${row} of Books was skipped`
  })
}
