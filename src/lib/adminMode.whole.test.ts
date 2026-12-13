/**
 * Admin Mode by kind of Book (ADR-0005, GLOSSARY: Burn Rate, Budget). A
 * Whole Book shows all-time spend against whole-life Budgets; a Monthly
 * Book shows what it always has.
 */
import { describe, expect, test } from 'vitest'
import type { Category, Expense, RecurringRule } from './api'
import { adminView, adminWords } from './adminMode'

const category = (name: string, monthlyBudgetLimit: number, emoji = '📦'): Category => ({
  name,
  emoji,
  colorHex: '#6E7250',
  monthlyBudgetLimit,
  visibleToRoles: ['all'],
})

let seq = 0
function expense(over: Partial<Expense>): Expense {
  seq += 1
  return {
    id: `w${seq}`,
    createdAt: '2026-10-30T10:00:00+05:30',
    updatedAt: '2026-10-30T10:00:00+05:30',
    expenseDate: '2026-10-30',
    loggedBy: 'ramesh',
    paidBy: 'ramesh',
    amount: 450,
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

const build = [category('Steel', 500000, '🔩'), category('Labour', 300000, '👷'), category('Paint', 0, '🎨')]

/** Home Build's whole Ledger: spend over three months, one Expense deleted. */
const ledger = [
  expense({ id: 'steel-aug', expenseDate: '2026-08-14', category: 'Steel', amount: 250000, paidBy: 'ramesh' }),
  expense({ id: 'steel-oct', expenseDate: '2026-10-02', category: 'Steel', amount: 300000.5, paidBy: 'meena' }),
  expense({ id: 'labour-sep', expenseDate: '2026-09-20', category: 'Labour', amount: 120000, paidBy: 'ramesh' }),
  expense({ id: 'paint-oct', expenseDate: '2026-10-21', category: 'paint ', amount: 18000, paidBy: 'meena' }),
  expense({ id: 'labour-gone', expenseDate: '2026-10-05', category: 'Labour', amount: 99999, status: 'deleted' }),
]

const whole = (over: Partial<Parameters<typeof adminView>[0]> = {}) =>
  adminView({ kind: 'whole', expenses: ledger, categories: build, recurringRules: [], month: '2026-10', filter: null, ...over })

describe('Admin Mode in a Whole Book', () => {
  test('Burn Rate is all-time spend against each Category’s whole-life Budget, whatever month is on screen', () => {
    const view = whole({ month: '2026-08' })
    expect(view.burn.categories.map((c) => [c.name, c.spent, c.budget, c.fraction, c.over, c.count])).toEqual([
      ['Steel', 550000.5, 500000, 1.100001, true, 2],
      ['Labour', 120000, 300000, 0.4, false, 1],
      ['Paint', 18000, 0, null, false, 1],
    ])
  })

  test('the Book’s Budget is the sum of its Categories’ Budgets, against everything ever spent', () => {
    expect(whole().burn.household).toEqual({ spent: 688000.5, budget: 800000, fraction: 688000.5 / 800000, over: false })
  })

  test('a Book whose Budgets are all 0 shows total spent with no fraction', () => {
    const unbudgeted = [category('Steel', 0), category('Labour', 0), category('Paint', 0)]
    const view = whole({ categories: unbudgeted })
    expect(view.burn.household).toEqual({ spent: 688000.5, budget: 0, fraction: null, over: false })
    expect(view.burn.categories.every((c) => c.fraction === null)).toBe(true)
  })

  test('soft-deleted Expenses count nowhere', () => {
    const view = whole({ month: '2026-10' })
    expect(view.burn.categories.find((c) => c.name === 'Labour')).toMatchObject({ spent: 120000, count: 1 })
    expect(view.monthExpenses.map((e) => e.id)).toEqual(['steel-oct', 'paint-oct'])
  })

  test('month browsing lists any month’s Expenses of the Book', () => {
    expect(whole({ month: '2026-08' }).monthExpenses.map((e) => e.id)).toEqual(['steel-aug'])
    expect(whole({ month: '2026-09' }).monthExpenses.map((e) => e.id)).toEqual(['labour-sep'])
    expect(whole({ month: '2026-07' }).monthExpenses).toEqual([])
  })

  test('the Member filter narrows the all-time view and the month alike', () => {
    const view = whole({ filter: 'meena', month: '2026-10' })
    expect(view.burn.household.spent).toBe(318000.5)
    expect(view.burn.categories.map((c) => [c.name, c.spent])).toEqual([
      ['Steel', 300000.5],
      ['Labour', 0],
      ['Paint', 18000],
    ])
    expect(view.monthExpenses.map((e) => e.id)).toEqual(['steel-oct', 'paint-oct'])
    expect(whole({ filter: 'meena', month: '2026-09' }).monthExpenses).toEqual([])
  })

  test('has no "due this month" section, even if the Ledger somehow lists Recurring Rules', () => {
    const rule: RecurringRule = { ruleId: 'r1', title: 'Site guard', amount: 9000, category: 'Labour', dueDayOfMonth: 1 }
    expect(whole({ recurringRules: [rule] }).due).toBeNull()
  })
})

describe('Admin Mode in a Monthly Book', () => {
  const family = [category('Groceries & Vegetables', 10000, '🥬'), category('Medical & Pharmacy', 2000, '💊')]
  const rent: RecurringRule = { ruleId: 'rent', title: 'Rent', amount: 25000, category: 'Groceries & Vegetables', dueDayOfMonth: 5 }
  const october = [
    expense({ id: 'veg', expenseDate: '2026-10-03', category: 'Groceries & Vegetables', amount: 2500, paidBy: 'ramesh' }),
    expense({ id: 'pharmacy', expenseDate: '2026-10-09', category: 'Medical & Pharmacy', amount: 500, paidBy: 'meena' }),
    // The month's read model can hold a day outside the month (the window's edge): it is not that month's.
    expense({ id: 'next', expenseDate: '2026-11-01', category: 'Medical & Pharmacy', amount: 700, paidBy: 'meena' }),
  ]
  const monthly = (over: Partial<Parameters<typeof adminView>[0]> = {}) =>
    adminView({ kind: 'monthly', expenses: october, categories: family, recurringRules: [rent], month: '2026-10', filter: null, ...over })

  test('Burn Rate is the month’s spend against monthly Budgets, as it has always been', () => {
    const view = monthly()
    expect(view.burn.household).toEqual({ spent: 3000, budget: 12000, fraction: 0.25, over: false })
    expect(view.burn.categories.map((c) => [c.name, c.spent, c.fraction])).toEqual([
      ['Groceries & Vegetables', 2500, 0.25],
      ['Medical & Pharmacy', 500, 0.25],
    ])
    expect(view.monthExpenses.map((e) => e.id)).toEqual(['veg', 'pharmacy'])
  })

  test('the Member filter narrows the month; "due this month" still looks at the whole Household', () => {
    const view = monthly({ filter: 'meena' })
    expect(view.burn.household.spent).toBe(500)
    expect(view.monthExpenses.map((e) => e.id)).toEqual(['pharmacy'])
    expect(view.due).toEqual([{ rule: rent, dueDate: '2026-10-05' }])
  })
})

describe('Admin Mode’s words by kind', () => {
  test('a Monthly Book says what Admin Mode has always said', () => {
    expect(adminWords('monthly', null, '2026-10')).toEqual({
      spentTitle: 'Household this month',
      nothingSpent: 'Nothing spent this month yet.',
      noExpensesInMonth: 'No Expenses this month.',
      loading: 'Loading October 2026…',
      couldNotLoad: 'Could not load October 2026',
    })
    expect(adminWords('monthly', 'Meena', '2026-10')).toEqual({
      spentTitle: 'Spent by Meena',
      nothingSpent: 'Meena paid for nothing this month.',
      noExpensesInMonth: 'No Expenses this month.',
      loading: 'Loading October 2026…',
      couldNotLoad: 'Could not load October 2026',
    })
  })

  test('a Whole Book speaks of everything spent so far, never of "this month"', () => {
    expect(adminWords('whole', null, '2026-08')).toEqual({
      spentTitle: 'Spent so far',
      nothingSpent: 'Nothing spent yet.',
      noExpensesInMonth: 'No Expenses in August 2026.',
      loading: 'Loading every Expense…',
      couldNotLoad: 'Could not load the Ledger',
    })
    expect(adminWords('whole', 'Meena', '2026-08')).toEqual({
      spentTitle: 'Spent by Meena so far',
      nothingSpent: 'Meena paid for nothing yet.',
      noExpensesInMonth: 'No Expenses in August 2026.',
      loading: 'Loading every Expense…',
      couldNotLoad: 'Could not load the Ledger',
    })
  })
})
