/**
 * Admin Mode's data in a Whole Book (ADR-0005): the Book's whole Ledger,
 * not the 90-day window, read once and browsed month by month.
 */
import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Expense, ReadModel } from './api'
import { adminModelQuery, loadWholeBook, markPaidBack, monthModelKey, wholeModelKey } from './adminData'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { OfflineQueue } from './offlineQueue'
import { readModelKey } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'

let dbCount = 0
const queueFor = (fetchImpl: typeof fetch) =>
  new OfflineQueue({ db: new ExpenseDb(`admin-whole-${++dbCount}`, { indexedDB, IDBKeyRange }, `admin-whole-legacy-${dbCount}`), fetchImpl, retryLater: () => {} })

const owed: Expense = {
  id: 'p',
  createdAt: '2025-03-12T10:00:00+05:30',
  updatedAt: '2025-03-12T10:00:00+05:30',
  expenseDate: '2025-03-12',
  loggedBy: 'meena',
  paidBy: 'meena',
  amount: 18000,
  currency: 'INR',
  category: 'Plumbing',
  merchantNote: 'pipes',
  paymentMethod: 'Cash',
  driveFileId: '',
  driveViewUrl: '',
  fileHash: '',
  reimbursementStatus: 'pending',
  status: 'active',
}
const model = (expenses: Expense[]): ReadModel => ({ expenses, members: [], categories: [], recurringRules: [], ledgerUrl: '', serverTime: '' })

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('the whole Ledger of a Book', () => {
  test('is asked for with a window covering every date an Expense can have, from that Book; with no Book named, from the current Book', async () => {
    const urls: string[] = []
    const fetchImpl: typeof fetch = async (url) => {
      urls.push(String(url))
      return Response.json(model([owed]))
    }

    const read = await loadWholeBook(fetchImpl, HOME_BUILD)
    setCurrentBook(HOME_BUILD)
    await loadWholeBook(fetchImpl)

    expect(read.expenses).toEqual([owed])
    expect(urls).toEqual([
      `/api/expenses?from=0001-01-01&to=9999-12-31&book=${HOME_BUILD}`,
      `/api/expenses?from=0001-01-01&to=9999-12-31&book=${HOME_BUILD}`,
    ])
  })

  test('is cached under the Book’s read model key, so every save in the Book refreshes it', () => {
    expect(wholeModelKey(HOME_BUILD)).toEqual(['readModel', HOME_BUILD, 'whole'])
  })
})

describe('what Admin Mode reads, by kind of Book', () => {
  test('a Whole Book reads its whole Ledger once, whichever month the Admin browses to', () => {
    expect(adminModelQuery(HOME_BUILD, 'whole', '2026-10').queryKey).toEqual(wholeModelKey(HOME_BUILD))
    expect(adminModelQuery(HOME_BUILD, 'whole', '2025-03').queryKey).toEqual(wholeModelKey(HOME_BUILD))
  })

  test('a Monthly Book reads the month on screen, as it always has', () => {
    expect(adminModelQuery(FAMILY_BOOK, 'monthly', '2026-10').queryKey).toEqual(monthModelKey(FAMILY_BOOK, '2026-10'))
  })

  test('the whole Ledger asked for is the Book’s own', async () => {
    const urls: string[] = []
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const fetchImpl: typeof fetch = async (url) => {
      urls.push(String(url))
      return Response.json(model([owed]))
    }
    const screen = new QueryObserver(client, adminModelQuery(HOME_BUILD, 'whole', '2026-10', fetchImpl))
    const unsubscribe = screen.subscribe(() => {})
    await screen.refetch()
    unsubscribe()

    expect(urls).toEqual([`/api/expenses?from=0001-01-01&to=9999-12-31&book=${HOME_BUILD}`])
  })
})

describe('marking a Reimbursement paid back in a Whole Book', () => {
  test('shows it done in that Book’s whole Ledger on screen, and in no other Book', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    for (const book of [FAMILY_BOOK, HOME_BUILD]) {
      client.setQueryData(readModelKey(book), model([owed]))
      client.setQueryData(wholeModelKey(book), model([owed]))
    }
    const fetchImpl: typeof fetch = async () => Response.json({ ...owed, reimbursementStatus: 'done', updatedAt: '2026-10-31T09:15:00+05:30' })

    await markPaidBack(owed, { client, queue: queueFor(fetchImpl), refetch: false, book: HOME_BUILD })

    const status = (key: readonly unknown[]) => client.getQueryData<ReadModel>(key)?.expenses[0]?.reimbursementStatus
    expect(status(wholeModelKey(HOME_BUILD))).toBe('done')
    expect(status(wholeModelKey(FAMILY_BOOK))).toBe('pending')
    expect(status(readModelKey(FAMILY_BOOK))).toBe('pending')
  })
})
