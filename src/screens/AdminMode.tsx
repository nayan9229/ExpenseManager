import {
  Camera,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  ExternalLink,
  Keyboard,
  Plug,
  QrCode,
  RotateCw,
  Trash2,
  Unplug,
  Users,
  Wrench,
} from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { useBookLook } from '../components/BookLook'
import { BookSwitch } from '../components/BookSwitch'
import { Button } from '../components/Button'
import { OfflineQueuePanel } from '../components/OfflineQueuePanel'
import { UpdateBanner } from '../components/UpdateBanner'
import { ActionTile, Amount, Chip, Meter, Notice, Page, PageHeader, Row, Rows, Section, Sheet, Spinner, Tag } from '../components/ui'
import { ApiError, runBootstrap, type Category, type Expense, type Member, type ReadModel } from '../lib/api'
import { receiptNumberLine } from '../lib/receipts'
import { markPaidBack, useAdminModel, usePendingReimbursements } from '../lib/adminData'
import { currentBook, useCurrentBook } from '../lib/book'
import { bookKind, skippedBookLines } from '../lib/bookList'
import { switchableBooks } from '../lib/bookSwitch'
import {
  adminView,
  adminWords,
  breakdown,
  categoryKey,
  mergeExpenses,
  paidByMember,
  prefillFromRule,
  reimbursableQueue,
  repairSummary,
  repairWarnings,
  type AdminWords,
  type Bar,
  type BurnRates,
  type DueRule,
  type PayeeTotal,
} from '../lib/adminMode'
import {
  ADMIN_DISCONNECTED,
  googleConnectionView,
  isGoogleDisconnected,
  reconnectStartProblem,
  whileOpeningGoogle,
  type PageChange,
} from '../lib/googleConnection'
import { dayLabel, istToday } from '../lib/istDate'
import { monthLabel, monthOf, shiftMonth, type Month } from '../lib/month'
import type { ExpenseDraft } from '../lib/quickExpense'
import { queryClient, readModelKey, useOfflineQueue } from '../lib/readModel'
import { beginReconnect, useGoogleConnection } from '../lib/reconnect'
import { formatRupees } from '../lib/rupees'

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

type Props = {
  /** The Admin, PIN already typed. */
  member: Member
  /** The default window (90 days): the Reimbursable Queue falls back to it until every pending Reimbursement has loaded. */
  model: ReadModel
  /** The month on screen and the Member filter; App keeps them so a trip to edit comes back to the same view. */
  month: Month
  onMonth: (month: Month) => void
  filter: string | null
  onFilter: (memberId: string | null) => void
  /** The Payee whose Expenses are listed, by `payeeKey` (Whole Book only); App keeps it with the month and filter. */
  openPayee: string | null
  onOpenPayee: (key: string | null) => void
  justSaved: Expense | null
  justDeleted: Expense | null
  /** Opens Quick Expense, prefilled when it comes from a due Recurring Rule. */
  onQuickExpense: (prefill?: Partial<ExpenseDraft>) => void
  /** Opens the existing edit screen: the Admin may edit any Expense. */
  onEdit: (expense: Expense) => void
  /** Opens Scan Receipt. */
  onScanReceipt: () => void
  /** Opens the pairing modal (QR and Pair Code). */
  onPairDevice: () => void
  onSwitch: () => void
  onUnpaired: () => void
}

/**
 * Admin Mode (user stories 57 to 65): the month at a glance in a Monthly
 * Book; in a Whole Book, everything spent so far against its whole-life
 * Budgets, with the months to browse below (ADR-0005). Every panel is
 * computed on the device (`adminView`), narrowed by the Member filter (Paid
 * By). The "Due this month" card, Monthly only, always looks at the whole
 * Household, since a Rule is logged by whoever pays it.
 *
 * Laid out as the Admin's ledger: one column on a phone; on a desktop the
 * money (the total, Burn Rate, breakdown, Payees, the month's Expenses) on
 * the left and what needs doing (Due, the Reimbursable Queue, Household
 * tools) on the right. On a phone the two columns melt into one
 * (`contents`) and `order` interleaves them in the order the Admin reads.
 */
