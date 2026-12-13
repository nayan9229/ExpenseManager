/**
 * The device's one table of the server's answers about a Book itself, not
 * about the request (spec "Offline and Sync", "On the device"): what each
 * means, whether a waiting item it answers keeps waiting or needs the
 * Member's attention, and the words the Member is told. The Offline Queue
 * and the messages of a Book that cannot open both read it.
 *
 * A leaf module (types only imported), so both may use it.
 */

/**
 * Why a Book other than Family cannot open.
 *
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

/** One answer about a Book: why it cannot open, and whether an item it refuses waits (true) or needs attention (false). */
export type BookRefusal = { reason: CannotOpenReason; waits: boolean }

/**
 * Every code by which the server refuses a Book itself, whoever asks. A
 * folder out of reach or a kind put back is the Admin's to fix and then
 * passes by itself, so its items wait; a Book gone from the list does not
 * come back by itself, so its items need the Member.
 */
const BOOK_REFUSALS: Readonly<Record<string, BookRefusal>> = {
  UNKNOWN_BOOK: { reason: 'gone', waits: false },
  BOOK_KIND_MISMATCH: { reason: 'kind-changed', waits: true },
  BOOK_UNREACHABLE: { reason: 'unreachable', waits: true },
}

/** The refusal the server's error `code` means, or undefined when it is not about the Book itself. */
export function bookRefusal(code: string | undefined): BookRefusal | undefined {
  return code === undefined ? undefined : BOOK_REFUSALS[code]
}
