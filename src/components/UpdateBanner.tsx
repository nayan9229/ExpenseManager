import { RotateCw } from 'lucide-react'
import { useUpdateReady } from '../lib/appUpdate'
import { Button } from './Button'
import { Notice } from './ui'

/**
 * "New version ready" on the home screens once a new deploy has taken over
 * (src/lib/appUpdate.ts). The app also reloads by itself the next time it
 * goes to the background, so ignoring this is fine: a calm boxed notice with
 * an outlined button, never competing with the screen's own main action.
 */
export function UpdateBanner() {
  const ready = useUpdateReady()
  if (!ready) return null
  return (
    <Notice
      role="status"
      tone="info"
      boxed
      action={
        <Button icon={RotateCw} variant="secondary" onClick={() => window.location.reload()} className="w-full">
          Reload now
        </Button>
      }
    >
      <span className="font-semibold text-ink-deep">A new version of the app is ready.</span>
    </Notice>
  )
}
