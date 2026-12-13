/**
 * Which Books a Member may open, and which Book the device opens for them
 * (spec: "On the device"; ADR-0005: Roles are enforced on the device only).
 */
import { describe, expect, test } from 'vitest'
import { ApiError, type Book, type Member, type ReadModel } from './api'
import { FAMILY_BOOK, type BookId } from './book'
import { afterAdminLock, bookToShow, resolveBook } from './bookResolver'
import { showsBookSwitch, switchableBooks } from './bookSwitch'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const SHOP = 'shop-folder'

const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const shop: Book = { id: SHOP, name: 'Shop', kind: 'monthly', accent: 'mocha', roles: ['all'] }
const list: Pick<ReadModel, 'books'> = { books: [homeBuild, shop] }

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
const household = [nayan, papa, riya]

/** What this phone remembers: the last Book of each Member. */
const lastBooks =
  (entries: Record<string, BookId>) =>
  (memberId: string): BookId | null =>
    entries[memberId] ?? null

describe('the Books the switch lists for a Role', () => {
  test('an Admin and a parent see every Book their Role is named on, Family first, in Books tab order', () => {
    const everyBook = [
      { id: FAMILY_BOOK, name: 'Family' },
      { id: HOME_BUILD, name: 'Home Build' },
      { id: SHOP, name: 'Shop' },
    ]

    expect(switchableBooks(list, 'admin')).toEqual(everyBook)
    expect(switchableBooks(list, 'parent')).toEqual(everyBook)
  })

  test('a kid does not see a Book only Admins and parents may open', () => {
    expect(switchableBooks(list, 'kid')).toEqual([
      { id: FAMILY_BOOK, name: 'Family' },
      { id: SHOP, name: 'Shop' },
    ])
  })

  test('a kid sees no switch when that leaves only Family', () => {
    const onlyHomeBuild = { books: [homeBuild] }

    expect(switchableBooks(onlyHomeBuild, 'kid')).toEqual([{ id: FAMILY_BOOK, name: 'Family' }])
    expect(showsBookSwitch(onlyHomeBuild, 'kid')).toBe(false)
    expect(showsBookSwitch(onlyHomeBuild, 'parent')).toBe(true)
  })

  test('a Book open to one Role is hidden from the others, the Admin included', () => {
    const kidsOnly = { books: [{ ...shop, roles: ['kid'] }] }

    expect(showsBookSwitch(kidsOnly, 'kid')).toBe(true)
    expect(showsBookSwitch(kidsOnly, 'parent')).toBe(false)
    expect(showsBookSwitch(kidsOnly, 'admin')).toBe(false)
  })
})

describe('the Book the device opens for a Member', () => {
  test('is the Book they used last, when it is still listed and their Role may still open it', () => {
    expect(resolveBook(list, papa, lastBooks({ papa: HOME_BUILD }))).toBe(HOME_BUILD)
  })

  test('is Family for a Member with no history on this phone', () => {
    expect(resolveBook(list, papa, lastBooks({}))).toBe(FAMILY_BOOK)
  })

  test('is Family when they used Family last', () => {
    expect(resolveBook(list, papa, lastBooks({ papa: FAMILY_BOOK }))).toBe(FAMILY_BOOK)
  })

  test('is Family when their last Book was removed from the list', () => {
    expect(resolveBook({ books: [shop] }, papa, lastBooks({ papa: HOME_BUILD }))).toBe(FAMILY_BOOK)
  })

  test('is Family when their Role was removed from their last Book', () => {
    const adminOnly = { books: [{ ...homeBuild, roles: ['admin'] }, shop] }

    expect(resolveBook(adminOnly, papa, lastBooks({ papa: HOME_BUILD }))).toBe(FAMILY_BOOK)
  })

  test('is Family when the read model lists no Books at all (kept before the update)', () => {
    expect(resolveBook({}, papa, lastBooks({ papa: HOME_BUILD }))).toBe(FAMILY_BOOK)
  })

  test('is Family when no Member is selected', () => {
    expect(resolveBook(list, null, lastBooks({ papa: HOME_BUILD }))).toBe(FAMILY_BOOK)
  })

  test('is each Member’s own: a parent’s last Book is not a kid’s', () => {
    const remembered = lastBooks({ papa: HOME_BUILD })

    expect(resolveBook(list, riya, remembered)).toBe(FAMILY_BOOK)
    expect(resolveBook(list, papa, remembered)).toBe(HOME_BUILD)
  })

  test('is Family for a kid whose last Book was later closed to kids', () => {
    const openToAll = { books: [{ ...homeBuild, roles: ['all'] }] }
    const remembered = lastBooks({ riya: HOME_BUILD })

    expect(resolveBook(openToAll, riya, remembered)).toBe(HOME_BUILD)
    expect(resolveBook(list, riya, remembered)).toBe(FAMILY_BOOK)
  })
})

