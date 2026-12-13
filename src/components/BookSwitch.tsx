import { BookOpen, CircleDashed, X } from 'lucide-react'
import { useState } from 'react'
import type { Member, ReadModel } from '../lib/api'
import { useCurrentBook, type BookId } from '../lib/book'
import { setBookNotice, useBookNotice } from '../lib/bookCannotOpen'
import { openBook, showsBookSwitch, switchableBooks } from '../lib/bookSwitch'

/**
 * The switch between Books in the header of Simple Mode and Admin Mode: one
 * button per Book the switch lists (bookSwitch.ts decides which), the open
 * one pressed. Tapping another opens it. Renders nothing when there is no
 * other Book, so a Household with only Family sees no change at all.
 *
 * Why a Book did not open is said under the switch, and the phone stays in
 * the Book it was in. Why the phone left a Book for Family (bookNotice) is
 * said here too, even when no other Book is left to switch to.
 */
export function BookSwitch({ model, member }: { model: Pick<ReadModel, 'books'>; member: Pick<Member, 'role'> }) {
  const open = useCurrentBook()
  const [opening, setOpening] = useState<BookId | null>(null)
  const [failed, setFailed] = useState<string | null>(null)
  const notice = useBookNotice()
  if (!showsBookSwitch(model)) return notice ? <LeftBook notice={notice} /> : null

  const choose = async (book: BookId) => {
    if (opening) return
    setOpening(book)
    setFailed(null)
    setBookNotice(null)
    try {
      await openBook(book, { role: member.role })
    } catch (err) {
      setFailed(err instanceof Error ? err.message : 'Could not open this Book.')
    } finally {
      setOpening(null)
    }
  }

  return (
    <nav aria-label="Books" className="flex flex-col gap-2">
      <ul className="flex flex-wrap gap-2">
        {switchableBooks(model).map((book) => {
          const pressed = book.id === open
          return (
            <li key={book.id}>
              <button
                type="button"
                aria-pressed={pressed}
                disabled={opening !== null}
                onClick={() => void choose(book.id)}
                className={
                  'inline-flex min-h-touch items-center gap-2 rounded-2xl px-4 py-2 text-lg font-semibold ' +
                  'outline-none focus-visible:ring-4 focus-visible:ring-olive-sage disabled:opacity-50 ' +
                  (pressed ? 'bg-mocha text-warm-white' : 'bg-sand text-mocha')
                }
              >
                {opening === book.id ? (
                  <CircleDashed aria-hidden="true" className="size-6 shrink-0 animate-spin" />
                ) : (
                  <BookOpen aria-hidden="true" className="size-6 shrink-0" />
                )}
                {book.name}
              </button>
            </li>
          )
        })}
      </ul>
      {failed && (
        <p role="alert" className="text-lg text-terracotta">
          {failed}
        </p>
      )}
      {notice && <LeftBook notice={notice} />}
    </nav>
  )
}

/** Why the phone is back in Family, until the Member dismisses it or opens a Book. */
function LeftBook({ notice }: { notice: string }) {
  return (
    <p role="alert" className="flex items-start gap-3 text-lg text-terracotta">
      <span className="min-w-0 flex-1 break-words">{notice}</span>
      <button
        type="button"
        aria-label="Dismiss"
        onClick={() => setBookNotice(null)}
        className="inline-flex size-touch shrink-0 items-center justify-center rounded-2xl text-mocha outline-none focus-visible:ring-4 focus-visible:ring-olive-sage"
      >
        <X aria-hidden="true" className="size-6" />
      </button>
    </p>
  )
}
