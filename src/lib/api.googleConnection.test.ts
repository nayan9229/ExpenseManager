import { describe, expect, test } from 'vitest'
import { ApiError, getGoogleConnection, startReconnect } from './api'

type Seen = { method: string; url: string; body: string | null }

function fake(status: number, body: unknown, seen: Seen[] = []): typeof fetch {
  return async (input, init) => {
    seen.push({ method: init?.method ?? 'GET', url: String(input), body: typeof init?.body === 'string' ? init.body : null })
    return Response.json(body, { status })
  }
}

describe('getGoogleConnection (status)', () => {
  test('asks google-connection and returns which account the Household is connected as', async () => {
    const seen: Seen[] = []

    const status = await getGoogleConnection(fake(200, { connected: true, email: 'nayan@example.com', canReconnect: true }, seen))

    expect(status).toEqual({ connected: true, email: 'nayan@example.com', canReconnect: true })
    expect(seen).toEqual([{ method: 'GET', url: '/api/google-connection', body: null }])
  })

  test('a dead Google Connection is an answer, not an error: disconnected, no email', async () => {
    const status = await getGoogleConnection(fake(200, { connected: false, email: null, canReconnect: true }))

    expect(status).toEqual({ connected: false, email: null, canReconnect: true })
  })

  test('an answer that does not say whether Google is connected is an error, never "disconnected"', async () => {
    await expect(getGoogleConnection(fake(200, { email: 'nayan@example.com' }))).rejects.toMatchObject({ code: 'BAD_RESPONSE' })
    await expect(getGoogleConnection(fake(200, { connected: true, email: 'nayan@example.com' }))).rejects.toMatchObject({ code: 'BAD_RESPONSE' })
  })

  test('an unpaired device gets NOT_PAIRED', async () => {
    const call = getGoogleConnection(fake(401, { code: 'NOT_PAIRED', message: 'This device is not paired with the Household' }))

    await expect(call).rejects.toMatchObject({ status: 401, code: 'NOT_PAIRED' })
    await expect(call).rejects.toBeInstanceOf(ApiError)
  })
})

describe('startReconnect (start)', () => {
  test('posts to google-connection and returns the Google consent address to navigate to', async () => {
    const seen: Seen[] = []
    const address = 'https://accounts.google.com/o/oauth2/auth?client_id=abc&state=xyz'

    expect(await startReconnect(fake(200, { url: address }, seen))).toBe(address)
    expect(seen).toEqual([{ method: 'POST', url: '/api/google-connection', body: null }])
  })

  test('a deployment that cannot Reconnect refuses with RECONNECT_UNAVAILABLE', async () => {
    const call = startReconnect(fake(409, { code: 'RECONNECT_UNAVAILABLE', message: 'Reconnect is not available here' }))

    await expect(call).rejects.toMatchObject({ status: 409, code: 'RECONNECT_UNAVAILABLE' })
    await expect(call).rejects.toBeInstanceOf(ApiError)
  })

  test.each([
    ['no address', {}],
    ['an empty address', { url: '' }],
    ['an address that is not a web address', { url: 'javascript:alert(1)' }],
    ['a path instead of a whole address', { url: '/somewhere' }],
  ])('an answer with %s is an error, so the window is never sent nowhere', async (_, body) => {
    await expect(startReconnect(fake(200, body))).rejects.toMatchObject({ code: 'BAD_RESPONSE' })
  })
})
