import { describe, expect, test } from 'vitest'
import { getReadModel, type ReadModel } from './api'
import { booksOf, skippedBookLines } from './bookList'

/** A fake `fetch` answering the `expenses` GET with `body`. */
const serving =
  (body: unknown): typeof fetch =>
  async () =>
    Response.json(body)

/** A read model as a server from before Books sends it, and as a phone kept it before the update. */
const family: ReadModel = { expenses: [], members: [], categories: [], recurringRules: [], ledgerUrl: '', serverTime: '' }

describe('the Books in the read model', () => {
  test('arrive as the server listed them, in Books tab order', async () => {
    const books = [
      { id: 'folder-build', name: 'Home Build', kind: 'whole', accent: 'mocha', roles: ['admin', 'parent'] },
      { id: 'folder-shop', name: 'Shop', kind: 'monthly', accent: 'brass', roles: ['all'] },
    ]
    const booksSkipped = [{ row: 4, reason: 'NO_FOLDER_ID' }]

    const model = await getReadModel(serving({ ...family, books, booksSkipped }))

    expect(booksOf(model)).toEqual(books)
    expect(model.booksSkipped).toEqual(booksSkipped)
  })

  test('a Household with no other Books has none', async () => {
    const model = await getReadModel(serving({ ...family, books: [], booksSkipped: [] }))

    expect(booksOf(model)).toEqual([])
    expect(skippedBookLines(model)).toEqual([])
  })

  test('a server from before Books, or a read model kept on the phone before the update, has none', async () => {
    const model = await getReadModel(serving(family))

    expect(booksOf(model)).toEqual([])
    expect(skippedBookLines(model)).toEqual([])
    expect(booksOf(family)).toEqual([])
    expect(skippedBookLines(family)).toEqual([])
  })

  test('anything that is not a list is no Books', async () => {
    const model = await getReadModel(serving({ ...family, books: 'Home Build', booksSkipped: { row: 2 } }))

    expect(booksOf(model)).toEqual([])
    expect(skippedBookLines(model)).toEqual([])
  })
})

describe('skippedBookLines', () => {
  test('says in plain words which row of Books was skipped and why, in tab order', () => {
    const lines = skippedBookLines({
      booksSkipped: [
        { row: 2, reason: 'NO_NAME' },
        { row: 3, reason: 'NO_FOLDER_ID' },
        { row: 5, reason: 'UNKNOWN_KIND' },
        { row: 6, reason: 'DUPLICATE_FOLDER' },
        { row: 9, reason: 'FAMILY_FOLDER' },
      ],
    })

    expect(lines).toEqual([
      'Row 2 of Books was skipped: no name',
      'Row 3 of Books was skipped: no folder ID',
      'Row 5 of Books was skipped: the kind must be monthly or whole',
      'Row 6 of Books was skipped: an earlier row already uses this folder ID',
      'Row 9 of Books was skipped: this is the Family folder',
    ])
  })

  test('a reason this version does not know is still reported, without one', () => {
    const lines = skippedBookLines({ booksSkipped: [{ row: 4, reason: 'SOMETHING_NEW' as never }] })

    expect(lines).toEqual(['Row 4 of Books was skipped'])
  })
})
