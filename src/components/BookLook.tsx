import { createContext, useContext, type ReactNode } from 'react'
import { useCurrentBook } from '../lib/book'
import { FAMILY_LOOK, bookLook, lookClasses, type BookLook } from '../lib/bookLook'
import { useReadModel } from '../lib/readModel'

const OpenBookLook = createContext<BookLook>(FAMILY_LOOK)

/**
 * Gives every screen of the paired app the open Book's name and accent,
 * from the open Book's read model, so a rename or a new accent in the
 * `Books` tab shows at the next read. Outside it (pairing) the app looks as
 * Family always has.
 */
export function BookLookProvider({ children }: { children: ReactNode }) {
  const book = useCurrentBook()
  const { data } = useReadModel()
  return <OpenBookLook.Provider value={bookLook(data ?? {}, book)}>{children}</OpenBookLook.Provider>
}

/** The open Book's header name (null: Family) and accent, with the classes it gives the header name and the primary buttons. */
export function useBookLook(): BookLook & ReturnType<typeof lookClasses> {
  const look = useContext(OpenBookLook)
  return { ...look, ...lookClasses(look.accent) }
}
