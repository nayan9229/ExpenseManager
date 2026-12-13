/**
 * The building blocks every screen is made of. Each one carries a decision
 * from the design tokens in `src/app.css`, so a screen composes these rather
 * than repeating class strings.
 *
 * - Page: the column a screen lives in, with room for the notch.
 * - PageHeader: the Book's mark and name, the title, and a ledger double rule.
 * - Section: a titled part of a page.
 * - Sheet / Rows / Row: a leaf laid on the page, holding ruled rows.
 * - Notice: one line of status, success, alert or offline news.
 * - Amount: money in the book face with figures that line up.
 * - Chip, Field, ActionTile, Tag, Spinner, Meter.
 */
import { CircleAlert, CircleCheck, Info, LoaderCircle, WifiOff, type LucideIcon } from 'lucide-react'
import { useEffect, useRef } from 'react'
import type { ButtonHTMLAttributes, HTMLAttributes, InputHTMLAttributes, ReactNode, RefObject } from 'react'
import { formatRupees } from '../lib/rupees'
import { useBookLook } from './BookLook'
import { buttonBase } from './Button'

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

/* ------------------------------------------------------------------ Page */

type PageWidth = 'narrow' | 'wide'

/**
 * The column a screen lives in. `narrow` (every phone screen) is one readable
 * column; `wide` lets Admin Mode spread into two columns on a desktop.
 * Renders `<main>` unless `as` says otherwise (a dialog's inner column).
 */
export function Page({
  children,
  width = 'narrow',
  className,
  as: Tag = 'main',
  ...rest
}: { children: ReactNode; width?: PageWidth; as?: 'main' | 'div' } & HTMLAttributes<HTMLElement>) {
  return (
    <Tag
      className={cx(
        'safe-x safe-bottom mx-auto flex min-h-dvh w-full flex-col gap-7 pt-[max(1.75rem,env(safe-area-inset-top))]',
        width === 'narrow' ? 'max-w-md' : 'max-w-md lg:max-w-6xl lg:pt-12',
        className,
      )}
      {...rest}
    >
      {children}
    </Tag>
  )
}

/* ------------------------------------------------------------ PageHeader */

/**
 * The head of a page, like the head of a ledger page: the open Book's mark
 * (a short ribbon in its accent) and name, the title in the book face, any
 * lines below it, and a double rule. `back` puts a labelled Back button
 * before the title on a form. `mark` false hides the Book line (pairing,
 * before any Book is open).
 */
export function PageHeader({
  title,
  eyebrow,
  back,
  mark = true,
  children,
  trailing,
  size = 'page',
}: {
  title: ReactNode
  /** Overrides the Book name on the eyebrow line (e.g. "Admin Mode · Family"). */
  eyebrow?: ReactNode
  back?: ReactNode
  mark?: boolean
  /** Lines under the title (the Book switch, a subtitle). */
  children?: ReactNode
  /** Something at the right of the title row on wide screens (a small action). */
  trailing?: ReactNode
  size?: 'page' | 'form'
}) {
  return (
    <header className="double-rule flex flex-col gap-3 pb-5">
      {mark && <BookMark label={eyebrow} />}
      <div className="flex items-center gap-3">
        {back}
        <h1
          className={cx(
            'min-w-0 flex-1 font-figures font-semibold tracking-[-0.01em] text-ink-deep',
            size === 'page' ? 'text-[2.15rem] leading-[1.08]' : 'text-[1.7rem] leading-tight',
          )}
        >
          {title}
        </h1>
        {trailing}
      </div>
      {children}
    </header>
  )
}

/** The open Book's ribbon and name: the line that says which book this is. */
export function BookMark({ label }: { label?: ReactNode }) {
  const look = useBookLook()
  return (
    <p className={cx('flex items-center gap-2.5 text-base font-semibold tracking-[0.08em] uppercase', look.headerText)}>
      <span aria-hidden="true" className={cx('h-5 w-1.5 rounded-full', look.mark)} />
      {label ?? look.title ?? 'Family Expenses'}
    </p>
  )
}

/* --------------------------------------------------------------- Section */

/** A titled part of a page. `aside` sits at the right of the title (a count, a small action). */
export function Section({
  title,
  icon: Icon,
  aside,
  children,
  className,
  titleId,
  ...rest
}: {
  title: ReactNode
  icon?: LucideIcon
  aside?: ReactNode
  children: ReactNode
  titleId?: string
} & HTMLAttributes<HTMLElement>) {
  return (
    <section aria-labelledby={titleId} className={cx('flex flex-col gap-3', className)} {...rest}>
      <div className="flex items-baseline justify-between gap-3">
        <h2 id={titleId} className="flex items-center gap-2.5 font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">
          {Icon && <Icon aria-hidden="true" className="size-6 shrink-0 self-center text-ink-soft" strokeWidth={2} />}
          {title}
        </h2>
        {aside && <div className="shrink-0 text-base text-ink-soft">{aside}</div>}
      </div>
      {children}
    </section>
  )
}

