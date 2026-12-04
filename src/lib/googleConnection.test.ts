import { describe, expect, test } from 'vitest'
import { ApiError, getReadModel, type GoogleConnectionStatus, type Member, type Role } from './api'
import {
  ADMIN_DISCONNECTED,
  RECEIPT_WAITS_FOR_RECONNECT,
  askTheAdminLine,
  connectionCheck,
  googleConnectionView,
  isGoogleDisconnected,
  lastHeardDisconnected,
  reconnectOutcomeFromUrl,
  reconnectOutcomeMessage,
  reconnectStartProblem,
  whileOpeningGoogle,
  type PageChange,
} from './googleConnection'

const member = (name: string, role: Role): Member => ({ memberId: name.toLowerCase(), name, role, defaultPaymentMethod: 'UPI', pinHash: null, avatarColor: '#6E7250' })

/** A server that answers every request the way a function does when the Google Connection is dead. */
const disconnectedServer: typeof fetch = async () =>
  Response.json({ code: 'GOOGLE_DISCONNECTED', message: 'Google is disconnected.' }, { status: 502 })

describe('isGoogleDisconnected', () => {
  test('a request the server answered with 502 GOOGLE_DISCONNECTED is a dead Google Connection', async () => {
    const err = await getReadModel(disconnectedServer).catch((e: unknown) => e)

    expect(isGoogleDisconnected(err)).toBe(true)
  })

  test('any other Google failure is not: Reconnecting would not help', () => {
    expect(isGoogleDisconnected(new ApiError(502, 'GOOGLE_ERROR', 'Sheets quota exceeded'))).toBe(false)
  })

  test('no answer at all (offline) is not', () => {
    expect(isGoogleDisconnected(new TypeError('Failed to fetch'))).toBe(false)
  })

  test('nothing went wrong: not disconnected', () => {
    expect(isGoogleDisconnected(null)).toBe(false)
    expect(isGoogleDisconnected(undefined)).toBe(false)
  })
})

describe('askTheAdminLine (Simple Mode)', () => {
  test('names the Admin when the Household has exactly one', () => {
    const members = [member('Nayan', 'admin'), member('Meena', 'parent'), member('Arjun', 'kid')]

    expect(askTheAdminLine(members)).toBe('Google is disconnected. Ask Nayan to reconnect. Your expenses are safe on this phone.')
  })

  test('says "the Admin" when the Household has several Admins: only one of them owns the Google account', () => {
    const members = [member('Nayan', 'admin'), member('Priya', 'admin'), member('Meena', 'parent')]

    expect(askTheAdminLine(members)).toBe('Google is disconnected. Ask the Admin to reconnect. Your expenses are safe on this phone.')
  })

  test('says "the Admin" when no Admin is among the saved Members', () => {
    expect(askTheAdminLine([member('Meena', 'parent'), member('Arjun', 'kid')])).toBe('Google is disconnected. Ask the Admin to reconnect. Your expenses are safe on this phone.')
    expect(askTheAdminLine([])).toBe('Google is disconnected. Ask the Admin to reconnect. Your expenses are safe on this phone.')
  })

  test('an Admin whose name is blank in the Ledger is "the Admin" too', () => {
    expect(askTheAdminLine([member('  ', 'admin')])).toBe('Google is disconnected. Ask the Admin to reconnect. Your expenses are safe on this phone.')
  })
})

describe('lastHeardDisconnected', () => {
  const disconnected = new ApiError(502, 'GOOGLE_DISCONNECTED', 'Google is disconnected.')

  test('the last load of the read model failed with a dead Google Connection', () => {
    expect(lastHeardDisconnected(disconnected, [])).toBe(true)
  })

  test('the read model loaded and nothing waits: connected', () => {
    expect(lastHeardDisconnected(null, [])).toBe(false)
  })

  test('a load that failed for another reason says nothing about Google', () => {
    expect(lastHeardDisconnected(new TypeError('Failed to fetch'), [])).toBe(false)
    expect(lastHeardDisconnected(new ApiError(502, 'GOOGLE_ERROR', 'Sheets is down'), [])).toBe(false)
  })
})

