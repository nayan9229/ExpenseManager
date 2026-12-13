/**
 * Waiting items across Books (ticket 08, spec "Offline and Sync"): what
 * becomes of a waiting item when its Book answers with a Book error, and
 * how the waiting items are counted and listed.
 *
 * Seam: the Offline Queue with a fake fetch and an in-memory IndexedDB, as
 * the other Offline Queue suites. The fake server keeps one Ledger per Book
 * and records every request per Book, so a test can assert that the other
 * Books were never asked.
 */
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, CreateExpenseInput, Expense, Role } from './api'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { OfflineQueue, refusalMessage, retryChoice } from './offlineQueue'
import type { PutFile } from './upload'
import { switchableBooks } from './bookSwitch'
import { waitingView } from './waitingItems'
import type { QueueItem, QueueState } from './db'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const SHOP = '1ShopFolder_y-2'

let dbCount = 0
const freshDb = () => new ExpenseDb(`waiting-items-test-${++dbCount}`, { indexedDB, IDBKeyRange }, `waiting-items-test-legacy-${dbCount}`)

const NOW = new Date('2026-10-31T03:45:00Z') // 09:15 IST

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

type Refusal = { status: number; code: string; message: string }

/**
 * A fake Household server with one Ledger per Book. A Book can be told to
 * answer every request with an error, the way the Go functions answer for a
 * Book whose row was deleted (UNKNOWN_BOOK) or whose folder cannot be
 * reached (BOOK_UNREACHABLE).
 */
function fakeServer() {
  const ledgers = new Map<string, Map<string, Expense>>()
  const ledger = (book: string) => {
    if (!ledgers.has(book)) ledgers.set(book, new Map())
    return ledgers.get(book)!
  }
  const answers = new Map<string, Refusal>()
  /** Every request, by the Book it named ('family' for none). */
  const calls = new Map<string, string[]>()
  const callsTo = (book: string) => calls.get(book) ?? []
  let offline = false

  const fetchImpl: typeof fetch = async (input, init) => {
    if (offline) throw new TypeError('Failed to fetch')
    const url = new URL(String(input), 'http://x')
    const method = init?.method ?? 'GET'
    const book = url.searchParams.get('book') ?? 'family'
    calls.set(book, [...callsTo(book), `${method} ${String(input)}`])
    const refusal = answers.get(book)
    if (refusal) return Response.json({ code: refusal.code, message: refusal.message }, { status: refusal.status })
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    if (url.pathname === '/api/upload-url') {
      return Response.json({ uploadUrl: `https://drive.example/${book}/${body.name}`, folderId: 'm', folderPath: 'Receipts/2026/10-October', name: body.name })
    }
    if (method === 'POST') {
      const row = { ...body, createdAt: '2026-10-31T10:00:00+05:30', updatedAt: '2026-10-31T10:00:00+05:30', status: 'active' } as Expense
      ledger(book).set(body.id, row)
      return Response.json(row, { status: 201 })
    }
    throw new Error(`unexpected ${method} ${String(input)}`)
  }

  return {
    ledger,
    callsTo,
    fetchImpl,
    answer: (book: string, refusal: Refusal) => void answers.set(book, refusal),
    /** The Admin put the row back (or fixed the folder): the Book answers normally again. */
    restore: (book: string) => void answers.delete(book),
    goOffline: () => void (offline = true),
    goOnline: () => void (offline = false),
  }
}

const UNKNOWN_BOOK: Refusal = { status: 404, code: 'UNKNOWN_BOOK', message: 'This Book is no longer in the list.' }
const BOOK_UNREACHABLE: Refusal = { status: 502, code: 'BOOK_UNREACHABLE', message: 'The app cannot reach Home Build’s folder in Google Drive.' }
const BOOK_KIND_MISMATCH: Refusal = { status: 409, code: 'BOOK_KIND_MISMATCH', message: 'Home Build was set up as a different kind of Book.' }

/** A phone with a queue, a fake server, and the Drive PUTs it saw. Saves wait on the phone until `sync()`. */
function setup() {
  const db = freshDb()
  const server = fakeServer()
  const puts: string[] = []
  const put: PutFile = async (url) => {
    puts.push(url)
    return { status: 200, body: JSON.stringify({ id: `drive-${puts.length}` }) }
  }
  const waits: number[] = []
  const queue = new OfflineQueue({
    db,
    fetchImpl: server.fetchImpl,
    put,
    now: () => NOW,
    sleep: async () => {},
    retryLater: (ms) => void waits.push(ms),
    isOffline: () => true,
  })
  return { db, server, queue, puts, waits }
}

