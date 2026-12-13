/**
 * Addressing a Book (ADR-0005): every money and Receipt call can name the
 * Book it acts on. Family is "no `book` given", so its requests are exactly
 * what they were before Books; the other suites pin those.
 */
import { afterEach, describe, expect, test } from 'vitest'
import { createExpense, deleteExpense, getReadModel, runBootstrap, updateExpense, type CreateExpenseInput } from './api'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { readReceipt } from './ocr'
import { sendReceipt } from './receiptPipeline'
import { requestUploadSession, uploadReceipt, type PutFile } from './upload'

const HOME_BUILD = '1HomeBuildFolder_x-9'

type Seen = { method: string; url: string; body: string | null }

/** A fake `fetch` that records each request as sent and answers `{}`. */
function recorder() {
  const seen: Seen[] = []
  const fetchImpl: typeof fetch = async (input, init) => {
    seen.push({ method: init?.method ?? 'GET', url: String(input), body: typeof init?.body === 'string' ? init.body : null })
    return Response.json({})
  }
  return { seen, fetchImpl }
}

const input: CreateExpenseInput = {
  id: '6f1c2a52-8a0e-4d7b-9d55-0b9e1c3f7a10',
  expenseDate: '2026-10-30',
  loggedBy: 'ramesh',
  paidBy: 'ramesh',
  amount: 45000,
  category: 'Steel',
  merchantNote: 'TMT bars',
  paymentMethod: 'Bank Transfer',
  reimbursementStatus: 'none',
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('the read model of a Book', () => {
  test('is asked for with the Book’s Drive folder ID, after the window', async () => {
    const { seen, fetchImpl } = recorder()

    await getReadModel(fetchImpl, {}, HOME_BUILD)
    await getReadModel(fetchImpl, { from: '2026-10-01', to: '2026-10-31' }, HOME_BUILD)
    await getReadModel(fetchImpl, { reimbursement: 'pending' }, HOME_BUILD)

    expect(seen.map((s) => s.url)).toEqual([
      `/api/expenses?book=${HOME_BUILD}`,
      `/api/expenses?from=2026-10-01&to=2026-10-31&book=${HOME_BUILD}`,
      `/api/expenses?reimbursement=pending&book=${HOME_BUILD}`,
    ])
  })

  test('Family’s is asked for with no book parameter', async () => {
    const { seen, fetchImpl } = recorder()

    await getReadModel(fetchImpl, {}, FAMILY_BOOK)
    await getReadModel(fetchImpl, { from: '2026-10-01', to: '2026-10-31' }, FAMILY_BOOK)

    expect(seen.map((s) => s.url)).toEqual(['/api/expenses', '/api/expenses?from=2026-10-01&to=2026-10-31'])
  })

  test('with no Book named, the current Book’s is asked for', async () => {
    const { seen, fetchImpl } = recorder()

    await getReadModel(fetchImpl)
    setCurrentBook(HOME_BUILD)
    await getReadModel(fetchImpl)

    expect(seen.map((s) => s.url)).toEqual(['/api/expenses', `/api/expenses?book=${HOME_BUILD}`])
  })
})

describe('Bootstrap of a Book', () => {
  test('names the Book; Family’s names none', async () => {
    const { seen, fetchImpl } = recorder()

    await runBootstrap(fetchImpl, HOME_BUILD)
    await runBootstrap(fetchImpl, FAMILY_BOOK)

    expect(seen).toEqual([
      { method: 'POST', url: `/api/bootstrap?book=${HOME_BUILD}`, body: null },
      { method: 'POST', url: '/api/bootstrap', body: null },
    ])
  })

  test('with no Book named, the current Book is Bootstrapped', async () => {
    const { seen, fetchImpl } = recorder()
    setCurrentBook(HOME_BUILD)

    await runBootstrap(fetchImpl)

    expect(seen.map((s) => s.url)).toEqual([`/api/bootstrap?book=${HOME_BUILD}`])
  })
})

describe('an Expense in a Book', () => {
  test('is created, edited and deleted in that Book: the address names it and the body is unchanged', async () => {
    const { seen, fetchImpl } = recorder()

    await createExpense(input, fetchImpl, HOME_BUILD)
    await updateExpense({ id: input.id, amount: 46000 }, fetchImpl, HOME_BUILD)
    await deleteExpense(input.id, fetchImpl, HOME_BUILD)

    expect(seen).toEqual([
      { method: 'POST', url: `/api/expenses?book=${HOME_BUILD}`, body: JSON.stringify(input) },
      { method: 'PUT', url: `/api/expenses?book=${HOME_BUILD}`, body: JSON.stringify({ id: input.id, amount: 46000 }) },
      { method: 'DELETE', url: `/api/expenses?id=${input.id}&book=${HOME_BUILD}`, body: null },
    ])
  })

  test('in Family is sent as it always was, whichever Book is open', async () => {
    const { seen, fetchImpl } = recorder()
    setCurrentBook(HOME_BUILD)

    await createExpense(input, fetchImpl, FAMILY_BOOK)
    await updateExpense({ id: input.id, amount: 46000 }, fetchImpl, FAMILY_BOOK)
    await deleteExpense(input.id, fetchImpl, FAMILY_BOOK)

    expect(seen).toEqual([
      { method: 'POST', url: '/api/expenses', body: JSON.stringify(input) },
      { method: 'PUT', url: '/api/expenses', body: JSON.stringify({ id: input.id, amount: 46000 }) },
      { method: 'DELETE', url: `/api/expenses?id=${input.id}`, body: null },
    ])
  })

  test('with no Book named, goes to the current Book', async () => {
    const { seen, fetchImpl } = recorder()
    setCurrentBook(HOME_BUILD)

    await createExpense(input, fetchImpl)
    await updateExpense({ id: input.id, amount: 46000 }, fetchImpl)
    await deleteExpense(input.id, fetchImpl)

    expect(seen.map((s) => s.url)).toEqual([`/api/expenses?book=${HOME_BUILD}`, `/api/expenses?book=${HOME_BUILD}`, `/api/expenses?id=${input.id}&book=${HOME_BUILD}`])
  })
})

describe('a Receipt uploaded for a Book', () => {
  const session = { name: `${input.id}.jpg`, mimeType: 'image/jpeg', size: 4, expenseDate: '2026-10-30' }
  const blob = () => new Blob(['jpeg'], { type: 'image/jpeg' })
  /** A fake `upload-url` that opens a session, and a fake Drive that takes the file. */
  function uploadTarget() {
    const seen: Seen[] = []
    const fetchImpl: typeof fetch = async (input, init) => {
      seen.push({ method: init?.method ?? 'GET', url: String(input), body: typeof init?.body === 'string' ? init.body : null })
      return Response.json({ uploadUrl: 'https://upload.test/session-1', folderId: 'm1', folderPath: 'Receipts/2026/10-October', name: session.name })
    }
    const put: PutFile = async () => ({ status: 200, body: JSON.stringify({ id: 'drive-1' }) })
    return { seen, fetchImpl, put }
  }

  test('asks for an upload address in that Book’s Receipt Store; the body is unchanged', async () => {
    const { seen, fetchImpl } = uploadTarget()

    await requestUploadSession(session, fetchImpl, HOME_BUILD)
    await requestUploadSession(session, fetchImpl, FAMILY_BOOK)

    expect(seen).toEqual([
      { method: 'POST', url: `/api/upload-url?book=${HOME_BUILD}`, body: JSON.stringify(session) },
      { method: 'POST', url: '/api/upload-url', body: JSON.stringify(session) },
    ])
  })

  test('the whole upload goes to the Book it was started for, even if another Book is opened before it ends', async () => {
    const { seen, fetchImpl, put } = uploadTarget()
    const first: PutFile = async () => {
      setCurrentBook(FAMILY_BOOK)
      return { status: 503, body: '' }
    }
    let puts = 0
    setCurrentBook(HOME_BUILD)

    await uploadReceipt(
      { blob: blob(), name: session.name, mimeType: 'image/jpeg', expenseDate: '2026-10-30' },
      { fetchImpl, put: (...args) => (puts++ === 0 ? first(...args) : put(...args)), sleep: async () => {} },
    )

    expect(seen.map((s) => s.url)).toEqual([`/api/upload-url?book=${HOME_BUILD}`, `/api/upload-url?book=${HOME_BUILD}`])
  })

  test('a Book named for the upload wins over the current Book', async () => {
    const { seen, fetchImpl, put } = uploadTarget()

    await uploadReceipt({ blob: blob(), name: session.name, mimeType: 'image/jpeg', expenseDate: '2026-10-30' }, { fetchImpl, put, book: HOME_BUILD })

    expect(seen.map((s) => s.url)).toEqual([`/api/upload-url?book=${HOME_BUILD}`])
  })

  test('with no Book named, a Scan uploads into the current Book’s Receipt Store', async () => {
    const { seen, fetchImpl, put } = uploadTarget()
    const ready = { prepared: { blob: blob(), mimeType: 'image/jpeg' as const, ext: 'jpg' as const }, fileHash: 'ab12' }
    setCurrentBook(HOME_BUILD)

    await sendReceipt(ready, input.id, '2026-10-30', { fetchImpl, put })

    expect(seen.map((s) => s.url)).toEqual([`/api/upload-url?book=${HOME_BUILD}`])
  })
})

describe('OCR of a Receipt in a Book', () => {
  test('names the Book, so the Receipt is looked for in its Receipt Store and its Categories are offered', async () => {
    const { seen, fetchImpl } = recorder()

    await readReceipt('drive-1', fetchImpl, HOME_BUILD)
    await readReceipt('drive-1', fetchImpl, FAMILY_BOOK)
    setCurrentBook(HOME_BUILD)
    await readReceipt('drive-1', fetchImpl)

    expect(seen).toEqual([
      { method: 'POST', url: `/api/ocr?book=${HOME_BUILD}`, body: '{"fileId":"drive-1"}' },
      { method: 'POST', url: '/api/ocr', body: '{"fileId":"drive-1"}' },
      { method: 'POST', url: `/api/ocr?book=${HOME_BUILD}`, body: '{"fileId":"drive-1"}' },
    ])
  })
})
