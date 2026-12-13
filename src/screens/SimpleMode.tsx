import { Camera, Check, CircleCheck, Download, Keyboard, Trash2, Unplug, Users } from 'lucide-react'
import { useState } from 'react'
import { BookSwitch } from '../components/BookSwitch'
import { Button } from '../components/Button'
import { UpdateBanner } from '../components/UpdateBanner'
import { IosInstallSteps } from '../components/IosInstallSteps'
import { NEEDS_ATTENTION, OfflineQueuePanel, QueueBadge, SAVED_ON_PHONE } from '../components/OfflineQueuePanel'
import { ReceiptLightbox } from '../components/ReceiptLightbox'
import { ReceiptThumb } from '../components/ReceiptThumb'
import { VoiceEntry, type VoiceResult } from '../components/VoiceEntry'
import { ActionTile, Amount, Notice, Page, PageHeader, Rows, Section, Sheet, Tag } from '../components/ui'
import type { Category, Expense, Member, ReadModel } from '../lib/api'
import { useCurrentBook } from '../lib/book'
import { bookKind } from '../lib/bookList'
import { switchableBooks } from '../lib/bookSwitch'
import { receiptNumberLine } from '../lib/receipts'
import { dismissInstallHint, installHintDismissed } from '../lib/device'
import { canEdit } from '../lib/editExpense'
import { currentInstallPlatform, useInstallPrompt } from '../lib/installPrompt'
import { showsInstallHintInSimpleMode } from '../lib/pairing'
import { dayLabel, istToday } from '../lib/istDate'
import type { QueueState } from '../lib/db'
import { waitingStates } from '../lib/offlineQueue'
import { lastFive } from '../lib/quickExpense'
import { askTheAdminLine, lastHeardDisconnected } from '../lib/googleConnection'
import { useOfflineQueue } from '../lib/readModel'
import { formatRupees } from '../lib/rupees'

type Props = {
  member: Member
  members: Member[]
  categories: Category[]
  expenses: Expense[]
  /** The read model's list of Books, for the switch and the header. */
  bookList: Pick<ReadModel, 'books'>
  /** Why the read model's last load failed, or null when it loaded: the screen then shows the copy kept on the phone. */
  loadError: unknown
  /** The Expense just saved, for the confirmation line. */
  justSaved: Expense | null
  /** The Expense just deleted, for the confirmation line. */
  justDeleted?: Expense | null
  onScanReceipt: () => void
  onQuickExpense: () => void
  /** A voice attempt finished: open Quick Expense with its prefill or its one-line failure. */
  onVoice: (result: VoiceResult) => void
  /** Opens an Expense for edit or delete. */
  onEdit: (expense: Expense) => void
  onSwitch: () => void
}

/**
 * Simple Mode (GLOSSARY): greeting, the two giant cards, and the Member's
 * own last five Expenses, each one tappable to edit or delete it. The mic
 * shows only where the browser can listen.
 */
