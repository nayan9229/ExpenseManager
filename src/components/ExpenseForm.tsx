import { ArrowLeft, Check, CircleAlert, Delete, ScanEye, Wallet } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { MAX_RECEIPT_NUMBER, PAYMENT_METHODS, type Category, type Expense, type Member, type ReimbursementStatus } from '../lib/api'
import { addDays, dayLabel } from '../lib/istDate'
import { pressKey, type Digit, type KeypadKey } from '../lib/keypad'
import { suggestPayees } from '../lib/payeeSuggestions'
import { draftProblem, findDuplicate, visibleCategories, type ExpenseDraft } from '../lib/quickExpense'
import { formatRupees } from '../lib/rupees'
import { Button } from './Button'
import { Amount, Chip, Label, Notice, Page, PageHeader, Row, Rows, Sheet, Tag, inputClass } from './ui'

const DIGITS: Digit[] = [1, 2, 3, 4, 5, 6, 7, 8, 9]
const ADDS = [50, 100, 500] as const
const REIMBURSEMENTS: { value: ReimbursementStatus; label: string }[] = [
  { value: 'none', label: 'Not owed' },
  { value: 'pending', label: 'To be paid back' },
  { value: 'done', label: 'Paid back' },
]

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

export type ExpenseFormProps = {
  /** Screen title, e.g. "Quick Expense" or "Edit Expense". */
  heading: string
  /** The Member logging it: their Role filters the Category grid. */
  member: Member
  members: Member[]
  categories: Category[]
  /** The loaded window, for the soft duplicate warning. */
  expenses: Expense[]
  /** Starting values: `newDraft(...)`, an existing Expense, OCR or voice output. */
  initial: ExpenseDraft
  /** Today in IST (`istToday()`), passed in so the screen and the rules agree. */
  today: string
  /** The Expense being edited, so it is not its own duplicate. */
  excludeId?: string
  submitLabel?: string
  /** True while the save is in flight: controls stay visible, Save is disabled. */
  busy?: boolean
  /** Why the last save failed, shown above Save. */
  error?: string | null
  onSubmit: (draft: ExpenseDraft) => void
  onCancel: () => void
  /** Rendered between the title and the amount (ticket 06 puts the Receipt here). */
  children?: ReactNode
  /**
   * Editing an existing Expense: a Paid By Member picker and a three-way
   * Reimbursement control replace the "I paid from my own pocket" toggle.
   */
  editing?: boolean
  /** Rendered below Save (the edit screen's Delete and its confirm step). */
  footer?: ReactNode
  /** Save's label while busy (the edit screen is busy deleting too). */
  busyLabel?: string
  /**
   * Fields to draw the eye to (OCR was unsure, ticket 07). A field stops
   * being highlighted once the user changes it.
   */
  highlight?: Partial<Record<keyof ExpenseDraft, boolean>>
  /** Called on every change the user makes, so a screen knows the draft is theirs now. */
  onEdit?: () => void
  /**
   * Shows the "Receipt No." field (the Scan form and the Edit screen; never
   * Quick Expense, whose Expenses have no Receipt).
   */
  receiptNumberField?: boolean
  /**
   * Shows the "Payee" field (GLOSSARY: Payee): true in a Whole Book on
   * Quick Expense, Scan and Edit; never in a Monthly Book. The screen
   * decides with `bookKind(model, book) === 'whole'`.
   */
  payeeField?: boolean
  /**
   * The Payees already used in the Book, most recently used first
   * (`usePayeeForm`): the ones matching what is typed are offered under
   * the Payee field.
   */
  payees?: readonly string[]
}

/** "Please check" beside a highlighted field's title: brass, like the outline round the field. */
function CheckThis() {
  return (
    <Tag tone="brass" icon={ScanEye}>
      Please check
    </Tag>
  )
}

/** A form part's title row: the title, and "Please check" when OCR was unsure of it. */
const titleRow = 'flex flex-wrap items-center gap-x-3 gap-y-1.5 text-lg font-semibold text-ink-deep'
const optional = <span className="font-normal text-ink-soft">(optional)</span>

/**
 * The Payee input: optional, free text, checked against MAX_PAYEE by
 * `draftProblem` on Save. Under it, the Payees already used in the Book
 * that match what is typed (`suggestPayees`), as ruled rows; tapping one
 * puts it in the field, spelled as it was last used.
 */
