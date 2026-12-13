/**
 * Payee through the Offline Queue (ticket 13): an Expense saved in Home
 * Build (a Whole Book) with no signal keeps its Payee while it waits,
 * Syncs with it, and an edit made offline changes it. The draft helpers
 * build the requests as the screens do. Driven at the Offline Queue seam
 * with a fake fetch; what is asserted is what each request carried.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, Expense, ReadModel } from './api'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { openBook } from './bookSwitch'
import { ExpenseDb } from './db'
import { draftFromExpense, toUpdateInput } from './editExpense'
import { OfflineQueue } from './offlineQueue'
import { newDraft, toCreateInput } from './quickExpense'
import { readModelKey, saveEdit, saveExpense } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const NOW = new Date('2026-10-31T03:45:00Z') // 09:15 IST
const ID = '6f1c2a52-8a0e-4d7b-9d55-0b9e1c3f7a10'

const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const ramesh = { memberId: 'ramesh', name: 'Ramesh', role: 'parent' as const, defaultPaymentMethod: 'Cash' as const, pinHash: null, avatarColor: '#A98545' }
const base = { members: [ramesh], recurringRules: [], serverTime: '2026-10-31T09:00:00+05:30', books: [homeBuild], booksSkipped: [], categories: [] }
const familyModel: ReadModel = { ...base, expenses: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [], ledgerUrl: 'https://sheets.example/home-build' }

/** A server that keeps what each POST and PUT carried, per Book, and stores Payee as the Go function does for a Whole Book. */
function household() {
  const bodies: { method: string; book: string; body: Record<string, unknown> }[] = []
  const rows = new Map<string, Expense>()
  let offline = true
  const fetchImpl: typeof fetch = async (input, init) => {
    if (offline) throw new TypeError('Failed to fetch')
    const method = init?.method ?? 'GET'
    const url = new URL(String(input), 'http://x')
    const book = url.searchParams.get('book') ?? FAMILY_BOOK
    const body = init?.body ? JSON.parse(String(init.body)) : {}
    bodies.push({ method, book, body })
    if (url.pathname === '/api/expenses' && method === 'POST') {
      const row = { ...body, payee: body.payee ?? '', receiptNumber: '', createdAt: '2026-10-31T10:00:00+05:30', updatedAt: '2026-10-31T10:00:00+05:30', currency: 'INR', status: 'active', driveFileId: '', driveViewUrl: '', fileHash: '' } as Expense
      rows.set(row.id, row)
      return Response.json(row, { status: 201 })
    }
    if (url.pathname === '/api/expenses' && method === 'PUT') {
      const row = { ...rows.get(body.id)!, ...body } as Expense
      rows.set(row.id, row)
      return Response.json(row)
    }
    throw new Error(`unexpected ${method} ${String(input)}`)
  }
  return { bodies, fetchImpl, row: (id: string) => rows.get(id), signalReturns: () => void (offline = false), signalGoes: () => void (offline = true), isOffline: () => offline }
}

let dbCount = 0

async function phoneInHomeBuild() {
  const server = household()
  const db = new ExpenseDb(`payee-offline-${++dbCount}`, { indexedDB, IDBKeyRange }, `payee-offline-legacy-${dbCount}`)
  const queue = new OfflineQueue({ db, fetchImpl: server.fetchImpl, now: () => NOW, sleep: async () => {}, retryLater: () => {}, isOffline: server.isOffline })
  await queue.remember(familyModel, FAMILY_BOOK)
  await queue.remember(homeModel, HOME_BUILD)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  await openBook(HOME_BUILD, { client, queue, fetchImpl: server.fetchImpl })
  const listed = (id: string) => client.getQueryData<ReadModel>(readModelKey(HOME_BUILD))?.expenses.find((e) => e.id === id)
  return { server, queue, client, listed }
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('a Payee saved offline in a Whole Book', () => {
  test('shows while it waits and Syncs with the Expense', async () => {
    const { server, queue, client, listed } = await phoneInHomeBuild()
    const draft = { ...newDraft(ramesh, '2026-10-31'), amount: 45000, category: 'Steel', payee: '  Sharma   Steel ' }

    const saved = await saveExpense(toCreateInput(draft, 'ramesh', ID), { client, queue, refetch: false })

    expect(saved.queued).toBe(true)
    expect(listed(ID)?.payee).toBe('Sharma Steel')

    server.signalReturns()
    expect(await queue.sync()).toMatchObject({ synced: 1, remaining: 0 })

    expect(server.bodies).toEqual([{ method: 'POST', book: HOME_BUILD, body: expect.objectContaining({ id: ID, payee: 'Sharma Steel' }) }])
    expect(server.row(ID)?.payee).toBe('Sharma Steel')
  })

  test('an edit of the Payee made offline shows at once and Syncs', async () => {
    const { server, queue, client, listed } = await phoneInHomeBuild()
    const draft = { ...newDraft(ramesh, '2026-10-31'), amount: 45000, category: 'Steel', payee: 'Sharma Steel' }
    server.signalReturns()
    await saveExpense(toCreateInput(draft, 'ramesh', ID), { client, queue, refetch: false })
    const stored = listed(ID)!
    server.signalGoes()

    const edit = toUpdateInput({ ...draftFromExpense(stored, 'whole'), payee: 'Sharma Steel Traders' }, ID)
    await saveEdit(edit, { base: stored, client, queue, refetch: false })

    expect(listed(ID)?.payee).toBe('Sharma Steel Traders')
    server.signalReturns()
    await queue.sync()
    expect(server.bodies.at(-1)).toEqual({ method: 'PUT', book: HOME_BUILD, body: expect.objectContaining({ id: ID, payee: 'Sharma Steel Traders' }) })
    expect(server.row(ID)?.payee).toBe('Sharma Steel Traders')
  })
})
