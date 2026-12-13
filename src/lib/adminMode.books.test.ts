import { describe, expect, test } from 'vitest'
import { repairSummary } from './adminMode'

const FAMILY_TABS = ['Expenses', 'Members', 'Categories', 'Recurring_Rules', 'Books']
const tabs = (created: string[] = []) => Object.fromEntries(FAMILY_TABS.map((t) => [t, { created: created.includes(t) }]))
const seeded = (over: Record<string, number> = {}) => ({ ...Object.fromEntries(FAMILY_TABS.map((t) => [t, 0])), ...over })
const found = { receiptsFolder: { id: 'f', created: false }, ledger: { id: 'l', created: false } }

describe('repairSummary with the Books tab', () => {
  test('says the Books tab was added to a Ledger made before Books', () => {
    expect(repairSummary({ ...found, tabs: tabs(['Books']), seeded: seeded() })).toEqual(['Added the Books tab.'])
  })

  test('names the Books tab after the tabs it recreated', () => {
    expect(repairSummary({ ...found, tabs: tabs(['Books', 'Categories']), seeded: seeded({ Categories: 7 }) })).toEqual([
      'Recreated the Categories tab.',
      'Added the Books tab.',
      'Added 7 starter Categories.',
    ])
  })

  test('counts the Books tab when nothing was missing', () => {
    expect(repairSummary({ ...found, tabs: tabs(), seeded: seeded() })).toEqual([
      'Nothing was missing. The Receipts folder, the Ledger and its five tabs are all there.',
    ])
  })

  test('counts the Books tab in a brand new Ledger', () => {
    expect(
      repairSummary({
        receiptsFolder: { id: 'f', created: true },
        ledger: { id: 'l', created: true },
        tabs: tabs(FAMILY_TABS),
        seeded: seeded({ Members: 1, Categories: 8 }),
      }),
    ).toEqual([
      'Recreated the Receipts folder in Drive.',
      'Created a new Ledger with its five tabs.',
      'Added 1 starter Member.',
      'Added 8 starter Categories.',
    ])
  })

  test('says which Books headers were put back', () => {
    expect(
      repairSummary({
        ...found,
        tabs: tabs(),
        seeded: seeded(),
        headersWritten: ['Books', 'Expenses'],
        headersExtended: [{ tab: 'Books', added: ['Accent_Color', 'Visible_To_Roles'] }],
      }),
    ).toEqual([
      'Wrote the headers in row 1 of the Expenses tab.',
      'Wrote the headers in row 1 of the Books tab.',
      'Added the Accent_Color, Visible_To_Roles columns to the Books tab.',
    ])
  })
})
