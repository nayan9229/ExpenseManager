/**
 * The Book a piece of money data belongs to (GLOSSARY: Book; ADR-0005).
 *
 * Everything the device keeps about money is keyed by a Book: Offline Queue
 * items, the kept read model, the Bootstrapped marker and the cached
 * queries. The current Book is the one the Member has open; it is read from
 * here and nowhere else.
 */
import { useSyncExternalStore } from 'react'

/**
 * What identifies a Book on the device: `FAMILY_BOOK` for Family, the Drive
 * folder ID for any other Book.
 */
export type BookId = string

/**
 * The Family Book. Known only to the device: the server takes "no `book`
 * given" to mean Family, so this value is never sent.
 */
export const FAMILY_BOOK: BookId = 'family'

let current: BookId = FAMILY_BOOK
const listeners = new Set<() => void>()

/** The Book the Member has open. Family until another Book is opened. */
export function currentBook(): BookId {
  return current
}

/** Opens `book`: it is the current Book from now on. */
export function setCurrentBook(book: BookId): void {
  if (book === current) return
  current = book
  listeners.forEach((listener) => listener())
}

/** Calls `listener` each time the current Book changes; the returned function stops it. */
export function onCurrentBookChange(listener: () => void): () => void {
  listeners.add(listener)
  return () => void listeners.delete(listener)
}

/** The current Book, for a component: it renders again when another Book is opened. */
export function useCurrentBook(): BookId {
  return useSyncExternalStore(onCurrentBookChange, currentBook, currentBook)
}

/**
 * `address` (an `/api` path, with or without a query) for `book`. Family's
 * is returned untouched, so a Family request is exactly what it was before
 * Books; any other Book adds `book=<Drive folder ID>` at the end.
 */
export function withBook(address: string, book: BookId): string {
  if (book === FAMILY_BOOK) return address
  return `${address}${address.includes('?') ? '&' : '?'}book=${encodeURIComponent(book)}`
}
