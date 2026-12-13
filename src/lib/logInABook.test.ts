/**
 * Logging in a Book, as the screens do it (ticket 05): Quick Expense and
 * Scan save through `saveExpense` with no Book named, the switch opens
 * another Book through `openBook`, and the Offline Queue Syncs. Driven at
 * the Offline Queue seam with a fake fetch and a fake Drive PUT; what is
 * asserted is the address every request went to.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, CreateExpenseInput, Expense, ReadModel } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook } from './book'
import { openBook } from './bookSwitch'
import { ExpenseDb, type QueuedReceipt } from './db'
import { OfflineQueue } from './offlineQueue'
import { readModelKey, saveExpense } from './readModel'
import type { PutFile } from './upload'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const NOW = new Date('2026-10-31T03:45:00Z') // 09:15 IST

const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const base = { members: [], recurringRules: [], serverTime: '2026-10-31T09:00:00+05:30', books: [homeBuild], booksSkipped: [] }
const familyModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/home-build' }

const steel: CreateExpenseInput = {
  id: '6f1c2a52-8a0e-4d7b-9d55-0b9e1c3f7a10',
  expenseDate: '2026-10-31',
  loggedBy: 'ramesh',
  paidBy: 'ramesh',
  amount: 45000,
  category: 'Steel',
  merchantNote: 'TMT bars',
  paymentMethod: 'Bank Transfer',
  reimbursementStatus: 'none',
}
const milk: CreateExpenseInput = { ...steel, id: '0b5c8f9e-1111-4c2a-9d55-0b9e1c3f7a10', amount: 60, category: 'Groceries', merchantNote: 'milk', paymentMethod: 'Cash' }

/** The Receipt the Scan screen kept on the phone when it could not upload. */
const keptReceipt = (): QueuedReceipt => ({ blob: new Blob(['invoice jpeg'], { type: 'image/jpeg' }), mimeType: 'image/jpeg', ext: 'jpg', fileHash: 'ab12' })

/**
 * A Household server with a Ledger and a Receipt Store per Book, resolved
 * the way the Go functions resolve `book` (none means Family), and the
 * Drive the browser PUTs Receipts into.
 */
function household() {
  /** Every request, as `METHOD address`, in order: API calls and Drive PUTs alike. */
  const requests: string[] = []
  const ledgers = new Map<string, Expense[]>()
  const receiptStores = new Map<string, string[]>()
  let offline = true

  const fetchImpl: typeof fetch = async (input, init) => {
    if (offline) throw new TypeError('Failed to fetch')
    const method = init?.method ?? 'GET'
    requests.push(`${method} ${String(input)}`)
    const url = new URL(String(input), 'http://x')
    const book = url.searchParams.get('book') ?? FAMILY_BOOK
    const body = init?.body ? JSON.parse(String(init.body)) : {}
    if (url.pathname === '/api/upload-url') {
      return Response.json({ uploadUrl: `https://drive.example/upload/${book}/${body.name}`, folderId: `${book}-2026-10`, folderPath: 'Receipts/2026/10-October', name: body.name })
    }
    if (url.pathname === '/api/expenses' && method === 'POST') {
      const row = { ...body, createdAt: '2026-10-31T10:00:00+05:30', updatedAt: '2026-10-31T10:00:00+05:30', currency: 'INR', status: 'active', driveViewUrl: '' } as Expense
      ledgers.set(book, [...(ledgers.get(book) ?? []), row])
      return Response.json(row, { status: 201 })
    }
    throw new Error(`unexpected ${method} ${String(input)}`)
  }
  const put: PutFile = async (url) => {
    if (offline) throw new TypeError('Failed to fetch')
    requests.push(`PUT ${url}`)
    const book = url.split('/')[4] ?? ''
    const id = `drive-file-${requests.length}`
    receiptStores.set(book, [...(receiptStores.get(book) ?? []), id])
    return { status: 200, body: JSON.stringify({ id }) }
  }
  return {
    requests,
    fetchImpl,
    put,
    ledger: (book: string) => ledgers.get(book) ?? [],
    receiptStore: (book: string) => receiptStores.get(book) ?? [],
    signalReturns: () => void (offline = false),
    isOffline: () => offline,
  }
}

let dbCount = 0

/** A phone that has opened both Books before, with no signal, Family open. */
async function phone() {
  const server = household()
  const db = new ExpenseDb(`log-in-a-book-${++dbCount}`, { indexedDB, IDBKeyRange }, `log-in-a-book-legacy-${dbCount}`)
  const queue = new OfflineQueue({ db, fetchImpl: server.fetchImpl, put: server.put, now: () => NOW, sleep: async () => {}, retryLater: () => {}, isOffline: server.isOffline })
  await queue.remember(familyModel, FAMILY_BOOK)
  await queue.remember(homeModel, HOME_BUILD)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  const open = (book: string) => openBook(book, { client, queue, fetchImpl: server.fetchImpl })
  const listed = (book: string) => client.getQueryData<ReadModel>(readModelKey(book))?.expenses.map((e) => e.id)
  return { server, queue, client, open, listed }
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('an Expense logged offline in a Book', () => {
  test('Syncs into that Book, Receipt and all, after a switch to Family before signal returns', async () => {
    const { server, queue, client, open, listed } = await phone()
    await open(HOME_BUILD)

    // Scan in Home Build: no signal, so the Receipt is kept with the Expense.
    const saved = await saveExpense(steel, { receipt: keptReceipt(), client, queue, refetch: false })
    await open(FAMILY_BOOK)
    expect(saved.queued).toBe(true)
    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(listed(HOME_BUILD)).toEqual([steel.id])
    expect(listed(FAMILY_BOOK)).toEqual([])

    server.signalReturns()
    const report = await queue.sync()

    expect(report).toMatchObject({ synced: 1, remaining: 0 })
    expect(server.requests).toEqual([
      `POST /api/upload-url?book=${HOME_BUILD}`,
      `PUT https://drive.example/upload/${HOME_BUILD}/${steel.id}.jpg`,
      `POST /api/expenses?book=${HOME_BUILD}`,
    ])
    expect(server.receiptStore(HOME_BUILD)).toEqual(['drive-file-2'])
    expect(server.ledger(HOME_BUILD).map((e) => [e.id, e.driveFileId, e.fileHash])).toEqual([[steel.id, 'drive-file-2', 'ab12']])
    expect(server.ledger(FAMILY_BOOK)).toEqual([])
    expect(server.receiptStore(FAMILY_BOOK)).toEqual([])
  })

  test('Sync sends every Book’s waiting items in one pass, each to its own Book', async () => {
    const { server, queue, client, open } = await phone()
    await open(HOME_BUILD)
    await saveExpense(steel, { receipt: keptReceipt(), client, queue, refetch: false })
    await open(FAMILY_BOOK)
    await saveExpense(milk, { client, queue, refetch: false })

    server.signalReturns()
    const report = await queue.sync()

    expect(report).toMatchObject({ synced: 2, remaining: 0 })
    expect(server.requests).toEqual([
      `POST /api/upload-url?book=${HOME_BUILD}`,
      `PUT https://drive.example/upload/${HOME_BUILD}/${steel.id}.jpg`,
      `POST /api/expenses?book=${HOME_BUILD}`,
      'POST /api/expenses',
    ])
    expect(server.ledger(HOME_BUILD).map((e) => e.id)).toEqual([steel.id])
    expect(server.ledger(FAMILY_BOOK).map((e) => e.id)).toEqual([milk.id])
  })
})
