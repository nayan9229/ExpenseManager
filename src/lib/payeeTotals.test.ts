/**
 * Payee totals in a Whole Book's Admin Mode (spec user stories 63 to 66,
 * GLOSSARY: Payee): what each Payee has been paid so far, largest first.
 */
import { describe, expect, test } from 'vitest'
import type { Category, Expense } from './api'
import { adminView, payeeTotals } from './adminMode'

let seq = 0
function expense(over: Partial<Expense>): Expense {
  seq += 1
  return {
    id: `p${seq}`,
    createdAt: '2026-10-30T10:00:00+05:30',
    updatedAt: '2026-10-30T10:00:00+05:30',
    expenseDate: '2026-10-30',
    loggedBy: 'ramesh',
    paidBy: 'ramesh',
    amount: 1000,
    currency: 'INR',
    category: 'Steel',
    merchantNote: '',
    paymentMethod: 'UPI',
    driveFileId: '',
    driveViewUrl: '',
    fileHash: '',
    reimbursementStatus: 'none',
    status: 'active',
    ...over,
  }
}

describe('Payee totals', () => {
  test('Payees that differ only in capitals or spacing are one Payee', () => {
    const totals = payeeTotals([
      expense({ id: 'a', payee: 'Sharma Steel', amount: 50000 }),
      expense({ id: 'b', payee: '  sharma   STEEL ', amount: 25000 }),
      expense({ id: 'c', payee: 'SHARMA\tsteel', amount: 10000 }),
    ])
    expect(totals.map((t) => [t.total, t.count])).toEqual([[85000, 3]])
  })

  test('a Payee shows its most recently used spelling, spaces tidied', () => {
    const totals = payeeTotals([
      expense({ payee: 'sharma steel', expenseDate: '2026-09-01' }),
      expense({ payee: '  Sharma   Steels ', expenseDate: '2026-08-01' }),
      expense({ payee: 'Sharma  STEEL ', expenseDate: '2026-10-12' }),
      expense({ payee: 'SHARMA STEEL', expenseDate: '2026-10-03' }),
    ])
    expect(totals.map((t) => t.name).sort()).toEqual(['Sharma STEEL', 'Sharma Steels'])
  })

  test('of two Expenses on the same day, the one logged later sets the spelling', () => {
    const totals = payeeTotals([
      expense({ payee: 'Raju', expenseDate: '2026-10-12', createdAt: '2026-10-12T18:00:00+05:30' }),
      expense({ payee: 'raju', expenseDate: '2026-10-12', createdAt: '2026-10-12T09:00:00+05:30' }),
    ])
    expect(totals.map((t) => t.name)).toEqual(['Raju'])
  })

  test('Expenses without a Payee, blank or never given, are grouped under "No Payee"', () => {
    const older = expense({ amount: 700 })
    delete older.payee // a copy kept from before release 2 has no field at all
    const totals = payeeTotals([older, expense({ payee: '', amount: 300 }), expense({ payee: '   ', amount: 1500 })])
    expect(totals.map((t) => [t.key, t.name, t.total, t.count])).toEqual([['', 'No Payee', 2500, 3]])
  })

  test('largest first, "No Payee" placed by its amount like any other', () => {
    const totals = payeeTotals([
      expense({ payee: 'Raju', amount: 9000 }),
      expense({ payee: 'Sharma Steel', amount: 250000 }),
      expense({ amount: 12000 }),
      expense({ payee: 'raju', amount: 4000.5 }),
      expense({ payee: 'Om Tiles', amount: 2000 }),
    ])
    expect(totals.map((t) => [t.name, t.total])).toEqual([
      ['Sharma Steel', 250000],
      ['Raju', 13000.5],
      ['No Payee', 12000],
      ['Om Tiles', 2000],
    ])
  })

  test('soft-deleted Expenses count nowhere, nor do they set the spelling', () => {
    const totals = payeeTotals([
      expense({ payee: 'Raju', amount: 9000, expenseDate: '2026-10-01' }),
      expense({ payee: 'RAJU', amount: 50000, expenseDate: '2026-10-20', status: 'deleted' }),
      expense({ payee: 'Gone Traders', amount: 7000, status: 'deleted' }),
    ])
    expect(totals.map((t) => [t.name, t.total, t.count, t.expenses.length])).toEqual([['Raju', 9000, 1, 1]])
  })

  test('a Payee lists its Expenses newest first', () => {
    const totals = payeeTotals([
      expense({ id: 'aug', payee: 'Raju', expenseDate: '2026-08-14' }),
      expense({ id: 'oct-morning', payee: 'raju', expenseDate: '2026-10-02', createdAt: '2026-10-02T09:00:00+05:30' }),
      expense({ id: 'sep', payee: 'Raju ', expenseDate: '2026-09-20' }),
      expense({ id: 'oct-evening', payee: 'Raju', expenseDate: '2026-10-02', createdAt: '2026-10-02T19:00:00+05:30' }),
    ])
    expect(totals[0]?.expenses.map((e) => e.id)).toEqual(['oct-evening', 'oct-morning', 'sep', 'aug'])
  })
})

