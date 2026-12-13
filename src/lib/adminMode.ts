/**
 * Admin Mode's numbers, computed on the device (spec: "Burn Rate and totals
 * are computed client-side"): from the selected month's Expenses in a
 * Monthly Book, from the whole Ledger in a Whole Book (ADR-0005). Pure
 * functions, so the dashboard only lays them out.
 */
import { isActive, type BookKind, type BootstrapReport, type Category, type Expense, type Member, type RecurringRule } from './api'
import { daysIn, monthLabel, monthOf, type Month } from './month'
import type { ExpenseDraft } from './quickExpense'

/** One bar: spend against a Budget. No Budget (0) means no bar: `fraction` is null. */
export type Bar = {
  spent: number
  budget: number
  /** spent / budget, uncapped (1.2 is 20% over); null when there is no Budget. */
  fraction: number | null
  /** Spend above the Budget: drawn in terracotta. */
  over: boolean
}

export type CategoryBurn = Bar & {
  name: string
  emoji: string
  /** How many Expenses make up `spent`. */
  count: number
}

export type BurnRates = {
  /** Every rupee spent in the month against the sum of the Category Budgets. */
  household: Bar
  /** Ledger order, then any Category an Expense names that the Ledger no longer has. */
  categories: CategoryBurn[]
}

/** Category names compare without case or surrounding spaces, like the server does. */
export const categoryKey = (name: string) => name.trim().toLowerCase()

/** Sums rupee amounts without floating-point dust (0.1 + 0.2 is 0.3). */
function addRupees(a: number, b: number): number {
  return Math.round((a + b) * 100) / 100
}

function bar(spent: number, budget: number): Bar {
  return budget > 0 ? { spent, budget, fraction: spent / budget, over: spent > budget } : { spent, budget: 0, fraction: null, over: false }
}

/** The Burn Rate (GLOSSARY) of each Category and of the Household for these Expenses. */
export function burnRates(categories: Category[], expenses: Expense[]): BurnRates {
  const totals = new Map<string, { name: string; spent: number; count: number }>()
  for (const c of categories) {
    if (!totals.has(categoryKey(c.name))) totals.set(categoryKey(c.name), { name: c.name, spent: 0, count: 0 })
  }
  let householdSpent = 0
  for (const e of expenses) {
    if (!isActive(e)) continue
    const key = categoryKey(e.category)
    const total = totals.get(key) ?? { name: e.category.trim(), spent: 0, count: 0 }
    total.spent = addRupees(total.spent, e.amount)
    total.count += 1
    totals.set(key, total)
    householdSpent = addRupees(householdSpent, e.amount)
  }
  const known = new Map(categories.map((c) => [categoryKey(c.name), c]))
  const rows = [...totals.entries()].map(([key, t]) => {
    const c = known.get(key)
    return { ...bar(t.spent, c?.monthlyBudgetLimit ?? 0), name: t.name, emoji: c?.emoji ?? '📦', count: t.count }
  })
  const householdBudget = categories.reduce((sum, c) => addRupees(sum, c.monthlyBudgetLimit > 0 ? c.monthlyBudgetLimit : 0), 0)
  return { household: bar(householdSpent, householdBudget), categories: rows }
}

/**
 * The Member filter: the Expenses `memberId` paid for (GLOSSARY: Paid By,
 * whose money it was), whoever logged them. Null is the whole Household.
 */
export function paidByMember(expenses: Expense[], memberId: string | null): Expense[] {
  return memberId === null ? expenses : expenses.filter((e) => e.paidBy === memberId)
}

export type BreakdownRow = CategoryBurn & {
  /** Fraction of the month's total spend. */
  share: number
}

/** The Category breakdown: Categories with spend, largest first, with their share of the total. */
export function breakdown(burn: BurnRates): BreakdownRow[] {
  const total = burn.household.spent
  return burn.categories
    .filter((c) => c.count > 0)
    .map((c) => ({ ...c, share: total > 0 ? c.spent / total : 0 }))
    .sort((a, b) => b.spent - a.spent)
}

/** One Member's share of the Reimbursable Queue. */
export type ReimbursementGroup = {
  /** The Paid By Member ID. */
  memberId: string
  /** Their name, or "Unknown" for a Member no longer in the Ledger. */
  name: string
  /** What the Household owes them. */
  total: number
  /** Oldest first: the longest-owed is settled first. */
  expenses: Expense[]
}