/** Saves `id` in `book` with no signal, so it waits on the phone. */
async function savedOffline(setupResult: ReturnType<typeof setup>, id: string, book: string) {
  setupResult.server.goOffline()
  await setupResult.queue.save({ kind: 'create', payload: input(id) }, book)
  setupResult.server.goOnline()
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('a waiting item whose Book is no longer in the list (UNKNOWN_BOOK)', () => {
  test('is marked "needs attention" with "This Book is no longer in the list", and kept', async () => {
    const phone = setup()
    await savedOffline(phone, 'home-new', HOME_BUILD)
    phone.server.answer(HOME_BUILD, UNKNOWN_BOOK)

    const report = await phone.queue.sync()

    expect(report).toMatchObject({ synced: 0, remaining: 1 })
    const [item] = await phone.queue.items()
    expect(item).toMatchObject({ expenseId: 'home-new', book: HOME_BUILD, state: 'needs-attention', lastError: { code: 'UNKNOWN_BOOK' } })
    expect(phone.server.callsTo('family')).toEqual([])
  })

  test('says "This Book is no longer in the list" in the device’s own words, offering Retry and Discard', async () => {
    const phone = setup()
    await savedOffline(phone, 'home-new', HOME_BUILD)
    // Whatever the server's wording, the Member reads the words the guide quotes.
    phone.server.answer(HOME_BUILD, { ...UNKNOWN_BOOK, message: 'book not listed' })

    await phone.queue.sync()

    const [item] = await phone.queue.items()
    expect(refusalMessage(item!)).toBe('This Book is no longer in the list.')
    expect(retryChoice(item!)).toEqual({ label: 'Retry', force: false })
  })

  test('Retry while the row is still missing keeps it "needs attention", sent nowhere else', async () => {
    const phone = setup()
    await savedOffline(phone, 'home-new', HOME_BUILD)
    phone.server.answer(HOME_BUILD, UNKNOWN_BOOK)
    await phone.queue.sync()
    const [item] = await phone.queue.items()

    await phone.queue.retry(item!.seq!)

    expect(await phone.queue.items()).toMatchObject([{ expenseId: 'home-new', book: HOME_BUILD, state: 'needs-attention' }])
    expect(phone.server.callsTo(HOME_BUILD)).toEqual([`POST /api/expenses?book=${HOME_BUILD}`, `POST /api/expenses?book=${HOME_BUILD}`])
    expect(phone.server.callsTo('family')).toEqual([])
  })

  test('after the Admin puts the row back, Retry sends it into the same Book, Receipt and all', async () => {
    const phone = setup()
    phone.server.goOffline()
    setCurrentBook(HOME_BUILD)
    const receipt = { blob: new Blob(['jpeg bytes'], { type: 'image/jpeg' }), mimeType: 'image/jpeg', ext: 'jpg', fileHash: 'ab12' }
    await phone.queue.save({ kind: 'create', payload: input('home-new'), receipt })
    setCurrentBook(FAMILY_BOOK)
    phone.server.goOnline()
    phone.server.answer(HOME_BUILD, UNKNOWN_BOOK)
    await phone.queue.sync()
    const [item] = await phone.queue.items()

    phone.server.restore(HOME_BUILD)
    const report = await phone.queue.retry(item!.seq!)

    expect(report).toMatchObject({ synced: 1, remaining: 0 })
    expect(phone.server.ledger(HOME_BUILD).get('home-new')).toMatchObject({ amount: 450, driveFileId: 'drive-1', fileHash: 'ab12' })
    expect(phone.puts).toEqual([`https://drive.example/${HOME_BUILD}/home-new.jpg`])
    expect(phone.server.callsTo('family')).toEqual([])
    expect(phone.server.ledger('family').size).toBe(0)
  })

  test('Discard drops it, and nothing of any other Book', async () => {
    const phone = setup()
    phone.server.goOffline()
    await phone.queue.save({ kind: 'create', payload: input('home-new') }, HOME_BUILD)
    await phone.queue.save({ kind: 'create', payload: input('home-2') }, HOME_BUILD)
    await phone.queue.save({ kind: 'create', payload: input('fam-new') }, FAMILY_BOOK)
    phone.server.goOnline()
    phone.server.answer(HOME_BUILD, UNKNOWN_BOOK)
    await phone.queue.sync()
    expect((await phone.queue.items()).map((i) => [i.expenseId, i.state])).toEqual([
      ['home-new', 'needs-attention'],
      ['home-2', 'needs-attention'],
    ])
    const [refused] = await phone.queue.items(HOME_BUILD)

    await phone.queue.discard(refused!.seq!)

    expect((await phone.queue.items()).map((i) => [i.expenseId, i.book])).toEqual([['home-2', HOME_BUILD]])
    expect([...phone.server.ledger('family').keys()]).toEqual(['fam-new'])
    expect(phone.server.ledger(HOME_BUILD).size).toBe(0)
  })
})

describe('a waiting item whose Book cannot be opened for now', () => {
  test.each([
    ['BOOK_UNREACHABLE', BOOK_UNREACHABLE],
    ['BOOK_KIND_MISMATCH', BOOK_KIND_MISMATCH],
  ])('%s keeps it waiting like a network failure, never "needs attention"', async (_code, refusal) => {
    const phone = setup()
    await savedOffline(phone, 'home-new', HOME_BUILD)
    phone.server.answer(HOME_BUILD, refusal)

    const report = await phone.queue.sync()

    expect(report).toMatchObject({ synced: 0, remaining: 1 })
    expect(await phone.queue.items()).toMatchObject([{ expenseId: 'home-new', book: HOME_BUILD, state: 'pending', lastError: { code: refusal.code } }])
    // Sync tries again later by itself, backing off as for no signal.
    expect(phone.waits.at(-1)).toBe(4_000)

    phone.server.restore(HOME_BUILD)
    await phone.queue.sync()

    expect(await phone.queue.items()).toEqual([])
    expect([...phone.server.ledger(HOME_BUILD).keys()]).toEqual(['home-new'])
    expect(phone.server.callsTo('family')).toEqual([])
  })

  test.each([
    ['BOOK_UNREACHABLE', BOOK_UNREACHABLE],
    ['BOOK_KIND_MISMATCH', BOOK_KIND_MISMATCH],
  ])('%s holds back only that Book: every other Book’s items still Sync in the same run', async (_code, refusal) => {
    const phone = setup()
    phone.server.goOffline()
    await phone.queue.save({ kind: 'create', payload: input('home-1') }, HOME_BUILD)
    await phone.queue.save({ kind: 'create', payload: input('fam-1') }, FAMILY_BOOK)
    await phone.queue.save({ kind: 'create', payload: input('home-2') }, HOME_BUILD)
    await phone.queue.save({ kind: 'create', payload: input('shop-1') }, SHOP)
    await phone.queue.sync()
    phone.server.goOnline()
    phone.server.answer(HOME_BUILD, refusal)
    const waitsBefore = phone.waits.length

    const report = await phone.queue.sync()

    expect(report).toMatchObject({ synced: 2, remaining: 2 })
    expect([...phone.server.ledger('family').keys()]).toEqual(['fam-1'])
    expect([...phone.server.ledger(SHOP).keys()]).toEqual(['shop-1'])
    // Home Build was asked once in this run; its later item waits behind the first, in order.
    expect(phone.server.callsTo(HOME_BUILD)).toEqual([`POST /api/expenses?book=${HOME_BUILD}`])
    expect((await phone.queue.items()).map((i) => [i.expenseId, i.book, i.state])).toEqual([
      ['home-1', HOME_BUILD, 'pending'],
      ['home-2', HOME_BUILD, 'pending'],
    ])
    expect(phone.waits.length).toBe(waitsBefore + 1)
  })
})

describe('saving with signal while the form is still open', () => {
  /** A phone with signal: Save waits for the server's answer. */
  function online() {
    const db = freshDb()
    const server = fakeServer()
    const queue = new OfflineQueue({ db, fetchImpl: server.fetchImpl, now: () => NOW, retryLater: () => {}, isOffline: () => false, saveWaitMs: 5_000 })
    return { server, queue }
  }

  test.each([
    ['BOOK_UNREACHABLE', BOOK_UNREACHABLE],
    ['BOOK_KIND_MISMATCH', BOOK_KIND_MISMATCH],
  ])('%s: the Expense is saved on the phone and waits for its Book', async (_code, refusal) => {
    const { server, queue } = online()
    server.answer(HOME_BUILD, refusal)

    const saved = await queue.save({ kind: 'create', payload: input('home-new') }, HOME_BUILD)

    expect(saved).toMatchObject({ queued: true, expense: { id: 'home-new' } })
    expect(await queue.items()).toMatchObject([{ expenseId: 'home-new', book: HOME_BUILD, state: 'pending' }])
  })

  test('UNKNOWN_BOOK is handed back to the open form, which keeps the draft, as every refusal is', async () => {
    const { server, queue } = online()
    server.answer(HOME_BUILD, UNKNOWN_BOOK)

    await expect(queue.save({ kind: 'create', payload: input('home-new') }, HOME_BUILD)).rejects.toMatchObject({ code: 'UNKNOWN_BOOK' })

    expect(await queue.items()).toEqual([])
    expect(server.callsTo('family')).toEqual([])
  })
})

describe('how waiting items are counted and listed', () => {
  let seq = 0
  const item = (expenseId: string, book: string, state: QueueState = 'pending'): QueueItem => ({
    seq: ++seq,
    kind: 'create',
    payload: input(expenseId),
    expenseId,
    book,
    queuedAt: '2026-10-31T09:15:00+05:30',
    attempts: 1,
    lastError: state === 'pending' ? null : { status: 404, code: 'UNKNOWN_BOOK', message: 'This Book is no longer in the list.' },
    state,
  })
  /** Books this Member can open: Family and Home Build, as the switch lists them. */
  const OPENABLE = [FAMILY_BOOK, HOME_BUILD]
  const ids = (items: QueueItem[]) => items.map((i) => i.expenseId)
  /** The Member on screen: Ramesh, a parent, who logged every item made by `item`. */
  const RAMESH = { memberId: 'ramesh', role: 'parent' as const }

  test('Family alone: every waiting change counted, every refused one listed, as before Books', () => {
    const items = [item('f1', FAMILY_BOOK), item('f2', FAMILY_BOOK, 'needs-attention'), item('f3', FAMILY_BOOK)]

    const view = waitingView(items, FAMILY_BOOK, [FAMILY_BOOK], RAMESH)

    expect(view.pending).toBe(2)
    expect(ids(view.refused)).toEqual(['f2'])
    expect(view.elsewhere).toEqual([])
  })

  test('the waiting count covers every Book, whichever Book is open', () => {
    const items = [item('f1', FAMILY_BOOK), item('h1', HOME_BUILD), item('h2', HOME_BUILD), item('s1', SHOP)]

    expect(waitingView(items, FAMILY_BOOK, OPENABLE, RAMESH).pending).toBe(4)
    expect(waitingView(items, HOME_BUILD, OPENABLE, RAMESH).pending).toBe(4)
  })

  test('the list inside a Book holds that Book’s items only; the others are counted by the Book that lists them', () => {
    const items = [item('f1', FAMILY_BOOK, 'needs-attention'), item('h1', HOME_BUILD, 'needs-attention'), item('h2', HOME_BUILD, 'needs-attention')]

    const inHomeBuild = waitingView(items, HOME_BUILD, OPENABLE, RAMESH)
    const inFamily = waitingView(items, FAMILY_BOOK, OPENABLE, RAMESH)

    expect(ids(inHomeBuild.refused)).toEqual(['h1', 'h2'])
    expect(inHomeBuild.elsewhere).toEqual([{ book: FAMILY_BOOK, count: 1 }])
    expect(ids(inFamily.refused)).toEqual(['f1'])
    expect(inFamily.elsewhere).toEqual([{ book: HOME_BUILD, count: 2 }])
  })

  test('an item of a Book this Member cannot open (gone from the list, or not for their Role) is listed in Family, never stranded', () => {
    const items = [item('s1', SHOP, 'needs-attention'), item('h1', HOME_BUILD, 'needs-attention'), item('f1', FAMILY_BOOK, 'needs-attention')]

    // Shop is not among the Books this Member can open.
    expect(ids(waitingView(items, FAMILY_BOOK, OPENABLE, RAMESH).refused)).toEqual(['s1', 'f1'])
    expect(waitingView(items, HOME_BUILD, OPENABLE, RAMESH).elsewhere).toEqual([{ book: FAMILY_BOOK, count: 2 }])
    // A Member who can open Family only sees every refused item there.
    expect(ids(waitingView(items, FAMILY_BOOK, [FAMILY_BOOK], RAMESH).refused)).toEqual(['s1', 'h1', 'f1'])
    // Family is always somewhere to look, even if the caller leaves it out.
    expect(ids(waitingView(items, FAMILY_BOOK, [HOME_BUILD], RAMESH).refused)).toEqual(['s1', 'f1'])
  })

  describe('an item whose Book the Member on screen cannot open', () => {
    // Home Build is for the Admin and parents; Garden left the Books tab, so
    // nobody can open it. Ramesh (a parent) logged both refused items.
    const books: Book[] = [{ id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }]
    const GARDEN = '1GardenFolder_z-3'
    const items = [item('h1', HOME_BUILD, 'needs-attention'), item('g1', GARDEN, 'needs-attention'), item('g2', GARDEN)]
    const viewOf = (memberId: string, role: Role) => waitingView(items, FAMILY_BOOK, switchableBooks({ books }, role).map((b) => b.id), { memberId, role })

    test('is never shown to a kid: not listed, not counted as needing attention, and nothing of it named', () => {
      const view = viewOf('kid1', 'kid')

      expect(ids(view.refused)).toEqual([])
      expect(view.elsewhere).toEqual([])
      // The plain count of changes waiting for signal still includes it.
      expect(view.pending).toBe(1)
    })

    test('is listed in Family to the Member who logged it', () => {
      const view = viewOf('ramesh', 'parent')

      expect(ids(view.refused)).toEqual(['g1'])
      expect(view.elsewhere).toEqual([{ book: HOME_BUILD, count: 1 }])
    })

    test('is not shown to another parent, who still sees what is in a Book they can open', () => {
      const view = viewOf('priya', 'parent')

      expect(ids(view.refused)).toEqual([])
      expect(view.elsewhere).toEqual([{ book: HOME_BUILD, count: 1 }])
    })

    test('is listed in Family to the Admin', () => {
      const view = viewOf('admin', 'admin')

      expect(ids(view.refused)).toEqual(['g1'])
      expect(view.elsewhere).toEqual([{ book: HOME_BUILD, count: 1 }])
    })

    test('an edit or delete, which names nobody as having logged it, is shown to the Admin only', () => {
      const edit: QueueItem = { ...item('g3', GARDEN, 'needs-attention'), kind: 'update', payload: { id: 'g3', amount: 500 } }
      const removal: QueueItem = { ...item('g4', GARDEN, 'needs-attention'), kind: 'delete', payload: { id: 'g4' } }
      const queue = [edit, removal]
      const forMember = (memberId: string, role: Role) => waitingView(queue, FAMILY_BOOK, switchableBooks({ books }, role).map((b) => b.id), { memberId, role })

      expect(ids(forMember('ramesh', 'parent').refused)).toEqual([])
      expect(ids(forMember('admin', 'admin').refused)).toEqual(['g3', 'g4'])
    })
  })
})

describe('an item is sent only to the Book it was stamped with', () => {
  test.each([
    ['UNKNOWN_BOOK', UNKNOWN_BOOK],
    ['BOOK_UNREACHABLE', BOOK_UNREACHABLE],
    ['BOOK_KIND_MISMATCH', BOOK_KIND_MISMATCH],
    ['a Google hiccup', { status: 503, code: 'GOOGLE_UNAVAILABLE', message: 'Google is busy' }],
    ['GOOGLE_DISCONNECTED', { status: 503, code: 'GOOGLE_DISCONNECTED', message: 'Ask the Admin to Reconnect' }],
    ['a lost Session', { status: 401, code: 'UNAUTHORIZED', message: 'Pair this phone again' }],
    ['a refusal of the item itself', { status: 400, code: 'UNKNOWN_CATEGORY', message: 'No such Category' }],
  ])('after %s, every try and every Retry goes to that Book; the other Books are never asked', async (_what, refusal) => {
    const phone = setup()
    phone.server.goOffline()
    setCurrentBook(HOME_BUILD)
    const receipt = { blob: new Blob(['jpeg bytes'], { type: 'image/jpeg' }), mimeType: 'image/jpeg', ext: 'jpg', fileHash: 'ab12' }
    await phone.queue.save({ kind: 'create', payload: input('home-new'), receipt })
    // The Member moves to Shop, then Family, while the item waits.
    setCurrentBook(SHOP)
    await phone.queue.sync()
    setCurrentBook(FAMILY_BOOK)
    phone.server.goOnline()
    phone.server.answer(HOME_BUILD, refusal)
    await phone.queue.sync()
    const [item] = await phone.queue.items()
    if (item?.state === 'needs-attention') await phone.queue.retry(item.seq!)

    phone.server.restore(HOME_BUILD)
    if ((await phone.queue.items())[0]?.state === 'needs-attention') await phone.queue.retry(item!.seq!)
    else await phone.queue.sync()

    expect(await phone.queue.items()).toEqual([])
    expect([...phone.server.ledger(HOME_BUILD).keys()]).toEqual(['home-new'])
    expect(phone.server.callsTo(HOME_BUILD).length).toBeGreaterThan(0)
    expect(phone.puts.every((url) => url.startsWith(`https://drive.example/${HOME_BUILD}/`))).toBe(true)
    expect(phone.server.callsTo('family')).toEqual([])
    expect(phone.server.callsTo(SHOP)).toEqual([])
  })
})
