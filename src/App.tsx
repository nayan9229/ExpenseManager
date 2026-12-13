import { Check, CircleCheck, CircleDashed, Info, Mic, RefreshCw, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BookLookProvider } from './components/BookLook'
import { Button } from './components/Button'
import type { VoiceResult } from './components/VoiceEntry'
import { ApiError, getSessionState, type Expense } from './lib/api'
import { setBusy } from './lib/appUpdate'
import { FAMILY_BOOK, currentBook, useCurrentBook } from './lib/book'
import { leaveRefusedBook } from './lib/bookCannotOpen'
import { afterAdminLock, bookToShow, enterBook, openFor } from './lib/bookResolver'
import { forgetMember, lastBookOf, rememberMember, rememberedMemberId } from './lib/device'
import { takePairToken } from './lib/installPrompt'
import { backgroundTimer, startingMember } from './lib/adminLock'
import { monthOf, type Month } from './lib/month'
import type { ExpenseDraft } from './lib/quickExpense'
import { reconnectOutcomeMessage, type ReconnectOutcome } from './lib/googleConnection'
import { queryClient, readModelKey, setRoleOnScreen, useReadModel } from './lib/readModel'
import { afterReconnect, landedReconnectOutcome, useGoogleConnection } from './lib/reconnect'
import { AdminMode } from './screens/AdminMode'
import { Gatekeeper } from './screens/Gatekeeper'
import { PairDevice } from './screens/PairDevice'
import { MemberPicker } from './screens/MemberPicker'
import { EditExpense } from './screens/EditExpense'
import { QuickExpense } from './screens/QuickExpense'
import { ScanReceipt } from './screens/ScanReceipt'
import { SimpleMode } from './screens/SimpleMode'

type Boot =
  | { status: 'checking' }
  | { status: 'unpaired' }
  | { status: 'paired' }
  | { status: 'unreachable' }

/** A read model kept on the device (ticket 09) means this phone was paired and has something to show. */
const hasKeptReadModel = () => queryClient.getQueryData(readModelKey(currentBook())) !== undefined

/**
 * Boot: ask the `pair` function whether this device holds a Session, then
 * show the Gatekeeper or the paired app. A paired device sees a neutral
 * splash while the answer is on its way and never the Gatekeeper; one with
 * a kept read model opens straight away (offline too) while it is asked.
 */
export default function App() {
  const [boot, setBoot] = useState<Boot>(() => (hasKeptReadModel() ? { status: 'paired' } : { status: 'checking' }))

  const check = useCallback(async () => {
    try {
      const { paired } = await getSessionState()
      // Already paired: a QR link's pairToken has nothing to do; drop it from the address.
      if (paired) takePairToken()
      setBoot({ status: paired ? 'paired' : 'unpaired' })
    } catch {
      // The server did not answer (offline, or a platform error). Not the
      // Gatekeeper: a paired phone must never be asked to pair again. With
      // a kept read model it is still useful.
      setBoot({ status: hasKeptReadModel() ? 'paired' : 'unreachable' })
    }
  }, [])

  useEffect(() => {
    void check()
  }, [check])

  // Back from Google's screen: say how the Reconnect ended, above whatever
  // this device shows. That can be the Gatekeeper: an iPhone's Home Screen
  // app may finish Google's screen in a browser window that is not paired.
  const [reconnect, setReconnect] = useState<ReconnectOutcome | null>(() => landedReconnectOutcome())

  const screen = () => {
    switch (boot.status) {
      case 'checking':
        return <Splash label="Opening…" />
      case 'unpaired':
        return <Gatekeeper onPaired={() => setBoot({ status: 'paired' })} />
      case 'paired':
        return (
          <BookLookProvider>
            <PairedApp onUnpaired={() => setBoot({ status: 'unpaired' })} />
          </BookLookProvider>
        )
      case 'unreachable':
        return (
          <Unreachable
            onRetry={() => {
              setBoot({ status: 'checking' })
              void check()
            }}
          />
        )
    }
  }

  return (
    <>
      {/* Whether this device is paired decides the words, so it waits until that is known. */}
      {reconnect && (boot.status === 'paired' || boot.status === 'unpaired') && (
        <ReconnectNotice outcome={reconnect} paired={boot.status === 'paired'} onDismiss={() => setReconnect(null)} />
      )}
      {screen()}
    </>
  )
}

const noticeLook = {
  good: { role: 'status', icon: CircleCheck, color: 'text-olive-sage' },
  plain: { role: 'status', icon: Info, color: 'text-brass' },
  bad: { role: 'alert', icon: TriangleAlert, color: 'text-terracotta' },
} as const

