import { CircleAlert, ExternalLink, FileText, RotateCw, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { ApiError } from '../lib/api'
import { loadReceiptView, type ReceiptView } from '../lib/receipts'
import { Spinner, onDarkButton, useModalFocus } from './ui'

type Props = {
  /** The Expense's Drive file ID. */
  fileId: string
  /** The Expense's Drive link, for PDFs and the oversize fallback. */
  driveViewUrl: string
  /** Read out with the dialog, e.g. "Receipt for ₹450, Groceries". */
  title: string
  /** "No. 004521/A" under the title, when the Expense has a Receipt Number. */
  subtitle?: string | null
  onClose: () => void
}

type Shown = { state: 'loading' } | { state: 'error'; message: string } | { state: 'ready'; view: ReceiptView; urls: Urls }
type Urls = { image?: string; thumb?: string }

function messageFor(err: unknown): string {
  if (err instanceof TypeError) return 'No internet. Try again when you are online.'
  if (err instanceof ApiError) {
    if (err.status === 404) return 'This receipt is no longer in Google Drive.'
    if (err.status === 401) return 'This phone needs pairing again. Close this and reopen the app.'
  }
  return 'The receipt could not be loaded. Please try again.'
}

/**
 * Full-screen Receipt viewer (spec "Receipt viewing", ADR-0003). Photos
 * fill the screen and can be pinch-zoomed; PDFs show Drive's first-page
 * thumbnail; Receipts over the proxy's 4 MB cap show the thumbnail and an
 * "Open in Google Drive" button. Close is a labelled 56px button at the top.
 */
export function ReceiptLightbox({ fileId, driveViewUrl, title, subtitle, onClose }: Props) {
  const [shown, setShown] = useState<Shown>({ state: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let live = true
    const made: string[] = []
    setShown({ state: 'loading' })
    loadReceiptView(fileId, driveViewUrl)
      .then((view) => {
        if (!live) return
        const urls: Urls = {}
        const url = (b: Blob) => {
          const u = URL.createObjectURL(b)
          made.push(u)
          return u
        }
        if (view.kind === 'image') urls.image = url(view.image)
        else if (view.thumb) urls.thumb = url(view.thumb)
        setShown({ state: 'ready', view, urls })
      })
      .catch((err: unknown) => live && setShown({ state: 'error', message: messageFor(err) }))
    return () => {
      live = false
      made.forEach((u) => URL.revokeObjectURL(u))
    }
  }, [fileId, driveViewUrl, attempt])

  // Focus starts on Close and stays in the viewer; Escape closes; the page
  // behind does not scroll; focus goes back to the thumbnail on close.
  const ref = useRef<HTMLDivElement>(null)
  useModalFocus(ref, onClose)

  return (
    <div
      ref={ref}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      tabIndex={-1}
      className="fixed inset-0 z-50 flex flex-col bg-ink-deep text-warm-white outline-none"
    >
      <div className="safe-x flex shrink-0 items-center gap-4 border-b border-warm-white/15 pt-[max(0.75rem,env(safe-area-inset-top))] pb-3">
        <div className="flex min-w-0 flex-1 flex-col">
          <p className="line-clamp-2 text-lg leading-snug font-semibold">{title}</p>
          {subtitle && <p className="truncate text-base text-warm-white/85">{subtitle}</p>}
        </div>
        <button type="button" data-autofocus onClick={onClose} className={`${onDarkButton.solid} shrink-0 px-5`}>
          <X aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
          <span>Close</span>
        </button>
      </div>

      {/* Pinch-zoom stays on: the viewport is scalable and touch-action allows it. */}
      <div className="safe-x safe-bottom flex min-h-0 flex-1 flex-col items-center justify-center gap-6 overflow-auto pt-4 [touch-action:pan-x_pan-y_pinch-zoom]">
        {shown.state === 'loading' && (
          <p role="status" className="flex items-center gap-3 text-xl font-semibold">
            <Spinner className="size-8" />
            Loading the receipt…
          </p>
        )}

        {shown.state === 'error' && (
          <>
            <p role="alert" className="flex max-w-sm flex-col items-center gap-3 text-center text-xl font-semibold">
              <CircleAlert aria-hidden="true" className="size-9 shrink-0" strokeWidth={2} />
              {shown.message}
            </p>
            <button type="button" onClick={() => setAttempt((n) => n + 1)} className={onDarkButton.outline}>
              <RotateCw aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
              <span>Try again</span>
            </button>
          </>
        )}

        {shown.state === 'ready' && <ViewBody view={shown.view} urls={shown.urls} />}
      </div>
    </div>
  )
}

function ViewBody({ view, urls }: { view: ReceiptView; urls: Urls }) {
  if (view.kind === 'image') {
    return <img src={urls.image} alt="The receipt" className="max-h-full max-w-full rounded-control object-contain" />
  }
  const note =
    view.kind === 'pdf'
      ? 'This receipt is a PDF. Its first page is shown.'
      : view.kind === 'tooLarge'
        ? 'This receipt is too large to show here.'
        : 'You are offline. This is a small preview.'
  return (
    <>
      {urls.thumb ? (
        <img src={urls.thumb} alt="Preview of the receipt" className="max-h-[60dvh] max-w-full rounded-control bg-warm-white object-contain" />
      ) : (
        <p className="flex flex-col items-center gap-3 text-xl">
          <FileText aria-hidden="true" className="size-10" strokeWidth={1.75} />
          No preview yet.
        </p>
      )}
      <p className="max-w-sm text-center text-xl font-semibold">{note}</p>
      {view.kind !== 'offline' && view.driveUrl && (
        <a href={view.driveUrl} target="_blank" rel="noopener noreferrer" className={onDarkButton.outline}>
          <ExternalLink aria-hidden="true" className="size-6 shrink-0" strokeWidth={2.25} />
          <span>Open in Google Drive</span>
        </a>
      )}
    </>
  )
}