describe('reconnectOutcomeFromUrl (the marker the app comes back from Google with)', () => {
  test('a successful Reconnect lands on /?google=reconnected; the clean address has no marker', () => {
    expect(reconnectOutcomeFromUrl('https://family.example/?google=reconnected')).toEqual({ outcome: 'reconnected', cleanUrl: '/' })
  })

  test.each([
    ['the wrong Google account was picked', 'wrong-account'],
    ['the Admin cancelled on Google\'s screen', 'cancelled'],
    ['the Reconnect was left open too long', 'expired'],
    ['the Reconnect did not work', 'failed'],
  ] as const)('%s: /?google=%s', (_, marker) => {
    expect(reconnectOutcomeFromUrl(`https://family.example/?google=${marker}`)).toEqual({ outcome: marker, cleanUrl: '/' })
  })

  test('keeps the rest of the address as it was', () => {
    expect(reconnectOutcomeFromUrl('http://localhost:3000/app?x=1&google=cancelled&y=2#top')).toEqual({
      outcome: 'cancelled',
      cleanUrl: '/app?x=1&y=2#top',
    })
  })

  test('an address without the marker has nothing to say and is left alone', () => {
    expect(reconnectOutcomeFromUrl('https://family.example/?pairToken=ABCD2345')).toEqual({ outcome: null, cleanUrl: '/?pairToken=ABCD2345' })
    expect(reconnectOutcomeFromUrl('https://family.example/')).toEqual({ outcome: null, cleanUrl: '/' })
  })

  test.each([
    ['a word the server never sends', '?google=banana'],
    ['an empty marker', '?google='],
    ['a marker with no value', '?google'],
    ['another spelling', '?google=Reconnected'],
    ['something trailing', '?google=reconnected%20now'],
    ['markup', '?google=%3Cscript%3Ealert(1)%3C%2Fscript%3E'],
    ['a name off the object prototype', '?google=constructor'],
  ])('junk (%s) is stripped from the address and says nothing', (_, query) => {
    expect(reconnectOutcomeFromUrl(`https://family.example/${query}`)).toEqual({ outcome: null, cleanUrl: '/' })
  })

  test('a marker given twice is read once: the first one', () => {
    expect(reconnectOutcomeFromUrl('https://family.example/?google=cancelled&google=reconnected')).toEqual({ outcome: 'cancelled', cleanUrl: '/' })
  })
})

describe('reconnectOutcomeMessage (what the app says on coming back from Google)', () => {
  test('reconnected names the Google account now connected, once the status call has returned it', () => {
    expect(reconnectOutcomeMessage('reconnected', { paired: true, email: 'nayan@example.com' })).toEqual({
      tone: 'good',
      text: 'Google is reconnected as nayan@example.com.',
    })
  })

  test('reconnected, before the status call has returned (or when it cannot): no account named, never a blank one', () => {
    expect(reconnectOutcomeMessage('reconnected', { paired: true }).text).toBe('Google is reconnected.')
    expect(reconnectOutcomeMessage('reconnected', { paired: true, email: null }).text).toBe('Google is reconnected.')
    expect(reconnectOutcomeMessage('reconnected', { paired: true, email: '' }).text).toBe('Google is reconnected.')
  })

  test.each([
    [
      'wrong-account',
      'bad',
      "That Google account does not own the Household's folder. Nothing was changed. In Admin Mode, tap Reconnect Google and pick the account that owns the folder.",
    ],
    ['cancelled', 'plain', 'Reconnect Google was cancelled. Nothing was changed.'],
    ['expired', 'bad', 'Reconnect Google was left open too long. Nothing was changed. In Admin Mode, tap Reconnect Google to start again.'],
    ['failed', 'bad', 'Reconnect Google did not work. Nothing was changed. In Admin Mode, try again in a moment.'],
  ] as const)('%s, on a paired device', (outcome, tone, text) => {
    expect(reconnectOutcomeMessage(outcome, { paired: true, email: 'nayan@example.com' })).toEqual({ tone, text })
  })

  // Google's screen can finish in a browser window that is not the app and is not paired (iOS Home Screen app).
  test.each([
    ['reconnected', 'good', 'Google is reconnected. Close this window and go back to the Family Expenses app.'],
    [
      'wrong-account',
      'bad',
      "That Google account does not own the Household's folder. Nothing was changed. Go back to the Family Expenses app and, in Admin Mode, tap Reconnect Google and pick the account that owns the folder.",
    ],
    ['cancelled', 'plain', 'Reconnect Google was cancelled. Nothing was changed. Close this window and go back to the Family Expenses app.'],
    [
      'expired',
      'bad',
      'Reconnect Google was left open too long. Nothing was changed. Go back to the Family Expenses app and, in Admin Mode, tap Reconnect Google to start again.',
    ],
    ['failed', 'bad', 'Reconnect Google did not work. Nothing was changed. Go back to the Family Expenses app and, in Admin Mode, try again in a moment.'],
  ] as const)('%s, on a device that is not paired: sends the Admin back to the app', (outcome, tone, text) => {
    expect(reconnectOutcomeMessage(outcome, { paired: false })).toEqual({ tone, text })
  })
})