export function AdminMode(props: Props) {
  const { member, model, month, onMonth, filter, onFilter } = props
  const today = istToday()
  const thisMonth = monthOf(today)
  const kind = bookKind(model, useCurrentBook())
  const whole = kind === 'whole'
  // The month on screen in a Monthly Book; the whole Ledger in a Whole Book.
  const monthModel = useAdminModel(kind, month)
  const pendingModel = usePendingReimbursements()
  const offlineItems = useOfflineQueue()
  const book = useCurrentBook()
  const data = monthModel.data
  const members = data?.members ?? model.members
  const categories = data?.categories ?? model.categories
  const loadingMonth = monthModel.isFetching && monthModel.isPlaceholderData
  // Its own query: no panel waits for the status call.
  const connection = useGoogleConnection()
  const google = googleConnectionView(connection.check, monthModel.error)

  const unpaired = [monthModel.error, pendingModel.error, connection.error].some((err) => err instanceof ApiError && err.status === 401)
  const { onUnpaired } = props
  useEffect(() => {
    if (unpaired) onUnpaired()
  }, [unpaired, onUnpaired])

  const recurringRules = data?.recurringRules ?? model.recurringRules
  const { burn, monthExpenses: shown, due, payees } = adminView({ kind, expenses: data?.expenses ?? [], categories, recurringRules, month, filter })
  // Every pending Reimbursement, however old; until that list arrives, the
  // ones in the windows already loaded.
  const owed = pendingModel.data?.expenses ?? mergeExpenses(model.expenses, data?.expenses ?? [])
  const queue = reimbursableQueue(paidByMember(owed, filter), members)
  const filterName = filter === null ? null : (members.find((m) => m.memberId === filter)?.name ?? 'Unknown')
  const words = adminWords(kind, filterName, month)
  const monthSelector = <MonthSelector month={month} thisMonth={thisMonth} onMonth={onMonth} />
  const look = useBookLook()
  const loaded = !monthModel.isPending && !(monthModel.isError && !data)
  // While another month loads over the last one: dimmed, and said busy.
  const panel = (order: string) => ({ 'aria-busy': loadingMonth, className: cx(order, 'lg:order-none transition-opacity', loadingMonth && 'opacity-60') })

  return (
    <Page width="wide">
      <UpdateBanner />
      <PageHeader eyebrow={look.title ? `Admin Mode · ${look.title}` : 'Admin Mode'} title={<>Hello, {member.name}.</>}>
        <BookSwitch model={model} member={member} />
      </PageHeader>

      {/* First thing on the page: nothing reaches the Ledger until Google is reconnected. */}
      {google.disconnected && (
        <GoogleDisconnectedAlert
          checking={monthModel.isFetching || connection.checking}
          onCheck={() => {
            void monthModel.refetch()
            connection.recheck()
          }}
        >
          {google.canReconnect && <ReconnectGoogleButton onUnpaired={props.onUnpaired} className="w-full sm:w-auto" />}
        </GoogleDisconnectedAlert>
      )}

      {/* A change refused after Save already let the Admin go (a late 409) waits here. */}
      <OfflineQueuePanel items={offlineItems} expenses={model.expenses} book={book} openable={switchableBooks(model, member.role)} member={member} />

      <div className="flex flex-col gap-7 lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] lg:items-start lg:gap-x-14 lg:gap-y-9">
        {/* The month and the Member filter govern both columns. A Whole Book browses months lower down. */}
        <div className="order-3 flex flex-col gap-5 lg:order-none lg:col-span-2 lg:flex-row lg:items-center lg:justify-between lg:gap-8">
          {!whole && monthSelector}
          <MemberFilter members={members} filter={filter} onFilter={onFilter} />
        </div>

        {/* The money: what was spent, against what, on what. */}
        <div className="contents lg:flex lg:flex-col lg:gap-9">
          {monthModel.isPending ? (
            <LoadingSheet words={words.loading} />
          ) : monthModel.isError && !data ? (
            // A dead Google Connection has its own alert above; the server's message is never shown for it.
            // On a desktop a quiet line holds the money column's place, so the page keeps its shape.
            isGoogleDisconnected(monthModel.error) ? (
              <Sheet className="hidden min-h-72 flex-col items-center justify-center gap-3 text-center lg:flex">
                <Unplug aria-hidden="true" className="size-8 text-ink-soft" strokeWidth={2} />
                <p className="text-lg text-ink-soft">{words.couldNotLoad}.</p>
              </Sheet>
            ) : (
              <Sheet tone="alert" role="alert" className="order-4 flex flex-col gap-4 lg:order-none">
                <p className="flex items-start gap-3 text-lg">
                  <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
                  <span>
                    {words.couldNotLoad}: {monthModel.error.message}
                  </span>
                </p>
                <Button icon={RotateCw} onClick={() => void monthModel.refetch()} className="w-full sm:w-auto sm:self-start">
                  Try again
                </Button>
              </Sheet>
            )
          ) : (
            <>
              <BurnRatePanel burn={burn} words={words} {...panel('order-4')} />
              <BreakdownPanel burn={burn} words={words} {...panel('order-5')} />
              {payees && (
                <PayeeTotals
                  payees={payees}
                  who={filterName}
                  words={words}
                  open={props.openPayee}
                  onOpen={props.onOpenPayee}
                  members={members}
                  categories={categories}
                  today={today}
                  onEdit={props.onEdit}
                  {...panel('order-6')}
                />
              )}
              <div {...panel('order-9 flex flex-col gap-5')}>
                {whole && monthSelector}
                <MonthExpenses
                  expenses={shown}
                  month={month}
                  who={filterName}
                  words={words}
                  members={members}
                  categories={categories}
                  today={today}
                  onEdit={props.onEdit}
                />
              </div>
            </>
          )}
        </div>

        {/* What needs doing: log, pay back, look after the Household. */}
        <div className="contents lg:flex lg:flex-col lg:gap-9">
          <div className="order-1 grid grid-cols-2 gap-3 lg:order-none">
            <ActionTile icon={Camera} primary onClick={props.onScanReceipt} hint="Photo of the bill">
              Scan Receipt
            </ActionTile>
            <ActionTile icon={Keyboard} onClick={() => props.onQuickExpense()} hint="Type the amount">
              Quick Expense
            </ActionTile>
          </div>

          <SavedLine justSaved={props.justSaved} justDeleted={props.justDeleted} className="order-2 lg:order-none" />

          {loaded && due && (
            <DuePanel
              due={due}
              month={month}
              hasRules={recurringRules.length > 0}
              onLog={(prefill) => props.onQuickExpense(prefill)}
              categories={categories}
              today={today}
              {...panel('order-7')}
            />
          )}
          {loaded && (
            <QueuePanel
              queue={queue}
              members={members}
              categories={categories}
              today={today}
              onUnpaired={props.onUnpaired}
              {...panel('order-8')}
            />
          )}

          <Section title="Household tools" className="order-10 lg:order-none">
            <Sheet pad={false} className="divide-y divide-sand">
              <div className="flex flex-col gap-4 p-5">
                <SkippedBooks lines={skippedBookLines(data ?? model)} />
                <Button
                  icon={ExternalLink}
                  variant="secondary"
                  disabled={model.ledgerUrl === ''}
                  onClick={() => window.open(model.ledgerUrl, '_blank', 'noopener,noreferrer')}
                  className="w-full"
                >
                  Open the Ledger
                </Button>
              </div>
              <GoogleConnectionRow value={google.row} disconnected={google.disconnected}>
                {google.canReconnect && <ReconnectGoogleButton variant="secondary" onUnpaired={props.onUnpaired} className="w-full" />}
              </GoogleConnectionRow>
              <div className="flex flex-col gap-4 p-5">
                <RepairButton onUnpaired={props.onUnpaired} />
              </div>
              <div className="p-5">
                <Button icon={QrCode} variant="secondary" onClick={props.onPairDevice} className="w-full">
                  Pair a device
                </Button>
              </div>
            </Sheet>
          </Section>

          <Button icon={Users} variant="secondary" onClick={props.onSwitch} className="order-11 w-full lg:order-none">
            Switch Member
          </Button>
        </div>
      </div>
    </Page>
  )
}

