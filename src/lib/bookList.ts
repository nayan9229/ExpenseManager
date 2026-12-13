/**
 * The Household's list of Books as the read model carries it: the valid rows
 * of the `Books` tab the Admin keeps in the Family Book's Ledger, and the
 * rows the server skipped. A read model from before Books has neither, which
 * is a Household with only the Family Book.
 */
import type { Book, BookSkipReason, ReadModel } from './api'

/** The Books other than Family, in `Books` tab order; none when the read model does not list any. */
export function booksOf(model: Pick<ReadModel, 'books'>): Book[] {
  return model.books ?? []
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
