import { BookOpen, CircleDashed } from 'lucide-react'
import { useState } from 'react'
import type { ReadModel } from '../lib/api'
import { useCurrentBook, type BookId } from '../lib/book'
import { openBook, showsBookSwitch, switchableBooks } from '../lib/bookSwitch'

/**
 * The switch between Books in the header of Simple Mode and Admin Mode: one
 * button per Book the switch lists (bookSwitch.ts decides which), the open
 * one pressed. Tapping another opens it. Renders nothing when there is no
 * other Book, so a Household with only Family sees no change at all.
 */
export function BookSwitch({ model }: { model: Pick<ReadModel, 'books'> }) {
  const open = useCurrentBook()
  const [opening, setOpening] = useState<BookId | null>(null)
  const [failed, setFailed] = useState<string | null>(null)
  if (!showsBookSwitch(model)) return null

  const choose = async (book: BookId) => {
    if (opening) return
    setOpening(book)
    setFailed(null)
    try {
      await openBook(book)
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
    </nav>
  )
}
