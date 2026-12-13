import { describe, expect, test } from 'vitest'
import type { Category, Member } from './api'
import { prefillFromOcr, type OcrResult } from './ocr'
import { newDraft } from './quickExpense'

const today = '2026-12-13'

const ramesh: Member = {
  memberId: 'ramesh',
  name: 'Ramesh',
  role: 'parent',
  defaultPaymentMethod: 'Cash',
  pinHash: null,
  avatarColor: '#6E7250',
}

const category = (name: string): Category => ({ name, emoji: '📦', colorHex: '#6E7250', monthlyBudgetLimit: 0, visibleToRoles: ['all'] })
const homeBuild = ['Cement & Concrete', 'Steel', 'Labour', 'Other'].map(category)

/** A clear steel invoice from a supplier, paid by UPI. */
const steelInvoice: OcrResult = {
  merchant: 'Sharma Steel Traders',
  expenseDate: '2026-12-12',
  totalAmount: 48500,
  taxAmount: 7398.31,
  currency: 'INR',
  category: 'Steel',
  paymentMethod: 'UPI',
  receiptNumber: 'INV-2291',
  confidence: { merchant: 0.94, expenseDate: 0.9, totalAmount: 0.96, category: 0.9, paymentMethod: 0.92, receiptNumber: 0.91 },
  lineItemSummary: 'TMT bars 12mm, binding wire',
  model: 'gemini-3.5-flash-lite',
}

const base = newDraft(ramesh, today)
const prefill = (result: OcrResult) => prefillFromOcr(result, base, homeBuild, today, 'whole')

describe('Scan in a Whole Book', () => {
  test("OCR's merchant reading prefills the Payee instead of the note; the note keeps what was bought", () => {
    const { draft, highlight } = prefill(steelInvoice)

    expect(draft).toEqual({
      ...base,
      amount: 48500,
      category: 'Steel',
      paymentMethod: 'UPI',
      expenseDate: '2026-12-12',
      payee: 'Sharma Steel Traders',
      note: 'TMT bars 12mm, binding wire',
      receiptNumber: 'INV-2291',
    })
    expect(highlight).toEqual({})
  })
})

describe('Scan in a Whole Book: a merchant reading to check', () => {
  test('a merchant the model was unsure of fills the Payee and highlights it, not the note', () => {
    const { draft, highlight } = prefill({ ...steelInvoice, confidence: { ...steelInvoice.confidence, merchant: 0.59 } })

    expect(draft.payee).toBe('Sharma Steel Traders')
    expect(highlight).toEqual({ payee: true })
  })

  test('no merchant read leaves the Payee empty and highlighted; the note is what was bought', () => {
    for (const merchant of [null, '', '   ']) {
      const { draft, highlight } = prefill({ ...steelInvoice, merchant, confidence: { ...steelInvoice.confidence, merchant: 0 } })

      expect(draft.payee).toBeUndefined()
      expect(draft.note).toBe('TMT bars 12mm, binding wire')
      expect(highlight).toEqual({ payee: true })
    }
  })
})

describe('Scan in a Whole Book: the Payee as the Ledger keeps it', () => {
  test('the merchant is trimmed and its inner spaces collapsed', () => {
    expect(prefill({ ...steelInvoice, merchant: '  Sharma   Steel\nTraders ' }).draft.payee).toBe('Sharma Steel Traders')
  })

  test('a merchant longer than 80 characters is cut to the 80 the Ledger takes, counted in characters', () => {
    expect(prefill({ ...steelInvoice, merchant: 'A'.repeat(100) }).draft.payee).toBe('A'.repeat(80))
    // 'श्री ' is five characters, so the 80th is a space: it is not kept.
    expect(prefill({ ...steelInvoice, merchant: 'श्री '.repeat(30) }).draft.payee).toBe('श्री '.repeat(16).trim())
  })
})

describe('Scan in a Monthly Book', () => {
  test('the merchant goes to the note as today, and no Payee is set', () => {
    const { draft, highlight } = prefillFromOcr(steelInvoice, base, homeBuild, today, 'monthly')

    expect(draft.note).toBe('Sharma Steel Traders: TMT bars 12mm, binding wire')
    expect(draft).not.toHaveProperty('payee')
    expect(highlight).toEqual({})
  })
})
