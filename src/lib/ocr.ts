/**
 * OCR prefill (spec "OCR", pipeline step 7; user stories 29 to 31, 33):
 * once the Receipt is in Drive, `ocr` reads it with Gemini, and the answer
 * becomes the form's starting values. Nothing is ever saved from it: the
 * parent sees and confirms the form. Fields the model was unsure of, or
 * could not fill, are highlighted.
 */
import { ApiError, MAX_RECEIPT_NUMBER, normaliseReceiptNumber, readJson, type BookKind, type Category, type PaymentMethod } from './api'
import { currentBook, withBook, type BookId } from './book'
import { isGoogleDisconnected } from './googleConnection'
import { addDays } from './istDate'
import { MAX_AMOUNT } from './keypad'
import { isTransient } from './offlineQueue'
import { fitPayee, payeeKey } from './payee'
import type { ExpenseDraft } from './quickExpense'

/** What the `ocr` function answers; null where the Receipt did not show it. */
export type OcrResult = {
  merchant: string | null
  expenseDate: string | null
  totalAmount: number | null
  taxAmount: number | null
  currency: string | null
  /** One of the Household's Categories (the Ledger's spelling), or null when none fitted. */
  category: string | null
  paymentMethod: PaymentMethod | null
  /** The number the merchant printed on the Receipt, as text (GLOSSARY: Receipt Number). */
  receiptNumber: string | null
  /** The model's 0..1 estimate per field. */
  confidence: { merchant: number; expenseDate: number; totalAmount: number; category: number; paymentMethod: number; receiptNumber: number }
  /** About five words on what was bought. */
  lineItemSummary: string
  model: string
}

/** Fields of the form to draw the eye to. */
export type Highlight = Partial<Record<keyof ExpenseDraft, boolean>>

/** Under this the model's answer is highlighted (spec "Receipt pipeline", step 7). */
export const LOW_CONFIDENCE = 0.6

/** The note field's limit (ExpenseForm `maxLength`). */
const NOTE_MAX = 500

/**
 * Reads the uploaded Receipt `fileId`, which sits in `book`'s Receipt Store
 * (the current Book's when left out). OCR can take 10 to 30 s.
 */
export async function readReceipt(fileId: string, fetchImpl: typeof fetch = fetch, book: BookId = currentBook()): Promise<OcrResult> {
  const res = await fetchImpl(withBook('/api/ocr', book), {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify({ fileId }),
  })
  return readJson<OcrResult>(res)
}

/** Names that differ only in capitals or spacing are one, as Payees are (payeeKey). */
const sameName = (a: string, b: string) => payeeKey(a) === payeeKey(b)

/**
 * The form's starting values from an OCR answer, over `base` (the blank
 * draft: the Member's Payment Method, today, "own pocket" off). `categories`
 * are the ones this Member can pick. A value that cannot be used (missing,
 * a Category not on the grid, a date after tomorrow, no amount) keeps the
 * base value and is highlighted, like a low-confidence one. The Receipt
 * No. is the exception: left blank when there is none, and highlighted only
 * when the model read one it was unsure of.
 *
 * `kind` is the Book's: in a Whole Book the merchant is who was paid, so
 * it prefills the Payee and the note keeps only what was bought. A
 * Monthly Book (the default) puts the merchant in the note, as always.
 */
export function prefillFromOcr(
  result: OcrResult,
  base: ExpenseDraft,
  categories: Category[],
  today: string,
  kind: BookKind = 'monthly',
): { draft: ExpenseDraft; highlight: Highlight } {
  const draft: ExpenseDraft = { ...base }
  const highlight: Highlight = {}
  const unsure = (score: number) => !(score >= LOW_CONFIDENCE)

  const amount = result.totalAmount === null ? 0 : Math.round(result.totalAmount * 100) / 100
  const usableAmount = amount > 0 && amount <= MAX_AMOUNT
  if (usableAmount) draft.amount = amount
  if (!usableAmount || unsure(result.confidence.totalAmount) || (result.currency !== null && result.currency !== 'INR')) {
    highlight.amount = true
  }

  const match = result.category === null ? undefined : categories.find((c) => sameName(c.name, result.category ?? ''))
  if (match) draft.category = match.name
  if (!match || unsure(result.confidence.category)) highlight.category = true

  if (result.paymentMethod) draft.paymentMethod = result.paymentMethod
  if (!result.paymentMethod || unsure(result.confidence.paymentMethod)) highlight.paymentMethod = true

  const date = result.expenseDate
  const usableDate = date !== null && /^\d{4}-\d{2}-\d{2}$/.test(date) && date <= addDays(today, 1)
  if (usableDate) draft.expenseDate = date
  if (!usableDate || unsure(result.confidence.expenseDate)) highlight.expenseDate = true

  const merchant = result.merchant?.trim() ?? ''
  const items = result.lineItemSummary.trim()
  if (kind === 'whole') {
    const { payee } = fitPayee(merchant)
    if (payee) draft.payee = payee
    if (items) draft.note = items.slice(0, NOTE_MAX)
    if (!payee || unsure(result.confidence.merchant)) highlight.payee = true
  } else {
    const note = [merchant, items].filter(Boolean).join(': ').slice(0, NOTE_MAX)
    if (note) draft.note = note
    if (!merchant || unsure(result.confidence.merchant)) highlight.note = true
  }

  // `?? null`: an answer from a server that predates the Receipt Number.
  const receiptNumber = normaliseReceiptNumber(result.receiptNumber)?.slice(0, MAX_RECEIPT_NUMBER)
  draft.receiptNumber = receiptNumber ?? ''
  // Many Receipts print no number, so a blank one is not a doubt: only a reading the model was unsure of is highlighted.
  if (receiptNumber && unsure(result.confidence.receiptNumber)) highlight.receiptNumber = true

  return { draft, highlight }
}

/** Why OCR failed, in one line, and whether reading the Receipt again may help. */
export type OcrFailure = { notice: string; canRetry: boolean }

/** The line for a failed reading the person can do nothing about but fill in the form. */
const FILL_IN_NOTICE = 'Could not read the receipt. Please fill in the details.'

/**
 * The model's own refusals: a reply that broke the schema or did not
 * finish. Each new reading is a new answer, so reading again may help,
 * though the server says 422 (which the Offline Queue, sending the same
 * Expense again, rightly treats as lasting).
 */
const MODEL_REFUSALS = new Set(['OCR_INVALID', 'OCR_BLOCKED'])

/**
 * What the Scan screen says when OCR failed; the form stays empty and the
 * Receipt stays attached. A busy model, no signal, or any other failure
 * that may pass can be read again. One that cannot (a lasting refusal such
 * as an oversized Receipt, no Gemini key, or a dead Google Connection only
 * the Admin can mend) offers no Try again.
 */
export function ocrFailure(err: unknown): OcrFailure {
  if (err instanceof ApiError && err.code === 'OCR_BUSY') {
    return { notice: 'Receipt reading is busy right now. Tap Try again, or fill in the details.', canRetry: true }
  }
  if (err instanceof ApiError && err.code === 'SERVER_MISCONFIGURED') {
    return { notice: 'Receipt reading is not set up yet. Please fill in the details.', canRetry: false }
  }
  const canRetry = !isGoogleDisconnected(err) && (isTransient(err) || (err instanceof ApiError && MODEL_REFUSALS.has(err.code)))
  return { notice: FILL_IN_NOTICE, canRetry }
}
