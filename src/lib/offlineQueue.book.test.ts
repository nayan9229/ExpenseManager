/**
 * The Offline Queue across Books (ADR-0005): an item is stamped with the
 * Book it was logged in when the Member saves, never when it is sent; Sync
 * sends each item to its own Book; and the device keeps a separate read
 * model per Book.
 */
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { CreateExpenseInput, Expense, ReadModel } from './api'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { OfflineQueue } from './offlineQueue'
import type { PutFile } from './upload'

const HOME_BUILD = '1HomeBuildFolder_x-9'

let dbCount = 0
const freshDb = () => new ExpenseDb(`queue-book-test-${++dbCount}`, { indexedDB, IDBKeyRange }, `queue-book-test-legacy-${dbCount}`)

const NOW = new Date('2026-10-31T03:45:00Z') // 09:15 IST

const stored = (id: string, over: Partial<Expense> = {}): Expense => ({
  id,
  createdAt: '2026-10-30T20:00:00+05:30',
  updatedAt: '2026-10-30T20:00:00+05:30',
  expenseDate: '2026-10-30',
  loggedBy: 'ramesh',
  paidBy: 'ramesh',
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

const input = (id: string, over: Partial<CreateExpenseInput> = {}): CreateExpenseInput => ({
  id,
  expenseDate: '2026-10-31',
  loggedBy: 'ramesh',
  paidBy: 'ramesh',
  amount: 450,
  category: 'Steel',
  merchantNote: 'TMT bars',
  paymentMethod: 'UPI',
  reimbursementStatus: 'none',
  ...over,
})

const model = (expenses: Expense[], over: Partial<ReadModel> = {}): ReadModel => ({
  expenses,
  members: [],
  categories: [],
  recurringRules: [],
  ledgerUrl: '',
  serverTime: '2026-10-31T09:00:00+05:30',
  ...over,
})

const familyModel = model([stored('fam-1')], { ledgerUrl: 'https://sheets.example/family' })
const homeModel = model([stored('home-1', { category: 'Cement & Concrete', amount: 90000 })], { ledgerUrl: 'https://sheets.example/home-build' })

/**
 * A fake Household server with one Ledger per Book: a request with no
 * `book` parameter acts on Family's, any other on the named Book's, the
 * way the Go functions resolve it.
 */
function fakeServer() {
  const ledgers = new Map<string, Map<string, Expense>>()
  const ledger = (book: string) => {
    if (!ledgers.has(book)) ledgers.set(book, new Map())
    return ledgers.get(book)!
  }
  /** Which Book's Receipt Store each upload address was opened in. */
  const uploads: string[] = []
  const calls: string[] = []
  let offline = false

  const fetchImpl: typeof fetch = async (input, init) => {
    if (offline) throw new TypeError('Failed to fetch')
    const url = new URL(String(input), 'http://x')
    const method = init?.method ?? 'GET'
    calls.push(`${method} ${String(input)}`)
    const book = url.searchParams.get('book') ?? 'family'
    const rows = ledger(book)
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    if (url.pathname === '/api/upload-url') {
      uploads.push(book)
      return Response.json({ uploadUrl: `https://drive.example/${book}/${body.name}`, folderId: 'm', folderPath: 'Receipts/2026/10-October', name: body.name })
    }
    if (method === 'POST') {
      const row = stored(body.id, { ...body, createdAt: '2026-10-31T10:00:00+05:30', updatedAt: '2026-10-31T10:00:00+05:30' })
      rows.set(body.id, row)
      return Response.json(row, { status: 201 })
    }
    if (method === 'PUT') {
      const row = rows.get(body.id)
      if (!row) return Response.json({ code: 'EXPENSE_NOT_FOUND', message: 'No such Expense' }, { status: 404 })
      const updated = { ...row, ...body, updatedAt: '2026-10-31T10:05:00+05:30' }
      rows.set(body.id, updated)
      return Response.json(updated)
    }
    if (method === 'DELETE') {
      const id = url.searchParams.get('id') ?? ''
      const row = rows.get(id)
      if (!row) return Response.json({ code: 'EXPENSE_NOT_FOUND', message: 'No such Expense' }, { status: 404 })
      const deleted = { ...row, status: 'deleted' as const }
      rows.set(id, deleted)
      return Response.json(deleted)
    }
    throw new Error(`unexpected ${method} ${String(input)}`)
  }

  return {
    ledger,
    uploads,
    calls,
    fetchImpl,
    goOffline: () => void (offline = true),
    goOnline: () => void (offline = false),
  }
}

/** A queue on a fresh phone, a fake server holding both Books' Expenses, and the Drive PUTs it saw. */
function setup() {
  const db = freshDb()
  const server = fakeServer()
  for (const e of familyModel.expenses) server.ledger('family').set(e.id, e)
  for (const e of homeModel.expenses) server.ledger(HOME_BUILD).set(e.id, e)
  const puts: string[] = []
  const put: PutFile = async (url) => {
    puts.push(url)
    return { status: 200, body: JSON.stringify({ id: `drive-${puts.length}` }) }
  }
  const queue = new OfflineQueue({ db, fetchImpl: server.fetchImpl, put, now: () => NOW, sleep: async () => {}, retryLater: () => {}, isOffline: () => true })
  return { db, server, queue, puts }
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('saving in a Book', () => {
  test('stamps the item with the Book that is open when the Member saves', async () => {
    const { server, queue } = setup()
    server.goOffline()

    await queue.save({ kind: 'create', payload: input('fam-new') })
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new') })
    await queue.save({ kind: 'update', payload: { id: 'home-1', amount: 95000 } })
    await queue.save({ kind: 'delete', id: 'home-1' })

    expect((await queue.items()).map((i) => [i.kind, i.expenseId, i.book])).toEqual([
      ['create', 'fam-new', 'family'],
      ['create', 'home-new', HOME_BUILD],
      ['update', 'home-1', HOME_BUILD],
      ['delete', 'home-1', HOME_BUILD],
    ])
  })
})

describe('Sync across Books', () => {
  const receipt = () => ({ blob: new Blob(['jpeg bytes'], { type: 'image/jpeg' }), mimeType: 'image/jpeg', ext: 'jpg', fileHash: 'ab12' })

  test('sends each waiting item to the Book it was saved in, whichever Book is open when signal returns', async () => {
    const { server, queue, puts } = setup()
    server.goOffline()
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new'), receipt: receipt() })
    await queue.save({ kind: 'update', payload: { id: 'home-new', amount: 500 } })
    await queue.save({ kind: 'delete', id: 'home-1' })
    setCurrentBook(FAMILY_BOOK)
    await queue.save({ kind: 'create', payload: input('fam-new', { category: 'Groceries' }) })
    await queue.save({ kind: 'delete', id: 'fam-1' })
    server.goOnline()

    const report = await queue.sync()

    expect(report).toMatchObject({ synced: 5, remaining: 0 })
    expect(server.calls).toEqual([
      `POST /api/upload-url?book=${HOME_BUILD}`,
      `POST /api/expenses?book=${HOME_BUILD}`,
      `PUT /api/expenses?book=${HOME_BUILD}`,
      `DELETE /api/expenses?id=home-1&book=${HOME_BUILD}`,
      'POST /api/expenses',
      'DELETE /api/expenses?id=fam-1',
    ])
    // The Receipt went into Home Build's Receipt Store, and nothing of Home Build's reached Family's Ledger.
    expect(server.uploads).toEqual([HOME_BUILD])
    expect(puts).toEqual([`https://drive.example/${HOME_BUILD}/home-new.jpg`])
    expect([...server.ledger(HOME_BUILD)].map(([id, e]) => [id, e.status, e.amount])).toEqual([
      ['home-1', 'deleted', 90000],
      ['home-new', 'active', 500],
    ])
    expect([...server.ledger('family')].map(([id, e]) => [id, e.status])).toEqual([
      ['fam-1', 'deleted'],
      ['fam-new', 'active'],
    ])
  })

  test('an item that waited through a failed try is sent to the same Book again', async () => {
    const { db, server, queue } = setup()
    server.goOffline()
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new') })
    setCurrentBook(FAMILY_BOOK)
    await queue.sync()
    expect((await queue.items()).map((i) => [i.book, i.attempts])).toEqual([[HOME_BUILD, 2]])
    server.goOnline()

    // The app was closed and opened again in Family: a new queue on the same phone.
    const reopened = new OfflineQueue({ db, fetchImpl: server.fetchImpl, now: () => NOW, retryLater: () => {} })
    await reopened.sync()

    expect(server.calls).toEqual([`POST /api/expenses?book=${HOME_BUILD}`])
    expect(server.ledger('family').has('home-new')).toBe(false)
  })
})

describe('a Book whose server answers fail for now', () => {
  /**
   * The Household's server, except that every request naming Home Build
   * fails the way `fail` says: a Google hiccup (a plain 502 GOOGLE_ERROR)
   * or no answer at all.
   */
  const homeBuildFails = (server: ReturnType<typeof fakeServer>, fail: 'google' | 'network'): typeof fetch => async (input, init) => {
    if (new URL(String(input), 'http://x').searchParams.get('book') === HOME_BUILD) {
      server.calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
      if (fail === 'network') throw new TypeError('Failed to fetch')
      return Response.json({ code: 'GOOGLE_ERROR', message: 'googleapi: Error 503: backend error' }, { status: 502 })
    }
    return server.fetchImpl(input, init)
  }

  for (const fail of ['google', 'network'] as const) {
    test(`holds back only that Book’s items: Family’s are still sent in the same run (${fail} failure)`, async () => {
      const { db, server, queue } = setup()
      server.goOffline()
      setCurrentBook(HOME_BUILD)
      await queue.save({ kind: 'create', payload: input('home-new') })
      await queue.save({ kind: 'update', payload: { id: 'home-new', amount: 500 } })
      setCurrentBook(FAMILY_BOOK)
      await queue.save({ kind: 'create', payload: input('fam-new', { category: 'Groceries' }) })
      await queue.sync()
      server.goOnline()
      const waits: number[] = []
      const sending = new OfflineQueue({ db, fetchImpl: homeBuildFails(server, fail), now: () => NOW, retryLater: (ms) => void waits.push(ms) })

      const report = await sending.sync()

      expect(report).toMatchObject({ synced: 1, remaining: 2 })
      expect(server.calls).toEqual([`POST /api/expenses?book=${HOME_BUILD}`, 'POST /api/expenses'])
      expect(server.ledger('family').has('fam-new')).toBe(true)
      // Home Build's items wait, in their order, for the next run; nothing needs the Member.
      expect((await sending.items()).map((i) => [i.expenseId, i.kind, i.book, i.state])).toEqual([
        ['home-new', 'create', HOME_BUILD, 'pending'],
        ['home-new', 'update', HOME_BUILD, 'pending'],
      ])
      expect(waits).toHaveLength(1)
    })
  }
})

describe('the kept read model of each Book', () => {
  test('is kept apart: one Book’s never shows as another’s, and a Book never loaded has none', async () => {
    const { queue } = setup()
    let clock = 1_000
    const timed = new OfflineQueue({ db: freshDb(), now: () => new Date(clock) })

    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    await timed.remember(familyModel, FAMILY_BOOK)
    clock = 2_000
    await timed.remember(homeModel, HOME_BUILD)

    expect(await queue.readModel(FAMILY_BOOK)).toEqual(familyModel)
    expect(await queue.readModel(HOME_BUILD)).toEqual(homeModel)
    expect(await queue.readModel('never-opened')).toBeNull()
    expect([await timed.rememberedAt(FAMILY_BOOK), await timed.rememberedAt(HOME_BUILD), await timed.rememberedAt('never-opened')]).toEqual([1_000, 2_000, null])
  })

  test('asked with no Book named, it is the current Book’s that is read', async () => {
    const { queue } = setup()

    await queue.remember(familyModel, FAMILY_BOOK)
    setCurrentBook(HOME_BUILD)
    expect(await queue.readModel()).toBeNull()
    expect(await queue.rememberedAt()).toBeNull()
    await queue.remember(homeModel, HOME_BUILD)

    expect(await queue.readModel()).toEqual(homeModel)
    expect(await queue.rememberedAt()).toBe(NOW.getTime())
    setCurrentBook(FAMILY_BOOK)
    expect(await queue.readModel()).toEqual(familyModel)
  })
})

describe('what a Book’s list shows while items wait', () => {
  test('only its own waiting changes are laid over it', async () => {
    const { server, queue } = setup()
    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    server.goOffline()
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new') })
    await queue.save({ kind: 'delete', id: 'home-1' })
    setCurrentBook(FAMILY_BOOK)
    await queue.save({ kind: 'create', payload: input('fam-new', { category: 'Groceries' }) })

    expect((await queue.readModel(FAMILY_BOOK))?.expenses.map((e) => e.id)).toEqual(['fam-new', 'fam-1'])
    expect((await queue.readModel(HOME_BUILD))?.expenses.map((e) => e.id)).toEqual(['home-new'])
    // Any other window of a Book (a month, the pending Reimbursements) is treated the same.
    expect((await queue.layOver(model([]), FAMILY_BOOK)).expenses.map((e) => e.id)).toEqual(['fam-new'])
    expect((await queue.layOver(model([]), HOME_BUILD)).expenses.map((e) => e.id)).toEqual(['home-new'])
    expect((await queue.layOver(model([]))).expenses.map((e) => e.id)).toEqual(['fam-new'])
  })

  test('the waiting items can be asked for one Book, or for every Book at once', async () => {
    const { server, queue } = setup()
    server.goOffline()
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new') })
    setCurrentBook(FAMILY_BOOK)
    await queue.save({ kind: 'create', payload: input('fam-new') })
    await queue.save({ kind: 'update', payload: { id: 'home-new', amount: 1 } }, HOME_BUILD)

    expect((await queue.items()).map((i) => i.expenseId)).toEqual(['home-new', 'fam-new', 'home-new'])
    expect((await queue.items(HOME_BUILD)).map((i) => [i.kind, i.expenseId])).toEqual([
      ['create', 'home-new'],
      ['update', 'home-new'],
    ])
    expect((await queue.items(FAMILY_BOOK)).map((i) => i.expenseId)).toEqual(['fam-new'])
    expect(await queue.items('never-opened')).toEqual([])
  })

  test('saving in a Book hands back the Expense as that Book’s list shows it', async () => {
    const { server, queue } = setup()
    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    server.goOffline()
    setCurrentBook(HOME_BUILD)

    const saved = await queue.save({ kind: 'update', payload: { id: 'home-1', amount: 95000 } })

    expect(saved).toMatchObject({ queued: true, expense: { id: 'home-1', amount: 95000, category: 'Cement & Concrete' } })
  })
})

describe('when a waiting item reaches the server', () => {
  test('the server’s copy goes into its own Book’s kept read model, and no other’s', async () => {
    const { server, queue } = setup()
    await queue.remember(familyModel, FAMILY_BOOK)
    await queue.remember(homeModel, HOME_BUILD)
    server.goOffline()
    setCurrentBook(HOME_BUILD)
    await queue.save({ kind: 'create', payload: input('home-new') })
    await queue.save({ kind: 'delete', id: 'home-1' })
    setCurrentBook(FAMILY_BOOK)
    server.goOnline()

    await queue.sync()

    expect(await queue.items()).toEqual([])
    expect((await queue.readModel(HOME_BUILD))?.expenses.map((e) => [e.id, e.createdAt])).toEqual([['home-new', '2026-10-31T10:00:00+05:30']])
    expect(await queue.readModel(FAMILY_BOOK)).toEqual(familyModel)
  })

  test('for a Book this phone keeps no read model of, it is simply sent', async () => {
    const { server, queue } = setup()
    await queue.remember(familyModel, FAMILY_BOOK)
    server.goOffline()
    await queue.save({ kind: 'create', payload: input('home-new') }, HOME_BUILD)
    server.goOnline()

    await queue.sync()

    expect(server.ledger(HOME_BUILD).has('home-new')).toBe(true)
    expect(await queue.readModel(HOME_BUILD)).toBeNull()
    expect(await queue.readModel(FAMILY_BOOK)).toEqual(familyModel)
  })
})
