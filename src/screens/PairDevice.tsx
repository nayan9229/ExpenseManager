import { useQuery } from '@tanstack/react-query'
import { RotateCw, Smartphone, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { encode } from 'uqr'
import { Button } from '../components/Button'
import { Notice, Page, Sheet, Spinner, useModalFocus } from '../components/ui'
import { ApiError, getPairToken } from '../lib/api'
import { countdown, formatPairCode } from '../lib/pairing'
import { PlainHeader } from './Gatekeeper'

/**
 * The Admin's pairing modal (user story 2): the QR link and the Pair Code
 * for the device being paired, how long the code still works, Refresh, and
 * the install-first hint. A new code is fetched by itself when the shown one
 * runs out. Rendered over Admin Mode, so the Admin lock closes it too.
 *
 * Pairing belongs to the Household, not to the open Book, so the head is
 * neutral. The QR code and the Pair Code sit together on one leaf, the
 * thing the other phone looks at.
 */
export function PairDevice({ onClose, onUnpaired }: { onClose: () => void; onUnpaired: () => void }) {
  const token = useQuery({
    queryKey: ['pairToken'],
    queryFn: () => getPairToken(),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  })
  const now = useNow()
  const left = token.data ? countdown(token.data.expiresAt, now) : null

  const unpaired = token.error instanceof ApiError && token.error.status === 401
  useEffect(() => {
    if (unpaired) onUnpaired()
  }, [unpaired, onUnpaired])

  // The shown code ran out: fetch the next one, once per code, so a phone
  // clock running ahead of the server cannot loop.
  const expiredAt = left?.expired ? token.data?.expiresAt : undefined
  const renewedFor = useRef<string | undefined>(undefined)
  const refetch = token.refetch
  useEffect(() => {
    if (expiredAt === undefined || renewedFor.current === expiredAt) return
    renewedFor.current = expiredAt
    void refetch()
  }, [expiredAt, refetch])

  const dialog = useRef<HTMLDivElement>(null)
  // Focus moves in (to Close), Tab stays inside, Escape closes, focus goes back to Pair a device.
  useModalFocus(dialog, onClose)

  return (
    <div
      ref={dialog}
      tabIndex={-1}
      role="dialog"
      aria-modal="true"
      aria-labelledby="pair-title"
      className="fixed inset-0 z-50 overflow-y-auto overscroll-contain bg-warm-white outline-none"
    >
      <Page as="div">
        <PlainHeader
          kicker="Admin"
          size="form"
          title={<span id="pair-title">Pair a device</span>}
          trailing={
            <Button icon={X} variant="secondary" onClick={onClose} className="shrink-0">
              Close
            </Button>
          }
        />

        <Notice tone="info" icon={Smartphone} boxed>
          <span className="font-semibold text-ink-deep">Install the app first, then pair inside it.</span>
        </Notice>

        <Sheet className="flex flex-col items-center gap-5 py-6">
          {token.data ? (
            <>
              <QrCodeImage value={token.data.url} />
              <div className="flex w-full flex-col items-center gap-1.5 border-t border-sand pt-5">
                <p className="text-base font-semibold tracking-[0.08em] text-ink-soft uppercase">Pair Code</p>
                <p
                  aria-label={`Pair Code ${token.data.pairCode.split('').join(' ')}`}
                  className="font-mono text-[2.6rem] leading-tight font-bold tracking-[0.06em] whitespace-nowrap text-ink-deep select-all min-[400px]:text-5xl"
                >
                  {formatPairCode(token.data.pairCode)}
                </p>
                <p role="timer" aria-live="off" className="text-lg text-ink-soft">
                  {left && !left.expired ? (
                    <>
                      Works for <strong className="font-semibold text-ink-deep tabular-nums">{left.label}</strong> more
                    </>
                  ) : (
                    'Getting a new code…'
                  )}
                </p>
              </div>
            </>
          ) : token.isError && !unpaired ? (
            <Notice role="alert" tone="alert" className="w-full py-10">
              Could not get a Pair Code. Check the connection and try again.
            </Notice>
          ) : (
            <p aria-live="polite" className="flex min-h-[240px] items-center justify-center gap-3 text-lg">
              <Spinner />
              Getting a Pair Code…
            </p>
          )}
        </Sheet>

        <Button
          icon={RotateCw}
          variant="secondary"
          busy={token.isFetching}
          disabled={token.isFetching}
          onClick={() => void token.refetch()}
          className="w-full"
        >
          {token.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>

        <p className="text-lg">
          <strong className="text-ink-deep">iPhone:</strong> add the app to the Home Screen (Share, then Add to Home Screen), open it, and
          type the code. <strong className="text-ink-deep">Android:</strong> scan the QR code with the camera, or type the code. The code
          works on any number of devices until it runs out.
        </p>
      </Page>
    </div>
  )
}

/** Ticks once a second for the countdown. */
function useNow(): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])
  return now
}

/**
 * The QR link as an SVG drawn from uqr's module matrix (no canvas, no
 * network). Mocha on Warm White with the standard four-module quiet zone;
 * crisp at any size, and never wider than 240px.
 */
function QrCodeImage({ value }: { value: string }) {
  const { size, path } = useMemo(() => {
    const qr = encode(value, { ecc: 'M', border: 4 })
    let d = ''
    qr.data.forEach((row, y) =>
      row.forEach((dark, x) => {
        if (dark) d += `M${x} ${y}h1v1h-1z`
      }),
    )
    return { size: qr.size, path: d }
  }, [value])
  return (
    <svg
      role="img"
      aria-label="QR code that opens the app and pairs it"
      viewBox={`0 0 ${size} ${size}`}
      shapeRendering="crispEdges"
      className="aspect-square w-full max-w-[240px] rounded-control bg-warm-white"
    >
      <rect width={size} height={size} className="fill-warm-white" />
      <path d={path} className="fill-mocha" />
    </svg>
  )
}
