/**
 * Receipt addresses for a Book (ADR-0005): a Receipt is fetched through the
 * Book whose Receipt Store holds it. Thumbnails stay one shared cache: a
 * Drive file ID is unique across Books.
 */
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { getThumbnail, loadReceiptView, receiptUrl } from './receipts'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3])
const JPEG = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 9, 9, 9])

/** A fake `receipt` function: a thumbnail for `thumb=1`, the photo otherwise; records every address asked. */
function fakeReceiptApi() {
  const requests: string[] = []
  const fetchImpl: typeof fetch = async (input) => {
    const url = String(input)
    requests.push(url)
    if (url.includes('thumb=1')) return new Response(PNG.slice(), { status: 200, headers: { 'Content-Type': 'image/png', 'X-Receipt-Type': 'image/jpeg' } })
    return new Response(JPEG.slice(), { status: 200, headers: { 'Content-Type': 'image/jpeg' } })
  }
  return { fetchImpl, requests }
}

let n = 0
const dbs: ExpenseDb[] = []
function freshDb() {
  const db = new ExpenseDb(`receipts-book-test-${++n}`, { indexedDB, IDBKeyRange }, `receipts-book-test-legacy-${n}`)
  dbs.push(db)
  return db
}
afterEach(async () => {
  setCurrentBook(FAMILY_BOOK)
  for (const db of dbs.splice(0)) await db.delete()
})

describe('a Receipt address', () => {
  test('for Family is what it always was', () => {
    expect(receiptUrl('drive-file-1', { book: FAMILY_BOOK })).toBe('/api/receipt?id=drive-file-1')
    expect(receiptUrl('drive-file-1', { thumb: true, book: FAMILY_BOOK })).toBe('/api/receipt?id=drive-file-1&thumb=1')
  })

  test('for any other Book names it at the end', () => {
    expect(receiptUrl('drive-file-1', { book: HOME_BUILD })).toBe(`/api/receipt?id=drive-file-1&book=${HOME_BUILD}`)
    expect(receiptUrl('drive-file-1', { thumb: true, book: HOME_BUILD })).toBe(`/api/receipt?id=drive-file-1&thumb=1&book=${HOME_BUILD}`)
  })

  test('with no Book named is the current Book’s', () => {
    expect(receiptUrl('drive-file-1', { thumb: true })).toBe('/api/receipt?id=drive-file-1&thumb=1')
    setCurrentBook(HOME_BUILD)
    expect(receiptUrl('drive-file-1', { thumb: true })).toBe(`/api/receipt?id=drive-file-1&thumb=1&book=${HOME_BUILD}`)
  })
})

describe('viewing a Receipt of a Book', () => {
  test('the thumbnail and the photo are both fetched through that Book', async () => {
    const api = fakeReceiptApi()

    const view = await loadReceiptView('drive-file-1', 'https://drive.example/view', { db: freshDb(), fetchImpl: api.fetchImpl, book: HOME_BUILD })

    expect(view.kind).toBe('image')
    expect(api.requests).toEqual([`/api/receipt?id=drive-file-1&thumb=1&book=${HOME_BUILD}`, `/api/receipt?id=drive-file-1&book=${HOME_BUILD}`])
  })

  test('with no Book named they are fetched through the current Book', async () => {
    const api = fakeReceiptApi()
    setCurrentBook(HOME_BUILD)

    await loadReceiptView('drive-file-1', 'https://drive.example/view', { db: freshDb(), fetchImpl: api.fetchImpl })

    expect(api.requests).toEqual([`/api/receipt?id=drive-file-1&thumb=1&book=${HOME_BUILD}`, `/api/receipt?id=drive-file-1&book=${HOME_BUILD}`])
  })

  test('thumbnails are one cache for every Book: one kept in a Book is served without the network in any other', async () => {
    const db = freshDb()
    const api = fakeReceiptApi()

    await getThumbnail('drive-file-1', { db, fetchImpl: api.fetchImpl, book: HOME_BUILD })
    const again = await getThumbnail('drive-file-1', { db, fetchImpl: api.fetchImpl, book: FAMILY_BOOK })

    expect(api.requests).toEqual([`/api/receipt?id=drive-file-1&thumb=1&book=${HOME_BUILD}`])
    expect(again?.fileId).toBe('drive-file-1')
    expect(await db.thumbnails.count()).toBe(1)
  })
})
