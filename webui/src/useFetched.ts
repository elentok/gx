import { useCallback, useEffect, useMemo, useState } from "react"
import type { Connection } from "./connection"
import { useLatest, useOnChange } from "./hooks"
import { readPageCache, writePageCache } from "./pageCache"
import { useRefetchOnEvents } from "./refetch"

export interface FetchedState<T> {
  data: T | null
  /** The first fetch failed and nothing is on screen. */
  failed: boolean
  /** Where the data on screen came from; null while nothing is shown. Feeds `useFetchedReady`. */
  source: "cache" | "network" | null
  retry: () => void
}

export interface FetchedOptions {
  id?: string
  debounceMs?: number
  refetchOnFocus?: boolean
  enabled?: boolean
}

/**
 * Fetches on mount, whenever `id` changes and on server events, and keeps the last result in the page cache under `key`.
 * Data of another `id` is never shown: a changed `id` repaints from its own cache entry or returns null. A failed refetch keeps
 * the last data; `failed` only shows while nothing is loaded. `refetchOnFocus` also refetches when the window regains focus.
 * While `enabled` is false nothing is fetched or shown, and turning it on starts over like a fresh mount.
 */
export function useFetched<T>(
  key: string,
  fetcher: () => Promise<T>,
  conn?: Connection,
  { id = "", debounceMs, refetchOnFocus = false, enabled = true }: FetchedOptions = {},
): FetchedState<T> {
  const latest = useLatest(fetcher)
  const [loaded, setLoaded] = useState<{ id: string; data: T } | null>(null)
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)

  // `attempt` only re-runs the fetch (retry, events, focus); nothing here reads it.
  useOnChange(
    [key, id, attempt, enabled],
    () => {
      let live = true
      setFailed(false)
      if (!enabled) {
        setLoaded(null)
        return
      }
      latest.current().then(
        (data) => {
          if (!live) return
          setLoaded({ id, data })
          writePageCache(key, data, id)
        },
        () => live && setFailed(true),
      )
      return () => {
        live = false
      }
    },
    { immediate: true },
  )

  const retry = useCallback(() => setAttempt((n) => n + 1), [])
  useRefetchOnEvents(conn, retry, debounceMs)
  // For state the server does not announce, such as files edited outside the app.
  useEffect(() => {
    if (!refetchOnFocus) return
    window.addEventListener("focus", retry)
    return () => window.removeEventListener("focus", retry)
  }, [refetchOnFocus, retry])

  // Memoized: each read parses a fresh object, and a changing identity re-fires effects keyed on `data`.
  const cached = useMemo(() => (enabled ? readPageCache<T>(key, id) : null), [key, id, enabled])
  // `enabled` is checked here too: the render that disables runs before the effect has cleared the state.
  const fresh = enabled && loaded?.id === id
  const data = fresh ? loaded.data : cached
  const source = fresh ? "network" : cached !== null ? "cache" : null
  return { data, failed: enabled && failed && data === null, source, retry }
}