/** What Admin Mode reads first is on its way: the shape of the money column, with the words. */
function LoadingSheet({ words }: { words: string }) {
  return (
    <Sheet className="order-4 flex min-h-72 flex-col items-center justify-center gap-4 lg:order-none lg:min-h-96">
      <Spinner className="size-8 text-ink-soft" />
      <p aria-live="polite" className="text-lg text-ink-soft">
        {words}
      </p>
    </Sheet>
  )
}

/**
 * The rows of the Ledger's Books tab the app could not read as a Book (spec
 * user story 15), one plain line each, above the Ledger link that fixes
 * them. Nothing at all when no row was skipped.
 */
function SkippedBooks({ lines }: { lines: string[] }) {
  if (lines.length === 0) return null
  return (
    <ul aria-label="Skipped rows of the Books tab" className="flex flex-col gap-2 text-lg">
      {lines.map((line) => (
        <li key={line} className="flex items-start gap-3">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
          {line}
        </li>
      ))}
    </ul>
  )
}

/**
 * The month's last load found the Google Connection dead (spec user stories
 * 1 to 4): plain fixed words, never the server's message. `children` is the
 * place for the Reconnect Google action, before "Check again".
 */
function GoogleDisconnectedAlert({ checking, onCheck, children }: { checking: boolean; onCheck: () => void; children?: ReactNode }) {
  return (
    <Sheet tone="alert" role="alert" className="flex flex-col gap-4">
      <h2 className="flex items-start gap-3 font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">
        <Unplug aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
        {ADMIN_DISCONNECTED.title}
      </h2>
      <p className="text-lg">{ADMIN_DISCONNECTED.detail}</p>
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-start">
        {children}
        <Button icon={RotateCw} variant="secondary" busy={checking} disabled={checking} onClick={onCheck} className="w-full sm:w-auto">
          {checking ? 'Checking…' : 'Check again'}
        </Button>
      </div>
    </Sheet>
  )
}

