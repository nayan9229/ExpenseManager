import { Mic, X } from 'lucide-react'
import { useEffect, useRef, useState, type RefObject } from 'react'
import type { BookKind, Category, Member } from '../lib/api'
import { setSpeechLanguage, speechLanguage, type SpeechLanguage } from '../lib/device'
import { visibleCategories, type ExpenseDraft } from '../lib/quickExpense'
import { failureMessage, listen, recognitionCtor } from '../lib/speech'
import { parseTranscript } from '../lib/voiceParser'
import { useBookLook } from './BookLook'
import { Chip, onDarkButton, useModalFocus } from './ui'

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ')

/** What a voice attempt hands to Quick Expense: a prefill and what was heard, or a one-line failure. */
export type VoiceResult = { kind: 'heard'; transcript: string; prefill: Partial<ExpenseDraft> } | { kind: 'failed'; message: string }

/** The UI is English; only the toggle names Hindi in its own script. */
const LANGUAGES: { lang: SpeechLanguage; label: string; example: string }[] = [
  { lang: 'en-IN', label: 'English', example: 'For example: “Paid 450 rupees for medicines by UPI”' },
  { lang: 'hi-IN', label: 'हिन्दी', example: 'Speak in Hindi, for example: 450 rupees for medicines by UPI' },
]

type Props = {
  member: Member
  categories: Category[]
  /** The open Book's kind: in a Whole Book only a spoken Category name sets the Category. */
  kind: BookKind
  onResult: (result: VoiceResult) => void
}

/**
 * The Simple Mode mic (spec: "Voice"): absent when the browser has no
 * speech recognition (iOS home-screen apps, older browsers), otherwise a
 * large mic button and the device's language toggle. Tapping starts
 * listening right in the tap handler and covers the screen with a large
 * listening state until a result, an error, or Cancel. Nothing is saved:
 * the result only prefills Quick Expense.
 */
export function VoiceEntry({ member, categories, kind, onResult }: Props) {
  const [ctor] = useState(() => recognitionCtor())
  const [lang, setLang] = useState<SpeechLanguage>(() => speechLanguage())
  const [listening, setListening] = useState(false)
  const cancelRef = useRef<(() => void) | null>(null)
  const micRef = useRef<HTMLButtonElement>(null)
  const look = useBookLook()

  // Leaving Simple Mode mid-listen (switch Member, unpair) stops the mic.
  useEffect(() => () => cancelRef.current?.(), [])

  if (!ctor) return null

  function start() {
    if (!ctor || cancelRef.current) return
    const attempt = listen({ ctor, lang })
    cancelRef.current = attempt.cancel
    setListening(true)
    void attempt.outcome.then((outcome) => {
      cancelRef.current = null
      setListening(false)
      if (outcome.kind === 'heard') {
        const prefill = parseTranscript(outcome.transcript, visibleCategories(categories, member.role), kind)
        onResult({ kind: 'heard', transcript: outcome.transcript, prefill })
      } else if (outcome.kind === 'failed') {
        onResult({ kind: 'failed', message: failureMessage(outcome.reason) })
      }
    })
  }

  function choose(next: SpeechLanguage) {
    setLang(next)
    setSpeechLanguage(next)
  }

  const current = LANGUAGES.find((l) => l.lang === lang) ?? LANGUAGES[0]!

  return (
    <section aria-label="Speak an Expense" className="flex flex-col gap-3">
      <button
        ref={micRef}
        type="button"
        onClick={start}
        className="focus-ring press flex min-h-touch items-center gap-4 rounded-sheet border-2 border-line bg-leaf p-3 pr-5 text-left text-xl font-semibold text-ink-deep hover:bg-wash/40"
      >
        {/* The mic takes the open Book's accent, like the Book's main action. */}
        <span aria-hidden="true" className={cx('flex size-14 shrink-0 items-center justify-center rounded-full', look.primaryButton)}>
          <Mic className="size-7" strokeWidth={2.25} />
        </span>
        Speak an Expense
      </button>
      <div className="flex items-center gap-3">
        <span aria-hidden="true" className="text-base text-ink-soft">
          Language
        </span>
        <div role="group" aria-label="Voice language" className="flex gap-2">
          {LANGUAGES.map((l) => (
            <Chip key={l.lang} lang={l.lang} selected={lang === l.lang} onClick={() => choose(l.lang)}>
              {l.label}
            </Chip>
          ))}
        </div>
      </div>

      {listening && <Listening language={current} restoreTo={micRef} onCancel={() => cancelRef.current?.()} />}
    </section>
  )
}

/**
 * The Listening sheet over the whole screen: the open Book named at the top
 * (so a word spoken here is plainly for this Book), the mic, what to say,
 * and Cancel, which has focus. Escape cancels too; Tab stays on Cancel.
 */
function Listening({
  language,
  restoreTo,
  onCancel,
}: {
  language: (typeof LANGUAGES)[number]
  restoreTo: RefObject<HTMLElement | null>
  onCancel: () => void
}) {
  const look = useBookLook()
  const ref = useRef<HTMLDivElement>(null)
  useModalFocus(ref, onCancel, restoreTo)

  return (
    <div
      ref={ref}
      role="dialog"
      aria-modal="true"
      aria-label="Listening"
      tabIndex={-1}
      className="safe-x fixed inset-0 z-50 flex flex-col overflow-y-auto bg-mocha pt-[max(1.75rem,env(safe-area-inset-top))] pb-[max(1.5rem,env(safe-area-inset-bottom))] text-warm-white outline-none"
    >
      <div className="mx-auto flex w-full max-w-md flex-1 flex-col gap-8">
        <p className="flex items-center gap-2.5 text-base font-semibold tracking-[0.08em] uppercase">
          <span aria-hidden="true" className={cx('h-5 w-1.5 rounded-full', look.mark === 'bg-mocha' ? 'bg-warm-white' : look.mark)} />
          {look.title ?? 'Family Expenses'}
        </p>

        <div className="flex flex-1 flex-col items-center justify-center gap-8 text-center">
          <span aria-hidden="true" className="relative flex size-36 items-center justify-center">
            <span className="absolute inset-0 animate-ping rounded-full border-2 border-warm-white/50 [animation-duration:1.8s] motion-reduce:hidden" />
            <span className="absolute -inset-3 rounded-full border border-warm-white/25" />
            <span className="relative flex size-36 items-center justify-center rounded-full bg-warm-white text-mocha">
              <Mic className="size-16" strokeWidth={2} />
            </span>
          </span>
          <p aria-live="assertive" className="font-figures text-[2.6rem] leading-none font-semibold">
            Listening…
          </p>
          <div className="flex flex-col gap-3 text-xl">
            <p>Say the amount, what it was for, and how you paid.</p>
            <p className="font-semibold">{language.example}</p>
            <p className="text-lg text-warm-white/85">
              Language: <span lang={language.lang}>{language.label}</span>
            </p>
          </div>
        </div>

        <button type="button" data-autofocus onClick={onCancel} className={cx(onDarkButton.solid, 'w-full')}>
          <X aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
          <span>Cancel</span>
        </button>
      </div>
    </div>
  )
}
