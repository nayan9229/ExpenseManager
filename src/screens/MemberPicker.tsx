import { ArrowLeft, Delete, ExternalLink, LockKeyhole } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../components/Button'
import { Notice, Page, PageHeader } from '../components/ui'
import type { Member } from '../lib/api'
import { verifyPin } from '../lib/pin'

type Props = {
  members: Member[]
  ledgerUrl: string
  onSelect: (member: Member) => void
}

type View = { kind: 'tiles' } | { kind: 'pin'; member: Member } | { kind: 'pinNotSet'; member: Member }

/**
 * One large tile per Member (user stories 9, 10, 14). A Member without a
 * PIN is selected on one tap; a Member with a PIN (every Admin) types it
 * on a large keypad, checked against `pinHash` on the device (ADR-0002).
 * An Admin whose PIN is still blank in the Ledger is told so (story 13).
 *
 * The header carries the open Book's mark and name, as Simple Mode shows
 * it: "Family Expenses" in Family, where the picker normally opens, and
 * never Family's name while another Book is still open.
 */
export function MemberPicker({ members, ledgerUrl, onSelect }: Props) {
  const [view, setView] = useState<View>({ kind: 'tiles' })

  function tap(member: Member) {
    if (member.pinHash !== null) {
      setView({ kind: 'pin', member })
    } else if (member.role === 'admin') {
      setView({ kind: 'pinNotSet', member })
    } else {
      onSelect(member)
    }
  }

  const back = () => setView({ kind: 'tiles' })

  if (view.kind === 'pin') {
    return <PinEntry member={view.member} onBack={back} onVerified={() => onSelect(view.member)} />
  }
  if (view.kind === 'pinNotSet') {
    return <AdminPinNotSet member={view.member} ledgerUrl={ledgerUrl} onBack={back} />
  }

  return (
    <Page>
      <PageHeader title="Who are you?" />

      {members.length === 0 ? (
        <NoMembers ledgerUrl={ledgerUrl} />
      ) : (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {members.map((member) => (
            <li key={member.memberId} className="flex">
              <MemberTile member={member} onTap={() => tap(member)} />
            </li>
          ))}
        </ul>
      )}
    </Page>
  )
}

function MemberTile({ member, onTap }: { member: Member; onTap: () => void }) {
  const locked = member.pinHash !== null
  return (
    <button
      type="button"
      onClick={onTap}
      aria-label={locked ? `${member.name}, PIN required` : member.name}
      className={
        'focus-ring press flex min-h-touch w-full flex-col items-center gap-3 rounded-sheet bg-leaf px-4 pt-6 pb-5 ' +
        'shadow-sheet transition-colors hover:bg-wash/40 active:bg-wash'
      }
    >
      <Avatar member={member} size="lg" />
      <span className="flex flex-col items-center gap-1">
        <span className="text-xl leading-tight font-semibold text-ink-deep">{member.name}</span>
        {/* Which tiles ask for a PIN, said in words as well as by the lock. */}
        <span className={'flex items-center gap-1.5 text-base text-ink-soft ' + (locked ? '' : 'invisible')}>
          <LockKeyhole aria-hidden="true" className="size-4.5 shrink-0" strokeWidth={2.25} />
          PIN
        </span>
      </span>
    </button>
  )
}

/** The Member's initial on their own colour, in whichever ink reads on it. */
function Avatar({ member, size }: { member: Member; size: 'lg' | 'md' }) {
  return (
    <span
      aria-hidden="true"
      style={{
        backgroundColor: member.avatarColor,
        color: textOn(member.avatarColor),
      }}
      className={
        'flex shrink-0 items-center justify-center rounded-full bg-mocha font-figures font-semibold ' +
        (size === 'lg' ? 'size-20 text-[2.6rem]' : 'size-14 text-[1.8rem]')
      }
    >
      {initialOf(member.name)}
    </span>
  )
}

function NoMembers({ ledgerUrl }: { ledgerUrl: string }) {
  return (
    <Notice role="alert" tone="alert" boxed action={<OpenLedgerButton ledgerUrl={ledgerUrl} />}>
      The Ledger has no Members yet. Add one on the Members tab.
    </Notice>
  )
}

function AdminPinNotSet({ member, ledgerUrl, onBack }: { member: Member; ledgerUrl: string; onBack: () => void }) {
  return (
    <Page>
      <PageHeader title="Admin PIN not set" trailing={<Avatar member={member} size="md" />} />

      <Notice role="alert" tone="alert" boxed action={<OpenLedgerButton ledgerUrl={ledgerUrl} />}>
        {member.name} has no PIN in the Ledger yet. Open it, find the Members tab, type a 4-digit PIN in the PIN_Code cell, then come back
        and tap the avatar again.
      </Notice>

      <Button icon={ArrowLeft} variant="secondary" onClick={onBack} className="mt-auto w-full">
        Back
      </Button>
    </Page>
  )
}

