import { describe, expect, test } from 'vitest'
import type { Category } from './api'
import { parseTranscript } from './voiceParser'

function category(name: string): Category {
  return { name, emoji: '📦', colorHex: '#6E7250', monthlyBudgetLimit: 0, visibleToRoles: ['all'] }
}

/** The fourteen Categories a fresh Whole Book is seeded with (pkg/bootstrap/seeds.go). */
const homeBuild = [
  'Cement & Concrete',
  'Steel',
  'Bricks & Blocks',
  'Sand & Aggregate',
  'Labour',
  'Plumbing',
  'Electrical',
  'Tiles & Flooring',
  'Wood & Carpentry',
  'Paint',
  'Fixtures & Fittings',
  'Architect & Engineer',
  'Approvals & Fees',
  'Other',
].map(category)

describe('voice entry in a Whole Book', () => {
  test('a Category name that is spoken sets the Category', () => {
    expect(parseTranscript('Paid 15000 for cement by UPI', homeBuild, 'whole')).toEqual({
      amount: 15000,
      category: 'Cement & Concrete',
      paymentMethod: 'UPI',
      note: 'cement',
    })
    expect(parseTranscript('8000 labour cash', homeBuild, 'whole')).toEqual({
      amount: 8000,
      category: 'Labour',
      paymentMethod: 'Cash',
      note: 'labour',
    })
  })

  test('a word spoken in the singular sets the Category whose name has it in the plural', () => {
    expect(parseTranscript('4000 for brick', homeBuild, 'whole').category).toBe('Bricks & Blocks')
    expect(parseTranscript('Paid 9000 tile by UPI', homeBuild, 'whole').category).toBe('Tiles & Flooring')
    expect(parseTranscript('2500 bathroom fixture cash', homeBuild, 'whole').category).toBe('Fixtures & Fittings')
  })

  test('no Category name spoken leaves the Category for the Member to tap', () => {
    expect(parseTranscript('Paid 12000 to Ramesh for the gate', homeBuild, 'whole')).toEqual({
      amount: 12000,
      note: 'Ramesh for the gate',
    })
  })

  test('family keywords do not set a Category, even one the Book shares with Family', () => {
    const withFamilyNames = [...homeBuild, category('Petrol & Transport'), category('Household & Help')]
    for (const said of ['500 for diesel', '600 cab', '700 plumber', '900 डीजल']) {
      expect(parseTranscript(said, withFamilyNames, 'whole').category).toBeUndefined()
    }
    expect(parseTranscript('500 transport', withFamilyNames, 'whole').category).toBe('Petrol & Transport')
  })

  test('the same words in a Monthly Book still use the family keywords', () => {
    const shop = [category('Petrol & Transport'), category('Household & Help'), category('Other')]
    expect(parseTranscript('500 for diesel', shop, 'monthly').category).toBe('Petrol & Transport')
    expect(parseTranscript('700 plumber', shop, 'monthly').category).toBe('Household & Help')
  })
})

describe('Payee (ticket 13)', () => {
  test('voice never sets the Payee, even when a name is said', () => {
    const heard = parseTranscript('Paid Sharma Steel 45000 for steel by UPI', homeBuild, 'whole')

    expect(heard).not.toHaveProperty('payee')
    expect(heard).toMatchObject({ amount: 45000, category: 'Steel', paymentMethod: 'UPI' })
  })
})
