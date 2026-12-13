import { Book, BookOpen, X } from 'lucide-react'
import { useState } from 'react'
import type { Member, ReadModel } from '../lib/api'
import { useCurrentBook, type BookId } from '../lib/book'
import { setBookNotice, useBookNotice } from '../lib/bookCannotOpen'
import { enterBook } from '../lib/bookResolver'
import { showsBookSwitch, switchableBooks } from '../lib/bookSwitch'
import { useBookLook } from './BookLook'
import { Button } from './Button'
import { Notice, Spinner } from './ui'

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

/**
 * The switch between Books in the header of Simple Mode and Admin Mode: one
 * button per Book the switch lists for `member`'s Role (bookSwitch.ts
 * decides which), the open one pressed in its accent. Tapping another opens
 * it and remembers it as the Member's last Book. Renders nothing when the
 * Role may open no other Book, so a kid, and a Household with only Family,
 * see no switch at all.
 *
 * It is drawn as the tabs of a set of books: the open Book is the leaf laid
 * on top, with an open-book icon and a ribbon in its accent along its foot;
 * the others are closed books on the wash behind it.
 *
 * Why a Book did not open is said under the switch, and the phone stays in
 * the Book it was in. Why the phone left a Book for Family (bookNotice) is
 * said here too, even when no other Book is left to switch to.
 */
export function BookSwitch({ model, member }: { model: Pick<ReadModel, 'books'>; member: Pick<Member, 'memberId' | 'role'> }) {
  const open = useCurrentBook()
  const look = useBookLook()
  const [opening, setOpening] = useState<BookId | null>(null)
  const [failed, setFailed] = useState<string | null>(null)
  const notice = useBookNotice()
  if (!showsBookSwitch(model, member.role)) return notice ? <LeftBook notice={notice} /> : null

  const choose = async (book: BookId) => {
    if (opening) return
    setOpening(book)
    setFailed(null)
    setBookNotice(null)
    try {
      await enterBook(member.memberId, book, { role: member.role })
    } catch (err) {
      setFailed(err instanceof Error ? err.message : 'Could not open this Book.')
    } finally {
      setOpening(null)
    }
  }

  const books = switchableBooks(model, member.role)
  const openingName = books.find((b) => b.id === opening)?.name

  return (
    <nav aria-label="Books" className="flex w-full max-w-md flex-col gap-3">
      <ul className="flex flex-wrap gap-1 rounded-sheet bg-wash p-1">
        {books.map((book) => {
          const pressed = book.id === open
          const busy = opening === book.id
          const Icon = pressed ? BookOpen : Book
          return (
            <li key={book.id} className="flex min-w-fit flex-1">
              <button
                type="button"
                aria-pressed={pressed}
                aria-busy={busy || undefined}
                disabled={opening !== null}
                onClick={() => void choose(book.id)}
                className={cx(
                  'focus-ring press relative flex min-h-touch w-full items-center justify-center gap-2.5 overflow-hidden rounded-control px-4 text-lg',
                  'disabled:cursor-wait',
                  pressed
                    ? 'bg-leaf font-bold text-ink-deep shadow-sheet'
                    : cx('font-semibold text-mocha hover:bg-leaf/60', busy ? 'bg-leaf/70' : 'disabled:opacity-60'),
                )}
              >
                {busy ? (
                  <Spinner className="text-ink-soft" />
                ) : (
                  <Icon aria-hidden="true" className={cx('size-6 shrink-0', pressed ? look.headerText : 'text-ink-soft')} strokeWidth={2.25} />
                )}
                {book.name}
                {pressed && <span aria-hidden="true" className={cx('absolute inset-x-3 bottom-0 h-[5px] rounded-t-full', look.mark)} />}
              </button>
            </li>
          )
        })}
      </ul>
      {openingName && (
        <p role="status" className="px-1 text-base text-ink-soft">
          Opening {openingName}…
        </p>
      )}
      {failed && (
        <Notice role="alert" tone="alert">
          {failed}
        </Notice>
      )}
      {notice && <LeftBook notice={notice} />}
    </nav>
  )
}

/** Why the phone is back in Family, until the Member dismisses it or opens a Book. */
function LeftBook({ notice }: { notice: string }) {
  return (
    <Notice
      role="alert"
      tone="alert"
      boxed
      action={
        <Button icon={X} variant="secondary" onClick={() => setBookNotice(null)} className="self-start">
          Dismiss
        </Button>
      }
    >
      <span className="break-words">{notice}</span>
    </Notice>
  )
}