export function SimpleMode({
  member,
  members,
  categories,
  expenses,
  bookList,
  loadError,
  justSaved,
  justDeleted = null,
  onScanReceipt,
  onQuickExpense,
  onVoice,
  onEdit,
  onSwitch,
}: Props) {
  const voiceKind = bookKind(bookList, useCurrentBook())
  const today = istToday()
  const mine = lastFive(expenses, member.memberId)
  const queue = useOfflineQueue()
  const waiting = waitingStates(queue)
  const googleDisconnected = lastHeardDisconnected(loadError, queue)
  const [viewing, setViewing] = useState<Expense | null>(null)
  const book = useCurrentBook()

  return (
    <Page>
      <UpdateBanner />
      <PageHeader title={<>Hello, {member.name}.</>}>
        <BookSwitch model={bookList} member={member} />
      </PageHeader>

      {/* One calm line and no button: only the Admin can Reconnect, from Admin Mode. */}
      {googleDisconnected && (
        <Notice role="status" tone="offline" icon={Unplug} boxed>
          {askTheAdminLine(members)}
        </Notice>
      )}

      <div className="grid grid-cols-2 gap-3">
        <ActionTile icon={Camera} primary onClick={onScanReceipt} hint="Photo of the bill">
          Scan Receipt
        </ActionTile>
        <ActionTile icon={Keyboard} onClick={onQuickExpense} hint="Type the amount">
          Quick Expense
        </ActionTile>
      </div>

      <VoiceEntry member={member} categories={categories} kind={voiceKind} onResult={onVoice} />

      {/* Always in the page so screen readers hear it; it takes no room until there is news. */}
      <div role="status" className="empty:hidden">
        {justSaved && (
          <Notice tone="success" icon={CircleCheck} boxed>
            Saved {formatRupees(justSaved.amount)} for {justSaved.category}
            {waiting.get(justSaved.id) === 'pending' ? `. ${SAVED_ON_PHONE}.` : '.'}
          </Notice>
        )}
        {!justSaved && justDeleted && (
          <Notice tone="info" icon={Trash2} boxed>
            Deleted {formatRupees(justDeleted.amount)} for {justDeleted.category}.
          </Notice>
        )}
      </div>

      <InstallHint />

      <OfflineQueuePanel items={queue} expenses={expenses} book={book} openable={switchableBooks(bookList, member.role)} member={member} />

      <Section title="Your last five">
        {mine.length > 0 && <p className="-mt-1 text-lg text-ink-soft">Tap one to fix or delete it.</p>}
        {mine.length === 0 ? (
          <Sheet>
            <p className="text-lg">Nothing logged in the last 90 days. Tap Quick Expense to add one.</p>
          </Sheet>
        ) : (
          <Sheet pad={false}>
            <Rows>
              {mine.map((e) => (
                <ExpenseRow
                  key={e.id}
                  expense={e}
                  category={categories.find((c) => c.name === e.category)}
                  members={members}
                  member={member}
                  today={today}
                  waiting={waiting.get(e.id)}
                  onEdit={canEdit(member, e) ? () => onEdit(e) : undefined}
                  onViewReceipt={() => setViewing(e)}
                />
              ))}
            </Rows>
          </Sheet>
        )}
      </Section>

      <Button icon={Users} variant="secondary" onClick={onSwitch} className="mt-auto w-full">
        Switch Member
      </Button>

      {viewing && (
        <ReceiptLightbox
          fileId={viewing.driveFileId}
          driveViewUrl={viewing.driveViewUrl}
          title={`Receipt for ${formatRupees(viewing.amount)}, ${viewing.category}`}
          subtitle={receiptNumberLine(viewing)}
          onClose={() => setViewing(null)}
        />
      )}
    </Page>
  )
}

