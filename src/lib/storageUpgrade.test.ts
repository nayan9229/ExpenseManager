/**
 * The storage upgrade to version 3 (Books; ADR-0005). It runs on real
 * phones holding real unsent Expenses, so every test starts from a database
 * built the way the previous release built it (version 2), with waiting
 * items, a kept read model and the Bootstrapped marker, and checks that
 * all of it is still there, in order, as the Family Book's.
 */
import Dexie from 'dexie'
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { describe, expect, test } from 'vitest'
import type { Expense, ReadModel } from './api'
import { ExpenseDb } from './db'

const deps = { indexedDB, IDBKeyRange }
let n = 0
const names = () => {
  n++
  return { name: `storage-upgrade-test-${n}`, legacy: `storage-upgrade-test-legacy-${n}` }
}

const expense = (id: string, over: Partial<Expense> = {}): Expense => ({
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

const create = (id: string) => ({
  id,
  expenseDate: '2026-10-31',
  loggedBy: 'ramesh',
  paidBy: 'ramesh',
  amount: 450,
  category: 'Medical & Pharmacy',
  merchantNote: 'medicines',
  paymentMethod: 'UPI',
  reimbursementStatus: 'none',
})

const keptModel: ReadModel = {
  expenses: [expense('old-1'), expense('old-2', { amount: 250 })],
  members: [{ memberId: 'ramesh', name: 'Ramesh', role: 'admin', defaultPaymentMethod: 'UPI', pinHash: null, avatarColor: '#7A8B5C' }],
  categories: [{ name: 'Groceries', emoji: '🛒', colorHex: '#7A8B5C', monthlyBudgetLimit: 12000, visibleToRoles: ['all'] }],
  recurringRules: [{ ruleId: 'r1', title: 'Rent', amount: 20000, category: 'Rent', dueDayOfMonth: 5 }],
  ledgerUrl: 'https://docs.google.com/spreadsheets/d/ledger-1',
  serverTime: '2026-10-31T09:00:00+05:30',
}
const KEPT_AT = 1_793_000_000_000

const RECEIPT_BYTES = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 1, 2, 3, 4])

/**
 * What waits on the phone, as the previous release wrote it (no Book
 * anywhere). The second item the Member saved was discarded, so the
 * sequence has a gap, as on a real phone.
 */
const waitingV2 = () => [
  {
    kind: 'create',
    expenseId: 'new-1',
    payload: create('new-1'),
    receipt: { blob: new Blob([RECEIPT_BYTES], { type: 'image/jpeg' }), mimeType: 'image/jpeg', ext: 'jpg', fileHash: 'ab12' },
    uploadedFileId: 'drive-9',
    queuedAt: '2026-10-31T09:15:00+05:30',
    attempts: 2,
    lastError: { status: 0, code: 'NETWORK', message: 'Failed to fetch' },
    state: 'pending',
  },
  { kind: 'create', expenseId: 'discarded', payload: create('discarded'), queuedAt: '2026-10-31T09:16:00+05:30', attempts: 0, lastError: null, state: 'pending' },
  { kind: 'update', expenseId: 'new-1', payload: { id: 'new-1', amount: 500 }, queuedAt: '2026-10-31T09:17:00+05:30', attempts: 0, lastError: null, state: 'pending' },
  {
    kind: 'create',
    expenseId: 'new-2',
    payload: { ...create('new-2'), receiptNumber: '004521/A' },
    queuedAt: '2026-10-31T09:18:00+05:30',
    attempts: 1,
    lastError: { status: 409, code: 'DUPLICATE_RECEIPT', message: 'This receipt was already added', body: { code: 'DUPLICATE_RECEIPT', expense: expense('old-2') } },
    state: 'needs-attention',
  },
  { kind: 'delete', expenseId: 'old-1', payload: { id: 'old-1' }, queuedAt: '2026-10-31T09:19:00+05:30', attempts: 0, lastError: null, state: 'pending' },
]