describe('connectionCheck (what the latest status call found)', () => {
  const status: GoogleConnectionStatus = { connected: true, email: 'nayan@example.com', canReconnect: true }

  test('no answer yet: checking', () => {
    expect(connectionCheck({ data: undefined, failed: false })).toEqual({ state: 'checking' })
  })

  test('answered: known', () => {
    expect(connectionCheck({ data: status, failed: false })).toEqual({ state: 'known', status })
  })

  test('the latest call failed: unknown, also when an earlier call had answered', () => {
    expect(connectionCheck({ data: undefined, failed: true })).toEqual({ state: 'unknown' })
    expect(connectionCheck({ data: status, failed: true })).toEqual({ state: 'unknown' })
  })

  test('the phone has no network: unknown, even with an answer from a moment ago and before any call has failed', () => {
    expect(connectionCheck({ data: status, failed: false, offline: true })).toEqual({ state: 'unknown' })
    expect(connectionCheck({ data: undefined, failed: false, offline: true })).toEqual({ state: 'unknown' })
  })
})

describe('googleConnectionView (Admin Mode: the quiet row and the disconnected message)', () => {
  const known = (status: GoogleConnectionStatus) => ({ state: 'known', status }) as const
  const dead = new ApiError(502, 'GOOGLE_DISCONNECTED', 'Google is disconnected.')

  test('connected: the row shows the Google account, and Reconnect Google is there to rehearse', () => {
    const view = googleConnectionView(known({ connected: true, email: 'nayan@example.com', canReconnect: true }), null)

    expect(view).toEqual({ row: 'nayan@example.com', disconnected: false, canReconnect: true })
  })

  test('connected, but Google did not name the account: "Connected"', () => {
    expect(googleConnectionView(known({ connected: true, email: null, canReconnect: true }), null).row).toBe('Connected')
  })

  test('the status call found the Google Connection dead: "Disconnected", and the message shows', () => {
    const view = googleConnectionView(known({ connected: false, email: null, canReconnect: true }), null)

    expect(view).toEqual({ row: 'Disconnected', disconnected: true, canReconnect: true })
  })

  test('the status call got no answer (offline, or the server failed): "Can\'t check right now", not "Disconnected"', () => {
    expect(googleConnectionView({ state: 'unknown' }, null)).toEqual({ row: "Can't check right now", disconnected: false, canReconnect: false })
    expect(googleConnectionView({ state: 'unknown' }, new TypeError('Failed to fetch'))).toEqual({
      row: "Can't check right now",
      disconnected: false,
      canReconnect: false,
    })
  })

  test('while the status call is on its way the row says so and offers nothing', () => {
    expect(googleConnectionView({ state: 'checking' }, null)).toEqual({ row: 'Checking…', disconnected: false, canReconnect: false })
  })

  test('a deployment that cannot Reconnect (Preview, or nowhere to store it) offers no Reconnect Google, connected or not', () => {
    expect(googleConnectionView(known({ connected: true, email: 'nayan@example.com', canReconnect: false }), null).canReconnect).toBe(false)
    expect(googleConnectionView(known({ connected: false, email: null, canReconnect: false }), dead)).toEqual({
      row: 'Disconnected',
      disconnected: true,
      canReconnect: false,
    })
  })

  // User story 30: the quiet row and the disconnected message never disagree.
  test('the month just failed with a dead Google Connection: the row says "Disconnected" whatever an earlier status call said', () => {
    const earlier = known({ connected: true, email: 'nayan@example.com', canReconnect: true })

    expect(googleConnectionView(earlier, dead)).toEqual({ row: 'Disconnected', disconnected: true, canReconnect: true })
  })

  test('the month failed with a dead Google Connection and the status call has no answer: "Disconnected", and no Reconnect Google until it is known to work here', () => {
    expect(googleConnectionView({ state: 'checking' }, dead)).toEqual({ row: 'Disconnected', disconnected: true, canReconnect: false })
    expect(googleConnectionView({ state: 'unknown' }, dead)).toEqual({ row: 'Disconnected', disconnected: true, canReconnect: false })
  })

  test('a month that failed for another reason says nothing about the Google Connection', () => {
    const view = googleConnectionView(known({ connected: true, email: 'nayan@example.com', canReconnect: true }), new ApiError(502, 'GOOGLE_ERROR', 'Sheets quota exceeded'))

    expect(view).toEqual({ row: 'nayan@example.com', disconnected: false, canReconnect: true })
  })
})