describe('the Payee section of Admin Mode', () => {
  const build: Category[] = [
    { name: 'Steel', emoji: '🔩', colorHex: '#6E7250', monthlyBudgetLimit: 500000, visibleToRoles: ['all'] },
    { name: 'Labour', emoji: '👷', colorHex: '#6E7250', monthlyBudgetLimit: 300000, visibleToRoles: ['all'] },
  ]
  /** Home Build's whole Ledger, over three months, one Expense deleted. */
  const ledger = [
    expense({ id: 'steel-aug', expenseDate: '2026-08-14', payee: 'Sharma Steel', amount: 250000.25, paidBy: 'ramesh' }),
    expense({ id: 'steel-oct', expenseDate: '2026-10-02', payee: 'sharma  steel', amount: 300000.5, paidBy: 'meena' }),
    expense({ id: 'labour-sep', expenseDate: '2026-09-20', category: 'Labour', payee: 'Raju', amount: 120000.1, paidBy: 'ramesh' }),
    expense({ id: 'cash-oct', expenseDate: '2026-10-21', category: 'Labour', amount: 18000.2, paidBy: 'meena' }),
    expense({ id: 'raju-gone', expenseDate: '2026-10-05', category: 'Labour', payee: 'Raju', amount: 99999, status: 'deleted' }),
  ]
  const view = (over: Partial<Parameters<typeof adminView>[0]> = {}) =>
    adminView({ kind: 'whole', expenses: ledger, categories: build, recurringRules: [], month: '2026-10', filter: null, ...over })
  const sum = (totals: { total: number }[]) => Math.round(totals.reduce((s, t) => s + t.total * 100, 0)) / 100

  test('in a Whole Book, totals are all-time whatever month is on screen', () => {
    for (const month of ['2026-08', '2026-10', '2027-01']) {
      expect(view({ month }).payees?.map((t) => [t.name, t.total])).toEqual([
        ['sharma steel', 550000.75],
        ['Raju', 120000.1],
        ['No Payee', 18000.2],
      ])
    }
  })

  test('the Payee totals add up to the Book’s total spent', () => {
    const v = view()
    expect(sum(v.payees ?? [])).toBe(688001.05)
    expect(v.burn.household.spent).toBe(688001.05)
  })

  test('the Member filter narrows the Payee totals, which still add up to what that Member paid', () => {
    const v = view({ filter: 'meena' })
    expect(v.payees?.map((t) => [t.name, t.total, t.expenses.map((e) => e.id)])).toEqual([
      ['sharma steel', 300000.5, ['steel-oct']],
      ['No Payee', 18000.2, ['cash-oct']],
    ])
    expect(sum(v.payees ?? [])).toBe(318000.7)
    expect(v.burn.household.spent).toBe(318000.7)
    expect(view({ filter: 'nobody' }).payees).toEqual([])
  })

  test('a Monthly Book, Family included, has no Payee section', () => {
    expect(view({ kind: 'monthly' }).payees).toBeNull()
  })
})
