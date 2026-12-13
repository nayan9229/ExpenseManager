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
import { booksOf } from './bookList'
import type { OfflineQueue } from './offlineQueue'
import { appQueue, queryClient, readModelKey, showKeptReadModel } from './readModel'

/**
 * - `ask-admin`: the Book has no Ledger yet and this Member is not the Admin.
 * - `offline`: this phone never opened the Book and cannot reach the server.
 * - `kind-changed`: the Books row's kind no longer matches the Book's Ledger (409 BOOK_KIND_MISMATCH).
 * - `unreachable`: the Google Connection cannot reach the Book's folder (502 BOOK_UNREACHABLE).
 * - `gone`: the Book is no longer a row of the Books tab (404 UNKNOWN_BOOK).
 */
export type CannotOpenReason = 'ask-admin' | 'offline' | 'kind-changed' | 'unreachable' | 'gone'

/** What the Member is told when `name` cannot open for `reason`. */
export function cannotOpenMessage(reason: CannotOpenReason, name: string): string {
  switch (reason) {
    case 'ask-admin':
      return `Ask the Admin to open ${name} once.`
    case 'offline':
      return `Connect to the internet once to open ${name}.`
    case 'kind-changed':
      return `${name} cannot open: its kind was changed after setup. Ask the Admin to put the Kind back.`
    case 'unreachable':
      return `${name} cannot open: the app cannot reach the Book's folder. Ask the Admin to check its folder ID.`
    case 'gone':
      return 'This Book is no longer in the list.'
  }
}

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

/** The server's answers that mean the Book itself cannot open, whoever asks. */
const answers: Record<string, CannotOpenReason> = {
  UNKNOWN_BOOK: 'gone',
  BOOK_KIND_MISMATCH: 'kind-changed',
  BOOK_UNREACHABLE: 'unreachable',
}

/**
 * Why a read of `book` that failed with `error` means the Book cannot be
 * open at all, or null when it does not (the network, a dead Google
 * Connection, anything else). Always null for Family.
 */
export function bookRefused(error: unknown, book: BookId): CannotOpenReason | null {
  if (book === FAMILY_BOOK) return null
  if (error instanceof BookCannotOpen) return error.reason
  if (error instanceof ApiError) return answers[error.code] ?? null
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
  const name = (books && booksOf(books).find((b) => b.id === book)?.name) ?? 'this Book'
  setBookNotice(reason === 'gone' ? 'This Book is no longer in the list, so the app is back in Family.' : cannotOpenMessage(reason, name))
  if (client.getQueryData(readModelKey(FAMILY_BOOK)) === undefined) await showKeptReadModel(client, queue, FAMILY_BOOK)
  setCurrentBook(FAMILY_BOOK)
  return true
}
