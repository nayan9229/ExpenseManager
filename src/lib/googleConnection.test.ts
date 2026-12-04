import { describe, expect, test } from 'vitest'
import { ApiError, getReadModel, type Member, type Role } from './api'
import { ADMIN_DISCONNECTED, RECEIPT_WAITS_FOR_RECONNECT, askTheAdminLine, isGoogleDisconnected, lastHeardDisconnected } from './googleConnection'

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

  test('Admin Mode shows no server text, folder ID or Google address', () => {
    expect(`${ADMIN_DISCONNECTED.title} ${ADMIN_DISCONNECTED.detail}`).not.toMatch(/https?:|invalid_grant|oauth/i)
  })
})
