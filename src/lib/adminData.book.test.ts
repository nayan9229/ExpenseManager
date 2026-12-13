/**
 * Admin Mode's data per Book (ADR-0005): a month, the Reimbursable Queue
 * and "Mark done" all belong to one Book and never touch another's.
 */
import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Expense, ReadModel } from './api'
import { loadMonth, loadPendingReimbursements, markPaidBack, monthModelKey, monthModelQuery, pendingModelKey } from './adminData'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { OfflineQueue } from './offlineQueue'
import { readModelKey } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'

let dbCount = 0
const queueFor = (fetchImpl: typeof fetch) =>
  new OfflineQueue({ db: new ExpenseDb(`admin-book-${++dbCount}`, { indexedDB, IDBKeyRange }, `admin-book-legacy-${dbCount}`), fetchImpl, retryLater: () => {} })

const owed: Expense = {
  id: 'p',
  createdAt: '2026-10-12T10:00:00+05:30',
  updatedAt: '2026-10-12T10:00:00+05:30',
  expenseDate: '2026-10-12',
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
const offline: typeof fetch = async () => {
  throw new TypeError('Failed to fetch')
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('cached query keys of a Book', () => {
  test('a month and the Reimbursable Queue sit under their own Book’s read model key, so a save in that Book refreshes them', () => {
    expect(monthModelKey(HOME_BUILD, '2026-10')).toEqual(['readModel', HOME_BUILD, 'month', '2026-10'])
    expect(pendingModelKey(HOME_BUILD)).toEqual(['readModel', HOME_BUILD, 'reimbursement', 'pending'])
    expect(monthModelKey(FAMILY_BOOK, '2026-10').slice(0, 2)).toEqual([...readModelKey(FAMILY_BOOK)])
    expect(pendingModelKey(FAMILY_BOOK).slice(0, 2)).toEqual([...readModelKey(FAMILY_BOOK)])
  })
})

describe('a month of a Book', () => {
  test('is asked for from that Book; with no Book named, from the current Book', async () => {
    const urls: string[] = []
    const fetchImpl: typeof fetch = async (url) => {
      urls.push(String(url))
      return Response.json(model([owed]))
    }

    await loadMonth('2026-02', fetchImpl, HOME_BUILD)
    await loadMonth('2026-02', fetchImpl, FAMILY_BOOK)
    setCurrentBook(HOME_BUILD)
    await loadMonth('2026-02', fetchImpl)

    expect(urls).toEqual([
      `/api/expenses?from=2026-02-01&to=2026-02-28&book=${HOME_BUILD}`,
      '/api/expenses?from=2026-02-01&to=2026-02-28',
      `/api/expenses?from=2026-02-01&to=2026-02-28&book=${HOME_BUILD}`,
    ])
  })
})

describe('the month on screen while another loads', () => {
  const october = model([owed])

  test('stays on screen when the Admin moves to another month of the same Book', () => {
    const client = new QueryClient()
    client.setQueryData(monthModelKey(HOME_BUILD, '2026-10'), october)
    const screen = new QueryObserver(client, monthModelQuery(HOME_BUILD, '2026-10'))
    expect(screen.getCurrentResult().data).toEqual(october)

    screen.setOptions(monthModelQuery(HOME_BUILD, '2026-09'))

    expect(screen.getCurrentResult()).toMatchObject({ data: october, isPlaceholderData: true })
  })

  test('is never shown as another Book’s month when another Book is opened', () => {
    const client = new QueryClient()
    client.setQueryData(monthModelKey(HOME_BUILD, '2026-10'), october)
    const screen = new QueryObserver(client, monthModelQuery(HOME_BUILD, '2026-10'))
    expect(screen.getCurrentResult().data).toEqual(october)

    screen.setOptions(monthModelQuery(FAMILY_BOOK, '2026-10'))

    expect(screen.getCurrentResult().data).toBeUndefined()
  })
})

describe('the Reimbursable Queue of a Book', () => {
  test('is asked for from that Book, with only that Book’s waiting changes laid over it', async () => {
    const urls: string[] = []
    const fetchImpl: typeof fetch = async (url) => {
      urls.push(String(url))
      return Response.json(model([owed]))
    }
    const reads = queueFor(offline)
    // The same Expense ID marked done in Family while offline must not show as done in Home Build.
    await reads.save({ kind: 'update', payload: { id: 'p', reimbursementStatus: 'done' } }, FAMILY_BOOK)

    const home = await loadPendingReimbursements({ fetchImpl, queue: reads, book: HOME_BUILD })
    const family = await loadPendingReimbursements({ fetchImpl, queue: reads, book: FAMILY_BOOK })

    expect(urls).toEqual([`/api/expenses?reimbursement=pending&book=${HOME_BUILD}`, '/api/expenses?reimbursement=pending'])
    expect(home.expenses.map((e) => e.reimbursementStatus)).toEqual(['pending'])
    expect(family.expenses.map((e) => e.reimbursementStatus)).toEqual(['done'])
  })

  test('with no network it falls back to that Book’s kept read model, never another Book’s', async () => {
    const queue = queueFor(offline)
    await queue.remember(model([{ ...owed, id: 'family-owed' }]), FAMILY_BOOK)
    await queue.remember(model([{ ...owed, id: 'home-owed' }]), HOME_BUILD)

    const home = await loadPendingReimbursements({ fetchImpl: offline, queue, book: HOME_BUILD })
    setCurrentBook(HOME_BUILD)
    const current = await loadPendingReimbursements({ fetchImpl: offline, queue })

    expect(home.expenses.map((e) => e.id)).toEqual(['home-owed'])
    expect(current.expenses.map((e) => e.id)).toEqual(['home-owed'])
    await expect(loadPendingReimbursements({ fetchImpl: offline, queue, book: 'never-opened' })).rejects.toBeInstanceOf(TypeError)
  })
})

describe('marking a Reimbursement paid back in a Book', () => {
  /** Both Books cached with an Expense still owed. They share an ID here, to prove the Book, not the ID, decides. */
  function cached() {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    for (const book of [FAMILY_BOOK, HOME_BUILD]) {
      client.setQueryData(readModelKey(book), model([owed]))
      client.setQueryData(monthModelKey(book, '2026-10'), model([owed]))
      client.setQueryData(pendingModelKey(book), model([owed]))
    }
    const status = (key: readonly unknown[]) => client.getQueryData<ReadModel>(key)?.expenses[0]?.reimbursementStatus
    const statuses = (book: string) => [status(readModelKey(book)), status(monthModelKey(book, '2026-10')), status(pendingModelKey(book))]
    return { client, statuses }
  }

  test('sends the edit to that Book and shows it done in that Book’s cached data only', async () => {
    const { client, statuses } = cached()
    const calls: string[] = []
    const fetchImpl: typeof fetch = async (url, init) => {
      calls.push(`${init?.method} ${String(url)}`)
      return Response.json({ ...owed, reimbursementStatus: 'done', updatedAt: '2026-10-31T09:15:00+05:30' })
    }

    await markPaidBack(owed, { client, queue: queueFor(fetchImpl), refetch: false, book: HOME_BUILD })

    expect(calls).toEqual([`PUT /api/expenses?book=${HOME_BUILD}`])
    expect(statuses(HOME_BUILD)).toEqual(['done', 'done', 'done'])
    expect(statuses(FAMILY_BOOK)).toEqual(['pending', 'pending', 'pending'])
  })

  test('with no Book named it is the Book open as the Admin taps, with or without signal', async () => {
    const { client, statuses } = cached()
    const queue = queueFor(offline)
    setCurrentBook(HOME_BUILD)

    const marking = markPaidBack(owed, { client, queue, refetch: false })
    setCurrentBook(FAMILY_BOOK)
    await marking

    expect(statuses(HOME_BUILD)).toEqual(['done', 'done', 'done'])
    expect(statuses(FAMILY_BOOK)).toEqual(['pending', 'pending', 'pending'])
    expect((await queue.items()).map((i) => [i.kind, i.book])).toEqual([['update', HOME_BUILD]])
  })
})
