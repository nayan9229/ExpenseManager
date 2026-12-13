import { Check, CircleAlert, CloudOff, RotateCw, Trash2 } from 'lucide-react'
import { useState } from 'react'
import type { Expense } from '../lib/api'
import type { BookId } from '../lib/book'
import type { BookChoice } from '../lib/bookSwitch'
import type { QueueItem, QueueState } from '../lib/db'
import { refusalMessage, retryChoice } from '../lib/offlineQueue'
import { discardQueued, retryQueued } from '../lib/readModel'
import { formatRupees } from '../lib/rupees'
import { waitingView, type Viewer } from '../lib/waitingItems'
import { Button } from './Button'
import { Notice, Sheet, Tag } from './ui'

/** The badge copy (user stories 41, 42, 46). */
export const SAVED_ON_PHONE = 'Saved on phone, will sync when online'
export const NEEDS_ATTENTION = 'Needs attention'

/** The small badge on an Expense row whose change is still on the phone. */
export function QueueBadge({ state }: { state: QueueState }) {
  if (state === 'needs-attention') {
    return (
      <Tag tone="alert" icon={CircleAlert}>
        {NEEDS_ATTENTION}
      </Tag>
    )
  }
  return (
    <Tag icon={CloudOff} wrap>
      {SAVED_ON_PHONE}
    </Tag>
  )
}

/** What a queued item is about, in a few words. */
function describe(item: QueueItem, expenses: Expense[]): string {
  const known = item.kind === 'create' ? item.payload : expenses.find((e) => e.id === item.expenseId)
  const what = known ? `${formatRupees(known.amount)} for ${known.category}` : 'an Expense'
  if (item.kind === 'create') return `New expense: ${what}`
  if (item.kind === 'update') return `Change to ${what}`
  return `Delete of ${what}`
}

/** "1 change" / "3 changes". */
const changes = (n: number) => (n === 1 ? '1 change' : `${n} changes`)

/**
 * The items the server refused for good, each with its message and Retry
 * and Discard, so the queue never sticks silently (user story 46). Also a
 * one-line count of changes still waiting for signal.
 *
 * `items` is every Book's queue: the count covers every Book, the refused
 * items listed are those of `book`, the Book on screen (plus, in Family,
 * those of Books the Member cannot open), and a line names each other
 * Book that lists some. `openable` is the Books this Member can open, as
 * the switch lists them; `member` is the Member on screen (an item of a
 * Book they cannot open is shown only to the Member who logged it and to
 * the Admin).
 */
export function OfflineQueuePanel({
  items,
  expenses,
  book,
  openable,
  member,
}: {
  items: QueueItem[]
  expenses: Expense[]
  book: BookId
  openable: BookChoice[]
  member: Viewer
}) {
  const [busy, setBusy] = useState<number | null>(null)
  const { pending, refused, elsewhere } = waitingView(items, book, openable.map((b) => b.id), member)
  if (items.length === 0) return null

  async function act(seq: number, action: () => Promise<void>) {
    setBusy(seq)
    try {
      await action()
    } finally {
      setBusy(null)
    }
  }

  return (
    <section aria-label="Saved on this phone" className="flex flex-col gap-3">
      {pending > 0 && (
        <Notice role="status" tone="offline" icon={CloudOff} boxed>
          {changes(pending)} saved on phone, will sync when online.
        </Notice>
      )}
      {elsewhere.map(({ book: where, count }) => (
        <Notice key={where} role="status" tone="alert" boxed>
          {changes(count)} in {openable.find((b) => b.id === where)?.name ?? 'Family'} {count === 1 ? 'needs' : 'need'} attention.
        </Notice>
      ))}
      {refused.map((item) => {
        const seq = item.seq ?? 0
        const choice = retryChoice(item)
        return (
          <Sheet key={seq} role="alert" tone="alert" className="flex flex-col gap-4">
            <div className="flex flex-col gap-1.5">
              <p className="flex items-center gap-2.5 text-lg font-bold text-terracotta-ink">
                <CircleAlert aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
                {NEEDS_ATTENTION}
              </p>
              <p className="text-xl leading-snug font-semibold text-ink-deep">{describe(item, expenses)}</p>
              {item.book !== book && <p className="text-lg text-ink-soft">Logged in another Book.</p>}
              <p className="text-lg break-words">{refusalMessage(item)}</p>
            </div>
            <div className="flex flex-wrap gap-3">
              <Button
                icon={choice.force ? Check : RotateCw}
                busy={busy === seq}
                disabled={busy !== null}
                onClick={() => void act(seq, () => retryQueued(seq, { force: choice.force }))}
                className="grow basis-40"
              >
                {busy === seq ? 'Sending…' : choice.label}
              </Button>
              <Button
                icon={Trash2}
                variant="secondary"
                disabled={busy !== null}
                onClick={() => void act(seq, () => discardQueued(seq))}
                className="grow basis-40"
              >
                Discard
              </Button>
            </div>
          </Sheet>
        )
      })}
    </section>
  )
}