describe('reconnectStartProblem (Reconnect Google was tapped and start failed)', () => {
  test('no answer from the server: check the connection', () => {
    expect(reconnectStartProblem(new TypeError('Failed to fetch'))).toBe(
      'Could not reach the server, so Reconnect Google did not start. Nothing was changed. Check the connection and try again.',
    )
  })

  test('a deployment that cannot Reconnect says so, not "try again"', () => {
    expect(reconnectStartProblem(new ApiError(409, 'RECONNECT_UNAVAILABLE', 'no Connection Store is configured'))).toBe(
      'Reconnect Google is not available here. Nothing was changed.',
    )
  })

  test('any other refusal is a plain sentence, never the server\'s message', () => {
    const problem = reconnectStartProblem(new ApiError(500, 'SERVER_MISCONFIGURED', 'googleclient: missing GOOGLE_CLIENT_SECRET'))

    expect(problem).toBe('Reconnect Google could not start. Nothing was changed. Try again in a moment.')
  })
})

describe('whileOpeningGoogle (when the busy Reconnect Google button is freed)', () => {
  /** The page changes in order, starting from a page that has stayed in view since the tap; true once the button is freed. */
  const freedAfter = (...changes: PageChange[]): boolean => {
    let wait = { wasHidden: false, free: false }
    for (const change of changes) wait = whileOpeningGoogle(wait.wasHidden, change)
    return wait.free
  }

  test("the browser's Back button restoring this very page frees it", () => {
    expect(freedAfter({ kind: 'shown', restored: true })).toBe(true)
  })

  test('an ordinary first showing of a page does not', () => {
    expect(freedAfter({ kind: 'shown', restored: false })).toBe(false)
  })

  test("coming back into view frees it: Google's screen opened in another browser view, and this page never reloads", () => {
    expect(freedAfter({ kind: 'hidden' }, { kind: 'visible' })).toBe(true)
  })

  test('it stays busy while the page is out of view', () => {
    expect(freedAfter({ kind: 'hidden' })).toBe(false)
  })

  test('a page that was never out of view is still on its way to Google', () => {
    expect(freedAfter({ kind: 'visible' })).toBe(false)
    expect(freedAfter({ kind: 'visible' }, { kind: 'shown', restored: false }, { kind: 'visible' })).toBe(false)
  })

  test('a phone that reports going out of view twice still frees it on the way back', () => {
    expect(freedAfter({ kind: 'hidden' }, { kind: 'hidden' }, { kind: 'shown', restored: false }, { kind: 'visible' })).toBe(true)
  })
})

describe('the words for a dead Google Connection', () => {
  const everyLine = [
    `${ADMIN_DISCONNECTED.title}. ${ADMIN_DISCONNECTED.detail}`,
    RECEIPT_WAITS_FOR_RECONNECT,
    askTheAdminLine([member('Nayan', 'admin')]),
    askTheAdminLine([]),
  ]

  test.each(everyLine)('"%s" says Google is disconnected and to reconnect', (line) => {
    expect(line).toContain('Google is disconnected')
    expect(line).toMatch(/reconnect/)
  })

  test.each(everyLine)('"%s" never says login, sign in or token', (line) => {
    expect(line).not.toMatch(/log[ -]?in|sign[ -]?in|token/i)
  })

  const outcomes = ['reconnected', 'wrong-account', 'cancelled', 'expired', 'failed'] as const
  const everyReconnectLine = [
    ...outcomes.map((outcome) => reconnectOutcomeMessage(outcome, { paired: true, email: 'nayan@example.com' }).text),
    ...outcomes.map((outcome) => reconnectOutcomeMessage(outcome, { paired: false }).text),
    reconnectStartProblem(new TypeError('Failed to fetch')),
    reconnectStartProblem(new ApiError(409, 'RECONNECT_UNAVAILABLE', 'x')),
    reconnectStartProblem(new ApiError(500, 'SERVER_MISCONFIGURED', 'x')),
    googleConnectionView({ state: 'checking' }, null).row,
    googleConnectionView({ state: 'unknown' }, null).row,
    googleConnectionView({ state: 'known', status: { connected: false, email: null, canReconnect: true } }, null).row,
    googleConnectionView({ state: 'known', status: { connected: true, email: null, canReconnect: true } }, null).row,
  ]

  test.each(everyReconnectLine)('"%s" never says login, sign in or token either', (line) => {
    expect(line).not.toMatch(/log[ -]?in|sign[ -]?in|token|oauth|re-?auth/i)
  })

  test('Admin Mode shows no server text, folder ID or Google address', () => {
    expect(`${ADMIN_DISCONNECTED.title} ${ADMIN_DISCONNECTED.detail}`).not.toMatch(/https?:|invalid_grant|oauth/i)
  })
})
