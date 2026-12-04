/**
 * The Google Connection as the app sees it (GLOSSARY: Google Connection,
 * Reconnect): telling a dead one apart from every other failure, and the
 * words the screens say about it.
 *
 * Every Google-backed function answers a dead Google Connection with `502`
 * and code `GOOGLE_DISCONNECTED`. It stays a 5xx on purpose: the Offline
 * Queue keeps retrying, so what waits on the phone Syncs by itself after a
 * Reconnect. Screens ask `isGoogleDisconnected`; none compares the code.
 *
 * Reconnect is here too, as rules and words only: what Admin Mode's quiet
 * "Google Connection" row and disconnected message show, the outcome marker
 * the app comes back from Google's screen with, and what to say for each
 * outcome. The window, the query cache and the Offline Queue are in
 * `reconnect.ts`. This module must not import `readModel.ts`, which
 * imports it.
 */
import { ApiError, type GoogleConnectionStatus, type Member } from './api'

/** The code every Google-backed function answers with when the Google Connection is dead. */
const GOOGLE_DISCONNECTED = 'GOOGLE_DISCONNECTED'

/** The code `google-connection` refuses a start with where Reconnect cannot work (a Preview deployment, or nowhere to store the Google Connection). */
const RECONNECT_UNAVAILABLE = 'RECONNECT_UNAVAILABLE'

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

/**
 * What the latest status call to `google-connection` found: still on its
 * way, `unknown` when it got no answer (offline, or the server failed), or
 * the status it returned.
 */
export type ConnectionCheck = { state: 'checking' } | { state: 'unknown' } | { state: 'known'; status: GoogleConnectionStatus }

/**
 * The latest status call as a `ConnectionCheck`. `data` is the last status
 * that arrived, `failed` whether the latest call failed, `offline` whether
 * the phone knows it has no network. The latest call decides, and with no
 * network nothing can be checked: a status from before is not shown as now.
 */
export function connectionCheck(latest: { data: GoogleConnectionStatus | undefined; failed: boolean; offline?: boolean }): ConnectionCheck {
  if (latest.failed || latest.offline) return { state: 'unknown' }
  return latest.data ? { state: 'known', status: latest.data } : { state: 'checking' }
}

/** What Admin Mode shows about the Google Connection. */
export type GoogleConnectionView = {
  /** The quiet "Google Connection" row's value. */
  row: string
  /** Whether the disconnected message shows. */
  disconnected: boolean
  /** Whether the row and the message offer Reconnect Google. */
  canReconnect: boolean
}

/**
 * Admin Mode's quiet row and disconnected message, from the latest status
 * call and the month's last load error (null when it loaded).
 */
export function googleConnectionView(check: ConnectionCheck, loadError: unknown): GoogleConnectionView {
  const status = check.state === 'known' ? check.status : null
  // Either source is enough, so the row and the message never disagree (user story 30).
  const disconnected = isGoogleDisconnected(loadError) || status?.connected === false
  // Offered only where the server has said Reconnect works: never on a guess.
  const canReconnect = status?.canReconnect === true
  if (disconnected) return { row: 'Disconnected', disconnected, canReconnect }
  if (!status) return { row: check.state === 'checking' ? 'Checking…' : "Can't check right now", disconnected, canReconnect }
  return { row: status.email ?? 'Connected', disconnected, canReconnect }
}

/**
 * How a Reconnect ended. Google's screen sends the browser back to the
 * `google-connection` function, which redirects to the app's root with one
 * of these in the address: `/?google=<outcome>`.
 */
export type ReconnectOutcome = (typeof RECONNECT_OUTCOMES)[number]

const RECONNECT_OUTCOMES = ['reconnected', 'wrong-account', 'cancelled', 'expired', 'failed'] as const

/**
 * Splits the Reconnect outcome marker off an address. `cleanUrl` is the same
 * address (path, other query parameters, hash) without it, ready for
 * `history.replaceState`, so a refresh does not say it all again. Anything
 * but the five outcomes is stripped and says nothing: the address is typed
 * by anyone, so its text is never shown.
 */