function OpenLedgerButton({ ledgerUrl }: { ledgerUrl: string }) {
  return (
    <Button
      icon={ExternalLink}
      disabled={ledgerUrl === ''}
      onClick={() => window.open(ledgerUrl, '_blank', 'noopener,noreferrer')}
      className="w-full"
    >
      Open the Ledger
    </Button>
  )
}

const PIN_LENGTH = 4
const KEYS = ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as const

function PinEntry({ member, onBack, onVerified }: { member: Member; onBack: () => void; onVerified: () => void }) {
  const [digits, setDigits] = useState('')
  const [wrong, setWrong] = useState(false)
  const [checking, setChecking] = useState(false)

  async function press(digit: string) {
    if (checking) return
    setWrong(false)
    const next = digits + digit
    setDigits(next)
    if (next.length < PIN_LENGTH) return
    setChecking(true)
    const ok = await verifyPin(member, next)
    setChecking(false)
    if (ok) {
      onVerified()
    } else {
      setWrong(true)
      setDigits('')
    }
  }

  function erase() {
    if (checking) return
    setWrong(false)
    setDigits((d) => d.slice(0, -1))
  }

  const keyBase =
    'focus-ring press flex h-20 items-center justify-center rounded-control font-figures text-[2.1rem] ' +
    'font-semibold text-ink-deep select-none disabled:opacity-55'
  const key = keyBase + ' bg-wash'

  return (
    <Page>
      <PageHeader title={<>PIN for {member.name}</>} trailing={<Avatar member={member} size="md" />} />

      <div className="flex flex-col items-center gap-3">
        <div role="img" aria-label={`${digits.length} of ${PIN_LENGTH} digits entered`} className="flex justify-center gap-6 py-2">
          {Array.from({ length: PIN_LENGTH }, (_, i) => (
            <span
              key={i}
              aria-hidden="true"
              className={
                'size-5 rounded-full border-[3px] transition-colors ' +
                (wrong ? 'border-terracotta-ink' : 'border-mocha') +
                (i < digits.length ? ' bg-mocha' : ' bg-transparent')
              }
            />
          ))}
        </div>

        <p role="alert" aria-live="assertive" className="min-h-7 text-center text-lg font-medium text-terracotta-ink">
          {wrong && 'Wrong PIN. Try again.'}
        </p>
      </div>

      <div role="group" aria-label="PIN keypad" className="grid grid-cols-3 gap-3">
        {KEYS.map((k) => (
          <button key={k} type="button" disabled={checking} onClick={() => void press(k)} className={key}>
            {k}
          </button>
        ))}
        <span aria-hidden="true" />
        <button type="button" disabled={checking} onClick={() => void press('0')} className={key}>
          0
        </button>
        <button
          type="button"
          disabled={checking}
          onClick={erase}
          aria-label="Erase last digit"
          className={keyBase + ' border-2 border-line'}
        >
          <Delete aria-hidden="true" className="size-8" strokeWidth={2} />
        </button>
      </div>

      <Button icon={ArrowLeft} variant="secondary" onClick={onBack} className="mt-auto w-full">
        Back
      </Button>
    </Page>
  )
}

function initialOf(name: string): string {
  const first = Array.from(name.trim())[0]
  return first ? first.toUpperCase() : '?'
}

/** The two inks an initial can take (app.css `--color-warm-white`, `--color-ink-deep`). */
const LIGHT_INK = '#F3EDE1'
const DARK_INK = '#2B2019'

/** WCAG relative luminance of a `#rrggbb` colour (linearised sRGB). */
function luminance(hex: string): number | null {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex.trim())
  if (!m) return null
  const [r, g, b] = [m[1], m[2], m[3]].map((c) => {
    const v = parseInt(c ?? '00', 16) / 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * (r ?? 0) + 0.7152 * (g ?? 0) + 0.0722 * (b ?? 0)
}

const contrast = (a: number, b: number) => (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)

/**
 * Warm White or deep ink, whichever has the higher contrast on the avatar
 * colour (WCAG, on linear luminance). On the palette's fills that is Warm
 * White on olive (4.3:1) and terracotta (4.1:1) and deep ink on brass
 * (4.6:1) and sand: each past 3:1 for an initial this large and bold.
 */
function textOn(hex: string): string {
  const bg = luminance(hex)
  if (bg === null) return LIGHT_INK
  const light = luminance(LIGHT_INK) ?? 1
  const dark = luminance(DARK_INK) ?? 0
  return contrast(bg, light) >= contrast(bg, dark) ? LIGHT_INK : DARK_INK
}
