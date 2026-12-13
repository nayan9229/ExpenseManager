import { describe, expect, test } from 'vitest'
import type { Expense, ReadModel } from './api'
import { FAMILY_BOOK } from './book'
import { heldPayees, suggestPayees } from './payeeSuggestions'

const HOME_BUILD = '1HomeBuildFolderId'

let seq = 0
function expense(over: Partial<Expense>): Expense {
  seq += 1
  return {
    id: `e${seq}`,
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

const model = (expenses: Expense[]): ReadModel => ({ expenses }) as unknown as ReadModel

/** The Book's kept read model, as the query cache holds it. */
const kept = (book: string, expenses: Expense[]) => [['readModel', book], model(expenses)] as const
/** The Book's whole Ledger, as Admin Mode of a Whole Book loads it. */
const whole = (book: string, expenses: Expense[]) => [['readModel', book, 'whole'], model(expenses)] as const

describe('heldPayees: the Payees on the Expenses the device holds for a Book', () => {
  test('Payees that differ only in capitals or spacing are one', () => {
    const windows = [
      kept(HOME_BUILD, [
        expense({ payee: 'Sharma Steel', expenseDate: '2026-12-10' }),
        expense({ payee: 'SHARMA  STEEL', expenseDate: '2026-12-09' }),
        expense({ payee: 'sharma steel', expenseDate: '2026-12-08' }),
      ]),
    ]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Sharma Steel'])
  })

  test('the most recently used Payee comes first: latest day, then latest logged that day', () => {
    const windows = [
      kept(HOME_BUILD, [
        expense({ payee: 'Raju Mistri', expenseDate: '2026-11-20' }),
        expense({ payee: 'Sharma Steel', expenseDate: '2026-12-05', createdAt: '2026-12-05T09:00:00+05:30' }),
        expense({ payee: 'Gupta Cement', expenseDate: '2026-12-05', createdAt: '2026-12-05T18:00:00+05:30' }),
        expense({ payee: 'Raju Mistri', expenseDate: '2026-12-01' }),
      ]),
    ]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Gupta Cement', 'Sharma Steel', 'Raju Mistri'])
  })

  test('a Payee is spelled as it was on its most recent Expense', () => {
    const windows = [
      kept(HOME_BUILD, [
        expense({ payee: 'sharma steel', expenseDate: '2026-11-02' }),
        expense({ payee: 'Sharma Steel Traders', expenseDate: '2026-12-02' }),
        expense({ payee: 'SHARMA STEEL', expenseDate: '2026-12-12' }),
        expense({ payee: 'Sharma Steel', expenseDate: '2026-12-01' }),
      ]),
    ]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['SHARMA STEEL', 'Sharma Steel Traders'])
  })

  test('a Payee typed by hand in the Ledger with extra spaces is offered as the Ledger keeps it, spaces collapsed', () => {
    const windows = [kept(HOME_BUILD, [expense({ payee: 'Raju   Mistri', expenseDate: '2026-12-10' }), expense({ payee: 'raju mistri', expenseDate: '2026-12-01' })])]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Raju Mistri'])
  })

  test('Expenses with no Payee, blank or from an older copy without the field, suggest nothing', () => {
    const { payee: _, ...older } = expense({})
    const windows = [kept(HOME_BUILD, [expense({ payee: '' }), expense({ payee: '   ' }), older as Expense])]

    expect(heldPayees(windows, HOME_BUILD)).toEqual([])
  })

  test("never another Book's Payees, even a Book whose ID starts the same", () => {
    const windows = [
      kept(FAMILY_BOOK, [expense({ payee: 'Apollo Pharmacy', expenseDate: '2026-12-12' })]),
      kept(`${HOME_BUILD}2`, [expense({ payee: 'Shop Supplier', expenseDate: '2026-12-12' })]),
      whole('1OtherWholeBook', [expense({ payee: 'Verma Tiles', expenseDate: '2026-12-12' })]),
      kept(HOME_BUILD, [expense({ payee: 'Sharma Steel', expenseDate: '2026-12-01' })]),
    ]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Sharma Steel'])
  })

  test("every window of the Book counts: the kept read model and the whole Ledger Admin Mode loaded", () => {
    const old = expense({ payee: 'Gupta Cement', expenseDate: '2025-06-01' })
    const recent = expense({ payee: 'Sharma Steel', expenseDate: '2026-12-01' })
    const windows = [kept(HOME_BUILD, [recent]), whole(HOME_BUILD, [recent, old])]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Sharma Steel', 'Gupta Cement'])
  })

  test('a query that holds no Expenses is passed over', () => {
    const windows = [[['readModel', HOME_BUILD, 'other'], undefined] as const, [['readModel', HOME_BUILD, 'x'], { expenses: 'no' }] as const, kept(HOME_BUILD, [expense({ payee: 'Sharma Steel' })])]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Sharma Steel'])
  })

  test('soft-deleted Expenses are left out', () => {
    const windows = [
      kept(HOME_BUILD, [
        expense({ payee: 'Wrong Supplier', status: 'deleted', expenseDate: '2026-12-12' }),
        expense({ payee: 'SHARMA STEEL', status: 'deleted', expenseDate: '2026-12-11' }),
        expense({ payee: 'Sharma Steel', expenseDate: '2026-12-01' }),
      ]),
    ]

    expect(heldPayees(windows, HOME_BUILD)).toEqual(['Sharma Steel'])
  })

  test('an Expense held in two windows counts as its latest copy: an edited Payee replaces the old one', () => {
    const before = expense({ payee: 'Sharma Steels', expenseDate: '2026-12-01', updatedAt: '2026-12-01T10:00:00+05:30' })
    const edited = { ...before, payee: 'Sharma Steel', updatedAt: '2026-12-02T08:00:00+05:30' }
    const deleted = { ...edited, status: 'deleted' as const, updatedAt: '2026-12-03T08:00:00+05:30' }

    // The whole Ledger was loaded before the edit and not reloaded since.
    expect(heldPayees([whole(HOME_BUILD, [before]), kept(HOME_BUILD, [edited])], HOME_BUILD)).toEqual(['Sharma Steel'])
    expect(heldPayees([kept(HOME_BUILD, [edited]), whole(HOME_BUILD, [before])], HOME_BUILD)).toEqual(['Sharma Steel'])
    expect(heldPayees([whole(HOME_BUILD, [before]), kept(HOME_BUILD, [deleted])], HOME_BUILD)).toEqual([])
  })
})

describe('suggestPayees: what is offered under the Payee field as the Member types', () => {
  // Most recently used first, as heldPayees gives them.
  const held = ['Sharma Steel', 'Raju Mistri', 'Gupta Cement Agency', 'Steel Point', 'Sharma Electricals']

  test('Payees containing what was typed, ignoring case and spacing, most recently used first', () => {
    expect(suggestPayees(held, 'steel')).toEqual(['Sharma Steel', 'Steel Point'])
    expect(suggestPayees(held, 'SHARMA')).toEqual(['Sharma Steel', 'Sharma Electricals'])
    expect(suggestPayees(held, '  sharma   st')).toEqual(['Sharma Steel'])
  })

  test('nothing is offered before anything is typed, or when nothing matches', () => {
    expect(suggestPayees(held, '')).toEqual([])
    expect(suggestPayees(held, '   ')).toEqual([])
    expect(suggestPayees(held, 'Verma')).toEqual([])
  })

  test('the Payee already in the field, as spelled there, is not offered again; another spelling of it is', () => {
    expect(suggestPayees(held, 'Sharma Steel')).toEqual([])
    expect(suggestPayees(held, 'sharma steel')).toEqual(['Sharma Steel'])
    expect(suggestPayees(held, 'Sharma Steel ')).toEqual([])
  })

  test('at most five are offered', () => {
    const many = ['A1', 'A2', 'A3', 'A4', 'A5', 'A6', 'A7']

    expect(suggestPayees(many, 'a')).toEqual(['A1', 'A2', 'A3', 'A4', 'A5'])
  })
})

