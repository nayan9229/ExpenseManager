import { LoaderCircle, type LucideIcon } from 'lucide-react'
import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { useBookLook } from './BookLook'

/**
 * - primary: the one main action of a screen, in the open Book's accent.
 * - secondary: any other action, drawn in ink outline so it reads on the page and on a sheet.
 * - danger: confirming a delete, in terracotta.
 * - danger-outline: offering a delete that a confirmation will follow; outlined so it never outweighs Save.
 * - quiet: a small way out (Cancel, Back, Not now) that should not compete.
 */
type Variant = 'primary' | 'secondary' | 'danger' | 'danger-outline' | 'quiet'

type ButtonProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> & {
  /** Every action carries an icon next to its label. */
  icon: LucideIcon
  /** The visible label. Icons alone are not enough for the parents. */
  children: ReactNode
  variant?: Variant
  /** Shows a spinner in place of the icon and marks the button busy. */
  busy?: boolean
}

/** Shared look of every button and of the few links drawn as one (Open in Google Drive). */
export const buttonBase =
  'focus-ring press inline-flex min-h-touch min-w-touch items-center justify-center gap-3 rounded-control px-6 py-3 ' +
  'text-lg font-bold leading-tight select-none ' +
  'disabled:cursor-not-allowed disabled:opacity-55'

export const buttonVariants: Record<Exclude<Variant, 'primary'>, string> = {
  secondary: 'border-2 border-mocha bg-transparent text-mocha hover:bg-wash/60',
  danger: 'bg-terracotta-ink text-warm-white hover:brightness-110',
  'danger-outline': 'border-2 border-terracotta-ink bg-transparent text-terracotta-ink hover:bg-wash/60',
  quiet: 'bg-transparent text-mocha underline decoration-sand decoration-2 underline-offset-[6px] hover:decoration-mocha',
}

/**
 * The one button primitive. At least 56px tall and wide, labelled, with an
 * icon, so it reads at arm's length on a phone. A primary button takes the
 * open Book's accent (Family's stays mocha).
 */
export function Button({ icon: Icon, children, variant = 'primary', busy = false, className = '', type = 'button', ...rest }: ButtonProps) {
  const { primaryButton } = useBookLook()
  const look = variant === 'primary' ? `${primaryButton} shadow-sheet hover:brightness-110` : buttonVariants[variant]
  return (
    <button type={type} aria-busy={busy || undefined} className={`${buttonBase} ${look} ${className}`} {...rest}>
      {busy ? (
        <LoaderCircle aria-hidden="true" className="size-6 shrink-0 animate-spin motion-reduce:animate-none" strokeWidth={2.25} />
      ) : (
        <Icon aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
      )}
      <span>{children}</span>
    </button>
  )
}