/* ----------------------------------------------------------------- Sheet */

/** A leaf laid on the page. `pad` false when it holds Rows, which pad themselves. */
export function Sheet({
  children,
  pad = true,
  tone = 'leaf',
  className,
  ...rest
}: { children: ReactNode; pad?: boolean; tone?: 'leaf' | 'alert' } & HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cx(
        'overflow-hidden rounded-sheet',
        tone === 'leaf' ? 'bg-leaf shadow-sheet' : 'border-2 border-terracotta-ink bg-leaf',
        pad && 'p-5',
        className,
      )}
      {...rest}
    >
      {children}
    </div>
  )
}

/** Ruled rows inside a Sheet: a list with a sand hairline between items. */
export function Rows({ children, className, ...rest }: { children: ReactNode } & HTMLAttributes<HTMLUListElement>) {
  return (
    <ul className={cx('divide-y divide-sand', className)} {...rest}>
      {children}
    </ul>
  )
}

const rowBase = 'flex min-h-touch w-full items-center gap-4 px-5 py-3.5 text-left'

/**
 * One row of a Rows list. With `onClick` it is a full-width button (a tap
 * target as wide as the sheet) and the wash shows on press; without, plain.
 */
export function Row({
  children,
  onClick,
  className,
  label,
  ...rest
}: {
  children: ReactNode
  onClick?: () => void
  /** The button's accessible name when the visible text alone is not enough. */
  label?: string
} & Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'onClick'>) {
  return (
    <li className="flex">
      {onClick ? (
        <button
          type="button"
          onClick={onClick}
          aria-label={label}
          className={cx(rowBase, 'focus-ring-inset transition-colors hover:bg-wash/50 active:bg-wash', className)}
          {...rest}
        >
          {children}
        </button>
      ) : (
        <div className={cx(rowBase, className)}>{children}</div>
      )}
    </li>
  )
}

/* ---------------------------------------------------------------- Notice */

type Tone = 'info' | 'success' | 'alert' | 'offline'

const toneIcon: Record<Tone, LucideIcon> = { info: Info, success: CircleCheck, alert: CircleAlert, offline: WifiOff }
const toneText: Record<Tone, string> = {
  info: 'text-mocha',
  success: 'text-olive-ink', // replaced by the Book's own name colour in Notice
  alert: 'text-terracotta-ink',
  offline: 'text-mocha',
}

/**
 * One line of news: info, success, an alert, or being offline. `boxed` lays
 * it on a sheet with a coloured edge (for news that must not be missed);
 * otherwise it is a plain line with its icon. Pass `role` ("status" or
 * "alert") when screen readers should hear it as it appears.
 */
export function Notice({
  tone = 'info',
  icon,
  children,
  boxed = false,
  action,
  className,
  ...rest
}: {
  tone?: Tone
  icon?: LucideIcon
  children: ReactNode
  boxed?: boolean
  /** A button under the text, inside the box. */
  action?: ReactNode
} & HTMLAttributes<HTMLDivElement>) {
  const Icon = icon ?? toneIcon[tone]
  // Success takes the open Book's colour: olive is Family's alone.
  const look = useBookLook()
  // Spelled out in full so Tailwind generates each class.
  const markEdge = { olive: 'border-l-olive-sage', brass: 'border-l-brass', mocha: 'border-l-mocha' }[look.accent]
  const edge = { info: 'border-l-mocha', success: markEdge, alert: 'border-l-terracotta', offline: 'border-l-line' }[tone]
  const iconText = tone === 'success' ? look.headerText : toneText[tone]
  return (
    <div
      className={cx(
        'flex flex-col gap-3 text-lg',
        boxed && cx('rounded-control border-l-[6px] bg-leaf p-4 shadow-sheet', edge),
        className,
      )}
      {...rest}
    >
      <p className="flex items-start gap-3">
        <Icon aria-hidden="true" className={cx('mt-0.5 size-6 shrink-0', iconText)} strokeWidth={2.25} />
        <span className={cx('min-w-0', tone === 'alert' && !boxed && 'text-terracotta-ink font-medium')}>{children}</span>
      </p>
      {action}
    </div>
  )
}

/* ---------------------------------------------------------------- Amount */

