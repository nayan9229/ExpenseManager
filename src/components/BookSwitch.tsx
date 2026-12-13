import { BookOpen, CircleDashed } from 'lucide-react'
import { useState } from 'react'
import type { Member, ReadModel } from '../lib/api'
import { useCurrentBook, type BookId } from '../lib/book'
import { enterBook } from '../lib/bookResolver'
import { showsBookSwitch, switchableBooks } from '../lib/bookSwitch'
import { useBookLook } from './BookLook'

/**
 * The switch between Books in the header of Simple Mode and Admin Mode: one
 * button per Book the switch lists for `member`'s Role (bookSwitch.ts
 * decides which), the open one pressed in its accent. Tapping another opens
 * it and remembers it as the Member's last Book. Renders nothing when the
 * Role may open no other Book, so a kid, and a Household with only Family,
 * see no switch at all.
 */
export function BookSwitch({ model, member }: { model: Pick<ReadModel, 'books'>; member: Pick<Member, 'memberId' | 'role'> }) {
  const open = useCurrentBook()
  const { primaryButton } = useBookLook()
  const [opening, setOpening] = useState<BookId | null>(null)
  const [failed, setFailed] = useState<string | null>(null)
  if (!showsBookSwitch(model, member.role)) return null

  const choose = async (book: BookId) => {
    if (opening) return
    setOpening(book)
    setFailed(null)
    try {
      await enterBook(member.memberId, book)
    } catch (err) {
      setFailed(err instanceof Error ? err.message : 'Could not open this Book.')
    } finally {
      setOpening(null)
    }
  }

  return (
    <nav aria-label="Books" className="flex flex-col gap-2">
      <ul className="flex flex-wrap gap-2">
        {switchableBooks(model, member.role).map((book) => {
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
                  (pressed ? primaryButton : 'bg-sand text-mocha')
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
    </nav>
  )
}
