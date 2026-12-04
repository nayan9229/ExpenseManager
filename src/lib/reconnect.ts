/**
 * Reconnect as the app does it (GLOSSARY: Reconnect, Google Connection):
 * the trip to Google's screen and back. The words and the rules are in
 * `googleConnection.ts`, pure and tested there; this module is where they
 * meet the window, the query cache and the Offline Queue.
 */
import { useQuery, type QueryClient } from '@tanstack/react-query'
import { useSyncExternalStore } from 'react'
import { getGoogleConnection, startReconnect } from './api'
import { connectionCheck, reconnectOutcomeFromUrl, type ConnectionCheck, type ReconnectOutcome } from './googleConnection'
import { appQueue, queryClient, readModelKey } from './readModel'

/** The status of the Google Connection. Apart from the read model's key: nothing a save invalidates asks Google who it is. */
export const googleConnectionKey = ['googleConnection'] as const

/**
 * The status call, for Admin Mode's quiet row. It is a query of its own, so
 * nothing on the dashboard waits for it. One try and no more: a call that
 * gets no answer says "Can't check right now" at once, where the default
 * retries would sit on "Checking…" for seconds. `networkMode: 'always'`
 * makes a phone with no network fail the same way instead of pausing.
 * `enabled: false` only reads what another screen already asked.
 */
export function useGoogleConnection({ enabled = true }: { enabled?: boolean } = {}): {
  check: ConnectionCheck
  /** Why the latest call failed; a 401 means the Session is gone. */
  error: unknown
  checking: boolean
  recheck: () => void
} {
  const query = useQuery({
    queryKey: googleConnectionKey,
    queryFn: () => getGoogleConnection(),
    enabled,
    retry: false,
    networkMode: 'always',
  })
  const offline = useSyncExternalStore(onNetworkChange, isOffline, () => false)
  return {
    check: connectionCheck({ data: query.data, failed: query.isError, offline }),
    error: query.error,
    checking: query.isFetching,
    recheck: () => void query.refetch(),
  }
}

/** True when the browser knows it has no network, as the Offline Queue asks it. */
const isOffline = () => globalThis.navigator?.onLine === false

function onNetworkChange(notify: () => void): () => void {
  window.addEventListener('online', notify)
  window.addEventListener('offline', notify)
  return () => {
    window.removeEventListener('online', notify)
    window.removeEventListener('offline', notify)
  }
}

let landed: ReconnectOutcome | null | undefined

/**
 * How the Reconnect this page load came back from ended, or null when it
 * did not come back from one. The first call reads the marker and strips it
 * from the address with `history.replaceState`, so a refresh or a bookmark
 * does not say it again; later calls (React StrictMode's double render)
 * answer the same.
 */
export function landedReconnectOutcome(): ReconnectOutcome | null {
  if (landed !== undefined) return landed
  const { pathname, search, hash, href } = window.location
  const { outcome, cleanUrl } = reconnectOutcomeFromUrl(href)
  if (cleanUrl !== pathname + search + hash) window.history.replaceState(window.history.state, '', cleanUrl)
  landed = outcome
  return landed
}

type BeginDeps = {
  fetchImpl?: typeof fetch
  /** Sends the whole window to an address; the app is gone until Google sends it back. */
  navigate?: (url: string) => void
}

/**
 * Reconnect Google was tapped: asks `google-connection` to start, then
 * sends the whole window to Google's screen. A failed start rejects and the
 * window stays where it was.
 */
export async function beginReconnect({ fetchImpl = fetch, navigate = (url) => window.location.assign(url) }: BeginDeps = {}): Promise<void> {
  navigate(await startReconnect(fetchImpl))
}

type AfterDeps = {
  client?: QueryClient
  queue?: { sync: () => Promise<unknown> }
}

/**
 * The app came back from Google reconnected. The read model is invalidated,
 * so the default window, the month on screen and the Reimbursable Queue
 * reload without a tap; and the Offline Queue is nudged to Sync, since an
 * item that waited through a dead Google Connection may be minutes away
 * from its next retry. Resolves when that Sync has run; never rejects.
 */
export async function afterReconnect({ client = queryClient, queue = appQueue() }: AfterDeps = {}): Promise<void> {
  void client.invalidateQueries({ queryKey: readModelKey })
  try {
    await queue.sync()
  } catch {
    // A Sync that cannot run now is not lost: the queue retries by itself.
  }
}
