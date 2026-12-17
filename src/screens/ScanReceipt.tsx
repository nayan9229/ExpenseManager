import { ArrowLeft, Camera, Check, CircleAlert, CircleCheck, CloudOff, FileText, ImageIcon, RotateCw, ScanText, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ChangeEvent } from 'react'
import { useBookLook } from '../components/BookLook'
import { Button } from '../components/Button'
import { ExpenseForm, backClass } from '../components/ExpenseForm'
import { Notice, Page, PageHeader, Spinner } from '../components/ui'
import { ApiError, duplicateReceiptOf, type Expense, type Member, type ReadModel } from '../lib/api'
import { RECEIPT_WAITS_FOR_RECONNECT, isGoogleDisconnected } from '../lib/googleConnection'
import { dayLabel, istToday } from '../lib/istDate'
import { ocrFailure, prefillFromOcr, readReceipt, type Highlight } from '../lib/ocr'
import { newDraft, newExpenseId, toCreateInput, visibleCategories, type ExpenseDraft } from '../lib/quickExpense'
import { usePayeeForm } from '../lib/payeeSuggestions'
import { saveExpense } from '../lib/readModel'
import { MAX_BYTES, NOT_A_RECEIPT, ReceiptRejected, receiptKind } from '../lib/receiptFile'
import { readyReceipt, sendReceipt, type AttachedReceipt, type ReadyReceipt } from '../lib/receiptPipeline'
import { currentBook } from '../lib/book'
import type { QueuedReceipt } from '../lib/db'
import { browserIsOffline, isTransient } from '../lib/offlineQueue'
import { formatRupees } from '../lib/rupees'
import { UploadFailed } from '../lib/upload'

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

type Props = {
  member: Member
  model: ReadModel
  onSaved: (expense: Expense) => void
  onCancel: () => void
  /** The Session is gone (401): back to the Gatekeeper. */
  onUnpaired: () => void
}

/**
 * Scan Receipt (user stories 25 to 36): pick a photo or PDF, and the Expense
 * form opens at once while the Receipt is shrunk and uploaded straight to
 * Drive, then read by OCR (ticket 07). The OCR answer refills the form
 * unless the user has started typing; then it is offered instead. If OCR
 * fails, a one-line notice says so and the form stays as it is, with the
 * Receipt still attached. Saving links the Receipt to the Expense.
 */
export function ScanReceipt({ member, model, onSaved, onCancel, onUnpaired }: Props) {
  const [file, setFile] = useState<File | null>(null)
  if (!file) return <ReceiptPicker onPick={setFile} onCancel={onCancel} />
  return <ReceiptExpense file={file} member={member} model={model} onSaved={onSaved} onCancel={onCancel} onUnpaired={onUnpaired} />
}

/** Camera first (it is what a parent wants nine times out of ten), then gallery, then PDF. */
function ReceiptPicker({ onPick, onCancel }: { onPick: (file: File) => void; onCancel: () => void }) {
  const camera = useRef<HTMLInputElement>(null)
  const gallery = useRef<HTMLInputElement>(null)
  const pdf = useRef<HTMLInputElement>(null)
  const { primaryButton } = useBookLook()
  const [error, setError] = useState<string | null>(null)

  function picked(e: ChangeEvent<HTMLInputElement>) {
    const chosen = e.target.files?.[0]
    // Cleared so picking the same file again still fires a change.
    e.target.value = ''
    if (!chosen) return
    if (!receiptKind(chosen)) {
      setError(NOT_A_RECEIPT)
      return
    }
    if (chosen.size > MAX_BYTES) {
      setError('This file is over 20 MB. Please choose a smaller photo or PDF.')
      return
    }
    setError(null)
    onPick(chosen)
  }

  return (
    <Page>
      <PageHeader
        size="form"
        title="Scan Receipt"
        back={
          <Button icon={ArrowLeft} variant="secondary" onClick={onCancel} className={backClass}>
            Back
          </Button>
        }
      />

      {/* accept="image/*" on purpose: listing types makes iOS transcode (research section 2). */}
      <input ref={camera} type="file" accept="image/*" capture="environment" hidden onChange={picked} />
      <input ref={gallery} type="file" accept="image/*" hidden onChange={picked} />
      <input ref={pdf} type="file" accept="application/pdf,.pdf" hidden onChange={picked} />

      <div className="flex flex-col gap-3">
        <button
          type="button"
          onClick={() => camera.current?.click()}
          className={cx('focus-ring press flex min-h-48 flex-col items-start justify-between gap-6 rounded-sheet p-6 text-left shadow-sheet', primaryButton)}
        >
          <Camera aria-hidden="true" className="size-12" strokeWidth={1.75} />
          <span className="font-figures text-[2rem] leading-[1.05] font-semibold">Take a photo</span>
        </button>
        <Button icon={ImageIcon} variant="secondary" onClick={() => gallery.current?.click()} className="w-full justify-start">
          Choose from gallery
        </Button>
        <Button icon={FileText} variant="secondary" onClick={() => pdf.current?.click()} className="w-full justify-start">
          Choose a PDF
        </Button>
      </div>
      {/* Always in the page so screen readers hear it; it takes no room until there is a problem. */}
      <div role="alert">{error && <Notice tone="alert">{error}</Notice>}</div>
    </Page>
  )
}