describe('the Book that may stay open for the Member on screen', () => {
  test('a kid picking their name on a phone a parent left in Home Build lands in Family', () => {
    expect(bookToShow(list, 'kid', HOME_BUILD)).toBe(FAMILY_BOOK)
  })

  test('a parent stays in Home Build', () => {
    expect(bookToShow(list, 'parent', HOME_BUILD)).toBe(HOME_BUILD)
  })

  test('with no Member selected (the Member picker) the phone goes back to Family', () => {
    expect(bookToShow(list, null, HOME_BUILD)).toBe(FAMILY_BOOK)
    expect(bookToShow(list, null, FAMILY_BOOK)).toBe(FAMILY_BOOK)
  })

  test('Family stays open for every Role', () => {
    expect(bookToShow({}, 'kid', FAMILY_BOOK)).toBe(FAMILY_BOOK)
  })

  test('a Role removed from the open Book in the Books tab moves the Member to Family at the next read', () => {
    const adminOnly = { books: [{ ...homeBuild, roles: ['admin'] }] }

    expect(bookToShow(adminOnly, 'parent', HOME_BUILD)).toBe(FAMILY_BOOK)
    expect(bookToShow(adminOnly, 'admin', HOME_BUILD)).toBe(HOME_BUILD)
  })

  test('a renamed or recoloured Book stays open', () => {
    const renamed = { books: [{ ...homeBuild, name: 'New House', accent: 'mocha' as const }] }

    expect(bookToShow(renamed, 'parent', HOME_BUILD)).toBe(HOME_BUILD)
  })

  test('the open Book removed from the list moves the Member to Family, though the copy on screen still lists it', () => {
    const removed = new ApiError(404, 'UNKNOWN_BOOK', 'This Book is no longer in the list.')

    expect(bookToShow(list, 'parent', HOME_BUILD, removed)).toBe(FAMILY_BOOK)
  })

  test('a read that failed for another reason (no signal) keeps the Book open', () => {
    expect(bookToShow(list, 'parent', HOME_BUILD, new TypeError('Failed to fetch'))).toBe(HOME_BUILD)
    expect(bookToShow(list, 'parent', HOME_BUILD, new ApiError(502, 'BOOK_UNREACHABLE', 'Home Build cannot be reached.'))).toBe(HOME_BUILD)
  })
})

describe('the Admin Mode lock handing the phone back', () => {
  test('hands back to a kid in Family, though the Admin was in Home Build', () => {
    expect(afterAdminLock(household, 'riya', list, lastBooks({ nayan: HOME_BUILD }))).toEqual({ member: riya, book: FAMILY_BOOK })
  })

  test('hands back to a kid in Family even when the phone remembers Home Build for them', () => {
    expect(afterAdminLock(household, 'riya', list, lastBooks({ riya: HOME_BUILD }))).toEqual({ member: riya, book: FAMILY_BOOK })
  })

  test('hands back to a parent in the Book they used last', () => {
    expect(afterAdminLock(household, 'papa', list, lastBooks({ papa: HOME_BUILD }))).toEqual({ member: papa, book: HOME_BUILD })
  })

  test('with nobody to hand back to, opens the Member picker in Family', () => {
    expect(afterAdminLock(household, null, list, lastBooks({ nayan: HOME_BUILD }))).toEqual({ member: null, book: FAMILY_BOOK })
  })
})
