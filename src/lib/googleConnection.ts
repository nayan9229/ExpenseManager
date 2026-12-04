/**
 * The Google Connection as the app sees it (GLOSSARY: Google Connection,
 * Reconnect): telling a dead one apart from every other failure, and the
 * words the screens say about it.
 *
 * Every Google-backed function answers a dead Google Connection with `502`
 * and code `GOOGLE_DISCONNECTED`. It stays a 5xx on purpose: the Offline
 * Queue keeps retrying, so what waits on the phone Syncs by itself after a
 * Reconnect. Screens ask `isGoogleDisconnected`; none compares the code.
 */
import type { Member } from './api'

/** The code every Google-backed function answers with when the Google Connection is dead. */
const GOOGLE_DISCONNECTED = 'GOOGLE_DISCONNECTED'

/**
 * Whether a failure means the Google Connection is dead. Takes a thrown
 * ApiError, or the `lastError` an Offline Queue item keeps of its last try.
 * Any other Google failure, and no answer at all, is not.
 */
export function isGoogleDisconnected(err: unknown): boolean {
  return typeof err === 'object' && err !== null && (err as { code?: unknown }).code === GOOGLE_DISCONNECTED
}

/**
 * Simple Mode's one line while the Google Connection is dead: who to ask,
 * and that nothing logged is lost. `members` are the saved Members.
 */
export function askTheAdminLine(members: Member[]): string {
  const admins = members.filter((m) => m.role === 'admin')
  // Several Admins: only one of them owns the Google account, and the app cannot tell which.
  const who = (admins.length === 1 && admins[0]?.name.trim()) || 'the Admin'
  return `Google is disconnected. Ask ${who} to reconnect. Your expenses are safe on this phone.`
}

/**
 * Whether the last the app heard from the server was a dead Google
 * Connection: the last load of the read model failed with it, or the last
 * try of a change waiting in the Offline Queue did. Both clear by
 * themselves once a load or a Sync gets through again.
 */
export function lastHeardDisconnected(loadError: unknown, waiting: readonly { lastError: unknown }[]): boolean {
  return isGoogleDisconnected(loadError) || waiting.some((item) => isGoogleDisconnected(item.lastError))
}

/**
 * Admin Mode's alert when the month's last load found the Google Connection
 * dead. Fixed words: the server's message is never shown.
 */
export const ADMIN_DISCONNECTED = {
  title: 'Google is disconnected',
  detail: 'Nothing can be loaded from the Ledger or synced to it until Google is reconnected. Expenses logged meanwhile are safe on each phone.',
} as const

/** Scan Receipt's line when the Receipt cannot upload because the Google Connection is dead. */
export const RECEIPT_WAITS_FOR_RECONNECT = 'Google is disconnected. Tap Save: the Receipt stays on this phone and uploads once Google is reconnected.'
