/**
 * Opening the Book the resolver chose: when the app opens, when a Member is
 * picked, and when the switch is tapped; and the device remembering it as
 * that Member's last Book.
 */
import { QueryClient } from '@tanstack/react-query'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import type { Book, Member, ReadModel } from './api'
import { FAMILY_BOOK, currentBook, setCurrentBook } from './book'
import { enterBook, openFor, reopenLastBook } from './bookResolver'
import { ExpenseDb } from './db'
import { lastBookOf, rememberLastBook, rememberMember, type DeviceStore } from './device'
import { OfflineQueue } from './offlineQueue'
import { readModelKey } from './readModel'

const HOME_BUILD = '1HomeBuildFolder_x-9'

const member = (memberId: string, role: Member['role']): Member => ({
  memberId,
  name: memberId,
  role,
  defaultPaymentMethod: 'UPI',
  pinHash: null,
  avatarColor: '#6E7250',
})
const papa = member('papa', 'parent')
const riya = member('riya', 'kid')
const nayan = member('nayan', 'admin')

const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const base = { members: [nayan, papa, riya], recurringRules: [], serverTime: '2026-10-31T12:00:00+05:30', books: [homeBuild], booksSkipped: [] }
const familyModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/family' }
const homeModel: ReadModel = { ...base, expenses: [], categories: [], ledgerUrl: 'https://sheets.example/home-build' }

let dbCount = 0
/** A phone: its device database and settings, and a server that answers Family and Home Build until it goes down. */
function phone() {
  const calls: string[] = []
  let down = false
  const fetchImpl: typeof fetch = async (input, init) => {
    if (down) throw new TypeError('Failed to fetch')
    calls.push(`${init?.method ?? 'GET'} ${String(input)}`)
    const url = new URL(String(input), 'http://x')
    if (url.pathname === '/api/expenses') return Response.json(url.searchParams.get('book') === HOME_BUILD ? homeModel : familyModel)
    throw new Error(`unexpected request to ${String(input)}`)
  }
  const db = new ExpenseDb(`book-resolver-${++dbCount}`, { indexedDB, IDBKeyRange }, `book-resolver-legacy-${dbCount}`)
  const queue = new OfflineQueue({ db, fetchImpl, retryLater: () => {} })
  const map = new Map<string, string>([
    ['fem.bootstrapped', '1'],
    [`fem.bootstrapped:${HOME_BUILD}`, '1'],
  ])
  const store: DeviceStore = { getItem: (key) => map.get(key) ?? null, setItem: (key, value) => void map.set(key, value), removeItem: (key) => void map.delete(key) }
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 } } })
  return { calls, queue, store, client, fetchImpl, deps: { client, queue, fetchImpl, store }, goDown: () => void (down = true) }
}

/** The phone as it is after a day's use: both Books kept, and the app closed. */
async function usedPhone(kept: { family?: ReadModel; home?: ReadModel } = {}) {
  const p = phone()
  await p.queue.remember(kept.family ?? familyModel, FAMILY_BOOK)
  await p.queue.remember(kept.home ?? homeModel, HOME_BUILD)
  return p
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('when the app opens', () => {
  test('a parent who left the phone in Home Build finds it in Home Build, from what the phone kept, with no request', async () => {
    const p = await usedPhone()
    rememberMember('papa', p.store)
    rememberLastBook('papa', HOME_BUILD, p.store)

    await reopenLastBook(p.deps)

    expect(currentBook()).toBe(HOME_BUILD)
    expect(p.client.getQueryData(readModelKey(HOME_BUILD))).toEqual(homeModel)
    expect(p.calls).toEqual([])
  })

  test('a kid remembered on the phone opens in Family when their Role may no longer open their last Book', async () => {
    const p = await usedPhone()
    rememberMember('riya', p.store)
    rememberLastBook('riya', HOME_BUILD, p.store)

    await reopenLastBook(p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('opens Family when the last Book was removed from the list', async () => {
    const p = await usedPhone({ home: { ...homeModel, books: [] } })
    rememberMember('papa', p.store)
    rememberLastBook('papa', HOME_BUILD, p.store)

    await reopenLastBook(p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('opens Family when no Member is remembered (the Member picker), or the Member has no history', async () => {
    const p = await usedPhone()
    rememberLastBook('papa', HOME_BUILD, p.store)

    await reopenLastBook(p.deps)
    expect(currentBook()).toBe(FAMILY_BOOK)

    rememberMember('mummy', p.store)
    await reopenLastBook(p.deps)
    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('opens Family when the phone kept nothing of the last Book', async () => {
    const p = phone()
    await p.queue.remember(familyModel, FAMILY_BOOK)
    rememberMember('papa', p.store)
    rememberLastBook('papa', HOME_BUILD, p.store)

    await reopenLastBook(p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(p.calls).toEqual([])
  })
})

describe('when a Member is picked', () => {
  test('a kid picking their name on a phone a parent left in Home Build lands in Family', async () => {
    const p = await usedPhone()
    p.client.setQueryData(readModelKey(FAMILY_BOOK), familyModel)
    p.client.setQueryData(readModelKey(HOME_BUILD), homeModel)
    setCurrentBook(HOME_BUILD)
    rememberLastBook('riya', HOME_BUILD, p.store) // a stale entry: Home Build was once open to every Role

    await openFor(riya, homeModel, p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(lastBookOf('riya', p.store)).toBe(FAMILY_BOOK)
  })

  test('a parent lands in the Book they used last, which the phone keeps remembering', async () => {
    const p = await usedPhone()
    rememberLastBook('papa', HOME_BUILD, p.store)

    await openFor(papa, familyModel, p.deps)

    expect(currentBook()).toBe(HOME_BUILD)
    expect(lastBookOf('papa', p.store)).toBe(HOME_BUILD)
  })

  test('an Admin with no history lands in Family', async () => {
    const p = await usedPhone()
    setCurrentBook(HOME_BUILD)

    await openFor(nayan, familyModel, p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
  })
})

describe('opening a Book for a Member', () => {
  test('remembers it as their last Book', async () => {
    const p = await usedPhone()

    await enterBook('papa', HOME_BUILD, p.deps)

    expect(currentBook()).toBe(HOME_BUILD)
    expect(lastBookOf('papa', p.store)).toBe(HOME_BUILD)
  })

  test('a Book that cannot be opened is not remembered, and the phone stays where it was', async () => {
    const p = phone()
    p.goDown()

    await expect(enterBook('papa', HOME_BUILD, p.deps)).rejects.toThrow()

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(lastBookOf('papa', p.store)).toBeNull()
  })

  test('Family is opened even when the phone kept nothing of it and is offline: no Member is left in a Book they may not open', async () => {
    const p = phone()
    p.goDown()
    setCurrentBook(HOME_BUILD)

    await enterBook('riya', FAMILY_BOOK, p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
  })

  test('with no Member (the Member picker) nothing is remembered', async () => {
    const p = await usedPhone()
    setCurrentBook(HOME_BUILD)

    await enterBook(null, FAMILY_BOOK, p.deps)

    expect(currentBook()).toBe(FAMILY_BOOK)
    expect(lastBookOf('null', p.store)).toBeNull()
  })
})