/** What OCR did for an attached Receipt. */
type Reading =
  | { kind: 'reading' }
  | { kind: 'filled'; unsure: boolean }
  /** Read after the user started typing: offered, not applied. */
  | { kind: 'offered'; draft: ExpenseDraft; highlight: Highlight }
  /** `canRetry`: the failure may pass, so the attached Receipt can be read again. */
  | { kind: 'failed'; notice: string; canRetry: boolean }

type Stage =
  | { kind: 'preparing' }
  | { kind: 'uploading'; fraction: number }
  | { kind: 'attached'; receipt: AttachedReceipt; reading: Reading }
  | { kind: 'failed'; message: string; retryable: boolean }
  /** No signal: the prepared Receipt is kept and saved with the Expense into the Offline Queue. */
  | { kind: 'offline' }
  /** The Google Connection is dead: kept and saved the same way as with no signal. */
  | { kind: 'disconnected' }
  | { kind: 'removed' }

/** The duplicate the server found, and the draft to save if the user adds it anyway. */
type Duplicate = { expense: Expense; draft: ExpenseDraft }

function ReceiptExpense({ file, member, model, onSaved, onCancel, onUnpaired }: Props & { file: File }) {
  const { categories } = model
  const { role } = member
  const [today] = useState(() => istToday())
  const [id] = useState(() => newExpenseId())
  const [initial] = useState(() => newDraft(member, today))
  // The Book the screen opened in: the upload, OCR and the save all act on
  // it, even if another Book is opened while they run.
  const [book] = useState(currentBook)
  // Its kind decides where OCR's merchant goes: the Payee in a Whole Book
  // (shown, with the Payees already used in it), the note in a Monthly Book.
  const { kind, payeeField, payees } = usePayeeForm(model, book)
  // The form owns its draft; OCR remounts it (new key) with a new start.
  const [form, setForm] = useState<{ key: number; initial: ExpenseDraft; highlight?: Highlight }>(() => ({ key: 0, initial }))
  const [stage, setStage] = useState<Stage>({ kind: 'preparing' })
  // True once the user typed or tapped anything: OCR must not overwrite it.
  const edited = useRef(false)
  const [preview, setPreview] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [duplicate, setDuplicate] = useState<Duplicate | null>(null)
  const panel = useRef<HTMLElement>(null)
  const { mark } = useBookLook()
  const ready = useRef<ReadyReceipt | null>(null)
  // Settles with the attached Receipt, or null when this try failed; Save awaits it.
  const pending = useRef<Promise<AttachedReceipt | null> | null>(null)
  const started = useRef(false)
  // True when the upload could not happen for network reasons: Save then
  // keeps the prepared Receipt on the phone and Sync uploads it later.
  const queueable = useRef(false)
  const isPdf = receiptKind(file) === 'pdf'

  // Reads an attached Receipt with OCR: fills the untouched form, or offers
  // the answer once the user has typed; Try again calls it once more.
  const read = useCallback(
    async (receipt: AttachedReceipt) => {
      let reading: Reading
      try {
        const result = await readReceipt(receipt.fileId, fetch, book)
        const { draft, highlight } = prefillFromOcr(result, initial, visibleCategories(categories, role), today, kind)
        if (edited.current) {
          reading = { kind: 'offered', draft, highlight }
        } else {
          setForm((f) => ({ key: f.key + 1, initial: draft, highlight }))
          reading = { kind: 'filled', unsure: Object.keys(highlight).length > 0 }
        }
      } catch (err) {
        reading = { kind: 'failed', ...ocrFailure(err) }
      }
      setStage((s) => (s.kind === 'attached' && s.receipt === receipt ? { ...s, reading } : s))
    },
    [initial, categories, role, today, book, kind],
  )

  /** Try again after a reading that may pass: the same uploaded Receipt, nothing sent twice. */
  function readAgain(receipt: AttachedReceipt) {
    setStage((s) => (s.kind === 'attached' && s.receipt === receipt ? { ...s, reading: { kind: 'reading' } } : s))
    void read(receipt)
  }

  const run = useCallback((): Promise<AttachedReceipt | null> => {
    const attempt = (async () => {
      try {
        if (!ready.current) {
          setStage({ kind: 'preparing' })
          ready.current = await readyReceipt(file)
          if (ready.current.prepared.mimeType === 'image/jpeg') setPreview(URL.createObjectURL(ready.current.prepared.blob))
        }
        queueable.current = false
        if (browserIsOffline()) {
          queueable.current = true
          setStage({ kind: 'offline' })
          return null
        }
        setStage({ kind: 'uploading', fraction: 0 })
        const receipt = await sendReceipt(ready.current, id, initial.expenseDate, {
          onProgress: (fraction) => setStage({ kind: 'uploading', fraction }),
          book,
        })
        setStage({ kind: 'attached', receipt, reading: { kind: 'reading' } })
        // Not awaited: Save needs the Receipt, never the OCR answer.
        void read(receipt)
        return receipt
      } catch (err) {
        queueable.current = ready.current !== null && isTransient(err)
        // Like no signal: the Receipt waits on the phone until the Admin Reconnects.
        if (queueable.current && isGoogleDisconnected(err)) setStage({ kind: 'disconnected' })
        else setStage({ kind: 'failed', message: uploadProblem(err), retryable: !(err instanceof ReceiptRejected) })
        return null
      }
    })()
    pending.current = attempt
    return attempt

  }, [file, id, initial, book, read])

  useEffect(() => {
    // Once per picked file, StrictMode's second effect run included.
    if (started.current) return
    started.current = true
    void run()
  }, [run])

  useEffect(() => () => void (preview && URL.revokeObjectURL(preview)), [preview])

  const showPanel = () => panel.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })

  function applyOffer(offer: { draft: ExpenseDraft; highlight: Highlight }) {
    edited.current = false
    setForm((f) => ({ key: f.key + 1, initial: offer.draft, highlight: offer.highlight }))
    setStage((s) => (s.kind === 'attached' ? { ...s, reading: { kind: 'filled', unsure: Object.keys(offer.highlight).length > 0 } } : s))
  }

  async function submit(draft: ExpenseDraft, force = false) {
    // A late OCR answer must not replace what is being saved.
    edited.current = true
    setBusy(true)
    setError(null)
    setDuplicate(null)
    let receipt: AttachedReceipt | null = null
    // The Receipt could not upload for network reasons: it stays on the
    // phone with the queued Expense and Sync uploads it later (OCR skipped).
    let kept: QueuedReceipt | undefined
    if (stage.kind !== 'removed') {
      receipt = await (pending.current ?? Promise.resolve(null))
      if (!receipt && queueable.current && ready.current) {
        const { prepared, fileHash } = ready.current
        kept = { blob: prepared.blob, mimeType: prepared.mimeType, ext: prepared.ext, fileHash }
      } else if (!receipt) {
        setBusy(false)
        setError('The Receipt has not uploaded. Tap Try again at the top, or Save without it.')
        showPanel()
        return
      }
    }
    try {
      const input = { ...toCreateInput(draft, member.memberId, id), ...(force ? { force: true } : {}) }
      const { expense } = await saveExpense(
        receipt ? { ...input, driveFileId: receipt.fileId, fileHash: receipt.fileHash } : input,
        kept ? { receipt: kept, book } : { book },
      )
      onSaved(expense)
    } catch (err) {
      setBusy(false)
      if (err instanceof ApiError && err.status === 401) {
        onUnpaired()
        return
      }
      const earlier = duplicateReceiptOf(err)
      if (earlier) {
        setDuplicate({ expense: earlier, draft })
        setError('This receipt was already added. See the message at the top.')
        showPanel()
        return
      }
      setError(
        err instanceof ApiError
          ? `Not saved: ${err.message}`
          : 'Not saved: could not reach the server. Check the connection and tap Save again.',
      )
    }
  }

  return (
    <ExpenseForm
      key={form.key}
      heading="Scan Receipt"
      member={member}
      members={model.members}
      categories={model.categories}
      expenses={model.expenses}
      initial={form.initial}
      highlight={form.highlight}
      onEdit={() => (edited.current = true)}
      today={today}
      busy={busy}
      error={error}
      onSubmit={(draft) => void submit(draft)}
      onCancel={onCancel}
      receiptNumberField
      payeeField={payeeField}
      payees={payees}
    >
      <section ref={panel} aria-label="Receipt" aria-live="polite" className="flex scroll-mt-4 flex-col gap-4 rounded-sheet bg-leaf p-5 shadow-sheet">
        {stage.kind !== 'removed' && (
          // A long line (no signal, Google disconnected) runs under the thumbnail, at full width.
          <div className={stage.kind === 'offline' || stage.kind === 'disconnected' ? 'flex flex-col gap-4' : 'flex items-start gap-4'}>
            {preview ? (
              <img src={preview} alt="The Receipt" className="size-22 shrink-0 rounded-control border border-sand bg-wash object-cover" />
            ) : (
              <span className="flex size-22 shrink-0 items-center justify-center rounded-control bg-wash text-ink-soft">
                {isPdf ? <FileText aria-hidden="true" className="size-10" strokeWidth={1.75} /> : <ImageIcon aria-hidden="true" className="size-10" strokeWidth={1.75} />}
              </span>
            )}
            <StageText stage={stage} isPdf={isPdf} />
          </div>
        )}
        {stage.kind === 'uploading' && (
          <div
            role="progressbar"
            aria-label="Upload progress"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(stage.fraction * 100)}
            className="h-3 overflow-hidden rounded-full bg-sand/70"
          >
            <div className={cx('h-full rounded-full transition-[width] motion-reduce:transition-none', mark)} style={{ width: `${Math.round(stage.fraction * 100)}%` }} />
          </div>
        )}
        {stage.kind === 'attached' && (
          <div className="border-t border-sand pt-4">
            <ReadingText reading={stage.reading} onUse={applyOffer} onRetry={() => readAgain(stage.receipt)} />
          </div>
        )}
        {stage.kind === 'failed' && (
          <div className="flex flex-col gap-3 border-t border-sand pt-4">
            <p className="text-lg">{stage.message} What you typed below is kept.</p>
            {queueable.current && <p className="text-lg text-ink-soft">Or tap Save: the Receipt stays on this phone and uploads by itself when the signal is back.</p>}
            {stage.retryable && (
              <Button icon={RotateCw} onClick={() => void run()} className="w-full">
                Try again
              </Button>
            )}
            <Button icon={X} variant="secondary" onClick={() => setStage({ kind: 'removed' })} className="w-full">
              Save without the Receipt
            </Button>
          </div>
        )}
        {stage.kind === 'removed' && <p className="text-xl font-semibold text-ink-deep">No Receipt: this Expense will be saved without one.</p>}
        {duplicate && (
          <Notice
            role="alert"
            tone="alert"
            className={cx('text-xl', stage.kind !== 'removed' && 'border-t border-sand pt-4')}
            action={
              <div className="flex flex-col gap-3">
                <Button icon={Check} onClick={() => void submit(duplicate.draft, true)} disabled={busy} className="w-full">
                  Add anyway
                </Button>
                <Button icon={X} variant="secondary" onClick={onCancel} disabled={busy} className="w-full">
                  Don’t add it
                </Button>
              </div>
            }
          >
            This receipt was already added {onDay(duplicate.expense.expenseDate, today)} for {formatRupees(duplicate.expense.amount)}
          </Notice>
        )}
      </section>
    </ExpenseForm>
  )
}

