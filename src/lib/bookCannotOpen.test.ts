/**
 * Every way a Book can fail to open ends in a plain message and the phone
 * still in a Book that works (spec "On the device"; ticket 07).
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import { ApiError, type Book, type ReadModel } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook } from './book'
import { bookNotice, leaveRefusedBook, setBookNotice } from './bookCannotOpen'
import { openBook } from './bookSwitch'
import { ExpenseDb } from './db'
import { isBootstrapped, type DeviceStore } from './device'
import { OfflineQueue } from './offlineQueue'
import { loadReadModel, readModelKey, retriesLoad } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const base = { members: [], recurringRules: [], serverTime: '2026-10-31T12:00:00+05:30', books: [homeBuild], booksSkipped: [] }
const familyModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/home-build' }
const report = { receiptsFolder: { created: true }, ledger: { created: true }, tabs: {}, seeded: {} }

type Answer = { status: number; body: unknown } | 'network-down'

const notYet: Answer = { status: 404, body: { code: 'LEDGER_NOT_FOUND', message: 'The Ledger is missing; run Bootstrap' } }

/**
 * A server holding Family and Home Build. Home Build's read answers
 * `homeRead` (its read model unless told otherwise); a Bootstrap makes
 * the Ledger of a Book that had none.
 */
function fakeServer({ homeRead = { status: 200, body: homeModel } as Answer } = {}) {
  const calls: string[] = []
  let read = homeRead
  const fetchImpl: typeof fetch = async (input, init) => {
    const url = new URL(String(input), 'http://x')
    calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
    const home = url.searchParams.get('book') === HOME_BUILD
    if (home && read === 'network-down') throw new TypeError('Failed to fetch')
    if (url.pathname === '/api/bootstrap') {
      if (home && read === notYet) read = { status: 200, body: homeModel }
      return Response.json(report)
    }
    if (url.pathname === '/api/expenses') {
      if (!home) return Response.json(familyModel)
      if (read === 'network-down') throw new TypeError('Failed to fetch')
      return Response.json(read.body, { status: read.status })
    }
    throw new Error(`unexpected request to ${String(input)}`)
  }
  return { calls, fetchImpl }
}

let dbCount = 0
function freshQueue(fetchImpl: typeof fetch) {
  const db = new ExpenseDb(`cannot-open-${++dbCount}`, { indexedDB, IDBKeyRange }, `cannot-open-legacy-${dbCount}`)
  return new OfflineQueue({ db, fetchImpl, retryLater: () => {} })
}

/** Device settings in memory: Family Bootstrapped, as on any phone in use. */
function memoryStore(): DeviceStore {
  const map = new Map<string, string>([['fem.bootstrapped', '1']])
  return { getItem: (key) => map.get(key) ?? null, setItem: (key, value) => void map.set(key, value), removeItem: (key) => void map.delete(key) }
}