/**
 * How the Reconnect this page came back from ended (spec user stories 15,
 * 16, 19, 21 to 24). On a paired device a success names the Google account
 * once the status call has returned it, reloads the read model and nudges
 * the Offline Queue. It offers no Reconnect action: that is Admin Mode's.
 */
function ReconnectNotice({ outcome, paired, onDismiss }: { outcome: ReconnectOutcome; paired: boolean; onDismiss: () => void }) {
  const reconnected = paired && outcome === 'reconnected'
  const { check } = useGoogleConnection({ enabled: reconnected })
  const email = check.state === 'known' && check.status.connected ? check.status.email : null
  const message = reconnectOutcomeMessage(outcome, { paired, email })
  const look = noticeLook[message.tone]

  useEffect(() => {
    if (reconnected) void afterReconnect()
  }, [reconnected])

  return (
    <div className="mx-auto w-full max-w-md px-5 pt-5">
      <section role={look.role} className="flex flex-col gap-4 rounded-3xl border-4 border-sand bg-warm-white p-5">
        <p className="flex items-start gap-3 text-lg">
          <look.icon aria-hidden="true" className={`mt-0.5 size-7 shrink-0 ${look.color}`} />
          <span className="min-w-0 break-words">{message.text}</span>
        </p>
        <Button icon={Check} variant="secondary" onClick={onDismiss} className="w-full">
          OK
        </Button>
      </section>
    </div>
  )
}

type View =
  | { kind: 'home'; justSaved: Expense | null; justDeleted?: Expense | null }
  /** `prefill` comes from a due Recurring Rule in Admin Mode. */
  | { kind: 'quickExpense'; voice?: VoiceResult; prefill?: Partial<ExpenseDraft> }
  | { kind: 'scanReceipt' }
  /** Edit or delete one Expense; Admin Mode opens any Expense here. */
  | { kind: 'edit'; expense: Expense }

/** Where Admin Mode is: the month shown, the Member filter, and the Payee whose Expenses are open (by `payeeKey`). */
type AdminView = { month: Month; filter: string | null; openPayee: string | null }

/** Admin Mode as it opens: this month, every Member, no Payee open. */
const freshAdminView = (): AdminView => ({ month: monthOf(new Date()), filter: null, openPayee: null })

/**
 * A paired device: Bootstrap once, load the read model, then either the
 * remembered Member's Simple Mode or the Member picker. A 401 means the
 * Session is gone (secret rotated): back to the Gatekeeper.
 *
 * An Admin who passes the PIN gets Admin Mode for as long as the app stays
 * open, and is never remembered: a reload, Switch Member, or five minutes
 * in the background asks for the PIN again (ADR-0002). The last non-Admin
 * Member is kept in memory so the lock returns the device to them.
 *
 * The Book follows the Member (bookResolver.ts): picking a Member and the
 * lock handing back open that Member's last Book if their Role may still
 * open it, else Family; the Member picker is shown in Family; and no
 * Member is ever shown a Book their Role may not open.
 */