/** The Receipt's line beside its thumbnail: one icon, the words in the text face. */
const big = 'flex min-w-0 flex-1 items-start gap-3 self-center text-left text-xl leading-snug font-semibold text-ink-deep'
/** A longer line (no signal, Google disconnected): the same, a size down so it does not run down the sheet. */
const long = 'flex min-w-0 flex-1 items-start gap-3 text-left text-lg leading-snug font-medium text-ink-deep'

function StageText({ stage, isPdf }: { stage: Stage; isPdf: boolean }) {
  const { headerText } = useBookLook()
  switch (stage.kind) {
    case 'preparing':
      return (
        <p className={big}>
          <Spinner className="mt-0.5 size-7 text-ink-soft" />
          {isPdf ? 'Getting the PDF ready…' : 'Shrinking the photo…'}
        </p>
      )
    case 'uploading':
      return (
        <p className={big}>
          <Spinner className="mt-0.5 size-7 text-ink-soft" />
          Uploading… {Math.round(stage.fraction * 100)}%
        </p>
      )
    case 'attached':
      return (
        <p className={big}>
          <CircleCheck aria-hidden="true" className={cx('mt-0.5 size-7 shrink-0', headerText)} strokeWidth={2.25} />
          Receipt attached
        </p>
      )
    case 'failed':
      return (
        <p role="alert" className={big + ' text-terracotta-ink'}>
          <CircleAlert aria-hidden="true" className="mt-0.5 size-7 shrink-0" strokeWidth={2.25} />
          The Receipt did not upload
        </p>
      )
    case 'offline':
      return (
        <p className={long}>
          <CloudOff aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-ink-soft" strokeWidth={2.25} />
          No signal. Tap Save: the Receipt stays on this phone and uploads when online.
        </p>
      )
    case 'disconnected':
      return (
        <p className={long}>
          <CloudOff aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-ink-soft" strokeWidth={2.25} />
          {RECEIPT_WAITS_FOR_RECONNECT}
        </p>
      )
    case 'removed':
      return null
  }
}

