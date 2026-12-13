import { describe, expect, test } from 'vitest'
import type { ReadModel } from './api'
import { FAMILY_BOOK } from './book'
import { bookKind } from './bookList'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const SHOP = 'folder-shop'
const listing: Pick<ReadModel, 'books'> = {
  books: [
    { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] },
    { id: SHOP, name: 'Shop', kind: 'monthly', accent: 'mocha', roles: ['all'] },
  ],
}

describe('the kind of a Book', () => {
  test('Family is a Monthly Book, with or without other Books listed', () => {
    expect(bookKind(listing, FAMILY_BOOK)).toBe('monthly')
    expect(bookKind({}, FAMILY_BOOK)).toBe('monthly')
  })

  test('another Book is the kind its row of the Books tab says', () => {
    expect(bookKind(listing, HOME_BUILD)).toBe('whole')
    expect(bookKind(listing, SHOP)).toBe('monthly')
  })

  test('a Book the list no longer has reads as Monthly, the shape Admin Mode has always had', () => {
    expect(bookKind(listing, 'gone-folder')).toBe('monthly')
    expect(bookKind({}, HOME_BUILD)).toBe('monthly')
  })
})
