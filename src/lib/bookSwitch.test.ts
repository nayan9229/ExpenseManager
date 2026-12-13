/**
 * The switch between Books (ADR-0005): which Books it lists, what the
 * header calls the open one, and opening one, with its Bootstrap the first
 * time and with no flash of another Book's data.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, ReadModel } from './api'
import { FAMILY_BOOK, currentBook, onCurrentBookChange, setCurrentBook } from './book'
import { bookTitle, openBook, showsBookSwitch, switchableBooks } from './bookSwitch'
import { ExpenseDb } from './db'
import type { DeviceStore } from './device'
import { OfflineQueue } from './offlineQueue'
import { visibleCategories } from './quickExpense'
import { readModelKey } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const SHOP = 'shop-folder'

const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const shop: Book = { id: SHOP, name: 'Shop', kind: 'monthly', accent: 'mocha', roles: ['all'] }

const base = { members: [], recurringRules: [], serverTime: '2026-10-31T12:00:00+05:30', books: [homeBuild, shop], booksSkipped: [] }
const familyModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = {
  ...base,
  expenses: [],
  categories: [{ name: 'Steel', emoji: '🔩', colorHex: '#4A3728', monthlyBudgetLimit: 0, visibleToRoles: ['all'] }],
  ledgerUrl: 'https://sheets.example/home-build',
}

const report = { receiptsFolder: { created: true }, ledger: { created: true }, tabs: {}, seeded: {} }

let dbCount = 0
function freshQueue(fetchImpl: typeof fetch) {
  const db = new ExpenseDb(`book-switch-${++dbCount}`, { indexedDB, IDBKeyRange }, `book-switch-legacy-${dbCount}`)
  return { db, queue: new OfflineQueue({ db, fetchImpl, retryLater: () => {} }) }
}

function memoryStore(): DeviceStore {
  const map = new Map<string, string>([['fem.bootstrapped', '1']])
  return { getItem: (key) => map.get(key) ?? null, setItem: (key, value) => void map.set(key, value), removeItem: (key) => void map.delete(key) }
}

/** A server with Family and Home Build; `down` answers nothing at all. */
function fakeServer() {
  const calls: string[] = []
  let down = false
  const fetchImpl: typeof fetch = async (input, init) => {
    if (down) throw new TypeError('Failed to fetch')
    const url = new URL(String(input), 'http://x')
    calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
    const home = url.searchParams.get('book') === HOME_BUILD
    if (url.pathname === '/api/bootstrap') return Response.json(report)
    if (url.pathname === '/api/expenses') return Response.json(home ? homeModel : familyModel)
    throw new Error(`unexpected request to ${String(input)}`)
  }
  return { calls, fetchImpl, goDown: () => void (down = true) }
}

const newClient = () => new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 } } })

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('the Books the switch lists', () => {
  test('are Family first, then every Book in Books tab order', () => {
    expect(switchableBooks(familyModel, 'admin')).toEqual([
      { id: FAMILY_BOOK, name: 'Family' },
      { id: HOME_BUILD, name: 'Home Build' },
      { id: SHOP, name: 'Shop' },
    ])
    expect(showsBookSwitch(familyModel, 'admin')).toBe(true)
  })

  test('with no other Book there is no switch', () => {
    const alone = { ...familyModel, books: [] }

    expect(switchableBooks(alone, 'admin')).toEqual([{ id: FAMILY_BOOK, name: 'Family' }])
    expect(showsBookSwitch(alone, 'admin')).toBe(false)
  })

  test('a read model from before Books has no switch', () => {
    const before: ReadModel = { ...familyModel, books: undefined, booksSkipped: undefined }

    expect(showsBookSwitch(before, 'admin')).toBe(false)
  })
})

describe('the header', () => {
  test('names the open Book when it is not Family', () => {
    expect(bookTitle(homeModel, HOME_BUILD)).toBe('Home Build')
  })

  test('names no Book in Family, which keeps its own header', () => {
    expect(bookTitle(familyModel, FAMILY_BOOK)).toBeNull()
  })
})

describe('opening a Book', () => {
  test('the first time on this phone Bootstraps it, loads and keeps its read model, then opens it', async () => {
    const server = fakeServer()
    const { queue } = freshQueue(server.fetchImpl)
    const client = newClient()
    client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
    const shownAtTheSwitch: unknown[] = []
    const stop = onCurrentBookChange(() => shownAtTheSwitch.push(client.getQueryData(readModelKey(currentBook()))))

    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store: memoryStore(), role: 'admin' })
    stop()

    expect(server.calls).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`])
    expect(currentBook()).toBe(HOME_BUILD)
    expect(shownAtTheSwitch).toEqual([homeModel])
    expect(await queue.readModel(HOME_BUILD)).toEqual(homeModel)
    expect(client.getQueryData(readModelKey(FAMILY_BOOK))).toEqual(familyModel)
  })

  test('switching back and forth shows each Book its own data, with no request', async () => {
    const server = fakeServer()
    const { queue } = freshQueue(server.fetchImpl)
    const client = newClient()
    client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
    const store = memoryStore()
    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store })
    server.calls.length = 0
    const shownAtTheSwitch: unknown[] = []
    const stop = onCurrentBookChange(() => shownAtTheSwitch.push(client.getQueryData(readModelKey(currentBook()))))

    await openBook(FAMILY_BOOK, { client, queue, fetchImpl: server.fetchImpl, store })
    await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store })
    stop()

    expect(shownAtTheSwitch).toEqual([familyModel, homeModel])
    expect(server.calls).toEqual([])
  })

  test('a Book opened before on this phone opens from what the phone kept, offline too', async () => {
    const server = fakeServer()
    const { db, queue } = freshQueue(server.fetchImpl)
    const store = memoryStore()
    await openBook(HOME_BUILD, { client: newClient(), queue, fetchImpl: server.fetchImpl, store })
    setCurrentBook(FAMILY_BOOK)
    server.goDown()
    server.calls.length = 0
    const client = newClient() // the app was closed and opened again
    const reopened = new OfflineQueue({ db, fetchImpl: server.fetchImpl, retryLater: () => {} })

    await openBook(HOME_BUILD, { client, queue: reopened, fetchImpl: server.fetchImpl, store })

    expect(currentBook()).toBe(HOME_BUILD)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toEqual(homeModel)
    expect(server.calls).toEqual([])
  })

  test('a Book that cannot be loaded is not opened: the phone stays in its Book', async () => {
    const server = fakeServer()
    server.goDown()
    const { queue } = freshQueue(server.fetchImpl)
    const client = newClient()

    await expect(openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl, store: memoryStore() })).rejects.toThrow()

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toBeUndefined()
  })
})

describe('one Role-visibility rule', () => {
  test('a Book is open to exactly the Members who would see a Category with the same Roles', () => {
    for (const roles of [['all'], ['admin', 'parent'], ['kid'], ['parent', 'all']]) {
      const book: Book = { ...homeBuild, roles }
      const category = { name: 'Steel', emoji: '🔩', colorHex: '#4A3728', monthlyBudgetLimit: 0, visibleToRoles: roles }
      for (const role of ['admin', 'parent', 'kid'] as const) {
        const opens = switchableBooks({ books: [book] }, role).some((b) => b.id === HOME_BUILD)
        expect(opens, `${role} with ${roles.join(', ')}`).toBe(visibleCategories([category], role).length === 1)
      }
    }
  })
})