/**
 * Money, in the book face with lining tabular figures so columns line up.
 * The rupee sign is set a little smaller and lighter than the figures.
 */
export function Amount({
  value,
  size = 'md',
  className,
}: {
  value: number
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'hero'
  className?: string
}) {
  const text = formatRupees(value)
  const sign = text.startsWith('₹') ? '₹' : text.startsWith('-₹') ? '-₹' : ''
  const sizes = {
    sm: 'text-lg',
    md: 'text-[1.4rem]',
    lg: 'text-[1.75rem]',
    xl: 'text-[2.25rem]',
    hero: 'text-[3.25rem] leading-none',
  }
  return (
    <span className={cx('font-figures font-semibold whitespace-nowrap text-ink-deep', sizes[size], className)}>
      {sign && <span className="mr-[0.08em] text-[0.72em] font-medium text-ink-soft">{sign}</span>}
      {text.slice(sign.length)}
    </span>
  )
}

/* ------------------------------------------------------------------ Chip */

/**
 * A choice among a few (Payment method, When, Paid by, language): a pressed
 * chip is filled mocha, the others outlined. At least 56px both ways.
 */
export function Chip({
  selected,
  children,
  className,
  type = 'button',
  ...rest
}: { selected: boolean; children: ReactNode } & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type={type}
      aria-pressed={selected}
      className={cx(
        'focus-ring press inline-flex min-h-touch min-w-touch items-center justify-center gap-2 rounded-control border-2 px-4 text-lg font-semibold',
        selected ? 'border-mocha bg-mocha text-warm-white' : 'border-line bg-leaf text-mocha hover:bg-wash/60',
        className,
      )}
      {...rest}
    >
      {children}
    </button>
  )
}

/* ----------------------------------------------------------------- Field */

/** The look of a text field; exported for inputs that need their own markup. */
export const inputClass =
  'focus-ring min-h-touch w-full rounded-control border-2 border-line bg-leaf px-4 text-xl text-ink-deep ' +
  'placeholder:text-ink-soft/80 aria-[invalid=true]:border-terracotta-ink disabled:opacity-60'

/** A labelled text field with an optional hint and error line under it. */
export function Field({
  label,
  hint,
  error,
  id,
  className,
  ...input
}: {
  label: ReactNode
  hint?: ReactNode
  error?: ReactNode
  id: string
} & InputHTMLAttributes<HTMLInputElement>) {
  const describedBy = [hint ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined
  return (
    <div className={cx('flex flex-col gap-2', className)}>
      <label htmlFor={id} className="text-lg font-semibold">
        {label}
      </label>
      <input id={id} aria-invalid={error ? true : undefined} aria-describedby={describedBy} className={inputClass} {...input} />
      {hint && (
        <p id={`${id}-hint`} className="text-base text-ink-soft">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} role="alert" className="flex items-start gap-2 text-lg font-medium text-terracotta-ink">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" />
          {error}
        </p>
      )}
    </div>
  )
}

/** A form part's heading ("Category", "Paid with"): smaller than a Section title. */
export function Label({ children, as: Tag = 'h2', id }: { children: ReactNode; as?: 'h2' | 'h3' | 'p'; id?: string }) {
  return (
    <Tag id={id} className="text-lg font-semibold text-ink-deep">
      {children}
    </Tag>
  )
}

/* ------------------------------------------------------------ ActionTile */

/**
 * One of the two big actions on the home screens (Scan Receipt, Quick
 * Expense). `primary` takes the open Book's accent; the other is a leaf.
 */
export function ActionTile({
  icon: Icon,
  children,
  hint,
  primary = false,
  className,
  ...rest
}: {
  icon: LucideIcon
  children: ReactNode
  hint?: ReactNode
  primary?: boolean
} & ButtonHTMLAttributes<HTMLButtonElement>) {
  const look = useBookLook()
  return (
    <button
      type="button"
      className={cx(
        'focus-ring press flex min-h-44 flex-col items-start justify-between gap-4 rounded-sheet p-5 text-left',
        primary ? cx(look.primaryButton, 'shadow-lift') : 'border-2 border-mocha bg-leaf text-ink-deep',
        className,
      )}
      {...rest}
    >
      <Icon aria-hidden="true" className="size-10" strokeWidth={1.75} />
      <span className="flex flex-col gap-1">
        <span className="font-figures text-[1.6rem] leading-[1.05] font-semibold">{children}</span>
        {hint && <span className="text-base opacity-90">{hint}</span>}
      </span>
    </button>
  )
}

/* ------------------------------------------------------------------- Tag */

/**
 * A short marker on a row: an Expense still on the phone, one that needs
 * attention, one to be paid back. Outlined, so a row never fills up with
 * colour.
 */
