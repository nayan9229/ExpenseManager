import { CircleAlert, Download, EllipsisVertical, Hash, KeyRound } from 'lucide-react'
import { useEffect, useRef, useState, type ComponentProps, type FormEvent, type ReactNode } from 'react'
import { Button } from '../components/Button'
import { IosInstallSteps } from '../components/IosInstallSteps'
import { inputClass, Notice, Page, PageHeader, Sheet } from '../components/ui'
import { ApiError, pairDevice, pairWithCode } from '../lib/api'
import { currentInstallPlatform, takePairToken, useInstallPrompt } from '../lib/installPrompt'
import { formatPairCode, normalisePairCode, PAIR_CODE_LENGTH, type InstallPlatform } from '../lib/pairing'

/** Which field an attempt came from; `link` is the `pairToken` of a QR link. */
type Source = 'pairCode' | 'accessCode' | 'link'

type Attempt = { status: 'idle' } | { status: 'pairing'; source: Source } | { status: 'failed'; source: Source; message: string }

const WRONG_CODE = "That code didn't work"
const STALE_LINK = 'That pairing link has expired. Ask the Admin for a new code and type it here.'
const SHORT_CODE = `A Pair Code has ${PAIR_CODE_LENGTH} letters and numbers`
const UNREACHABLE = 'Could not reach the server. Check the connection and try again.'

/**
 * The Pair Code field: the shared field look, set large and spaced in a
 * fixed-width face so it reads like the code on the Admin's screen.
 */
const codeInputClass =
  'focus-ring min-h-touch w-full rounded-control border-2 border-line bg-leaf px-3 py-2.5 text-center font-mono ' +
  'text-[1.9rem] font-bold tracking-[0.12em] text-ink-deep uppercase placeholder:font-normal placeholder:text-ink-soft/70 ' +
  'aria-[invalid=true]:border-terracotta-ink disabled:opacity-60'

/**
 * The screen an unpaired device sees (GLOSSARY: Gatekeeper). It pairs with
 * a Pair Code (typed, or the `pairToken` of the Admin's QR link, taken from
 * the address on load) or the Household Access Code, and explains how to
 * install the app on this phone first.
 *
 * Laid out as the front page of the Household's book: the app's name, the
 * one thing to do here, then the Pair Code on a leaf of its own as the main
 * way in, and the Access Code below it as the quieter other way.
 */
export function Gatekeeper({ onPaired }: { onPaired: () => void }) {
  const [pairCode, setPairCode] = useState('')
  const [accessCode, setAccessCode] = useState('')
  const [attempt, setAttempt] = useState<Attempt>({ status: 'idle' })
  const pairField = useRef<HTMLInputElement>(null)
  const accessField = useRef<HTMLInputElement>(null)
  const [platform] = useState<InstallPlatform>(() => currentInstallPlatform())

  async function tryPairing(source: Source, code: string) {
    setAttempt({ status: 'pairing', source })
    try {
      if (source === 'accessCode') await pairDevice(code)
      else await pairWithCode(code)
      onPaired()
    } catch (err) {
      const wrong = err instanceof ApiError && err.status === 401
      const message = !wrong ? UNREACHABLE : source === 'link' ? STALE_LINK : WRONG_CODE
      setAttempt({ status: 'failed', source, message })
      if (source === 'accessCode') accessField.current?.focus()
      else pairField.current?.focus()
    }
  }

  // A QR link opens the app as /?pairToken=CODE: pair with it straight away.
  useEffect(() => {
    const token = takePairToken()
    if (token === null) return
    setPairCode(formatPairCode(token))
    void tryPairing('link', token)
    // Once on load; tryPairing only touches setters and refs.
  }, [])

  function submitPairCode(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const code = normalisePairCode(pairCode)
    if (code.length < PAIR_CODE_LENGTH) {
      setAttempt({ status: 'failed', source: 'pairCode', message: SHORT_CODE })
      pairField.current?.focus()
      return
    }
    void tryPairing('pairCode', code)
  }

  function submitAccessCode(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const code = accessCode.trim()
    if (!code) {
      accessField.current?.focus()
      return
    }
    void tryPairing('accessCode', code)
  }

  const pairing = attempt.status === 'pairing'
  const failedOn = (source: 'pairCode' | 'accessCode') =>
    attempt.status === 'failed' && (attempt.source === source || (source === 'pairCode' && attempt.source === 'link'))
  const clearFailure = () => {
    if (attempt.status === 'failed') setAttempt({ status: 'idle' })
  }
  const busyOn = (source: 'pairCode' | 'accessCode') =>
    attempt.status === 'pairing' && (attempt.source === source || (source === 'pairCode' && attempt.source === 'link'))

  return (
    <Page>
      <PlainHeader kicker="Family Expenses" title="Pair this phone">
        <p className="text-lg">Type the Pair Code shown on the Admin's phone, or the Household Access Code. You only do this once.</p>
      </PlainHeader>

      <InstallHint platform={platform} />

      <Sheet className="flex flex-col gap-4">
        <form onSubmit={submitPairCode} noValidate className="flex flex-col gap-4">
          <div className="flex flex-col gap-2">
            <label className="flex flex-col gap-2">
              <span className="font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">Pair Code</span>
              <input
                ref={pairField}
                name="pairCode"
                type="text"
                inputMode="text"
                value={pairCode}
                placeholder="XXXX-XXXX"
                onChange={(e) => {
                  setPairCode(formatPairCode(e.target.value))
                  clearFailure()
                }}
                disabled={pairing}
                autoComplete="off"
                autoCapitalize="characters"
                autoCorrect="off"
                spellCheck={false}
                enterKeyHint="go"
                aria-invalid={failedOn('pairCode')}
                aria-describedby="pair-code-error"
                className={codeInputClass}
              />
            </label>
            <ErrorLine id="pair-code-error">{failedOn('pairCode') && attempt.status === 'failed' && attempt.message}</ErrorLine>
          </div>
          <Button type="submit" icon={Hash} busy={busyOn('pairCode')} disabled={pairing} className="w-full">
            {busyOn('pairCode') ? 'Pairing…' : 'Pair with this code'}
          </Button>
        </form>
      </Sheet>

      <form onSubmit={submitAccessCode} noValidate className="flex flex-col gap-4 border-t border-sand pt-6">
        <div className="flex flex-col gap-2">
          <label className="flex flex-col gap-2">
            <span className="text-lg font-semibold text-ink-deep">Or the Household Access Code</span>
            <input
              ref={accessField}
              name="accessCode"
              type="text"
              value={accessCode}
              onChange={(e) => {
                setAccessCode(e.target.value)
                clearFailure()
              }}
              disabled={pairing}
              autoComplete="off"
              autoCapitalize="none"
              autoCorrect="off"
              spellCheck={false}
              enterKeyHint="go"
              aria-invalid={failedOn('accessCode')}
              aria-describedby="access-code-error"
              className={`${inputClass} tracking-wide`}
            />
          </label>
          <ErrorLine id="access-code-error">{failedOn('accessCode') && attempt.status === 'failed' && attempt.message}</ErrorLine>
        </div>
        <Button type="submit" variant="secondary" icon={KeyRound} busy={busyOn('accessCode')} disabled={pairing} className="w-full">
          {busyOn('accessCode') ? 'Pairing…' : 'Pair with the Access Code'}
        </Button>
      </form>
    </Page>
  )
}