/**
 * The Reimbursable Queue (GLOSSARY): active Expenses whose Reimbursement is
 * `pending`, grouped by the Member who paid, in Ledger order (unknown
 * payers last).
 */
export function reimbursableQueue(expenses: Expense[], members: Member[]): ReimbursementGroup[] {
  const groups = new Map<string, ReimbursementGroup>()
  for (const e of expenses) {
    if (!isActive(e) || e.reimbursementStatus !== 'pending') continue
    const group = groups.get(e.paidBy) ?? {
      memberId: e.paidBy,
      name: members.find((m) => m.memberId === e.paidBy)?.name ?? 'Unknown',
      total: 0,
      expenses: [],
    }
    group.total = addRupees(group.total, e.amount)
    group.expenses.push(e)
    groups.set(e.paidBy, group)
  }
  const order = (id: string) => {
    const i = members.findIndex((m) => m.memberId === id)
    return i < 0 ? members.length : i
  }
  for (const g of groups.values()) g.expenses.sort((a, b) => (a.expenseDate === b.expenseDate ? a.createdAt.localeCompare(b.createdAt) : a.expenseDate < b.expenseDate ? -1 : 1))
  return [...groups.values()].sort((a, b) => order(a.memberId) - order(b.memberId))
}

/**
 * Several fetched windows as one list: one copy per ID, the most recently
 * updated copy winning (the month view and the default window overlap).
 */
export function mergeExpenses(...lists: Expense[][]): Expense[] {
  const byId = new Map<string, Expense>()
  for (const e of lists.flat()) {
    const seen = byId.get(e.id)
    if (!seen || e.updatedAt > seen.updatedAt) byId.set(e.id, e)
  }
  return [...byId.values()]
}

/** What one Payee (GLOSSARY) has been paid, from the Expenses given. */
export type PayeeTotal = {
  /** The grouping key: lowercase, surrounding and repeated spaces dropped. */
  key: string
  /** The most recently used spelling, spaces tidied; `NO_PAYEE` for Expenses without one. */
  name: string
  total: number
  /** How many Expenses make up `total`. */
  count: number
  /** Newest first. */
  expenses: Expense[]
}

/** The name Admin Mode gives Expenses without a Payee; their key is ''. */
export const NO_PAYEE = 'No Payee'

/** Spaces around and repeated inside a Payee dropped, as the server stores it. */
const tidyPayee = (payee: string | undefined) => (payee ?? '').trim().split(/\s+/).join(' ')

/** A Payee's grouping key: Payees that differ only in capitals or spacing are one. */
export const payeeKey = (payee: string | undefined) => tidyPayee(payee).toLowerCase()

/** Newest first: the later Expense Date, then the one logged later. */
function newestFirst(a: Expense, b: Expense): number {
  if (a.expenseDate !== b.expenseDate) return a.expenseDate < b.expenseDate ? 1 : -1
  return a.createdAt === b.createdAt ? 0 : a.createdAt < b.createdAt ? 1 : -1
}

/** The Payee totals of Admin Mode in a Whole Book. */
export function payeeTotals(expenses: Expense[]): PayeeTotal[] {
  const groups = new Map<string, Expense[]>()
  for (const e of expenses) {
    if (!isActive(e)) continue
    const key = payeeKey(e.payee)
    groups.set(key, [...(groups.get(key) ?? []), e])
  }
  return [...groups.entries()]
    .map(([key, list]) => {
      const sorted = [...list].sort(newestFirst)
      return {
        key,
        name: key === '' ? NO_PAYEE : tidyPayee(sorted[0]?.payee),
        total: sorted.reduce((sum, e) => addRupees(sum, e.amount), 0),
        count: sorted.length,
        expenses: sorted,
      }
    })
    .sort((a, b) => b.total - a.total || a.name.toLowerCase().localeCompare(b.name.toLowerCase()))
}

/** What Admin Mode's body shows for one Book, month and Member filter. */
export type AdminView = {
  /**
   * The Burn Rate (GLOSSARY), narrowed by the Member filter: the month's
   * spend against monthly Budgets in a Monthly Book; everything ever spent
   * against whole-life Budgets in a Whole Book.
   */
  burn: BurnRates
  /** The month's Expenses, narrowed by the Member filter: the month browsing list. */
  monthExpenses: Expense[]
  /** The "Due this month, not logged" card; null in a Whole Book, which has no such section. */
  due: DueRule[] | null
  /** All-time Payee totals, narrowed by the Member filter; null in a Monthly Book, which has no Payee section. */
  payees: PayeeTotal[] | null
}

