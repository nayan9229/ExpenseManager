/**
 * The Book resolver (spec: "On the device"; ADR-0005): which Book the
 * device opens for a Member. Opening the app, picking a Member, and the
 * Admin Mode lock handing back to another Member all ask it the same way:
 * that Member's last Book on this phone if it is still listed and their
 * Role may still open it, otherwise Family.
 *
 * Roles are enforced here, on the device, as Category visibility is: the
 * server cannot tell Members apart (ADR-0002).
 */
import { ApiError, type Member, type ReadModel } from './api'
import { memberAfterAdmin, startingMember } from './adminLock'
import { FAMILY_BOOK, setCurrentBook, type BookId } from './book'
import { openBook, switchableBooks } from './bookSwitch'
import { lastBookOf as rememberedLastBook, rememberLastBook, rememberedMemberId } from './device'
import { appQueue, queryClient, readModelKey, showKeptReadModel } from './readModel'

/** The last Book a Member used on this phone, or null when they have none. */
export type LastBookOf = (memberId: string) => BookId | null

/**
 * Whether `book` may be open for a Member with `role`: Family always, any
 * other Book only while the switch lists it for that Role. With no Member
 * selected only Family may be open.
 */
export function mayStayIn(model: Pick<ReadModel, 'books'>, role: Member['role'] | null, book: BookId): boolean {
  if (book === FAMILY_BOOK) return true
  if (role === null) return false
  return switchableBooks(model, role).some((choice) => choice.id === book)
}

/** The Book to open for `member` (null: no Member selected). */
export function resolveBook(model: Pick<ReadModel, 'books'>, member: Pick<Member, 'memberId' | 'role'> | null, lastBookOf: LastBookOf): BookId {
  if (member === null) return FAMILY_BOOK
  const last = lastBookOf(member.memberId)
  return last !== null && mayStayIn(model, member.role, last) ? last : FAMILY_BOOK
}

/**
 * The Book that must be open for the Member on screen (`role`; null on the
 * Member picker) while `open` is: `open` itself while their Role may open
 * it, otherwise Family. Checked on every render, so a kid picking their
 * name on a phone left in Home Build, a Role removed in the `Books` tab, or
 * the open Book's read answering that the Book is no longer in the list
 * (`readError`, while the copy on screen still lists it) all land in
 * Family.
 */
export function bookToShow(model: Pick<ReadModel, 'books'>, role: Member['role'] | null, open: BookId, readError?: unknown): BookId {
  const removed = readError instanceof ApiError && readError.code === 'UNKNOWN_BOOK'
  return !removed && mayStayIn(model, role, open) ? open : FAMILY_BOOK
}

/**
 * Who the Admin Mode lock hands the phone back to (the last non-Admin
 * Member, or nobody: the Member picker) and the Book it opens for them,
 * resolved for that Member as if they had just picked their name.
 */
export function afterAdminLock(
  members: Member[],
  lastNonAdminId: string | null,
  model: Pick<ReadModel, 'books'>,
  lastBookOf: LastBookOf,
): { member: Member | null; book: BookId } {
  const member = memberAfterAdmin(members, lastNonAdminId)
  return { member, book: resolveBook(model, member, lastBookOf) }
}

/** What opening a Book needs: `openBook`'s own (defaults: the app's query cache, Offline Queue and device settings). */
type OpenDeps = NonNullable<Parameters<typeof openBook>[1]>

/**
 * Opens `book` for `memberId` (null: no Member selected) and remembers it
 * as their last Book on this phone. A Book that cannot be opened is not
 * remembered and rejects, leaving the phone where it was; Family is made
 * the open Book even when it cannot be loaded, so a failure never leaves a
 * Member in a Book their Role may not open.
 */
export async function enterBook(memberId: string | null, book: BookId, deps: OpenDeps = {}): Promise<void> {
  try {
    await openBook(book, deps)
  } catch (err) {
    if (book !== FAMILY_BOOK) throw err
    setCurrentBook(FAMILY_BOOK)
  }
  if (memberId !== null) rememberLastBook(memberId, book, deps.store)
}

/**
 * A Member was picked, or the Admin Mode lock handed the phone to them
 * (null: back to the Member picker): opens the Book the resolver chooses
 * for them, from the list in `model`.
 */
export async function openFor(member: Member | null, model: Pick<ReadModel, 'books'>, deps: OpenDeps = {}): Promise<void> {
  const book = resolveBook(model, member, (memberId) => rememberedLastBook(memberId, deps.store))
  await enterBook(member?.memberId ?? null, book, { ...deps, role: deps.role ?? member?.role })
}

/**
 * The app opens: before the first screen, reopens the remembered Member's
 * last Book from what this phone kept of it (no network), when the list
 * kept with it still lets their Role open it. Otherwise the app opens in
 * Family, as it always has.
 */
export async function reopenLastBook({ client = queryClient, queue = appQueue(), store }: OpenDeps = {}): Promise<void> {
  const memberId = rememberedMemberId(store)
  const last = memberId === null ? null : rememberedLastBook(memberId, store)
  if (memberId === null || last === null || last === FAMILY_BOOK) return
  if (!(await showKeptReadModel(client, queue, last))) return
  const kept = client.getQueryData<ReadModel>(readModelKey(last))
  if (!kept) return
  if (resolveBook(kept, startingMember(kept.members, memberId), () => last) === last) setCurrentBook(last)
}