/**
 * The quiet row beside the Ledger link (spec user stories 28 to 32): which
 * Google account the Household is connected as, "Disconnected", or that it
 * cannot be checked right now. `children` is the Reconnect Google action.
 */
function GoogleConnectionRow({ value, disconnected, children }: { value: string; disconnected: boolean; children?: ReactNode }) {
  return (
    <section aria-labelledby="google-connection-title" className="flex flex-col gap-3 p-5">
      <p className="flex flex-col gap-0.5 text-lg">
        <span id="google-connection-title" className="font-semibold text-ink-deep">
          Google Connection
        </span>
        <span aria-live="polite" className={cx('flex min-w-0 items-start gap-2 break-all', disconnected ? 'font-medium text-terracotta-ink' : 'text-ink-soft')}>
          {disconnected && <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />}
          {value}
        </span>
      </p>
      {children}
    </section>
  )
}

type ReconnectState = { kind: 'idle' } | { kind: 'starting' } | { kind: 'failed'; message: string }

/**
 * Reconnect Google (spec user stories 12, 13 and 29): asks the server to
 * start, then the whole window goes to Google's own screen. A start that
 * fails says so in fixed plain words and stays here.
 */
function ReconnectGoogleButton({
  variant = 'primary',
  onUnpaired,
  className,
}: {
  variant?: 'primary' | 'secondary'
  onUnpaired: () => void
  className?: string
}) {
  const [state, setState] = useState<ReconnectState>({ kind: 'idle' })
  const starting = state.kind === 'starting'

  // The window is leaving for Google, so the button stays busy. It is freed
  // when the Admin is back on this very page without a reload; the rule is
  // `whileOpeningGoogle`.
  useEffect(() => {
    if (!starting) return
    let wasHidden = document.visibilityState === 'hidden'
    const onChange = (change: PageChange) => {
      const wait = whileOpeningGoogle(wasHidden, change)
      wasHidden = wait.wasHidden
      if (wait.free) setState({ kind: 'idle' })
    }
    const onShow = (event: PageTransitionEvent) => onChange({ kind: 'shown', restored: event.persisted })
    const onVisibility = () => onChange({ kind: document.visibilityState === 'hidden' ? 'hidden' : 'visible' })
    window.addEventListener('pageshow', onShow)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('pageshow', onShow)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [starting])

  async function reconnect() {
    setState({ kind: 'starting' })
    try {
      await beginReconnect()
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) return onUnpaired()
      setState({ kind: 'failed', message: reconnectStartProblem(err) })
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <Button icon={Plug} variant={variant} busy={starting} disabled={starting} onClick={() => void reconnect()} className={className}>
        {starting ? 'Opening Google…' : 'Reconnect Google'}
      </Button>
      <p role="alert" className="text-lg empty:hidden">
        {state.kind === 'failed' && (
          <span className="flex items-start gap-2 font-medium text-terracotta-ink">
            <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />
            {state.message}
          </span>
        )}
      </p>
    </div>
  )
}

function SavedLine({ justSaved, justDeleted, className }: { justSaved: Expense | null; justDeleted: Expense | null; className?: string }) {
  return (
    <div role="status" className={cx('empty:hidden', className)}>
      {justSaved && (
        <Notice tone="success" icon={CircleCheck} boxed>
          Saved {formatRupees(justSaved.amount)} for {justSaved.category}.
        </Notice>
      )}
      {!justSaved && justDeleted && (
        <Notice tone="info" icon={Trash2} boxed>
          Deleted {formatRupees(justDeleted.amount)} for {justDeleted.category}.
        </Notice>
      )}
    </div>
  )
}

const stepButton =
  'focus-ring press inline-flex min-h-touch min-w-touch items-center justify-center gap-1 rounded-control border-2 border-line bg-leaf ' +
  'px-3 text-lg font-semibold text-mocha hover:bg-wash/60 disabled:cursor-not-allowed disabled:opacity-40'

function MonthSelector({ month, thisMonth, onMonth }: { month: Month; thisMonth: Month; onMonth: (m: Month) => void }) {
  const prev = shiftMonth(month, -1)
  const next = shiftMonth(month, 1)
  const short = (m: Month) => monthLabel(m).slice(0, 3)
  return (
    <nav aria-label="Month" className="grid grid-cols-2 items-center gap-3 lg:flex lg:justify-start lg:gap-5">
      <button type="button" onClick={() => onMonth(prev)} aria-label={`Previous month, ${monthLabel(prev)}`} className={stepButton}>
        <ChevronLeft aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
        {short(prev)}
      </button>
      <h2 aria-live="polite" className="order-first col-span-2 min-w-0 font-figures text-[1.6rem] leading-tight font-semibold whitespace-nowrap text-ink-deep lg:order-none lg:min-w-[9.5em] lg:text-center lg:text-[1.75rem]">
        {monthLabel(month)}
      </h2>
      <button
        type="button"
        onClick={() => onMonth(next)}
        disabled={month >= thisMonth}
        aria-label={`Next month, ${monthLabel(next)}`}
        className={stepButton}
      >
        {short(next)}
        <ChevronRight aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
      </button>
    </nav>
  )
}

function MemberFilter({ members, filter, onFilter }: { members: Member[]; filter: string | null; onFilter: (id: string | null) => void }) {
  const options: { id: string | null; label: string }[] = [{ id: null, label: 'Everyone' }, ...members.map((m) => ({ id: m.memberId, label: m.name }))]
  return (
    <section className="flex flex-col gap-3 lg:flex-row lg:items-center lg:gap-4">
      <h2 id="filter-title" className="text-lg font-semibold text-ink-deep">
        Paid by
      </h2>
      <div role="group" aria-labelledby="filter-title" className="flex flex-wrap gap-2.5">
        {options.map((o) => (
          <Chip key={o.id ?? '*'} selected={filter === o.id} onClick={() => onFilter(o.id)}>
            {filter === o.id && <Check aria-hidden="true" className="size-5" strokeWidth={2.25} />}
            {o.label}
          </Chip>
        ))}
      </div>
    </section>
  )
}

function barWords(bar: Bar): string {
  if (bar.fraction === null) return `${formatRupees(bar.spent)} spent, no Budget`
  return `${formatRupees(bar.spent)} of ${formatRupees(bar.budget)}`
}

/** How far through its Budget a bar is, in words: "51%", or "₹1,100 over" in terracotta. */
function OverLine({ bar }: { bar: Bar }) {
  if (bar.fraction === null) return null
  if (!bar.over) return <span className="font-figures text-ink-soft">{Math.round(bar.fraction * 100)}%</span>
  return (
    <span className="inline-flex items-center gap-1.5 font-semibold text-terracotta-ink">
      <CircleAlert aria-hidden="true" className="size-5 shrink-0" strokeWidth={2.25} />
      <span className="font-figures">{formatRupees(Math.round((bar.spent - bar.budget) * 100) / 100)} over</span>
    </span>
  )
}

type PanelProps = { 'aria-busy'?: boolean; className?: string }

/**
 * The Burn Rate (GLOSSARY): the total spent as the page's hero figure, its
 * Budget and how far through it in words, then every Category against its
 * own Budget as ruled lines of a ledger.
 */
function BurnRatePanel({ burn, words, ...rest }: { burn: BurnRates; words: AdminWords } & PanelProps) {
  const h = burn.household
  // A Category with no Budget and nothing spent has nothing to show.
  const rows = burn.categories.filter((c) => c.fraction !== null || c.count > 0)
  return (
    <Section title={words.spentTitle} {...rest}>
      <Sheet pad={false}>
        <div className="flex flex-col gap-3 p-5 lg:px-7 lg:pt-6">
          <Amount value={h.spent} size="hero" />
          {h.fraction === null ? (
            <p className="text-lg text-ink-soft">No Budgets set in the Ledger yet.</p>
          ) : (
            <>
              <p className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-lg">
                <span className="text-mocha">
                  of <span className="font-figures font-semibold text-ink-deep">{formatRupees(h.budget)}</span> Budget
                </span>
                <OverLine bar={h} />
              </p>
              <Meter fraction={h.fraction} over={h.over} />
            </>
          )}
        </div>

        <div className="border-t border-sand">
          <h3 className="px-5 pt-5 pb-1 text-base font-semibold tracking-[0.06em] text-ink-soft uppercase lg:px-7">Burn Rate by Category</h3>
          <ul className="divide-y divide-sand">
            {rows.map((c) => (
              <li key={c.name} className="flex flex-col gap-2 px-5 py-3.5 lg:px-7">
                <p className="flex items-baseline justify-between gap-4 text-lg">
                  <span className="flex min-w-0 items-baseline gap-2.5 font-semibold text-ink-deep">
                    <span aria-hidden="true" className="w-7 shrink-0 text-center text-[1.3rem] leading-none">
                      {c.emoji}
                    </span>
                    {c.name}
                  </span>
                  <span className="shrink-0">
                    <OverLine bar={c} />
                  </span>
                </p>
                <div className="flex flex-col gap-1.5 pl-[2.375rem] lg:flex-row lg:items-center lg:gap-5">
                  {c.fraction !== null && (
                    <div className="min-w-0 lg:flex-1">
                      <Meter fraction={c.fraction} over={c.over} size="sm" />
                    </div>
                  )}
                  <span
                    className={cx(
                      'font-figures text-lg whitespace-nowrap text-mocha',
                      c.fraction === null ? 'lg:flex-1' : 'self-end lg:w-[12.5rem] lg:shrink-0 lg:self-auto lg:text-right',
                    )}
                  >
                    {barWords(c)}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </Sheet>
    </Section>
  )
}

/** Where the money went: Categories with spend, largest first, with their share of the total. */
function BreakdownPanel({ burn, words, ...rest }: { burn: BurnRates; words: AdminWords } & PanelProps) {
  const rows = breakdown(burn)
  return (
    <Section title="Category breakdown" {...rest}>
      {rows.length === 0 ? (
        <Sheet>
          <p className="text-lg">{words.nothingSpent}</p>
        </Sheet>
      ) : (
        <Sheet pad={false}>
          <Rows>
            {rows.map((r) => (
              <Row key={r.name} className="lg:px-7">
                <span aria-hidden="true" className="w-7 shrink-0 text-center text-[1.3rem]">
                  {r.emoji}
                </span>
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="text-lg leading-snug font-semibold text-ink-deep">{r.name}</span>
                  <span className="text-base text-ink-soft">
                    {r.count} {r.count === 1 ? 'Expense' : 'Expenses'} · {Math.round(r.share * 100)}%
                  </span>
                </span>
                <Amount value={r.spent} size="sm" className="shrink-0 text-xl" />
              </Row>
            ))}
          </Rows>
        </Sheet>
      )}
    </Section>
  )
}

function DuePanel({
  due,
  month,
  hasRules,
  categories,
  today,
  onLog,
  ...rest
}: {
  due: DueRule[]
  month: Month
  hasRules: boolean
  categories: Category[]
  today: string
  onLog: (prefill: Partial<ExpenseDraft>) => void
} & PanelProps) {
  return (
    <Section title="Due this month, not logged" {...rest}>
      {!hasRules ? (
        <Sheet>
          <p className="text-lg">No Recurring Rules yet. Add rent or school fees on the Recurring_Rules tab of the Ledger.</p>
        </Sheet>
      ) : due.length === 0 ? (
        <Notice tone="success" icon={CircleCheck}>
          Everything due in {monthLabel(month)} is logged.
        </Notice>
      ) : (
        <Sheet pad={false}>
          <Rows>
            {due.map(({ rule, dueDate }) => (
              <Row
                key={rule.ruleId}
                onClick={() => onLog(prefillFromRule(rule, dueDate, categories, today))}
                label={`Log ${rule.title}, ${formatRupees(rule.amount)}, due ${dayLabel(dueDate, today)}`}
              >
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="flex items-baseline justify-between gap-3">
                    <span className="min-w-0 text-lg leading-snug font-semibold text-ink-deep">{rule.title}</span>
                    <Amount value={rule.amount} size="sm" className="shrink-0 text-xl" />
                  </span>
                  <span className="text-base text-ink-soft">{rule.category}</span>
                  <span className="flex items-center justify-between gap-3">
                    <span className="text-base font-medium text-mocha">Due {dayLabel(dueDate, today)}</span>
                    <span className="inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-control border-2 border-mocha px-3 text-lg font-bold text-mocha">
                      <Keyboard aria-hidden="true" className="size-5" strokeWidth={2.25} />
                      Log
                    </span>
                  </span>
                </span>
              </Row>
            ))}
          </Rows>
        </Sheet>
      )}
    </Section>
  )
}

function QueuePanel({
  queue,
  members,
  categories,
  today,
  onUnpaired,
  ...rest
}: {
  queue: ReturnType<typeof reimbursableQueue>
  members: Member[]
  categories: Category[]
  today: string
  onUnpaired: () => void
} & PanelProps) {
  const [busy, setBusy] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  async function markDone(expense: Expense) {
    setBusy(expense.id)
    setErrors(({ [expense.id]: _, ...rest }) => rest)
    try {
      await markPaidBack(expense)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) return onUnpaired()
      const message =
        err instanceof ApiError && err.code === 'EXPENSE_NOT_FOUND'
          ? 'This Expense was deleted on another phone.'
          : err instanceof ApiError
            ? `Not marked: ${err.message}`
            : 'Not marked: could not reach the server. Try again.'
      setErrors((e) => ({ ...e, [expense.id]: message }))
    } finally {
      setBusy(null)
    }
  }

  return (
    <Section title="Reimbursable Queue" {...rest}>
      {queue.length === 0 ? (
        <Sheet>
          <p className="text-lg">Nobody is waiting to be paid back.</p>
        </Sheet>
      ) : (
        <ul className="flex flex-col gap-5">
          {queue.map((g) => (
            <li key={g.memberId} className="flex flex-col gap-2">
              <h3 className="flex items-baseline justify-between gap-3 px-1 text-lg">
                <span className="font-semibold text-ink-deep">{g.name} is owed</span>
                <Amount value={g.total} size="sm" className="text-xl" />
              </h3>
              <Sheet pad={false}>
                <Rows>
                  {g.expenses.map((e) => (
                    <li key={e.id} className="flex flex-col gap-3 py-4 pr-4 pl-3 lg:px-6">
                      <ExpenseLines expense={e} members={members} categories={categories} today={today} />
                      <div className="flex flex-col gap-3 pl-[4.25rem]">
                        <Button
                          icon={Check}
                          variant="secondary"
                          busy={busy === e.id}
                          disabled={busy !== null}
                          onClick={() => void markDone(e)}
                          aria-label={`Mark done: ${g.name} paid back ${formatRupees(e.amount)} for ${e.category}`}
                          className="self-start"
                        >
                          {busy === e.id ? 'Marking…' : 'Mark done'}
                        </Button>
                        {errors[e.id] && (
                          <p role="alert" className="flex items-start gap-2 text-lg font-medium text-terracotta-ink">
                            <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />
                            {errors[e.id]}
                          </p>
                        )}
                      </div>
                    </li>
                  ))}
                </Rows>
              </Sheet>
            </li>
          ))}
        </ul>
      )}
    </Section>
  )
}

/**
 * One Expense as a ruled line of the ledger, the way Simple Mode draws it:
 * the Category's emoji, the note (or Category) with the amount at the right,
 * then the day, any Receipt Number, and who logged and paid it.
 */
function ExpenseLines({ expense, members, categories, today }: { expense: Expense; members: Member[]; categories: Category[]; today: string }) {
  const name = (id: string) => members.find((m) => m.memberId === id)?.name ?? 'Unknown'
  const emoji = categories.find((c) => categoryKey(c.name) === categoryKey(expense.category))?.emoji ?? '📦'
  const receiptNumber = receiptNumberLine(expense)
  return (
    <span className="flex min-w-0 flex-1 items-center gap-3">
      <span role="img" aria-label={expense.category} className="flex size-14 shrink-0 items-center justify-center self-start rounded-control bg-wash text-[1.6rem]">
        {emoji}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex items-baseline justify-between gap-3">
          <span className="line-clamp-2 min-w-0 text-lg leading-snug font-semibold text-ink-deep">{expense.merchantNote || expense.category}</span>
          <Amount value={expense.amount} size="sm" className="shrink-0 text-xl" />
        </span>
        <span className="text-base text-ink-soft">
          {dayLabel(expense.expenseDate, today)}
          {expense.merchantNote ? ` · ${expense.category}` : ''}
        </span>
        {receiptNumber && <span className="truncate text-base text-ink-soft">{receiptNumber}</span>}
        <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-base text-ink-soft">
          <span>
            {expense.paidBy === expense.loggedBy
              ? `By ${name(expense.loggedBy)}`
              : `Logged by ${name(expense.loggedBy)}, paid by ${name(expense.paidBy)}`}
          </span>
          {expense.reimbursementStatus === 'pending' && <Tag tone="brass">To be paid back</Tag>}
        </span>
      </span>
    </span>
  )
}

function MonthExpenses({
  expenses,
  month,
  who,
  words,
  members,
  categories,
  today,
  onEdit,
}: {
  expenses: Expense[]
  month: Month
  who: string | null
  words: AdminWords
  members: Member[]
  categories: Category[]
  today: string
  onEdit: (expense: Expense) => void
}) {
  return (
    <Section title={`${who ? `Paid by ${who}` : 'Every Expense'} in ${monthLabel(month)}`}>
      {expenses.length > 0 && <p className="-mt-1 text-lg text-ink-soft">Tap one to fix or delete it.</p>}
      {expenses.length === 0 ? (
        <Sheet>
          <p className="text-lg">{words.noExpensesInMonth}</p>
        </Sheet>
      ) : (
        <Sheet pad={false}>
          <ExpenseList expenses={expenses} members={members} categories={categories} today={today} onEdit={onEdit} />
        </Sheet>
      )}
    </Section>
  )
}

/** Admin Mode's list of Expenses, as ruled rows: each one opens the edit screen. */
function ExpenseList({
  expenses,
  members,
  categories,
  today,
  onEdit,
  id,
}: {
  expenses: Expense[]
  members: Member[]
  categories: Category[]
  today: string
  onEdit: (expense: Expense) => void
  id?: string
}) {
  return (
    <Rows id={id}>
      {expenses.map((e) => (
        <li key={e.id} className="flex">
          <button
            type="button"
            onClick={() => onEdit(e)}
            aria-label={`Edit ${formatRupees(e.amount)} for ${e.category}, ${dayLabel(e.expenseDate, today)}`}
            className="focus-ring-inset flex min-h-touch w-full items-center py-3.5 pr-4 pl-3 text-left transition-colors hover:bg-wash/40 active:bg-wash lg:px-6"
          >
            <ExpenseLines expense={e} members={members} categories={categories} today={today} />
          </button>
        </li>
      ))}
    </Rows>
  )
}

/**
 * What each Payee has been paid so far, largest first (spec user stories 63
 * to 66), narrowed by the Member filter. Whole Book only. Tapping a Payee
 * lists its Expenses, newest first, each opening as in the month's list.
 */
function PayeeTotals({
  payees,
  who,
  words,
  open,
  onOpen,
  members,
  categories,
  today,
  onEdit,
  ...rest
}: {
  payees: PayeeTotal[]
  who: string | null
  words: AdminWords
  open: string | null
  onOpen: (key: string | null) => void
  members: Member[]
  categories: Category[]
  today: string
  onEdit: (expense: Expense) => void
} & PanelProps) {
  return (
    <Section title={who ? `Paid by ${who}, to each Payee` : 'Paid to each Payee'} {...rest}>
      {payees.length === 0 ? (
        <Sheet>
          <p className="text-lg">{words.nothingSpent}</p>
        </Sheet>
      ) : (
        <>
          <p className="-mt-1 text-lg text-ink-soft">Everything so far, largest first. Tap one to see its Expenses.</p>
          <Sheet pad={false}>
            <ul className="divide-y divide-sand">
              {payees.map((p, i) => {
                const expanded = open === p.key
                const listId = `payee-expenses-${i}`
                return (
                  <li key={p.key} className="flex flex-col">
                    <button
                      type="button"
                      aria-expanded={expanded}
                      aria-controls={expanded ? listId : undefined}
                      onClick={() => onOpen(expanded ? null : p.key)}
                      className={cx(
                        'focus-ring-inset flex min-h-touch w-full items-center gap-4 px-5 py-3.5 text-left transition-colors hover:bg-wash/50 active:bg-wash lg:px-7',
                        expanded && 'bg-wash/60',
                      )}
                    >
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className={cx('text-lg leading-snug font-semibold break-words text-ink-deep', p.key === '' && 'italic')}>{p.name}</span>
                        <span className="text-base text-ink-soft">
                          {p.count} {p.count === 1 ? 'Expense' : 'Expenses'}
                        </span>
                      </span>
                      <Amount value={p.total} size="sm" className="shrink-0 text-xl" />
                      <ChevronDown
                        aria-hidden="true"
                        className={cx('size-6 shrink-0 text-ink-soft transition-transform motion-reduce:transition-none', expanded && 'rotate-180')}
                        strokeWidth={2.25}
                      />
                    </button>
                    {expanded && (
                      <div className="border-t border-sand bg-wash/30 py-1 pl-2.5 lg:pl-6">
                        <div className="border-l-[3px] border-line/60">
                          <ExpenseList id={listId} expenses={p.expenses} members={members} categories={categories} today={today} onEdit={onEdit} />
                        </div>
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          </Sheet>
        </>
      )}
    </Section>
  )
}

type RepairState =
  | { kind: 'idle' }
  | { kind: 'running' }
  | { kind: 'done'; lines: string[]; warnings: string[] }
  | { kind: 'failed'; message: string }

/** Repair: run Bootstrap again and say what it put back (user story 64). */
function RepairButton({ onUnpaired }: { onUnpaired: () => void }) {
  const [state, setState] = useState<RepairState>({ kind: 'idle' })

  async function repair() {
    setState({ kind: 'running' })
    try {
      const book = currentBook()
      const report = await runBootstrap(fetch, book)
      setState({ kind: 'done', lines: repairSummary(report), warnings: repairWarnings(report) })
      void queryClient.invalidateQueries({ queryKey: readModelKey(book) })
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) return onUnpaired()
      setState({ kind: 'failed', message: err instanceof Error ? err.message : 'Could not reach the server.' })
    }
  }

  return (
    <>
      <Button icon={Wrench} variant="secondary" busy={state.kind === 'running'} disabled={state.kind === 'running'} onClick={() => void repair()} className="w-full">
        {state.kind === 'running' ? 'Repairing…' : 'Repair the Ledger and Drive folder'}
      </Button>
      <div role="status" className="empty:hidden">
        {state.kind === 'done' && (
          <ul className="flex flex-col gap-2 text-lg">
            {state.lines.map((line) => (
              <li key={line} className="flex items-start gap-3">
                <CircleCheck aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-mocha" strokeWidth={2.25} />
                {line}
              </li>
            ))}
            {state.warnings.map((warning) => (
              <li key={warning} className="flex items-start gap-3">
                <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-terracotta-ink" strokeWidth={2.25} />
                {warning}
              </li>
            ))}
          </ul>
        )}
        {state.kind === 'failed' && (
          <p className="flex items-start gap-3 text-lg font-medium text-terracotta-ink">
            <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />
            Repair failed: {state.message}
          </p>
        )}
      </div>
    </>
  )
}