export function Tag({
  children,
  tone = 'plain',
  icon: Icon,
  wrap = false,
}: {
  children: ReactNode
  tone?: 'plain' | 'alert' | 'brass'
  icon?: LucideIcon
  /** Lets a long marker wrap onto a second line in a narrow row (the icon stays on the first). */
  wrap?: boolean
}) {
  const tones = {
    plain: 'border-line text-mocha',
    alert: 'border-terracotta-ink text-terracotta-ink',
    brass: 'border-brass text-brass-ink',
  }
  return (
    <span
      className={cx(
        'inline-flex gap-1.5 rounded-md border-[1.5px] px-2 py-0.5 text-base leading-snug font-medium',
        wrap ? 'items-start' : 'items-center whitespace-nowrap',
        tones[tone],
      )}
    >
      {Icon && <Icon aria-hidden="true" className={cx('size-4.5 shrink-0', wrap && 'mt-[0.2em]')} strokeWidth={2.25} />}
      {children}
    </span>
  )
}

/* --------------------------------------------------------------- Spinner */

/** The one spinner. Decorative: say what is happening in words next to it. */
export function Spinner({ className }: { className?: string }) {
  return <LoaderCircle aria-hidden="true" className={cx('size-6 shrink-0 animate-spin motion-reduce:animate-none', className)} />
}

/* ----------------------------------------------------------------- Meter */

/**
 * A bar for spend against a Budget: the Book's accent inside the Budget,
 * terracotta once over. `marker` draws a thin tick (e.g. where today's
 * share of the month would be). Decorative; say the numbers in words.
 */
export function Meter({ fraction, over, marker, size = 'md' }: { fraction: number; over: boolean; marker?: number; size?: 'sm' | 'md' }) {
  const look = useBookLook()
  return (
    <div aria-hidden="true" className={cx('relative w-full overflow-hidden rounded-full bg-sand/70', size === 'md' ? 'h-3.5' : 'h-2.5')}>
      <div className={cx('h-full rounded-full', over ? 'bg-terracotta' : look.mark)} style={{ width: `${Math.min(Math.max(fraction, 0), 1) * 100}%` }} />
      {marker !== undefined && marker > 0 && marker < 1 && (
        <div className="absolute inset-y-0 w-0.5 bg-ink-deep/70" style={{ left: `${marker * 100}%` }} />
      )}
    </div>
  )
}

/* ---------------------------------------------------------------- Dialog */

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

/**
 * What a modal dialog does with focus: focus moves in (to the control marked
 * `data-autofocus`, else the first one), Tab and Shift+Tab stay inside,
 * Escape calls `onEscape`, the page behind does not scroll, and on close
 * focus goes back to `restoreTo` (else to whatever had it before). Call it
 * in a component that is mounted only while the dialog is open; give the
 * dialog `tabIndex={-1}` so it can hold focus when it has no control.
 */
export function useModalFocus(ref: RefObject<HTMLElement | null>, onEscape: () => void, restoreTo?: RefObject<HTMLElement | null>) {
  const escape = useRef(onEscape)
  useEffect(() => {
    escape.current = onEscape
  })
  useEffect(() => {
    const node = ref.current
    if (!node) return
    const back = restoreTo?.current ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null)
    const controls = () => [...node.querySelectorAll<HTMLElement>(FOCUSABLE)]
    ;(node.querySelector<HTMLElement>('[data-autofocus]') ?? controls()[0] ?? node).focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        escape.current()
        return
      }
      if (e.key !== 'Tab') return
      const list = controls()
      const first = list[0]
      const last = list[list.length - 1]
      if (!first || !last) return e.preventDefault()
      const at = document.activeElement
      const outside = !node.contains(at)
      if (e.shiftKey ? at === first || outside : at === last || outside) {
        e.preventDefault()
        ;(e.shiftKey ? last : first).focus()
      }
    }
    document.addEventListener('keydown', onKey)
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = overflow
      if (back?.isConnected) back.focus({ preventScroll: true })
    }
  }, [ref, restoreTo])
}

const onDarkBase = buttonBase.replace(/\bfocus-ring\b/, 'focus-ring-light')

/**
 * Buttons (and links drawn as one) on a dark surface: the Receipt viewer and
 * the Listening sheet. `solid` is the main way out, `outline` any other;
 * both carry the light focus mark.
 */
export const onDarkButton = {
  solid: `${onDarkBase} bg-warm-white text-mocha hover:bg-leaf`,
  outline: `${onDarkBase} border-2 border-warm-white/85 text-warm-white hover:bg-warm-white/10`,
}
