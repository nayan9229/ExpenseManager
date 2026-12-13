/**
 * The read model per Book (ADR-0005): each Book is Bootstrapped, loaded,
 * kept and cached under its own name, so opening another Book never shows
 * one Book's data as another's.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { CreateExpenseInput, Expense, ReadModel } from './api'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import type { DeviceStore } from './device'
import { OfflineQueue } from './offlineQueue'
import { allReadModelsKey, discardQueued, loadReadModel, offlineQueueKey, readModelKey, removeExpense, retryQueued, saveEdit, saveExpense, showKeptReadModel, showQueue } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'

let dbCount = 0
const dbOf = new WeakMap<OfflineQueue, ExpenseDb>()
function freshQueue(fetchImpl?: typeof fetch) {
  const db = new ExpenseDb(`rm-book-${++dbCount}`, { indexedDB, IDBKeyRange }, `rm-book-legacy-${dbCount}`)
  const queue = new OfflineQueue({ db, ...(fetchImpl ? { fetchImpl } : {}), retryLater: () => {} })
  dbOf.set(queue, db)
  return queue
}
/** The same phone as `queue`, now reaching a server that answers with `fetchImpl`. */
const freshQueueOn = (queue: OfflineQueue, fetchImpl: typeof fetch) => new OfflineQueue({ db: dbOf.get(queue)!, fetchImpl, retryLater: () => {} })

const expense = (id: string, over: Partial<Expense> = {}): Expense => ({
  id,
  createdAt: '2026-10-30T20:00:00+05:30',
  updatedAt: '2026-10-30T20:00:00+05:30',
  expenseDate: '2026-10-30',
  loggedBy: 'admin',
  paidBy: 'admin',
  amount: 100,
  currency: 'INR',
  category: 'Groceries',
  merchantNote: '',
  paymentMethod: 'UPI',
  driveFileId: '',
  driveViewUrl: '',
  fileHash: '',
  reimbursementStatus: 'none',
  status: 'active',
  ...over,
})

const base = { members: [], categories: [], recurringRules: [], serverTime: '2026-10-31T12:00:00+05:30' }
const familyModel: ReadModel = { ...base, expenses: [expense('fam-1')], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [expense('home-1', { category: 'Steel', amount: 45000 })], ledgerUrl: 'https://sheets.example/home-build' }

const report = { receiptsFolder: { created: false }, ledger: { created: false }, tabs: {}, seeded: {} }

function memoryStore(): DeviceStore & { map: Map<string, string> } {
  const map = new Map<string, string>()
  return {
    map,
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => void map.set(key, value),
    removeItem: (key) => void map.delete(key),
  }
}

