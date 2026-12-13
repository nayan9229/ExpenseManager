/**
 * How the open Book looks (spec: "On the device"): Family exactly as before,
 * any other Book with its own name and its accent on the header name and the
 * primary buttons, so the two are hard to confuse. Terracotta keeps its one
 * meaning (alerts, over Budget) in every Book.
 */
import { describe, expect, test } from 'vitest'
import type { Book } from './api'
import { FAMILY_BOOK } from './book'
import { bookLook, lookClasses } from './bookLook'

const HOME_BUILD = '1HomeBuildFolder_x-9'
const SHOP = 'shop-folder'
const homeBuild: Book = { id: HOME_BUILD, name: 'Home Build', kind: 'whole', accent: 'brass', roles: ['admin', 'parent'] }
const shop: Book = { id: SHOP, name: 'Shop', kind: 'monthly', accent: 'mocha', roles: ['all'] }
const list = { books: [homeBuild, shop] }

describe('the look of the open Book', () => {
  test('Family marks "Family Expenses" in olive and keeps its mocha primary buttons, as before Books', () => {
    const look = bookLook(list, FAMILY_BOOK)

    expect(look).toEqual({ title: null, accent: 'olive' })
    expect(lookClasses(look.accent)).toEqual({ mark: 'bg-olive-sage', headerText: 'text-olive-ink', primaryButton: 'bg-mocha text-warm-white' })
  })

  test('a brass Book shows its own name, with brass on the header name and the primary buttons', () => {
    const look = bookLook(list, HOME_BUILD)

    expect(look).toEqual({ title: 'Home Build', accent: 'brass' })
    expect(lookClasses(look.accent)).toEqual({ mark: 'bg-brass', headerText: 'text-brass-ink', primaryButton: 'bg-brass text-ink-deep' })
  })

  test('a mocha Book shows its own name, with mocha on the header name and the primary buttons', () => {
    const look = bookLook(list, SHOP)

    expect(look).toEqual({ title: 'Shop', accent: 'mocha' })
    expect(lookClasses(look.accent)).toEqual({ mark: 'bg-mocha', headerText: 'text-mocha', primaryButton: 'bg-mocha text-warm-white' })
  })

  test('a rename or a new accent in the Books tab shows at the next read', () => {
    const renamed = { books: [{ ...homeBuild, name: 'New House', accent: 'mocha' as const }] }

    expect(bookLook(renamed, HOME_BUILD)).toEqual({ title: 'New House', accent: 'mocha' })
  })

  test('a Book the list on screen does not name yet still shows a name, in mocha, never as Family', () => {
    expect(bookLook({}, HOME_BUILD)).toEqual({ title: 'this Book', accent: 'mocha' })
  })

  test('no Book uses terracotta, which means alerts and over Budget only', () => {
    for (const accent of ['olive', 'brass', 'mocha'] as const) {
      expect(Object.values(lookClasses(accent)).join(' ')).not.toContain('terracotta')
    }
  })
})
