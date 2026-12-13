import { ArrowLeft, CircleAlert, Trash2, X } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { Button } from '../components/Button'
import { ExpenseForm, backClass } from '../components/ExpenseForm'
import { Amount, Notice, Page, PageHeader, useModalFocus } from '../components/ui'
import { ApiError, type Expense, type Member, type ReadModel } from '../lib/api'
import { currentBook } from '../lib/book'
import { canEdit, draftFromExpense, toUpdateInput } from '../lib/editExpense'
import { dayLabel, istToday } from '../lib/istDate'
import { usePayeeForm } from '../lib/payeeSuggestions'
import type { ExpenseDraft } from '../lib/quickExpense'
import { removeExpense, saveEdit } from '../lib/readModel'

type Props = {
  /** The Member acting: their Role filters the Category grid and decides who may edit. */
  member: Member
  model: ReadModel
  /** The Expense as it was when the screen opened. */
  expense: Expense
  onSaved: (expense: Expense) => void
  onDeleted: (expense: Expense) => void
  onCancel: () => void
  /** The Session is gone (401): back to the Gatekeeper. */
  onUnpaired: () => void
}

/** Words for a failed save or delete, shown above Save. */
function failure(err: unknown, verb: 'saved' | 'deleted'): string {
  if (err instanceof ApiError && err.code === 'EXPENSE_NOT_FOUND') return 'This Expense was deleted on another phone. Tap Back.'
  if (err instanceof ApiError) return `Not ${verb}: ${err.message}`
  return `Not ${verb}: could not reach the server. Check the connection and try again.`
}

/**
 * Edit Expense (user stories 53 to 56): the Quick Expense form prefilled
 * from the Expense, with Paid By and Reimbursement, plus Delete behind an
 * explicit Yes / No. An Admin may edit any Expense, everyone else only the
 * ones they logged (ADR-0002: the device enforces it, not the server).
 */
export function EditExpense({ member, model, expense, onSaved, onDeleted, onCancel, onUnpaired }: Props) {
  const [today] = useState(() => istToday())
  // The Book the Expense was opened from: the edit or delete acts there.
  const [book] = useState(currentBook)
  // A Whole Book's Expense shows and sends its Payee, with the Payees already used in it as suggestions; a Monthly Book's never does.
  const { kind, payeeField, payees } = usePayeeForm(model, book)
  const [pending, setPending] = useState<'saved' | 'deleted' | null>(null)
  const busy = pending !== null
  const [confirming, setConfirming] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // Delete, so focus goes back to it when the confirmation closes.
  const deleteButton = useRef<HTMLElement | null>(null)

  async function run<T>(action: () => Promise<T>, verb: 'saved' | 'deleted', done: (value: T) => void) {
    setPending(verb)
    setError(null)
    try {
      done(await action())
    } catch (err) {
      setPending(null)
      setConfirming(false)
      if (err instanceof ApiError && err.status === 401) {
        onUnpaired()
        return
      }
      setError(failure(err, verb))
    }
  }

  if (!canEdit(member, expense)) {
    return (
      <Page>
        <PageHeader
          size="form"
          title="Edit Expense"
          back={
            <Button icon={ArrowLeft} variant="secondary" onClick={onCancel} className={backClass}>
              Back
            </Button>
          }
        />
        <Notice boxed>Only the Member who logged this Expense, or the Admin, can change it.</Notice>
      </Page>
    )
  }

  const footer = (
    <>
      <div ref={(area) => void (deleteButton.current = area?.querySelector('button') ?? null)} className="flex flex-col">
        <Button icon={Trash2} variant="danger-outline" disabled={busy} onClick={() => setConfirming(true)} className="w-full">
          Delete
        </Button>
      </div>
      {confirming && (
        <ConfirmDialog
          busy={busy}
          onClose={() => setConfirming(false)}
          restoreTo={deleteButton}
          title="Delete this expense?"
          what={
            <>
              <span className="min-w-0 text-lg text-ink-soft">
                {expense.category}, {dayLabel(expense.expenseDate, today)}
              </span>
              <Amount value={expense.amount} size="lg" className="shrink-0" />
            </>
          }
        >
          <Button
            icon={Trash2}
            variant="danger"
            disabled={busy}
            busy={pending === 'deleted'}
            className="w-full"
            onClick={() => void run(() => removeExpense(expense.id, { book }), 'deleted', () => onDeleted(expense))}
          >
            {busy ? 'Deleting…' : 'Yes, delete'}
          </Button>
          <Button
            icon={X}
            variant="secondary"
            disabled={busy}
            data-autofocus
            onClick={() => setConfirming(false)}
            className="w-full"
          >
            No, keep it
          </Button>
        </ConfirmDialog>
      )}
    </>
  )

  return (
    <ExpenseForm
      heading="Edit Expense"
      member={member}
      members={model.members}
      categories={model.categories}
      expenses={model.expenses}
      initial={draftFromExpense(expense, kind)}
      today={today}
      excludeId={expense.id}
      editing
      busy={busy}
      busyLabel={pending === 'deleted' ? 'Save' : 'Saving…'}
      error={error}
      onSubmit={(draft: ExpenseDraft) => void run(() => saveEdit(toUpdateInput(draft, expense.id), { base: expense, book }), 'saved', onSaved)}
      onCancel={onCancel}
      footer={footer}
      receiptNumberField
      payeeField={payeeField}
      payees={payees}
    />
  )
}

/**
 * The Delete confirmation: an `alertdialog` over the form. Focus moves in
 * (to "No, keep it", the safe answer), Tab stays inside, Escape answers No
 * (not while deleting), the page behind is inert while it is open, and
 * focus goes back to Delete once it closes (`useModalFocus`). A failed
 * delete closes it and the reason shows above Save.
 */
function ConfirmDialog({
  title,
  what,
  busy,
  onClose,
  restoreTo,
  children,
}: {
  title: string
  what: ReactNode
  busy: boolean
  onClose: () => void
  /** Where focus goes back to once the dialog is gone. */
  restoreTo: RefObject<HTMLElement | null>
  children: ReactNode
}) {
  const box = useRef<HTMLDivElement>(null)

  // Declared before useModalFocus, so the page is live again before focus is put back on it.
  useEffect(() => {
    const root = document.getElementById('root')
    root?.setAttribute('inert', '')
    return () => root?.removeAttribute('inert')
  }, [])
  useModalFocus(
    box,
    () => {
      if (!busy) onClose()
    },
    restoreTo,
  )

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-ink-deep/45 safe-x pt-6 pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:items-center">
      <div
        ref={box}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="confirm-delete"
        tabIndex={-1}
        className="flex w-full max-w-md flex-col gap-5 rounded-sheet bg-leaf p-5 shadow-lift outline-none"
      >
        <div className="flex flex-col gap-2">
          <h2 id="confirm-delete" className="flex items-center gap-2.5 font-figures text-[1.5rem] leading-tight font-semibold text-ink-deep">
            <CircleAlert aria-hidden="true" className="size-7 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
            {title}
          </h2>
          <p className="flex items-baseline justify-between gap-3 border-t border-sand pt-3">{what}</p>
        </div>
        <div className="flex flex-col gap-3">{children}</div>
      </div>
    </div>,
    document.body,
  )
}