/** A fake server with two Books: no `book` parameter is Family, as on the real one. */
function fakeServer({ homeLedgerMissing = false } = {}) {
  const calls: string[] = []
  const fetchImpl: typeof fetch = async (input, init) => {
    const url = new URL(String(input), 'http://x')
    calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
    const home = url.searchParams.get('book') === HOME_BUILD
    if (url.pathname === '/api/bootstrap') return Response.json(report)
    if (url.pathname === '/api/expenses') {
      if (home && homeLedgerMissing) return Response.json({ code: 'LEDGER_NOT_FOUND', message: 'run Bootstrap' }, { status: 404 })
      return Response.json(home ? homeModel : familyModel)
    }
    throw new Error(`unexpected request to ${String(input)}`)
  }
  return { calls, fetchImpl }
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('loading the read model of a Book', () => {
  // The Admin's loads: only an Admin Bootstraps a Book other than Family
  // (readModel.bootstrap.test.ts covers everyone else).
  test('Bootstraps that Book the first time only, and loads its own read model', async () => {
    const store = memoryStore()
    store.setItem('fem.bootstrapped', '1')
    const server = fakeServer()

    const first = await loadReadModel({ fetchImpl: server.fetchImpl, store, queue: null, book: HOME_BUILD, role: 'admin' })
    const second = await loadReadModel({ fetchImpl: server.fetchImpl, store, queue: null, book: HOME_BUILD, role: 'admin' })
    const family = await loadReadModel({ fetchImpl: server.fetchImpl, store, queue: null, book: FAMILY_BOOK })

    expect([first, second, family]).toEqual([homeModel, homeModel, familyModel])
    expect(server.calls).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`, 'GET /api/expenses'])
  })

  test('a Book whose Ledger went missing is Bootstrapped again next time; Family is not', async () => {
    const store = memoryStore()
    const ok = fakeServer()
    await loadReadModel({ fetchImpl: ok.fetchImpl, store, queue: null, book: FAMILY_BOOK })
    await loadReadModel({ fetchImpl: ok.fetchImpl, store, queue: null, book: HOME_BUILD, role: 'admin' })
    const broken = fakeServer({ homeLedgerMissing: true })

    await expect(loadReadModel({ fetchImpl: broken.fetchImpl, store, queue: null, book: HOME_BUILD, role: 'admin' })).rejects.toMatchObject({ code: 'LEDGER_NOT_FOUND' })
    await loadReadModel({ fetchImpl: ok.fetchImpl, store, queue: null, book: HOME_BUILD, role: 'admin' })
    await loadReadModel({ fetchImpl: ok.fetchImpl, store, queue: null, book: FAMILY_BOOK })

    expect(broken.calls).toEqual([`GET /api/expenses?book=${HOME_BUILD}`])
    expect(ok.calls.slice(4)).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`, 'GET /api/expenses'])
  })

  test('with no Book named, it is the current Book that is loaded', async () => {
    const store = memoryStore()
    const server = fakeServer()
    setCurrentBook(HOME_BUILD)

    const loaded = await loadReadModel({ fetchImpl: server.fetchImpl, store, queue: null, role: 'admin' })

    expect(loaded).toEqual(homeModel)
    expect(server.calls).toEqual([`POST /api/bootstrap?book=${HOME_BUILD}`, `GET /api/expenses?book=${HOME_BUILD}`])
  })

  test('each Book’s read model is kept on the device apart, and shown under its own name with no network', async () => {
    const store = memoryStore()
    const queue = freshQueue()
    const server = fakeServer()
    await loadReadModel({ fetchImpl: server.fetchImpl, store, queue, book: FAMILY_BOOK })
    await loadReadModel({ fetchImpl: server.fetchImpl, store, queue, book: HOME_BUILD })

    const client = new QueryClient()
    expect(await showKeptReadModel(client, queue, HOME_BUILD)).toBe(true)

    expect(client.getQueryData(readModelKey(HOME_BUILD))).toEqual(homeModel)
    expect(client.getQueryData(readModelKey(FAMILY_BOOK))).toBeUndefined()
    expect(await showKeptReadModel(client, queue, FAMILY_BOOK)).toBe(true)
    expect(client.getQueryData(readModelKey(FAMILY_BOOK))).toEqual(familyModel)
    expect(await showKeptReadModel(client, queue, 'never-opened')).toBe(false)
    expect(client.getQueryData(readModelKey('never-opened'))).toBeUndefined()
  })

  test('at the start of the app it is the current Book’s kept read model that is shown', async () => {
    const queue = freshQueue()
    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    const client = new QueryClient()

    await showKeptReadModel(client, queue)

    expect(client.getQueryData(readModelKey(FAMILY_BOOK))).toEqual(familyModel)
    expect(client.getQueryData(readModelKey(HOME_BUILD))).toBeUndefined()
  })
})

describe('cached query keys', () => {
  test('carry the Book right after the root, so every Book’s read models can be told apart and reached together', () => {
    expect(readModelKey(FAMILY_BOOK)).toEqual(['readModel', 'family'])
    expect(readModelKey(HOME_BUILD)).toEqual(['readModel', HOME_BUILD])
    expect(allReadModelsKey).toEqual(['readModel'])
  })
})

