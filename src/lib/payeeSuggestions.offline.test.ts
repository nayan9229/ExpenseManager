/**
 * Payee suggestions from what the phone keeps (ticket 14): with no signal,
 * a phone that has kept Home Build's read model suggests the Payees on it,
 * and on Expenses still waiting in the Offline Queue, never Family's, and
 * makes no request. Driven at the query cache the screens read, filled the
 * way the app fills it (`showKeptReadModel`, a save through the queue, the
 * whole Ledger Admin Mode loads).
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { describe, expect, test } from 'vitest'
import type { Expense, ReadModel } from './api'
import { wholeModelKey } from './adminData'
import { FAMILY_BOOK } from './book'
import { ExpenseDb } from './db'
import { OfflineQueue } from './offlineQueue'
import { payeesHeldFor } from './payeeSuggestions'
import { newDraft, toCreateInput } from './quickExpense'
import { saveExpense, showKeptReadModel } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const NOW = new Date('2026-12-13T03:45:00Z') // 09:15 IST

const ramesh = { memberId: 'ramesh', name: 'Ramesh', role: 'parent' as const, defaultPaymentMethod: 'Cash' as const, pinHash: null, avatarColor: '#A98545' }

let seq = 0
function expense(over: Partial<Expense>): Expense {
  seq += 1
  return {
    id: `x${seq}`,
    createdAt: '2026-12-01T10:00:00+05:30',
    updatedAt: '2026-12-01T10:00:00+05:30',
    expenseDate: '2026-12-01',
    loggedBy: 'ramesh',
    paidBy: 'ramesh',
    amount: 5000,
    currency: 'INR',
    category: 'Steel',
    merchantNote: '',
    paymentMethod: 'UPI',
    driveFileId: '',
    driveViewUrl: '',
    fileHash: '',
    reimbursementStatus: 'none',
    status: 'active',
    receiptNumber: '',
    payee: '',
    ...over,
  }
}

const readModel = (expenses: Expense[]): ReadModel => ({
  members: [ramesh],
  categories: [],
  recurringRules: [],
  serverTime: '2026-12-13T09:00:00+05:30',
  books: [],
  booksSkipped: [],
  ledgerUrl: 'https://sheets.example/ledger',
  expenses,
})

let dbCount = 0

/** A phone with no signal that kept Family's and Home Build's read models earlier. */
async function offlinePhone() {
  const requests: string[] = []
  const fetchImpl: typeof fetch = async (input) => {
    requests.push(String(input))
    throw new TypeError('Failed to fetch')
  }
  const db = new ExpenseDb(`payee-suggestions-${++dbCount}`, { indexedDB, IDBKeyRange }, `payee-suggestions-legacy-${dbCount}`)
  const queue = new OfflineQueue({ db, fetchImpl, now: () => NOW, sleep: async () => {}, retryLater: () => {}, isOffline: () => true })
  await queue.remember(readModel([expense({ payee: 'Apollo Pharmacy', expenseDate: '2026-12-12' })]), FAMILY_BOOK)
  await queue.remember(
    readModel([expense({ payee: 'Sharma Steel', expenseDate: '2026-12-10' }), expense({ payee: 'Raju Mistri', expenseDate: '2026-12-05' })]),
    HOME_BUILD,
  )
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  await showKeptReadModel(client, queue, FAMILY_BOOK)
  await showKeptReadModel(client, queue, HOME_BUILD)
  return { client, queue, requests }
}

describe('Payee suggestions offline, from what the phone kept', () => {
  test("the kept read model's Payees are suggested with no request, and never Family's", async () => {
    const { client, requests } = await offlinePhone()

    expect(payeesHeldFor(client, HOME_BUILD)).toEqual(['Sharma Steel', 'Raju Mistri'])
    expect(requests).toEqual([])
  })

  test('a Payee on an Expense still waiting to Sync is suggested too, as the most recent', async () => {
    const { client, queue } = await offlinePhone()
    const draft = { ...newDraft(ramesh, '2026-12-13'), amount: 1800, category: 'Labour', payee: 'Verma Tiles' }

    const saved = await saveExpense(toCreateInput(draft, 'ramesh', 'b3c1f6c2-5d3e-4a8b-9f0e-2c7d1a6b5e40'), { client, queue, refetch: false, book: HOME_BUILD })

    expect(saved.queued).toBe(true)
    expect(payeesHeldFor(client, HOME_BUILD)).toEqual(['Verma Tiles', 'Sharma Steel', 'Raju Mistri'])
    expect(payeesHeldFor(client, FAMILY_BOOK)).toEqual(['Apollo Pharmacy'])
  })

  test('the whole Ledger Admin Mode loaded adds the Payees older than the kept window', async () => {
    const { client } = await offlinePhone()
    client.setQueryData(wholeModelKey(HOME_BUILD), readModel([expense({ payee: 'Gupta Cement', expenseDate: '2025-04-02' })]))

    expect(payeesHeldFor(client, HOME_BUILD)).toEqual(['Sharma Steel', 'Raju Mistri', 'Gupta Cement'])
  })
})
