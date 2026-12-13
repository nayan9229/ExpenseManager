/**
 * Only an Admin triggers the first Bootstrap of a Book other than Family
 * (spec), on every path: opening it, the shared read model's refetch, and a
 * refetch after its Ledger went missing. Family is Bootstrapped for anyone,
 * as before.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, ReadModel } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook } from './book'
import { BookCannotOpen, bookNotice, leaveRefusedBook, setBookNotice } from './bookCannotOpen'
import { ExpenseDb } from './db'
import { isBootstrapped, markBootstrapped, type DeviceStore } from './device'
import { OfflineQueue } from './offlineQueue'
import { loadReadModel, readModelKey, readModelQuery, setRoleOnScreen } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const base = { members: [], recurringRules: [], serverTime: '2026-10-31T12:00:00+05:30', books: [homeBuild], booksSkipped: [] }
const familyModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/home-build' }
const report = { receiptsFolder: { created: true }, ledger: { created: true }, tabs: {}, seeded: {} }

/**
 * A server on which Home Build has no Ledger (it was deleted by hand, or
 * never made) until a Bootstrap makes one; Family always has its Ledger.
 */
function fakeServer() {
  const calls: string[] = []
  let homeHasLedger = false
  const fetchImpl: typeof fetch = async (input, init) => {
    const url = new URL(String(input), 'http://x')
    calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
    const home = url.searchParams.get('book') === HOME_BUILD
    if (url.pathname === '/api/bootstrap') {
      if (home) homeHasLedger = true
      return Response.json(report)
    }
    if (!home) return Response.json(familyModel)
    if (!homeHasLedger) return Response.json({ code: 'LEDGER_NOT_FOUND', message: 'The Ledger is missing; run Bootstrap' }, { status: 404 })
    return Response.json(homeModel)
  }
  const bootstraps = () => calls.filter((call) => call.startsWith('POST /api/bootstrap'))
  return { calls, fetchImpl, bootstraps }
}

let dbCount = 0
const freshQueue = (fetchImpl: typeof fetch) =>
  new OfflineQueue({ db: new ExpenseDb(`bootstrap-gate-${++dbCount}`, { indexedDB, IDBKeyRange }, `bootstrap-gate-legacy-${dbCount}`), fetchImpl, retryLater: () => {} })

/** Device settings in memory, holding `marked` Bootstrapped markers. */
function memoryStore(...marked: string[]): DeviceStore {
  const map = new Map<string, string>()
  const store: DeviceStore = { getItem: (key) => map.get(key) ?? null, setItem: (key, value) => void map.set(key, value), removeItem: (key) => void map.delete(key) }
  for (const book of marked) markBootstrapped(store, book)
  return store
}

afterEach(() => {
  setCurrentBook(FAMILY_BOOK)
  setRoleOnScreen(null)
  setBookNotice(null)
})

describe('a refetch of a Book whose Ledger went missing', () => {
  test('by a parent never Bootstraps it, however often it is tried, and is told to ask the Admin', async () => {
    const server = fakeServer()
    // The Admin opened Home Build on this phone once; its Ledger has since gone.
    const store = memoryStore(FAMILY_BOOK, HOME_BUILD)
    const deps = { fetchImpl: server.fetchImpl, store, queue: freshQueue(server.fetchImpl), book: HOME_BUILD, role: 'parent' as const }

    const first = loadReadModel(deps)
    await expect(first).rejects.toBeInstanceOf(BookCannotOpen)
    await expect(first).rejects.toMatchObject({ reason: 'ask-admin', book: HOME_BUILD })
    await expect(loadReadModel(deps)).rejects.toMatchObject({ reason: 'ask-admin' })

    expect(server.bootstraps()).toEqual([])
    expect(server.calls).toEqual([`GET /api/expenses?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`])
  })

  test('by the Admin Bootstraps it again on the next load', async () => {
    const server = fakeServer()
    const store = memoryStore(FAMILY_BOOK, HOME_BUILD)
    const deps = { fetchImpl: server.fetchImpl, store, queue: freshQueue(server.fetchImpl), book: HOME_BUILD, role: 'admin' as const }

    await expect(loadReadModel(deps)).rejects.toMatchObject({ code: 'LEDGER_NOT_FOUND' })
    const model = await loadReadModel(deps)

    expect(model.ledgerUrl).toBe(homeModel.ledgerUrl)
    expect(server.bootstraps()).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`])
    expect(isBootstrapped(store, HOME_BUILD)).toBe(true)
  })

  test('by a Member whose Role is not known never Bootstraps it', async () => {
    const server = fakeServer()
    const store = memoryStore(FAMILY_BOOK)

    await expect(loadReadModel({ fetchImpl: server.fetchImpl, store, queue: freshQueue(server.fetchImpl), book: HOME_BUILD })).rejects.toMatchObject({ reason: 'ask-admin' })

    expect(server.bootstraps()).toEqual([])
  })

  test('takes the phone back to Family saying "Ask the Admin to open Home Build once."', async () => {
    const server = fakeServer()
    const store = memoryStore(FAMILY_BOOK, HOME_BUILD)
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
    const queue = freshQueue(server.fetchImpl)
    setCurrentBook(HOME_BUILD)
    const error = await loadReadModel({ fetchImpl: server.fetchImpl, store, queue, book: HOME_BUILD, role: 'kid' }).catch((err: unknown) => err)

    const left = await leaveRefusedBook(error, { book: HOME_BUILD, books: familyModel, client, queue })

    expect(left).toBe(true)
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(bookNotice()).toBe('Ask the Admin to open Home Build once.')
  })
})

describe('the read model every screen shares', () => {
  const fetchWith = async (role: 'admin' | 'parent' | null) => {
    const server = fakeServer()
    const store = memoryStore(FAMILY_BOOK)
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    setRoleOnScreen(role)
    const result = await client.fetchQuery(readModelQuery(HOME_BUILD, { fetchImpl: server.fetchImpl, store, queue: freshQueue(server.fetchImpl) })).catch((err: unknown) => err)
    return { server, result }
  }

  test('is loaded with the Role of the Member on screen: a parent only reads', async () => {
    const { server, result } = await fetchWith('parent')

    expect(result).toMatchObject({ reason: 'ask-admin' })
    expect(server.bootstraps()).toEqual([])
  })

  test('with nobody on screen (the Member picker) only reads', async () => {
    const { server } = await fetchWith(null)

    expect(server.bootstraps()).toEqual([])
  })

  test('with the Admin on screen Bootstraps a Book this phone never has', async () => {
    const { server, result } = await fetchWith('admin')

    expect(result).toMatchObject({ ledgerUrl: homeModel.ledgerUrl })
    expect(server.bootstraps()).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`])
  })
})

describe('Family', () => {
  test('is Bootstrapped for any Member on a phone that never has, as before', async () => {
    const server = fakeServer()
    const store = memoryStore()

    await loadReadModel({ fetchImpl: server.fetchImpl, store, queue: freshQueue(server.fetchImpl), book: FAMILY_BOOK, role: 'kid' })

    expect(server.calls).toEqual(['POST /api/bootstrap', 'GET /api/expenses'])
    expect(isBootstrapped(store, FAMILY_BOOK)).toBe(true)
  })
})