const settingsV2 = [
  { key: 'fem.bootstrapped', value: '1' },
  { key: 'fem.installHintDismissed', value: '1' },
  { key: 'fem.movedFromLocalStorage', value: '1' },
  { key: 'fem.persistRequested', value: 'granted' },
  { key: 'fem.selectedMemberId', value: 'ramesh' },
  { key: 'fem.speechLanguage', value: 'hi-IN' },
]

/** A phone's database exactly as the previous release (schema version 2) left it. */
async function phoneAtVersion2(name: string) {
  const v2 = new Dexie(name, deps)
  v2.version(1).stores({ queue: '++seq, expenseId, state', cache: 'key', settings: 'key' })
  v2.version(2).stores({ thumbnails: 'fileId, savedAt' })
  for (const item of waitingV2()) await v2.table('queue').add(item)
  await v2.table('queue').where('expenseId').equals('discarded').delete()
  await v2.table('cache').put({ key: 'readModel', model: keptModel, savedAt: KEPT_AT })
  await v2.table('settings').bulkPut(settingsV2)
  await v2.table('thumbnails').put({ fileId: 'drive-file-1', blob: new Blob(['png'], { type: 'image/png' }), receiptType: 'image/jpeg', savedAt: 7 })
  expect(v2.verno).toBe(2)
  v2.close()
}

const bytesOf = async (blob: Blob) => new Uint8Array(await blob.arrayBuffer())

/** The waiting items with their Receipt bytes read out, so two lists can be compared whole. */
async function readable(items: object[]) {
  return Promise.all(
    items.map(async (item) => {
      const receipt = (item as { receipt?: { blob: Blob } }).receipt
      return receipt ? { ...item, receipt: { ...receipt, blob: { type: receipt.blob.type, bytes: await bytesOf(receipt.blob) } } } : item
    }),
  )
}

