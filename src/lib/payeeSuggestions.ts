/**
 * Payee suggestions (spec "Payee", user story 58): as a Member types a
 * Payee in a Whole Book, the Payees already used in that Book are offered,
 * so one contractor is not spelled five ways. They come only from what the
 * device already holds for the Book, so they work offline and cost no
 * request.
 */
import { useQueryClient, type QueryClient, type QueryKey } from '@tanstack/react-query'
import { useState } from 'react'
import { isActive, normalisePayee, type Expense } from './api'
import { payeeKey } from './adminMode'
import type { BookId } from './book'
import { byNewest } from './quickExpense'
import { allReadModelsKey } from './readModel'

/** One cached query as the query cache lists it: its key and its data. */
export type CachedWindow = readonly [QueryKey, unknown]

/** The most Payees offered at once. */
export const MAX_SUGGESTIONS = 5

/** The Expenses a cached query holds, when it is a read model; none otherwise. */
function expensesIn(data: unknown): Expense[] {
  const expenses = (data as { expenses?: unknown } | null | undefined)?.expenses
  return Array.isArray(expenses) ? (expenses as Expense[]) : []
}

/** Whether a cached query is one of `book`'s read model windows: `['readModel', book, ...]` (readModelKey). */
const ofBook = (key: QueryKey, book: BookId) => key[0] === allReadModelsKey[0] && key[1] === book

/**
 * Every distinct Payee on the active Expenses that `windows` (the query
 * cache's read model windows) hold for `book`, each in its most recently
 * used spelling (spaces collapsed, as the Ledger keeps it), most recently
 * used first. Payees are one when Admin Mode's Payee totals count them as
 * one (`payeeKey`), so a suggestion is always a name the totals show. Every window of the Book counts:
 * its kept read model and any wider one Admin Mode has loaded; an Expense
 * held by several counts once, as its latest copy. Another Book's are
 * never looked at.
 */
export function heldPayees(windows: readonly CachedWindow[], book: BookId): string[] {
  // One copy per Expense: windows loaded at different times may hold an older one.
  const latest = new Map<string, Expense>()
  for (const expense of windows.filter(([key]) => ofBook(key, book)).flatMap(([, data]) => expensesIn(data))) {
    const held = latest.get(expense.id)
    if (!held || held.updatedAt < expense.updatedAt) latest.set(expense.id, expense)
  }
  const expenses = [...latest.values()].filter(isActive).sort(byNewest)
  const seen = new Map<string, string>()
  for (const expense of expenses) {
    const payee = normalisePayee(expense.payee)
    if (!payee) continue
    const key = payeeKey(payee)
    if (!seen.has(key)) seen.set(key, payee)
  }
  return [...seen.values()]
}

/**
 * The `held` Payees (as `heldPayees` gives them) to offer under the Payee
 * field while it holds `typed`: those containing it, ignoring case and
 * spacing, most recently used first, at most MAX_SUGGESTIONS. Nothing
 * before anything is typed. The Payee already in the field, spelled as it
 * is there, is not offered again; another spelling of it is, so the field
 * can take the one already used.
 */
export function suggestPayees(held: readonly string[], typed: string): string[] {
  const wanted = payeeKey(typed)
  if (!wanted) return []
  const inField = normalisePayee(typed)
  return held.filter((payee) => payeeKey(payee).includes(wanted) && normalisePayee(payee) !== inField).slice(0, MAX_SUGGESTIONS)
}

/**
 * The Payees `client`'s query cache holds for `book`: every read model
 * window of it the device already has (the kept read model, which is there
 * offline too, and any wider one Admin Mode loaded). No request is made.
 */
export function payeesHeldFor(client: QueryClient, book: BookId): string[] {
  return heldPayees(client.getQueriesData({ queryKey: allReadModelsKey }), book)
}

/**
 * The Payees to suggest on a form screen of `book`, read once as the
 * screen opens; none when the form shows no Payee field (`wanted` false).
 */
export function useHeldPayees(book: BookId, wanted: boolean): string[] {
  const client = useQueryClient()
  const [held] = useState(() => (wanted ? payeesHeldFor(client, book) : []))
  return held
}

