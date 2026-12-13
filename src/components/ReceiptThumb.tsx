import { FileText, ReceiptText } from 'lucide-react'
import { useEffect, useState } from 'react'
import { getThumbnail } from '../lib/receipts'

type Thumb = { state: 'loading' } | { state: 'ready'; url: string; isPdf: boolean } | { state: 'none' }

/**
 * The object URL of a Receipt's thumbnail, from the Dexie cache or the
 * `receipt` function; revoked when the component goes. `none` covers "Drive
 * has not made one yet" and "offline with nothing cached" alike: the row
 * still shows a Receipt icon to tap.
 */
export function useThumbnail(fileId: string): Thumb {
  const [thumb, setThumb] = useState<Thumb>({ state: 'loading' })
  useEffect(() => {
    let url: string | null = null
    let live = true
    setThumb({ state: 'loading' })
    getThumbnail(fileId)
      .then((row) => {
        if (!live) return
        if (!row) return setThumb({ state: 'none' })
        url = URL.createObjectURL(row.blob)
        setThumb({ state: 'ready', url, isPdf: row.receiptType === 'application/pdf' })
      })
      .catch(() => live && setThumb({ state: 'none' }))
    return () => {
      live = false
      if (url) URL.revokeObjectURL(url)
    }
  }, [fileId])
  return thumb
}

/**
 * A 56px square, tappable Receipt thumbnail for the last-five list: the same
 * size and corners as the Category emoji tile it stands in for, with a
 * hairline edge so a white bill does not melt into the leaf.
 */
export function ReceiptThumb({ fileId, label, onOpen }: { fileId: string; label: string; onOpen: () => void }) {
  const thumb = useThumbnail(fileId)
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={label}
      aria-busy={thumb.state === 'loading' || undefined}
      className="focus-ring press relative flex size-14 shrink-0 items-center justify-center overflow-hidden rounded-control border border-sand bg-wash text-ink-soft"
    >
      {thumb.state === 'ready' ? (
        <>
          <img src={thumb.url} alt="" className="absolute inset-0 size-full object-cover" />
          {thumb.isPdf && (
            <span className="absolute inset-x-0 bottom-0 bg-mocha/90 text-center text-base leading-snug font-bold text-warm-white">PDF</span>
          )}
        </>
      ) : thumb.state === 'loading' ? (
        <ReceiptText aria-hidden="true" className="size-7 animate-pulse motion-reduce:animate-none" strokeWidth={2} />
      ) : (
        <FileText aria-hidden="true" className="size-7" strokeWidth={2} />
      )}
    </button>
  )
}