/** The OCR line under "Receipt attached". */
function ReadingText({
  reading,
  onUse,
  onRetry,
}: {
  reading: Reading
  onUse: (offer: { draft: ExpenseDraft; highlight: Highlight }) => void
  /** Reads the attached Receipt again, after a failure that may pass. */
  onRetry: () => void
}) {
  const line = 'flex items-start gap-3 text-lg leading-snug'
  const icon = 'mt-0.5 size-6 shrink-0 text-ink-soft'
  switch (reading.kind) {
    case 'reading':
      return (
        <p className={line}>
          <Spinner className={icon} />
          Reading the receipt…
        </p>
      )
    case 'filled':
      return (
        <p className={line}>
          <ScanText aria-hidden="true" className={icon} strokeWidth={2.25} />
          {reading.unsure ? 'Filled in from the receipt. Please check the marked parts.' : 'Filled in from the receipt. Check it, then Save.'}
        </p>
      )
    case 'offered':
      return (
        <div className="flex flex-col gap-3">
          <p className={line}>
            <ScanText aria-hidden="true" className={icon} strokeWidth={2.25} />
            The receipt has been read. Filling it in replaces what you typed.
          </p>
          <Button icon={ScanText} variant="secondary" onClick={() => onUse(reading)} className="w-full">
            Fill in from the receipt
          </Button>
        </div>
      )
    case 'failed':
      return (
        <div className="flex flex-col gap-3">
          <p role="status" className={line}>
            <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
            {reading.notice}
          </p>
          {reading.canRetry && (
            <Button icon={RotateCw} variant="secondary" onClick={onRetry} className="w-full">
              Try again
            </Button>
          )}
        </div>
      )
  }
}

/** `today`, `yesterday`, or `on Thu 29 Oct`, for a sentence. */
function onDay(date: string, today: string): string {
  const label = dayLabel(date, today)
  return /^(Today|Yesterday|Tomorrow)$/.test(label) ? label.toLowerCase() : `on ${label}`
}

/** Words for a failed prepare or upload; never the session URL. */
function uploadProblem(err: unknown): string {
  if (err instanceof ReceiptRejected) return err.message
  if (err instanceof ApiError) {
    if (err.status === 401) return 'This phone needs to be paired again.'
    if (err.code === 'SERVER_MISCONFIGURED') return 'The server is not set up for Receipts yet.'
    return err.message
  }
  if (err instanceof UploadFailed) return 'The connection kept dropping.'
  if (err instanceof Error && /https/.test(err.message)) return err.message
  return 'Something went wrong while preparing the file.'
}