function PairedApp({ onUnpaired }: { onUnpaired: () => void }) {
  const model = useReadModel()
  const [memberId, setMemberId] = useState<string | null>(() => rememberedMemberId())
  const [lastNonAdminId, setLastNonAdminId] = useState<string | null>(() => rememberedMemberId())
  const [adminId, setAdminId] = useState<string | null>(null)
  const [adminView, setAdminView] = useState<AdminView>(freshAdminView)
  const [view, setView] = useState<View>({ kind: 'home', justSaved: null })
  /** The Admin's pairing modal, drawn over Admin Mode; closed whenever Admin Mode closes. */
  const [pairOpen, setPairOpen] = useState(false)

  const unpaired = model.error instanceof ApiError && model.error.status === 401
  useEffect(() => {
    if (unpaired) onUnpaired()
  }, [unpaired, onUnpaired])
  // Each view starts at the top, like a new page.
  useEffect(() => {
    window.scrollTo(0, 0)
  }, [view.kind])
  // A new version never reloads the app over a form or the pairing modal.
  useEffect(() => {
    setBusy(view.kind !== 'home' || pairOpen)
    return () => setBusy(false)
  }, [view.kind, pairOpen])

  // Five minutes in the background closes Admin Mode (user story 12).
  const members = model.data?.members
  const membersRef = useRef(members)
  membersRef.current = members
  const bookListRef = useRef(model.data)
  bookListRef.current = model.data
  useEffect(() => {
    if (adminId === null) return
    const timer = backgroundTimer()
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') {
        timer.hidden(Date.now())
      } else if (timer.visible(Date.now())) {
        const back = afterAdminLock(membersRef.current ?? [], lastNonAdminId, bookListRef.current ?? {}, (id) => lastBookOf(id))
        setAdminId(null)
        setPairOpen(false)
        setMemberId(back.member?.memberId ?? null)
        if (back.member) rememberMember(back.member.memberId)
        setView({ kind: 'home', justSaved: null })
        void enterBook(back.member?.memberId ?? null, back.book, { role: back.member?.role }).catch(() => {})
      }
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [adminId, lastNonAdminId])

  // A Member is never shown a Book their Role may not open: a kid on a phone
  // left in Home Build, a Role or a Book taken out of the Books tab, and the
  // Member picker all go back to Family. Forms are left to finish.
  const open = useCurrentBook()
  const onScreen = model.data ? (model.data.members.find((m) => m.memberId === adminId && m.role === 'admin') ?? startingMember(model.data.members, memberId)) : null
  const leaving = model.data !== undefined && view.kind === 'home' && bookToShow(model.data, onScreen?.role ?? null, open, model.error) !== open
  // Every load of the shared read model is for the Member on screen: only
  // while the Admin is, may it Bootstrap a Book other than Family.
  const roleOnScreen = onScreen?.role ?? null
  useLayoutEffect(() => setRoleOnScreen(roleOnScreen), [roleOnScreen])
  useEffect(() => {
    if (leaving) void enterBook(null, FAMILY_BOOK).catch(() => {})
  }, [leaving])
  // The open Book refused on a read (no longer in the list, its kind
  // changed, its folder out of reach): back to Family, saying why.
  const listed = model.data
  useEffect(() => {
    if (model.error) void leaveRefusedBook(model.error, { book: open, books: listed })
  }, [model.error, open, listed])

  if (model.isPending) return <Splash label="Loading the Household…" />
  // A failed background refetch (after a save) keeps the data on screen.
  if (model.isError && !model.data) return <LoadFailed error={model.error} onRetry={() => void model.refetch()} />

  const { ledgerUrl } = model.data
  const admin = model.data.members.find((m) => m.memberId === adminId && m.role === 'admin')
  const current = admin ?? startingMember(model.data.members, memberId)
  if (current && leaving) return <Splash label="Opening Family…" />
  if (!current) {
    return (
      <MemberPicker
        members={model.data.members}
        ledgerUrl={ledgerUrl}
        onSelect={(member) => {
          setView({ kind: 'home', justSaved: null })
          if (member.role === 'admin') {
            // PIN typed: Admin Mode until the app closes or locks. Not remembered.
            setAdminId(member.memberId)
            setAdminView(freshAdminView())
          } else {
            rememberMember(member.memberId)
            setMemberId(member.memberId)
            setLastNonAdminId(member.memberId)
          }
          void openFor(member, model.data).catch(() => {})
        }}
      />
    )
  }
  const home = (done: Partial<Extract<View, { kind: 'home' }>> = {}) => setView({ kind: 'home', justSaved: null, ...done })
  const switchMember = () => {
    forgetMember()
    setAdminId(null)
    setPairOpen(false)
    setMemberId(null)
    home()
  }
  if (view.kind === 'edit') {
    return (
      <EditExpense
        member={current}
        model={model.data}
        expense={view.expense}
        onSaved={(expense) => home({ justSaved: expense })}
        onDeleted={(expense) => home({ justDeleted: expense })}
        onCancel={() => home()}
        onUnpaired={onUnpaired}
      />
    )
  }
  if (view.kind === 'quickExpense') {
    return (
      <QuickExpense
        member={current}
        model={model.data}
        prefill={view.prefill ?? (view.voice?.kind === 'heard' ? view.voice.prefill : undefined)}
        notice={view.voice && <VoiceNotice result={view.voice} />}
        onSaved={(expense) => home({ justSaved: expense })}
        onCancel={() => home()}
        onUnpaired={onUnpaired}
      />
    )
  }
  if (view.kind === 'scanReceipt') {
    return (
      <ScanReceipt
        member={current}
        model={model.data}
        onSaved={(expense) => home({ justSaved: expense })}
        onCancel={() => home()}
        onUnpaired={onUnpaired}
      />
    )
  }
  if (current.role === 'admin') {
    return (
      <>
        <AdminMode
          member={current}
          model={model.data}
          month={adminView.month}
          onMonth={(month) => setAdminView((v) => ({ ...v, month }))}
          filter={adminView.filter}
          onFilter={(filter) => setAdminView((v) => ({ ...v, filter }))}
          openPayee={adminView.openPayee}
          onOpenPayee={(openPayee) => setAdminView((v) => ({ ...v, openPayee }))}
          justSaved={view.justSaved}
          justDeleted={view.justDeleted ?? null}
          onQuickExpense={(prefill) => setView({ kind: 'quickExpense', prefill })}
          onScanReceipt={() => setView({ kind: 'scanReceipt' })}
          onEdit={(expense) => setView({ kind: 'edit', expense })}
          onPairDevice={() => setPairOpen(true)}
          onSwitch={switchMember}
          onUnpaired={onUnpaired}
        />
        {pairOpen && <PairDevice onClose={() => setPairOpen(false)} onUnpaired={onUnpaired} />}
      </>
    )
  }
  return (
    <SimpleMode
      member={current}
      members={model.data.members}
      categories={model.data.categories}
      expenses={model.data.expenses}
      bookList={model.data}
      loadError={model.error}
      justSaved={view.justSaved}
      justDeleted={view.justDeleted}
      onScanReceipt={() => setView({ kind: 'scanReceipt' })}
      onQuickExpense={() => setView({ kind: 'quickExpense' })}
      onVoice={(voice) => setView({ kind: 'quickExpense', voice })}
      onEdit={(expense) => setView({ kind: 'edit', expense })}
      onSwitch={switchMember}
    />
  )
}

