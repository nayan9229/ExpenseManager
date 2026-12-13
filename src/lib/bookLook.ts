/**
 * How the open Book looks (spec: "On the device"): Family exactly as it
 * always has, any other Book with its own name and its accent on the header
 * name and the primary buttons, so it is hard to log into the wrong one.
 *
 * Only the palette's six hues exist (`src/app.css`). Olive is Family's
 * alone; another Book is `brass` or `mocha`; terracotta keeps its one
 * meaning, alerts and over Budget, in every Book.
 */
import type { BookAccent, ReadModel } from './api'
import { FAMILY_BOOK, type BookId } from './book'
import { bookOf } from './bookList'
import { bookTitle } from './bookSwitch'

/** Family's olive, or another Book's accent. */
export type Accent = 'olive' | BookAccent

/** The open Book's header name (null: Family, whose header is "Family Expenses") and accent. */
export type BookLook = { title: string | null; accent: Accent }

/** Family's look: what every screen showed before Books. */
export const FAMILY_LOOK: BookLook = { title: null, accent: 'olive' }

/** How `book` looks, from the list of Books in `model`. A Book the list does not name is mocha, the `Books` tab's default. */
export function bookLook(model: Pick<ReadModel, 'books'>, book: BookId): BookLook {
  if (book === FAMILY_BOOK) return FAMILY_LOOK
  return { title: bookTitle(model, book), accent: bookOf(model, book)?.accent ?? 'mocha' }
}

/**
 * The classes an accent gives the Book's mark (the ribbon beside its name),
 * the header name, and the primary buttons. Every text colour here reads at
 * 4.5:1 or better: the name uses the accent's `-ink` tone, and brass buttons
 * carry ink-deep, which reads on brass where Warm White does not.
 */
export function lookClasses(accent: Accent): { mark: string; headerText: string; primaryButton: string } {
  switch (accent) {
    case 'olive':
      return { mark: 'bg-olive-sage', headerText: 'text-olive-ink', primaryButton: 'bg-mocha text-warm-white' }
    case 'brass':
      return { mark: 'bg-brass', headerText: 'text-brass-ink', primaryButton: 'bg-brass text-ink-deep' }
    case 'mocha':
      return { mark: 'bg-mocha', headerText: 'text-mocha', primaryButton: 'bg-mocha text-warm-white' }
  }
}