/**
 * Admin Mode's numbers for a Book of `kind`. `expenses` is what was read
 * for it: the month's read model in a Monthly Book, the whole Ledger in a
 * Whole Book. `filter` is the Member filter (Paid By; null is everyone).
 * "Due this month" looks at the whole Household, since a Rule is logged by
 * whoever pays it.
 */
export function adminView({
  kind,
  expenses,
  categories,
  recurringRules,
  month,
  filter,
}: {
  kind: BookKind
  expenses: Expense[]
  categories: Category[]
  recurringRules: RecurringRule[]
  month: Month
  filter: string | null
}): AdminView {
  if (kind === 'whole') {
    const all = paidByMember(expenses.filter(isActive), filter)
    return {
      burn: burnRates(categories, all),
      monthExpenses: all.filter((e) => monthOf(e.expenseDate) === month),
      due: null,
      payees: payeeTotals(all),
    }
  }
  const inMonth = expenses.filter((e) => monthOf(e.expenseDate) === month)
  const shown = paidByMember(inMonth, filter)
  return { burn: burnRates(categories, shown), monthExpenses: shown, due: dueNotLogged(recurringRules, inMonth, month), payees: null }
}

/** The words of Admin Mode's panels that depend on the kind of Book. */
export type AdminWords = {
  /** The Burn Rate panel's title. */
  spentTitle: string
  /** The Category breakdown with nothing in it. */
  nothingSpent: string
  /** The month browsing list with nothing in it. */
  noExpensesInMonth: string
  /** While what Admin Mode reads first loads. */
  loading: string
  /** Before the server's message, when that read fails. */
  couldNotLoad: string
}

/**
 * Admin Mode's words for a Book of `kind`, with `who` the Member filter's
 * name (null for everyone). A Monthly Book keeps the words Admin Mode has
 * always had; a Whole Book's panels cover everything spent so far, so none
 * of them says "this month".
 */
export function adminWords(kind: BookKind, who: string | null, month: Month): AdminWords {
  if (kind === 'whole') {
    return {
      spentTitle: who ? `Spent by ${who} so far` : 'Spent so far',
      nothingSpent: who ? `${who} paid for nothing yet.` : 'Nothing spent yet.',
      noExpensesInMonth: `No Expenses in ${monthLabel(month)}.`,
      loading: 'Loading every Expense…',
      couldNotLoad: 'Could not load the Ledger',
    }
  }
  return {
    spentTitle: who ? `Spent by ${who}` : 'Household this month',
    nothingSpent: who ? `${who} paid for nothing this month.` : 'Nothing spent this month yet.',
    noExpensesInMonth: 'No Expenses this month.',
    loading: `Loading ${monthLabel(month)}…`,
    couldNotLoad: `Could not load ${monthLabel(month)}`,
  }
}

/** A Recurring Rule not yet logged in the month, and the day it falls due. */
export type DueRule = {
  rule: RecurringRule
  /** `YYYY-MM-DD`; a due day past the month's end falls on its last day. */
  dueDate: string
}

/**
 * The "Due this month, not logged" card: Recurring Rules not yet logged in
 * `month`, soonest due first. A Rule is logged when an active Expense dated
 * in the month has the Rule's Category and either its note contains the
 * Rule's Title (any case) or its Amount equals the Rule's. Any other spend
 * in the Category (stationery under School & Kids) does not count.
 */
export function dueNotLogged(rules: RecurringRule[], expenses: Expense[], month: Month): DueRule[] {
  const inMonth = expenses.filter((e) => isActive(e) && monthOf(e.expenseDate) === month)
  const lastDay = daysIn(month)
  return rules
    .filter((rule) => !inMonth.some((e) => logs(e, rule)))
    .map((rule) => ({ rule, dueDate: `${month}-${String(Math.min(rule.dueDayOfMonth, lastDay)).padStart(2, '0')}` }))
    .sort((a, b) => (a.dueDate === b.dueDate ? 0 : a.dueDate < b.dueDate ? -1 : 1))
}

