import { Share, SquarePlus } from 'lucide-react'
import type { ReactNode } from 'react'
import { Sheet } from './ui'

/**
 * The iPhone "Add to Home Screen" steps (iOS has no install prompt;
 * see Apple's web app configuration guide). Shown by the
 * Gatekeeper before pairing and by Simple Mode on a device paired in the
 * browser. `afterInstall` is the last step, which differs between the two;
 * `children` go under the steps (a note, a dismiss button).
 *
 * A leaf with the steps numbered down the margin in the book face, like a
 * numbered list in a ledger, and the iPhone's own icons drawn where Safari
 * shows them.
 */
export function IosInstallSteps({
  platform,
  afterInstall,
  children,
}: {
  platform: 'ios-safari' | 'ios-other-browser'
  afterInstall: ReactNode
  children?: ReactNode
}) {
  return (
    <Sheet role="region" aria-labelledby="install-title" className="flex flex-col gap-4 text-lg">
      <h2 id="install-title" className="font-figures text-[1.45rem] leading-tight font-semibold text-ink-deep">
        First, add the app to your Home Screen
      </h2>
      {platform === 'ios-safari' ? (
        <ol className="flex flex-col gap-3.5">
          <Step n={1}>
            Tap the Share button <Glyph icon={Share} label="Share" /> at the bottom of Safari.
          </Step>
          <Step n={2}>
            Scroll down and tap <strong>Add to Home Screen</strong> <Glyph icon={SquarePlus} />.
          </Step>
          <Step n={3}>
            Tap <strong>Add</strong>.
          </Step>
          <Step n={4}>{afterInstall}</Step>
        </ol>
      ) : (
        <p>
          Open this page in <strong>Safari</strong>, tap Share <Glyph icon={Share} label="Share" />, then{' '}
          <strong>Add to Home Screen</strong>. {afterInstall}
        </p>
      )}
      {children}
    </Sheet>
  )
}

/** An iPhone icon in the running text; `label` names it for screen readers, otherwise it is decoration next to its name. */
function Glyph({ icon: Icon, label }: { icon: typeof Share; label?: string }) {
  return label ? (
    <Icon role="img" aria-label={label} className="inline size-6 align-text-bottom text-ink-deep" strokeWidth={2.25} />
  ) : (
    <Icon aria-hidden="true" className="inline size-6 align-text-bottom text-ink-deep" strokeWidth={2.25} />
  )
}

function Step({ n, children }: { n: number; children: ReactNode }) {
  return (
    <li className="flex items-start gap-3.5">
      <span
        aria-hidden="true"
        className="flex size-8 shrink-0 items-center justify-center rounded-full border-2 border-mocha font-figures text-lg leading-none font-semibold text-ink-deep"
      >
        {n}
      </span>
      <span className="min-w-0 pt-0.5">{children}</span>
    </li>
  )
}