describe('saving in a Book', () => {
  const input: CreateExpenseInput = {
    id: '6f1c2a52-8a0e-4d7b-9d55-0b9e1c3f7a10',
    expenseDate: '2026-10-31',
    loggedBy: 'admin',
    paidBy: 'admin',
    amount: 450,
    category: 'Steel',
    merchantNote: '',
    paymentMethod: 'UPI',
    reimbursementStatus: 'none',
  }
  const homeMonth = [...readModelKey(HOME_BUILD), 'month', '2026-10']
  const familyMonth = [...readModelKey(FAMILY_BOOK), 'month', '2026-10']

  /** Both Books loaded and cached, a month window of each on screen, and a server that stores what it is sent. */
  async function setup({ offline = false } = {}) {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const calls: string[] = []
    const fetchImpl: typeof fetch = async (url, init) => {
      if (offline) throw new TypeError('Failed to fetch')
      calls.push(`${init?.method ?? 'GET'} ${String(url)}`)
      const body = init?.body ? JSON.parse(String(init.body)) : {}
      if (init?.method === 'DELETE') return Response.json(expense('home-1', { status: 'deleted' }))
      return Response.json(expense(body.id, { ...body, updatedAt: '2026-10-31T10:00:00+05:30' }), { status: init?.method === 'POST' ? 201 : 200 })
    }
    const queue = freshQueue(fetchImpl)
    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
    client.setQueryData(readModelKey(HOME_BUILD), homeModel)
    client.setQueryData(homeMonth, homeModel)
    client.setQueryData(familyMonth, familyModel)
    const listed = (book: string) => client.getQueryData<ReadModel>(readModelKey(book))?.expenses.map((e) => e.id)
    const stale = (key: readonly unknown[]) => client.getQueryState(key)?.isInvalidated
    return { client, calls, queue, listed, stale }
  }

  test('with no signal the Expense waits for that Book and shows in that Book’s list only', async () => {
    const { client, queue, listed } = await setup({ offline: true })

    const saved = await saveExpense(input, { client, queue, refetch: false, book: HOME_BUILD })

    expect(saved.queued).toBe(true)
    expect(listed(HOME_BUILD)).toEqual([input.id, 'home-1'])
    expect(listed(FAMILY_BOOK)).toEqual(['fam-1'])
    expect(client.getQueryData<{ expenseId: string; book: string }[]>(offlineQueueKey)?.map((i) => [i.expenseId, i.book])).toEqual([[input.id, HOME_BUILD]])
  })

  test('with signal it goes to that Book, and only that Book’s cached read models are refreshed', async () => {
    const { client, calls, queue, listed, stale } = await setup()

    await saveExpense(input, { client, queue, refetch: false, book: HOME_BUILD })

    expect(calls).toEqual([`POST /api/expenses?book=${HOME_BUILD}`])
    expect(listed(HOME_BUILD)).toEqual([input.id, 'home-1'])
    expect(listed(FAMILY_BOOK)).toEqual(['fam-1'])
    expect([stale(readModelKey(HOME_BUILD)), stale(homeMonth)]).toEqual([true, true])
    expect([stale(readModelKey(FAMILY_BOOK)), stale(familyMonth)]).toEqual([false, false])
  })

  test('an edit and a delete act on the Book they are made in', async () => {
    const { client, calls, queue, listed, stale } = await setup()

    const edited = await saveEdit({ id: 'home-1', amount: 46000 }, { client, queue, refetch: false, book: HOME_BUILD })
    await removeExpense('home-1', { client, queue, refetch: false, book: HOME_BUILD })

    expect(edited).toMatchObject({ id: 'home-1', amount: 46000 })
    expect(calls).toEqual([`PUT /api/expenses?book=${HOME_BUILD}`, `DELETE /api/expenses?id=home-1&book=${HOME_BUILD}`])
    expect(listed(HOME_BUILD)).toEqual([])
    expect(listed(FAMILY_BOOK)).toEqual(['fam-1'])
    expect(stale(readModelKey(FAMILY_BOOK))).toBe(false)
  })

  test('with no Book named, the save belongs to the Book that is open as the Member saves, even if another is opened before the server answers', async () => {
    const { client, calls, queue, listed, stale } = await setup()
    setCurrentBook(HOME_BUILD)

    const saving = saveExpense(input, { client, queue, refetch: false })
    setCurrentBook(FAMILY_BOOK)
    await saving

    expect(calls).toEqual([`POST /api/expenses?book=${HOME_BUILD}`])
    expect(listed(HOME_BUILD)).toEqual([input.id, 'home-1'])
    expect(listed(FAMILY_BOOK)).toEqual(['fam-1'])
    expect([stale(readModelKey(HOME_BUILD)), stale(readModelKey(FAMILY_BOOK))]).toEqual([true, false])
  })

  test('Retry of a waiting item marks every Book’s cached read models stale: Sync may have sent any Book’s items', async () => {
    const { client, queue, stale } = await setup({ offline: true })
    await saveExpense(input, { client, queue, refetch: false, book: HOME_BUILD })
    const [item] = await queue.items()
    const online = freshQueueOn(queue, async (_url, init) => Response.json(expense(JSON.parse(String(init?.body)).id), { status: 201 }))

    await retryQueued(item!.seq!, { client, queue: online })

    expect(client.getQueryData(offlineQueueKey)).toEqual([])
    expect([stale(readModelKey(HOME_BUILD)), stale(homeMonth), stale(readModelKey(FAMILY_BOOK)), stale(familyMonth)]).toEqual([true, true, true, true])
  })

  test('Discard takes the waiting change off its Book’s list', async () => {
    const { client, queue, listed } = await setup({ offline: true })
    setCurrentBook(HOME_BUILD)
    await saveExpense(input, { client, queue, refetch: false })
    const [item] = await queue.items()
    expect(listed(HOME_BUILD)).toEqual([input.id, 'home-1'])

    await discardQueued(item!.seq!, { client, queue })

    expect(listed(HOME_BUILD)).toEqual(['home-1'])
    expect(client.getQueryData(offlineQueueKey)).toEqual([])
  })

  test('showing the queue refreshes the named Book’s list and leaves the other Book’s cached list alone', async () => {
    const { client, queue, listed } = await setup({ offline: true })
    await queue.save({ kind: 'create', payload: input }, HOME_BUILD)
    await queue.save({ kind: 'delete', id: 'fam-1' }, FAMILY_BOOK)

    await showQueue(client, queue, HOME_BUILD)

    expect(listed(HOME_BUILD)).toEqual([input.id, 'home-1'])
    expect(listed(FAMILY_BOOK)).toEqual(['fam-1'])
    await showQueue(client, queue)
    expect(listed(FAMILY_BOOK)).toEqual([])
  })
})