/** Whether an Expense is the month's instance of a Recurring Rule. */
function logs(e: Expense, rule: RecurringRule): boolean {
  if (categoryKey(e.category) !== categoryKey(rule.category)) return false
  const title = rule.title.trim().toLowerCase()
  if (title && e.merchantNote.toLowerCase().includes(title)) return true
  return Math.round(e.amount * 100) === Math.round(rule.amount * 100)
}

/**
 * The Quick Expense prefill for one tap on a due Rule: its amount, its
 * Category in the Ledger's spelling (null if the Ledger no longer has it),
 * its title as the note (so the saved Expense counts as logged in
 * dueNotLogged even if the amount is corrected), dated the due day or today
 * if that is still ahead.
 */
export function prefillFromRule(rule: RecurringRule, dueDate: string, categories: Category[], today: string): Partial<ExpenseDraft> {
  return {
    amount: rule.amount,
    category: categories.find((c) => categoryKey(c.name) === categoryKey(rule.category))?.name ?? null,
    note: rule.title,
    expenseDate: dueDate > today ? today : dueDate,
  }
}

const TAB_ORDER = ['Expenses', 'Members', 'Categories', 'Recurring_Rules', 'Books']
/** Tabs a Ledger made before they existed never had: Repair adds them, it does not recreate them. */
const ADDED_LATER = new Set(['Books'])
const COUNT_WORDS: Record<number, string> = { 2: 'two', 3: 'three', 4: 'four', 5: 'five' }
/** "its five tabs", counting the tabs the server says this Ledger has. */
const itsTabs = (report: BootstrapReport) => {
  const word = COUNT_WORDS[Object.keys(report.tabs).length]
  return word ? `its ${word} tabs` : 'its tabs'
}
const ROW_NAMES: Record<string, [string, string]> = {
  Expenses: ['Expense', 'Expenses'],
  Members: ['Member', 'Members'],
  Categories: ['Category', 'Categories'],
  Recurring_Rules: ['Recurring Rule', 'Recurring Rules'],
}
const tabName = (tab: string) => tab.replace(/_/g, ' ')

/** What Repair (Bootstrap again) found missing and put back, one sentence per thing. */
export function repairSummary(report: BootstrapReport): string[] {
  const lines: string[] = []
  if (report.receiptsFolder.created) lines.push('Recreated the Receipts folder in Drive.')
  const tabs = Object.keys(report.tabs).sort((a, b) => TAB_ORDER.indexOf(a) - TAB_ORDER.indexOf(b))
  if (report.ledger.created) {
    lines.push(`Created a new Ledger with ${itsTabs(report)}.`)
  } else {
    for (const tab of tabs) {
      if (report.tabs[tab]?.created) lines.push(`${ADDED_LATER.has(tab) ? 'Added' : 'Recreated'} the ${tabName(tab)} tab.`)
    }
  }
  const seeded = Object.keys(report.seeded).sort((a, b) => TAB_ORDER.indexOf(a) - TAB_ORDER.indexOf(b))
  for (const tab of seeded) {
    const n = report.seeded[tab] ?? 0
    if (n <= 0) continue
    const [one, many] = ROW_NAMES[tab] ?? [`${tabName(tab)} row`, `${tabName(tab)} rows`]
    lines.push(`Added ${n} starter ${n === 1 ? one : many}.`)
  }
  const headed = [...(report.headersWritten ?? [])].sort((a, b) => TAB_ORDER.indexOf(a) - TAB_ORDER.indexOf(b))
  for (const tab of headed) lines.push(`Wrote the headers in row 1 of the ${tabName(tab)} tab.`)
  const extended = [...(report.headersExtended ?? [])].sort((a, b) => TAB_ORDER.indexOf(a.tab) - TAB_ORDER.indexOf(b.tab))
  for (const { tab, added } of extended) {
    lines.push(`Added the ${added.join(', ')} column${added.length === 1 ? '' : 's'} to the ${tabName(tab)} tab.`)
  }
  return lines.length > 0 ? lines : [`Nothing was missing. The Receipts folder, the Ledger and ${itsTabs(report)} are all there.`]
}

/** What Repair found wrong but would not overwrite: the server's sentence for each tab. */
export function repairWarnings(report: BootstrapReport): string[] {
  return (report.headerMismatches ?? []).map((m) => m.message)
}