/**
 * The head of a page where no Book is open yet (pairing, the boot splash
 * and its errors, the Admin's pairing sheet): a neutral eyebrow, in no
 * Book's colour, over the usual title and double rule.
 */
export function PlainHeader({ kicker, ...header }: { kicker: ReactNode } & Omit<ComponentProps<typeof PageHeader>, 'mark' | 'eyebrow'>) {
  return (
    <div className="flex flex-col gap-3">
      <PlainMark>{kicker}</PlainMark>
      <PageHeader mark={false} {...header} />
    </div>
  )
}

/** The neutral eyebrow: a sand ribbon and quiet ink, the shape of a Book's mark without its colour. */
export function PlainMark({ children }: { children: ReactNode }) {
  return (
    <p className="flex items-center gap-2.5 text-base font-semibold tracking-[0.08em] text-ink-soft uppercase">
      <span aria-hidden="true" className="h-5 w-1.5 rounded-full bg-sand" />
      {children}
    </p>
  )
}

/**
 * The error line under a field. Always in the page, so screen readers hear
 * it as it fills; it takes no room until there is an error.
 */
function ErrorLine({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} role="alert" aria-live="assertive" className="text-lg font-medium text-terracotta-ink">
      {children && (
        <span className="flex items-start gap-2">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" strokeWidth={2.25} />
          {children}
        </span>
      )}
    </p>
  )
}

/**
 * Install first, then pair inside the installed app (spec "Simple Mode",
 * user stories 4 and 5). An iPhone home-screen app keeps its own storage,
 * apart from Safari, so a Session made in Safari is not there; Android's
 * installed app shares Chrome's cookies, so pairing in either is enough.
 */
function InstallHint({ platform }: { platform: InstallPlatform }) {
  const prompt = useInstallPrompt()
  const [outcome, setOutcome] = useState<'accepted' | 'dismissed' | null>(null)

  if (platform === 'installed' || platform === 'other') return null

  if (platform === 'ios-safari' || platform === 'ios-other-browser') {
    return (
      <IosInstallSteps
        platform={platform}
        afterInstall={
          <>
            Open <strong>Expenses</strong> from the Home Screen and type the Pair Code there.
          </>
        }
      >
        {platform === 'ios-safari' && (
          <p className="text-base text-ink-soft">Pairing here in Safari does not carry over to the Home Screen app.</p>
        )}
      </IosInstallSteps>
    )
  }
  // Android
  return (
    <section aria-labelledby="install-title" className="flex flex-col gap-3 text-lg">
      <h2 id="install-title" className="font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">
        Put the app on your home screen
      </h2>
      {prompt.available ? (
        <Button icon={Download} variant="secondary" onClick={() => void prompt.install().then(setOutcome)} className="w-full">
          Install the app
        </Button>
      ) : outcome === 'accepted' ? (
        <Notice role="status" tone="success">
          Installed. Pair here or in the app: on Android both share the pairing.
        </Notice>
      ) : (
        <p>
          Open the browser menu{' '}
          <EllipsisVertical role="img" aria-label="menu" className="inline size-6 align-text-bottom text-ink-deep" strokeWidth={2.25} /> and
          tap <strong>Install app</strong> or <strong>Add to Home screen</strong>. Pairing here also pairs the installed app.
        </p>
      )}
    </section>
  )
}