function PayeeField({
  id,
  value,
  title,
  payees,
  onChange,
}: {
  id: string
  value: string
  title: ReactNode
  payees: readonly string[]
  onChange: (payee: string) => void
}) {
  const suggestions = suggestPayees(payees, value)
  return (
    <>
      <label htmlFor={id} className={titleRow}>
        {title}
      </label>
      <input
        id={id}
        type="text"
        value={value}
        autoComplete="off"
        autoCapitalize="words"
        enterKeyHint="done"
        placeholder="Who was paid, e.g. Sharma Steel"
        onChange={(e) => onChange(e.target.value)}
        className={inputClass}
      />
      {suggestions.length > 0 && (
        <Sheet pad={false} className="-mt-1">
          <Rows aria-label="Payees used before">
            {suggestions.map((payee) => (
              <Row key={payee} onClick={() => onChange(payee)} className="text-lg font-semibold text-ink-deep">
                <span className="min-w-0 flex-1 truncate">{payee}</span>
              </Row>
            ))}
          </Rows>
        </Sheet>
      )}
    </>
  )
}

/** `yesterday`, `today`, or `on Thu 29 Oct`, for a sentence. */
function onDay(date: string, today: string): string {
  const label = dayLabel(date, today)
  return /^(Today|Yesterday|Tomorrow)$/.test(label) ? label.toLowerCase() : `on ${label}`
}

/** The Back button beside a form's title: compact, so the title keeps one line on a phone. */
export const backClass = 'shrink-0 gap-2! px-3.5!'

/** A key of the amount keypad: a quiet wash tile, at least 56px, that answers a press. */
const keyClass =
  'focus-ring press flex h-16 min-w-touch items-center justify-center rounded-control bg-wash text-[1.6rem] font-semibold text-ink-deep select-none ' +
  'hover:bg-sand/70 active:bg-sand'

/**
 * The Expense form (spec "Simple Mode", Quick Expense): oversized keypad,
 * Category grid filtered by Role, Payment Method chips, Today / Yesterday /
 * date picker, note, "I paid from my own pocket", Save. Every control is at
 * least 56px. It owns the draft and hands it to `onSubmit`; saving is the
 * caller's job, so the same form serves create, edit, Receipt and voice.
 *
 * The head names the open Book (its ribbon and name), so nobody logs into
 * the wrong one. Save, with the lines that answer it (the error, the
 * duplicate question), stays at the foot of the screen while the form
 * scrolls, so it is never lost at the end of a long form.
 */