describe('upgrading a phone from schema version 2', () => {
  test('every waiting item is still there, in the order it was saved, now the Family Book’s, Receipt and all', async () => {
    const { name, legacy } = names()
    await phoneAtVersion2(name)

    const db = new ExpenseDb(name, deps, legacy)
    await db.open()

    expect(db.verno).toBe(3)
    const before = waitingV2().filter((i) => i.expenseId !== 'discarded')
    const expected = [
      { ...before[0], seq: 1, book: 'family' },
      { ...before[1], seq: 3, book: 'family' },
      { ...before[2], seq: 4, book: 'family' },
      { ...before[3], seq: 5, book: 'family' },
    ]
    expect(await readable(await db.queue.orderBy('seq').toArray())).toEqual(await readable(expected))
    expect(await db.queue.where('book').equals('family').count()).toBe(4)
    const first = (await db.queue.get(1)) as { receipt?: { blob: Blob } }
    expect(first.receipt?.blob.type).toBe('image/jpeg')
    expect(await bytesOf(first.receipt!.blob)).toEqual(RECEIPT_BYTES)
    db.close()
  })

  test('the kept read model becomes the Family Book’s, with the time it was loaded', async () => {
    const { name, legacy } = names()
    await phoneAtVersion2(name)

    const db = new ExpenseDb(name, deps, legacy)
    await db.open()

    expect(await db.readModels.toArray()).toEqual([{ book: 'family', model: keptModel, savedAt: KEPT_AT }])
    // The table it was kept in is gone: nothing reads the read model from two places.
    expect([...db.backendDB().objectStoreNames].sort()).toEqual(['queue', 'readModels', 'settings', 'thumbnails'])
    db.close()
  })

  test('the selected Member, the other device settings and the Receipt thumbnails are untouched', async () => {
    const { name, legacy } = names()
    await phoneAtVersion2(name)

    const db = new ExpenseDb(name, deps, legacy)
    await db.open()

    expect(await db.settings.orderBy('key').toArray()).toEqual(settingsV2)
    const thumbnails = await db.thumbnails.toArray()
    expect(thumbnails.map(({ blob: _blob, ...row }) => row)).toEqual([{ fileId: 'drive-file-1', receiptType: 'image/jpeg', savedAt: 7 }])
    expect(await thumbnails[0]!.blob.text()).toBe('png')
    db.close()
  })

  test('the next Expense saved queues after everything that was already waiting', async () => {
    const { name, legacy } = names()
    await phoneAtVersion2(name)
    const db = new ExpenseDb(name, deps, legacy)

    const seq = await db.queue.add({ kind: 'delete', expenseId: 'old-2', book: 'family', payload: { id: 'old-2' }, queuedAt: 'x', attempts: 0, lastError: null, state: 'pending' })

    expect(seq).toBe(6)
    expect((await db.queue.orderBy('seq').toArray()).map((i) => [i.seq, i.expenseId])).toEqual([
      [1, 'new-1'],
      [3, 'new-1'],
      [4, 'new-2'],
      [5, 'old-1'],
      [6, 'old-2'],
    ])
    db.close()
  })

  test('opening the app again after the upgrade changes nothing more', async () => {
    const { name, legacy } = names()
    await phoneAtVersion2(name)
    const first = new ExpenseDb(name, deps, legacy)
    await first.open()
    const queueAfterUpgrade = await readable(await first.queue.orderBy('seq').toArray())
    first.close()

    const again = new ExpenseDb(name, deps, legacy)
    await again.open()

    expect(await readable(await again.queue.orderBy('seq').toArray())).toEqual(queueAfterUpgrade)
    expect(await again.queue.count()).toBe(4)
    expect(await again.readModels.toArray()).toEqual([{ book: 'family', model: keptModel, savedAt: KEPT_AT }])
    expect(await again.settings.orderBy('key').toArray()).toEqual(settingsV2)
    again.close()
  })

  test('a phone that never loaded a read model keeps its waiting items and still has none', async () => {
    const { name, legacy } = names()
    const v2 = new Dexie(name, deps)
    v2.version(1).stores({ queue: '++seq, expenseId, state', cache: 'key', settings: 'key' })
    v2.version(2).stores({ thumbnails: 'fileId, savedAt' })
    await v2.table('queue').add(waitingV2()[4])
    v2.close()

    const db = new ExpenseDb(name, deps, legacy)

    expect((await db.queue.toArray()).map((i) => [i.seq, i.expenseId, i.book])).toEqual([[1, 'old-1', 'family']])
    expect(await db.readModels.count()).toBe(0)
    db.close()
  })
})

describe('upgrading a phone that skipped a release (schema version 1)', () => {
  test('its waiting items and kept read model become the Family Book’s in one step', async () => {
    const { name, legacy } = names()
    const v1 = new Dexie(name, deps)
    v1.version(1).stores({ queue: '++seq, expenseId, state', cache: 'key', settings: 'key' })
    await v1.table('queue').bulkAdd([waitingV2()[2], waitingV2()[4]])
    await v1.table('cache').put({ key: 'readModel', model: keptModel, savedAt: KEPT_AT })
    await v1.table('settings').put({ key: 'fem.bootstrapped', value: '1' })
    v1.close()

    const db = new ExpenseDb(name, deps, legacy)
    await db.open()

    expect(db.verno).toBe(3)
    expect((await db.queue.orderBy('seq').toArray()).map((i) => [i.seq, i.kind, i.expenseId, i.book])).toEqual([
      [1, 'update', 'new-1', 'family'],
      [2, 'delete', 'old-1', 'family'],
    ])
    expect(await db.readModels.get('family')).toEqual({ book: 'family', model: keptModel, savedAt: KEPT_AT })
    expect(await db.settings.get('fem.bootstrapped')).toEqual({ key: 'fem.bootstrapped', value: '1' })
    db.close()
  })
})
