/**
 * Why a Book other than Family cannot open, and the plain words the Member
 * is told (spec "On the device"; README "When a Book does not open").
 *
 * Every way a Book can fail to open ends in one of these messages and the
 * phone in a Book that works: the one it was in, or Family. Family itself
 * never gets one of these messages: its failures are told as they always
 * were.
 */
import type { QueryClient } from '@tanstack/react-query'
import { useSyncExternalStore } from 'react'
import { ApiError, type ReadModel } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook, type BookId } from './book'
import { UNNAMED_BOOK, bookName } from './bookList'
import { bookRefusal, cannotOpenMessage, type CannotOpenReason } from './bookRefusals'
import type { OfflineQueue } from './offlineQueue'
import { appQueue, queryClient, readModelKey, showKeptReadModel } from './readModel'

/** A Book that did not open, and why; its message is what the Member is told. */
export class BookCannotOpen extends Error {
  readonly reason: CannotOpenReason
  readonly book: BookId

  constructor(reason: CannotOpenReason, book: BookId, name: string, options?: { cause?: unknown }) {
    super(cannotOpenMessage(reason, name), options)
    this.name = 'BookCannotOpen'
    this.reason = reason
    this.book = book
  }
}

/**
 * Why a read of `book` that failed with `error` means the Book cannot be
 * open at all, or null when it does not (the network, a dead Google
 * Connection, anything else). Always null for Family.
 */
export function bookRefused(error: unknown, book: BookId): CannotOpenReason | null {
  if (book === FAMILY_BOOK) return null
  if (error instanceof BookCannotOpen) return error.reason
  if (error instanceof ApiError) return bookRefusal(error.code)?.reason ?? null
  return null
}

let notice: string | null = null
const listeners = new Set<() => void>()

/**
 * What the device says after it left a Book that could no longer stay open
 * (it is back in Family); null when there is nothing to say.
 */
export function bookNotice(): string | null {
  return notice
}

/** Sets (or, with null, clears) what the device says about leaving a Book. */
export function setBookNotice(message: string | null): void {
  if (message === notice) return
  notice = message
  listeners.forEach((listener) => listener())
}

/** The notice, for a component: it renders again when the notice changes. */
export function useBookNotice(): string | null {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener)
      return () => void listeners.delete(listener)
    },
    bookNotice,
    bookNotice,
  )
}

type LeaveDeps = {
  /** The Book whose read failed; the current Book when left out. */
  book?: BookId
  /** A read model listing the Book (its own last one will do), for its name. */
  books?: Pick<ReadModel, 'books'>
  client?: QueryClient
  queue?: OfflineQueue
}

/**
 * The open Book's read failed with `error`. When that means the Book cannot
 * be open any more (no longer in the list, its kind changed, its folder out
 * of reach) the phone returns to Family, which always opens, and says why;
 * resolves true then. Anything else (the network, a dead Google Connection)
 * leaves the phone where it is, showing what it kept, and resolves false.
 * Family is never left.
 */
export async function leaveRefusedBook(
  error: unknown,
  { book = currentBook(), books, client = queryClient, queue = appQueue() }: LeaveDeps = {},
): Promise<boolean> {
  const reason = bookRefused(error, book)
  if (reason === null || book !== currentBook()) return false
  const name = books ? bookName(books, book) : UNNAMED_BOOK
  setBookNotice(reason === 'gone' ? 'This Book is no longer in the list, so the app is back in Family.' : cannotOpenMessage(reason, name))
  if (client.getQueryData(readModelKey(FAMILY_BOOK)) === undefined) await showKeptReadModel(client, queue, FAMILY_BOOK)
  setCurrentBook(FAMILY_BOOK)
  return true
}