export function reconnectOutcomeFromUrl(href: string): { outcome: ReconnectOutcome | null; cleanUrl: string } {
  const url = new URL(href)
  const marker = url.searchParams.get('google')
  url.searchParams.delete('google')
  const outcome = RECONNECT_OUTCOMES.find((known) => known === marker) ?? null
  return { outcome, cleanUrl: url.pathname + url.search + url.hash }
}

/** What the app says about how a Reconnect ended: `good` it worked, `plain` nothing happened, `bad` it was refused or failed. */
export type OutcomeMessage = { tone: 'good' | 'plain' | 'bad'; text: string }

/**
 * The words for a Reconnect outcome. `email` is the connected Google
 * account, once the status call has returned it.
 */
export function reconnectOutcomeMessage(outcome: ReconnectOutcome, where: { paired: boolean; email?: string | null }): OutcomeMessage {
  const { tone, what, again } = OUTCOME_WORDS[outcome]
  const happened = outcome === 'reconnected' && where.email ? `Google is reconnected as ${where.email}.` : what
  // A window that is not paired is not the app (an iPhone's Home Screen app
  // hands Google's screen to a browser view): the Admin is sent back.
  const next = where.paired
    ? again && `In Admin Mode, ${again}.`
    : again
      ? `Go back to the Family Expenses app and, in Admin Mode, ${again}.`
      : 'Close this window and go back to the Family Expenses app.'
  return { tone, text: next ? `${happened} ${next}` : happened }
}

/**
 * What to say when Reconnect Google was tapped and start failed, so the
 * window stayed where it was. Fixed words: the server's message is never
 * shown.
 */
export function reconnectStartProblem(err: unknown): string {
  if (!(err instanceof ApiError)) {
    return 'Could not reach the server, so Reconnect Google did not start. Nothing was changed. Check the connection and try again.'
  }
  if (err.code === RECONNECT_UNAVAILABLE) return 'Reconnect Google is not available here. Nothing was changed.'
  return 'Reconnect Google could not start. Nothing was changed. Try again in a moment.'
}

/**
 * Something that happens to the page while Reconnect Google is busy:
 * `shown` is the browser showing it (`restored` when the Back button brought
 * this very page back instead of loading it again), `hidden` and `visible`
 * are the page going out of view and coming back into it.
 */
export type PageChange = { kind: 'shown'; restored: boolean } | { kind: 'hidden' } | { kind: 'visible' }

/**
 * Reconnect Google stays busy ("Opening Google…") once tapped, because the
 * window is leaving for Google's screen. This says when to free it again
 * because the Admin is back on this same page without a reload:
 *
 * - the browser's Back button restored the page as it was;
 * - the page came back into view after having been out of it. A phone can
 *   finish Google's screen in a separate browser view (the installed Home
 *   Screen app does), and then this page never leaves and never reloads.
 *
 * `wasHidden` is whether the page has been out of view since the tap; the
 * answer carries it forward for the next change.
 */
export function whileOpeningGoogle(wasHidden: boolean, change: PageChange): { wasHidden: boolean; free: boolean } {
  switch (change.kind) {
    case 'shown':
      return { wasHidden, free: change.restored }
    case 'hidden':
      return { wasHidden: true, free: false }
    case 'visible':
      return { wasHidden, free: wasHidden }
  }
}

/** Per outcome: what happened, and what the Admin does in Admin Mode to try again (null when there is nothing to redo). */
const OUTCOME_WORDS: Record<ReconnectOutcome, { tone: OutcomeMessage['tone']; what: string; again: string | null }> = {
  reconnected: { tone: 'good', what: 'Google is reconnected.', again: null },
  'wrong-account': {
    tone: 'bad',
    what: "That Google account does not own the Household's folder. Nothing was changed.",
    again: 'tap Reconnect Google and pick the account that owns the folder',
  },
  cancelled: { tone: 'plain', what: 'Reconnect Google was cancelled. Nothing was changed.', again: null },
  expired: { tone: 'bad', what: 'Reconnect Google was left open too long. Nothing was changed.', again: 'tap Reconnect Google to start again' },
  failed: { tone: 'bad', what: 'Reconnect Google did not work. Nothing was changed.', again: 'try again in a moment' },
}