/** What voice entry heard (so a misheard word is easy to spot), or why it failed. */
function VoiceNotice({ result }: { result: VoiceResult }) {
  if (result.kind === 'failed') {
    return (
      <p role="alert" className="flex items-start gap-3 text-lg text-terracotta">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-7 shrink-0" />
        {result.message}
      </p>
    )
  }
  return (
    <p role="status" className="flex items-start gap-3 rounded-2xl bg-sand p-4 text-lg">
      <Mic aria-hidden="true" className="mt-0.5 size-7 shrink-0 text-olive-sage" />
      <span>
        Heard “{result.transcript}”. Check it and tap Save.
      </span>
    </p>
  )
}

function Splash({ label }: { label: string }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-5 py-10">
      <p className="text-base font-semibold uppercase tracking-wide text-olive-sage">Family Expenses</p>
      <p aria-live="polite" className="flex items-center gap-3 text-xl">
        <CircleDashed aria-hidden="true" className="size-8 shrink-0 animate-spin text-brass" />
        {label}
      </p>
    </main>
  )
}

function Unreachable({ onRetry }: { onRetry: () => void }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col gap-8 px-5 py-10">
      <header className="flex flex-col gap-2">
        <p className="text-base font-semibold uppercase tracking-wide text-olive-sage">Family Expenses</p>
        <h1 className="text-3xl font-bold leading-tight">Could not reach the server</h1>
      </header>
      <p role="alert" className="flex items-start gap-3 text-xl text-terracotta">
        <TriangleAlert aria-hidden="true" className="mt-1 size-8 shrink-0" />
        Check the connection and try again.
      </p>
      <Button icon={RefreshCw} onClick={onRetry} className="w-full">
        Try again
      </Button>
    </main>
  )
}

/** The read model (or Bootstrap before it) failed with a definite answer. */
function LoadFailed({ error, onRetry }: { error: Error; onRetry: () => void }) {
  const misconfigured = error instanceof ApiError && error.code === 'SERVER_MISCONFIGURED'
  const title = misconfigured ? 'The server is not set up yet' : 'Could not load the Household'
  const hint = misconfigured
    ? 'The Admin needs to finish the setup guide and add the Google settings to the deployment.'
    : 'Check the connection and try again.'
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col gap-8 px-5 py-10">
      <header className="flex flex-col gap-2">
        <p className="text-base font-semibold uppercase tracking-wide text-olive-sage">Family Expenses</p>
        <h1 className="text-3xl font-bold leading-tight">{title}</h1>
      </header>
      <p role="alert" className="flex items-start gap-3 text-xl text-terracotta">
        <TriangleAlert aria-hidden="true" className="mt-1 size-8 shrink-0" />
        {hint}
      </p>
      <p className="break-words rounded-2xl bg-sand p-4 text-base">{error.message}</p>
      <Button icon={RefreshCw} onClick={onRetry} className="w-full">
        Try again
      </Button>
    </main>
  )
}
