import { QueryClient } from '@tanstack/react-query'
import { describe, expect, test } from 'vitest'
import { monthModelKey, pendingModelKey } from './adminData'
import { FAMILY_BOOK } from './book'
import { readModelKey } from './readModel'
import { afterReconnect, beginReconnect } from './reconnect'

const answer = (status: number, body: unknown): typeof fetch => async () => Response.json(body, { status })

describe('beginReconnect (Reconnect Google was tapped)', () => {
  test('asks google-connection to start and sends the whole window to the address it returns', async () => {
    const address = 'https://accounts.google.com/o/oauth2/auth?client_id=abc&state=xyz'
    const went: string[] = []

    await beginReconnect({ fetchImpl: answer(200, { url: address }), navigate: (url) => went.push(url) })

    expect(went).toEqual([address])
  })

  test.each([
    ['refused where Reconnect is not available', answer(409, { code: 'RECONNECT_UNAVAILABLE', message: 'Reconnect is not available here' }), { code: 'RECONNECT_UNAVAILABLE' }],
    ['answered without an address', answer(200, {}), { code: 'BAD_RESPONSE' }],
    ['never answered', (async () => Promise.reject(new TypeError('Failed to fetch'))) as typeof fetch, { name: 'TypeError' }],
  ])('a start that was %s leaves the window where it is and passes the failure on', async (_, fetchImpl, failure) => {
    const went: string[] = []

    await expect(beginReconnect({ fetchImpl, navigate: (url) => went.push(url) })).rejects.toMatchObject(failure)

    expect(went).toEqual([])
  })
})

describe('afterReconnect (the app came back from Google reconnected)', () => {
  const model = { expenses: [], members: [], categories: [], recurringRules: [], ledgerUrl: '', serverTime: '' }

  test('invalidates the read model, so the default window, the month on screen and the Reimbursable Queue all reload without a tap', () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(readModelKey(FAMILY_BOOK), model)
    client.setQueryData(monthModelKey(FAMILY_BOOK, '2026-12'), model)
    client.setQueryData(pendingModelKey(FAMILY_BOOK), model)

    void afterReconnect({ client, queue: { sync: async () => {} } })

    expect([readModelKey(FAMILY_BOOK), monthModelKey(FAMILY_BOOK, '2026-12'), pendingModelKey(FAMILY_BOOK)].map((key) => client.getQueryState(key)?.isInvalidated)).toEqual([true, true, true])
  })

  test('nudges the Offline Queue to Sync, so what waited on the phone goes now instead of at its next retry', () => {
    let nudges = 0

    void afterReconnect({
      client: new QueryClient(),
      queue: {
        sync: async () => {
          nudges++
        },
      },
    })

    expect(nudges).toBe(1)
  })

  test('a Sync that fails does not break the app: the queue keeps retrying by itself', async () => {
    const nudged = afterReconnect({ client: new QueryClient(), queue: { sync: () => Promise.reject(new Error('IndexedDB is closed')) } })

    await expect(nudged).resolves.toBeUndefined()
  })
})