function ExpenseRow({
  expense,
  category,
  members,
  member,
  today,
  waiting,
  onEdit,
  onViewReceipt,
}: {
  expense: Expense
  category: Category | undefined
  members: Member[]
  member: Member
  today: string
  /** Set while a change to this Expense is still on the phone. */
  waiting?: QueueState | undefined
  /** Absent when this Member may not change it. */
  onEdit?: () => void
  /** Opens the ReceiptLightbox; only used when the Expense has a Receipt. */
  onViewReceipt: () => void
}) {
  const paidBy = expense.paidBy !== member.memberId ? (members.find((m) => m.memberId === expense.paidBy)?.name ?? 'Unknown') : null
  const body = (
    <>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex items-baseline justify-between gap-3">
          <span className="line-clamp-2 min-w-0 text-lg leading-snug font-semibold text-ink-deep">{expense.merchantNote || expense.category}</span>
          <Amount value={expense.amount} size="sm" className="shrink-0 text-xl" />
        </span>
        <span className="text-base text-ink-soft">
          {dayLabel(expense.expenseDate, today)}
          {expense.merchantNote ? ` · ${expense.category}` : ''}
        </span>
        {(expense.reimbursementStatus === 'pending' || paidBy || waiting) && (
          <span className="mt-1 flex flex-wrap items-center gap-2 text-base">
            {waiting && <QueueBadge state={waiting} />}
            {expense.reimbursementStatus === 'pending' && <Tag tone="brass">To be paid back</Tag>}
            {paidBy && <span className="text-ink-soft">Paid by {paidBy}</span>}
          </span>
        )}
      </span>
    </>
  )
  const row = 'flex min-h-touch min-w-0 flex-1 items-center gap-3 py-3.5 pr-4 text-left'
  return (
    <li className="flex items-center gap-3 pl-3">
      {expense.driveFileId ? (
        <ReceiptThumb
          fileId={expense.driveFileId}
          label={`View the Receipt for ${formatRupees(expense.amount)}, ${expense.category}`}
          onOpen={onViewReceipt}
        />
      ) : (
        /* Without a Receipt, the Category's emoji stands where the thumbnail would. */
        <span role="img" aria-label={expense.category} className="flex size-14 shrink-0 items-center justify-center rounded-control bg-wash text-[1.7rem]">
          {category?.emoji ?? '📦'}
        </span>
      )}
      {onEdit ? (
        <button
          type="button"
          onClick={onEdit}
          aria-label={`Edit ${formatRupees(expense.amount)} for ${expense.category}, ${dayLabel(expense.expenseDate, today)}${waiting ? `, ${waiting === 'pending' ? SAVED_ON_PHONE : NEEDS_ATTENTION}` : ''}`}
          className={row + ' focus-ring-inset transition-colors hover:bg-wash/40 active:bg-wash'}
        >
          {body}
        </button>
      ) : (
        <div className={row}>{body}</div>
      )}
    </li>
  )
}

/**
 * Install guidance for a device paired in the browser (a scanned QR link
 * skips the Gatekeeper and its install steps). On an iPhone: the "Add to
 * Home Screen" steps; Safari can clear a site's storage after a week without
 * use, and the Home Screen app keeps its own storage, so the app is better
 * installed and paired once more there. On Android: Chrome's Install button
 * while it is offered (the installed app shares Chrome's pairing). Shown
 * until dismissed on this device; never in the installed app itself.
 */
function InstallHint() {
  const [platform] = useState(() => currentInstallPlatform())
  const [dismissed, setDismissed] = useState(() => installHintDismissed())
  const prompt = useInstallPrompt()
  if (!showsInstallHintInSimpleMode({ platform, dismissed, promptAvailable: prompt.available })) return null
  const dismiss = () => {
    dismissInstallHint()
    setDismissed(true)
  }
  const hide = (
    <Button icon={Check} variant={platform === 'android' ? 'secondary' : 'primary'} onClick={dismiss} className="w-full">
      Got it, hide this
    </Button>
  )
  if (platform === 'ios-safari' || platform === 'ios-other-browser') {
    return (
      <IosInstallSteps
        platform={platform}
        afterInstall={
          <>
            Open <strong>Expenses</strong> from the Home Screen. It asks to be paired once more: ask the Admin for a Pair
            Code.
          </>
        }
      >
        <p className="text-base text-ink-soft">What you log here is saved either way.</p>
        {hide}
      </IosInstallSteps>
    )
  }
  return (
    <Sheet aria-labelledby="install-title" role="region" className="flex flex-col gap-3 text-lg">
      <h2 id="install-title" className="font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">
        Put the app on your home screen
      </h2>
      <p className="text-ink-soft">It opens like any other app and stays paired.</p>
      <Button
        icon={Download}
        onClick={() =>
          void prompt.install().then((outcome) => {
            if (outcome === 'accepted') dismiss()
          })
        }
        className="w-full"
      >
        Install the app
      </Button>
      {hide}
    </Sheet>
  )
}