const newClient = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 } } })
  client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
  return client
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('only an Admin opens a Book for the first time', () => {
  test('a parent opening a Book with no Ledger yet is asked to get the Admin to open it, and nothing is Bootstrapped', async () => {
    const server = fakeServer({ homeRead: notYet })
    const store = memoryStore()

    const opening = openBook(HOME_BUILD, { client: newClient(), queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store, role: 'parent' })

    await expect(opening).rejects.toThrow('Ask the Admin to open Home Build once.')
    expect(server.calls).toEqual([`GET /api/expenses?book=${HOME_BUILD}`])
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(isBootstrapped(store, HOME_BUILD)).toBe(false)
  })

  test('a parent opens a Book the Admin has already opened, without Bootstrapping it, and later loads do not either', async () => {
    const server = fakeServer()
    const store = memoryStore()
    const queue = freshQueue(server.fetchImpl)
    const client = newClient()

    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store, role: 'parent' })
    await loadReadModel({ fetchImpl: server.fetchImpl, store, queue, book: HOME_BUILD })

    expect(currentBook()).toBe(HOME_BUILD)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toEqual(homeModel)
    expect(server.calls).toEqual([`GET /api/expenses?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`])
  })

  test("the Admin's first open Bootstraps the Book", async () => {
    const server = fakeServer({ homeRead: notYet })
    const store = memoryStore()

    await openBook(HOME_BUILD, { client: newClient(), queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store, role: 'admin' })

    expect(server.calls).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`])
    expect(currentBook()).toBe(HOME_BUILD)
    expect(isBootstrapped(store, HOME_BUILD)).toBe(true)
  })

  test('a Member whose Role is not known is not taken for an Admin', async () => {
    const server = fakeServer({ homeRead: notYet })

    const opening = openBook(HOME_BUILD, { client: newClient(), queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store: memoryStore() })

    await expect(opening).rejects.toThrow('Ask the Admin to open Home Build once.')
    expect(server.calls.some((call) => call.startsWith('POST /api/bootstrap'))).toBe(false)
  })
})

describe('a Book never opened on this phone', () => {
  test('cannot be opened offline: the Member is told to connect once and stays in the current Book, with no request', async () => {
    const server = fakeServer()

    const opening = openBook(HOME_BUILD, {
      client: newClient(),
      queue: freshQueue(server.fetchImpl),
      fetchImpl: server.fetchImpl,
      store: memoryStore(),
      role: 'admin',
      online: () => false,
    })

    await expect(opening).rejects.toThrow('Connect to the internet once to open Home Build.')
    expect(server.calls).toEqual([])
    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('nor when the phone thinks it is online but the request does not get through', async () => {
    const server = fakeServer({ homeRead: 'network-down' })

    const opening = openBook(HOME_BUILD, { client: newClient(), queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store: memoryStore(), role: 'parent' })

    await expect(opening).rejects.toThrow('Connect to the internet once to open Home Build.')
    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('opened before, opens offline from what the phone kept', async () => {
    const server = fakeServer()
    const queue = freshQueue(server.fetchImpl)
    const store = memoryStore()
    await openBook(HOME_BUILD, { client: newClient(), queue, fetchImpl: server.fetchImpl, store, role: 'parent' })
    setCurrentBook(FAMILY_BOOK)
    server.calls.length = 0
    const client = newClient() // the app closed and opened again

    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store, role: 'parent', online: () => false })

    expect(currentBook()).toBe(HOME_BUILD)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toEqual(homeModel)
    expect(server.calls).toEqual([])
  })
})

describe('a Book the server refuses to open', () => {
  const refusals: [string, Answer, string][] = [
    [
      'its kind was changed after setup',
      { status: 409, body: { code: 'BOOK_KIND_MISMATCH', message: 'Home Build cannot open: its kind was changed after setup. Ask the Admin to put the Kind back.' } },
      'Home Build cannot open: its kind was changed after setup. Ask the Admin to put the Kind back.',
    ],
    [
      'its folder cannot be reached',
      { status: 502, body: { code: 'BOOK_UNREACHABLE', message: 'Home Build cannot open: the app cannot reach the Book\'s folder. Ask the Admin to check its folder ID.' } },
      "Home Build cannot open: the app cannot reach the Book's folder. Ask the Admin to check its folder ID.",
    ],
    ['it is no longer in the list', { status: 404, body: { code: 'UNKNOWN_BOOK', message: 'This Book is no longer in the list.' } }, 'This Book is no longer in the list.'],
  ]

  test.each(refusals)('says so when %s, and the phone stays in its Book', async (_, answer, message) => {
    const server = fakeServer({ homeRead: answer })
    const client = newClient()

    const opening = openBook(HOME_BUILD, { client, queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store: memoryStore(), role: 'admin' })

    await expect(opening).rejects.toThrow(message)
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toBeUndefined()
  })

  test('a folder that cannot be reached is not asked about again and again', () => {
    expect(retriesLoad(0, new ApiError(502, 'BOOK_UNREACHABLE', 'Home Build cannot open'))).toBe(false)
    expect(retriesLoad(0, new ApiError(502, 'GOOGLE_ERROR', 'Backend Error'))).toBe(true)
  })
})

describe('the open Book refused on a later read', () => {
  afterEach(() => setBookNotice(null))

  const inHomeBuild = async () => {
    const server = fakeServer()
    const queue = freshQueue(server.fetchImpl)
    const client = newClient()
    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store: memoryStore(), role: 'admin' })
    return { client, queue }
  }

  test('no longer in the list: the phone returns to Family and says so', async () => {
    const { client, queue } = await inHomeBuild()

    const left = await leaveRefusedBook(new ApiError(404, 'UNKNOWN_BOOK', 'This Book is no longer in the list.'), { books: homeModel, client, queue })

    expect(left).toBe(true)
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(client.getQueryData(readModelKey(FAMILY_BOOK))).toEqual(familyModel)
    expect(bookNotice()).toBe('This Book is no longer in the list, so the app is back in Family.')
  })

  test('its kind changed after setup: the phone returns to Family and says which Book and why', async () => {
    const { client, queue } = await inHomeBuild()

    await leaveRefusedBook(new ApiError(409, 'BOOK_KIND_MISMATCH', 'from the server'), { books: homeModel, client, queue })

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(bookNotice()).toBe('Home Build cannot open: its kind was changed after setup. Ask the Admin to put the Kind back.')
  })

  test.each([
    ['the network is down', new TypeError('Failed to fetch')],
    ['the Google Connection is dead', new ApiError(502, 'GOOGLE_DISCONNECTED', 'The Google Connection is disconnected. Ask the Admin to Reconnect Google.')],
    ['Google hiccupped', new ApiError(502, 'GOOGLE_ERROR', 'Backend Error')],
  ])('%s: the phone stays in the Book with what it kept, and says nothing new', async (_, error) => {
    const { client, queue } = await inHomeBuild()

    const left = await leaveRefusedBook(error, { books: homeModel, client, queue })

    expect(left).toBe(false)
    expect(currentBook()).toBe(HOME_BUILD)
    expect(bookNotice()).toBeNull()
  })

  test('Family is never left and never gets one of these messages', async () => {
    const left = await leaveRefusedBook(new ApiError(404, 'UNKNOWN_BOOK', 'This Book is no longer in the list.'), { books: familyModel, client: newClient() })

    expect(left).toBe(false)
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(bookNotice()).toBeNull()
  })
})

describe('Family', () => {
  test("is opened by any Member as before, Bootstrapping it on a phone that never has, and the switch's messages never name it", async () => {
    const server = fakeServer()
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const store: DeviceStore = memoryStore()
    store.removeItem('fem.bootstrapped')
    setCurrentBook(HOME_BUILD)

    await openBook(FAMILY_BOOK, { client, queue: freshQueue(server.fetchImpl), fetchImpl: server.fetchImpl, store, role: 'kid', online: () => false })

    expect(server.calls).toEqual(['POST /api/bootstrap', 'GET /api/expenses'])
    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('failing to load is told in its own words, not as a Book that cannot open', async () => {
    const down: typeof fetch = async () => {
      throw new TypeError('Failed to fetch')
    }
    setCurrentBook(HOME_BUILD)

    const opening = openBook(FAMILY_BOOK, { client: new QueryClient({ defaultOptions: { queries: { retry: false } } }), queue: freshQueue(down), fetchImpl: down, store: memoryStore() })

    await expect(opening).rejects.toThrow('Failed to fetch')
    expect(currentBook()).toBe(HOME_BUILD)
  })
})