export function ExpenseForm({
  heading,
  member,
  members,
  categories,
  expenses,
  initial,
  today,
  excludeId,
  submitLabel = 'Save',
  busy = false,
  error = null,
  onSubmit,
  onCancel,
  children,
  editing = false,
  footer,
  busyLabel = 'Saving…',
  highlight,
  onEdit,
  receiptNumberField = false,
  payeeField = false,
  payees = [],
}: ExpenseFormProps) {
  const [draft, setDraft] = useState<ExpenseDraft>(initial)
  const [attempted, setAttempted] = useState(false)
  const [duplicateAccepted, setDuplicateAccepted] = useState(false)
  const [changed, setChanged] = useState<Partial<Record<keyof ExpenseDraft, boolean>>>({})
  const ids = { note: useId(), date: useId(), amount: useId(), receiptNumber: useId(), payee: useId(), category: useId(), paidBy: useId() }

  function change(patch: Partial<ExpenseDraft>) {
    setDraft((d) => ({ ...d, ...patch }))
    setDuplicateAccepted(false)
    setChanged((c) => ({ ...c, ...Object.fromEntries(Object.keys(patch).map((k) => [k, true])) }))
    onEdit?.()
  }
  const flagged = (field: keyof ExpenseDraft) => highlight?.[field] === true && !changed[field]
  // An outline does not move the layout when the highlight goes away.
  // Brass-ink, so the mark reads against the page (plain brass does not reach 3:1).
  const flag = (field: keyof ExpenseDraft) => (flagged(field) ? 'rounded-sheet outline-[3px] outline-offset-[7px] outline-brass-ink' : '')
  const press = (key: KeypadKey) => change({ amount: pressKey(draft.amount, key) })

  const grid = visibleCategories(categories, member.role, draft.category)
  const problem = draftProblem(draft, today)
  const duplicate =
    draft.category && draft.amount > 0
      ? findDuplicate(expenses, { amount: draft.amount, category: draft.category, expenseDate: draft.expenseDate }, excludeId)
      : null
  const showDuplicate = attempted && duplicate !== null && !duplicateAccepted
  const yesterday = addDays(today, -1)
  const ownPocket = draft.reimbursementStatus !== 'none'
  const alertLine = attempted && problem ? problem : error

  function save() {
    setAttempted(true)
    if (problem || busy) return
    if (duplicate && !duplicateAccepted) return
    onSubmit(draft)
  }

  function saveAnyway() {
    setDuplicateAccepted(true)
    if (!problem && !busy) onSubmit(draft)
  }

  return (
    <Page>
      <PageHeader
        size="form"
        title={heading}
        back={
          <Button icon={ArrowLeft} variant="secondary" onClick={onCancel} disabled={busy} className={backClass}>
            Back
          </Button>
        }
      />

      {children}

      {/* The amount is the hero: the figure in the book face, a calm keypad under it. */}
      <section aria-labelledby={ids.amount} className={cx('flex flex-col gap-4', flag('amount'))}>
        <h2 id={ids.amount} className={flagged('amount') ? titleRow : 'sr-only'}>
          Amount {flagged('amount') && <CheckThis />}
        </h2>
        <output
          aria-live="polite"
          className={cx(
            'double-rule flex min-h-24 items-end justify-center px-2 pb-3 text-center',
            draft.amount === 0 && '[&_span]:text-ink-soft',
          )}
        >
          <Amount value={draft.amount} size="hero" className="text-[3.6rem]! tracking-[-0.01em]" />
        </output>
        <div role="group" aria-label="Add to the amount" className="grid grid-cols-3 gap-2.5">
          {ADDS.map((n) => (
            <button
              key={n}
              type="button"
              aria-label={`Add ${n} rupees`}
              onClick={() => press({ add: n })}
              className="focus-ring press flex min-h-touch items-center justify-center rounded-control border-2 border-line bg-leaf text-xl font-semibold text-ink-deep select-none hover:bg-wash/60 active:bg-wash"
            >
              +{n}
            </button>
          ))}
        </div>
        <div role="group" aria-label="Amount keypad" className="grid grid-cols-3 gap-2.5">
          {DIGITS.map((d) => (
            <button key={d} type="button" onClick={() => press(d)} className={keyClass}>
              {d}
            </button>
          ))}
          <button type="button" onClick={() => press('clear')} className={cx(keyClass, 'text-lg!')}>
            Clear
          </button>
          <button type="button" onClick={() => press(0)} className={keyClass}>
            0
          </button>
          <button type="button" onClick={() => press('backspace')} aria-label="Erase last digit" className={keyClass}>
            <Delete aria-hidden="true" className="size-8" strokeWidth={2} />
          </button>
        </div>
      </section>

      {/* Categories as ruled choices on one leaf: the picked one filled mocha. */}
      <section aria-labelledby={ids.category} className={cx('flex flex-col gap-3', flag('category'))}>
        <h2 id={ids.category} className={titleRow}>
          Category {flagged('category') && <CheckThis />}
        </h2>
        {grid.length === 0 ? (
          <Sheet>
            <p className="text-lg">No Categories for you yet. Ask the Admin to add one.</p>
          </Sheet>
        ) : (
          <Sheet pad={false}>
            <div className="grid grid-cols-2 gap-px bg-sand">
              {grid.map((c, i) => {
                const selected = draft.category === c.name
                const last = i === grid.length - 1 && grid.length % 2 === 1
                return (
                  <button
                    key={c.name}
                    type="button"
                    aria-pressed={selected}
                    onClick={() => change({ category: c.name })}
                    className={cx(
                      'focus-ring-inset flex min-h-[5.5rem] flex-col items-start justify-center gap-1.5 px-4 py-3 text-left text-lg leading-tight font-semibold transition-colors',
                      last && 'col-span-2',
                      selected ? 'bg-mocha text-warm-white' : 'bg-leaf text-ink-deep hover:bg-wash/60 active:bg-wash',
                    )}
                  >
                    <span aria-hidden="true" className="text-[1.5rem] leading-none">
                      {c.emoji}
                    </span>
                    <span className="min-w-0">{c.name}</span>
                  </button>
                )
              })}
            </div>
          </Sheet>
        )}
      </section>

      <section className={cx('flex flex-col gap-3', flag('paymentMethod'))}>
        <h2 className={titleRow}>
          Paid with {flagged('paymentMethod') && <CheckThis />}
        </h2>
        <div className="grid grid-cols-2 gap-2.5">
          {PAYMENT_METHODS.map((pm) => (
            <Chip key={pm} selected={draft.paymentMethod === pm} onClick={() => change({ paymentMethod: pm })} className="px-2! whitespace-nowrap">
              {pm}
            </Chip>
          ))}
        </div>
      </section>

      <section className={cx('flex flex-col gap-3', flag('expenseDate'))}>
        <h2 className={titleRow}>
          When {flagged('expenseDate') && <CheckThis />}
        </h2>
        <div className="grid grid-cols-2 gap-2.5">
          <Chip selected={draft.expenseDate === today} onClick={() => change({ expenseDate: today })}>
            Today
          </Chip>
          <Chip selected={draft.expenseDate === yesterday} onClick={() => change({ expenseDate: yesterday })}>
            Yesterday
          </Chip>
        </div>
        <label htmlFor={ids.date} className="mt-1 text-lg text-mocha">
          Another day
        </label>
        <input
          id={ids.date}
          type="date"
          value={draft.expenseDate}
          max={addDays(today, 1)}
          onChange={(e) => change({ expenseDate: e.target.value })}
          className={inputClass}
        />
        {draft.expenseDate && draft.expenseDate !== today && draft.expenseDate !== yesterday && (
          <p className="text-lg font-semibold text-ink-deep">{dayLabel(draft.expenseDate, today)}</p>
        )}
      </section>

      {payeeField && (
        <section className={cx('flex flex-col gap-3', flag('payee'))}>
          <PayeeField
            id={ids.payee}
            value={draft.payee ?? ''}
            title={
              <>
                <span>Payee {optional}</span> {flagged('payee') && <CheckThis />}
              </>
            }
            payees={payees}
            onChange={(payee) => change({ payee })}
          />
        </section>
      )}

      <section className={cx('flex flex-col gap-3', flag('note'))}>
        <label htmlFor={ids.note} className={titleRow}>
          <span>Note {optional}</span> {flagged('note') && <CheckThis />}
        </label>
        <input
          id={ids.note}
          type="text"
          value={draft.note}
          maxLength={500}
          enterKeyHint="done"
          placeholder="medicines for Papa"
          onChange={(e) => change({ note: e.target.value })}
          className={inputClass}
        />
      </section>

      {receiptNumberField && (
        <section className={cx('flex flex-col gap-3', flag('receiptNumber'))}>
          <label htmlFor={ids.receiptNumber} className={titleRow}>
            <span>Receipt No. {optional}</span> {flagged('receiptNumber') && <CheckThis />}
          </label>
          <input
            id={ids.receiptNumber}
            type="text"
            value={draft.receiptNumber ?? ''}
            maxLength={MAX_RECEIPT_NUMBER}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            enterKeyHint="done"
            placeholder="The Receipt Number printed on it"
            onChange={(e) => change({ receiptNumber: e.target.value })}
            className={inputClass}
          />
        </section>
      )}

      {editing ? (
        <>
          <section className="flex flex-col gap-3">
            <Label id={ids.paidBy}>Paid by</Label>
            <div className="flex flex-wrap gap-2.5">
              {members.map((m) => (
                <Chip key={m.memberId} selected={draft.paidBy === m.memberId} onClick={() => change({ paidBy: m.memberId })}>
                  {m.name}
                </Chip>
              ))}
              {/* The Expense names a Member no longer in the Household: shown, not a choice. */}
              {!members.some((m) => m.memberId === draft.paidBy) && (
                <span className="inline-flex min-h-touch items-center gap-2 rounded-control border-2 border-dashed border-line px-4 text-lg font-semibold text-ink-deep">
                  <Check aria-hidden="true" className="size-5 shrink-0" strokeWidth={2.25} />
                  Unknown
                </span>
              )}
            </div>
          </section>
          <section className="flex flex-col gap-3">
            <Label>Pay back</Label>
            <div className="flex flex-wrap gap-2.5">
              {REIMBURSEMENTS.map((r) => (
                <Chip key={r.value} selected={draft.reimbursementStatus === r.value} onClick={() => change({ reimbursementStatus: r.value })}>
                  {r.label}
                </Chip>
              ))}
            </div>
          </section>
        </>
      ) : (
        <button
          type="button"
          role="switch"
          aria-checked={ownPocket}
          onClick={() => change({ reimbursementStatus: ownPocket ? 'none' : 'pending' })}
          className={cx(
            'focus-ring press flex min-h-touch w-full items-center gap-4 rounded-sheet bg-leaf p-4 text-left shadow-sheet hover:bg-wash/40',
          )}
        >
          <Wallet aria-hidden="true" className="size-7 shrink-0 text-ink-soft" strokeWidth={2} />
          <span className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="text-lg leading-snug font-semibold text-ink-deep">I paid from my own pocket</span>
            <span className="text-base text-ink-soft">
              {draft.reimbursementStatus === 'done'
                ? 'Already paid back'
                : ownPocket
                  ? 'The Admin will pay you back'
                  : 'Tap if the Household owes you this'}
            </span>
          </span>
          {/* The switch itself: a track and a knob, mocha when on. */}
          <span
            aria-hidden="true"
            className={cx(
              'relative inline-flex h-8 w-14 shrink-0 items-center rounded-full border-2 transition-colors',
              ownPocket ? 'border-mocha bg-mocha' : 'border-line bg-wash',
            )}
          >
            <span
              className={cx(
                'absolute size-6 rounded-full shadow-sheet transition-transform motion-reduce:transition-none',
                ownPocket ? 'translate-x-[1.45rem] bg-warm-white' : 'translate-x-0.5 bg-leaf',
              )}
            />
          </span>
        </button>
      )}

      {!editing && draft.paidBy !== member.memberId && (
        <p className="-mt-3 text-lg text-ink-soft">Paid by {members.find((m) => m.memberId === draft.paidBy)?.name ?? 'Unknown'}</p>
      )}

      {/*
        Save, held at the foot of the screen while the form scrolls. The lines
        that answer a tap on it (the duplicate question, the error) sit in the
        same bar, so they are seen where Save was tapped.
      */}
      <div
        className={cx(
          'sticky bottom-0 z-10 -mr-[max(1.25rem,env(safe-area-inset-right))] -ml-[max(1.25rem,env(safe-area-inset-left))] flex flex-col',
          'safe-x border-t border-sand bg-leaf pt-3 pb-[max(0.875rem,env(safe-area-inset-bottom))]',
          'sm:mx-0 sm:rounded-t-sheet sm:border-x sm:px-4 sm:shadow-[0_-6px_16px_-10px_rgb(74_55_40/0.3)]',
          !footer && '-mb-[max(1.5rem,env(safe-area-inset-bottom))]',
        )}
      >
        {showDuplicate && duplicate && (
          <Notice
            role="alert"
            tone="alert"
            boxed
            className="mb-3 shadow-none!"
            action={
              <Button icon={Check} onClick={saveAnyway} disabled={busy} className="w-full">
                Save anyway
              </Button>
            }
          >
            {formatRupees(duplicate.amount)} for {duplicate.category} {onDay(duplicate.expenseDate, today)} is already logged
            {duplicate.loggedBy !== member.memberId && ` by ${members.find((m) => m.memberId === duplicate.loggedBy)?.name ?? 'Unknown'}`}
            . Is this a second one?
          </Notice>
        )}
        {/* Always in the bar so screen readers hear it; it takes no room until there is something to say. */}
        <p role="alert" className="text-lg font-medium text-terracotta-ink">
          {alertLine && (
            <span className="mb-3 flex items-start gap-2.5">
              <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />
              <span className="min-w-0">{alertLine}</span>
            </span>
          )}
        </p>
        <Button icon={Check} onClick={save} disabled={busy} busy={busy && busyLabel !== submitLabel} className="w-full">
          {busy ? busyLabel : submitLabel}
        </Button>
      </div>

      {footer && <div className="-mt-2 flex flex-col gap-3">{footer}</div>}
    </Page>
  )
}
