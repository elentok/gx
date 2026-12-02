import { useCallback, useEffect, useMemo, useRef, useState } from "react"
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
  /**
   * Fetches again. The promise resolves, also on failure, once a fetch started after this call has settled, or when
   * disabling or unmounting means none will.
   */
  retry: () => Promise<void>
}

export interface FetchedOptions {
  id?: string
  debounceMs?: number
  /** Event refetches run at most this often, and not in a hidden tab. Fetches on mount, `id` change and `retry` are not limited. */
  minRefetchIntervalMs?: number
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
  {
    id = "",
    debounceMs,
    minRefetchIntervalMs,
    refetchOnFocus = false,
    enabled = true,
  }: FetchedOptions = {},
): FetchedState<T> {
  const latest = useLatest(fetcher)
  const [loaded, setLoaded] = useState<{ id: string; data: T } | null>(null)
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)

  // The open `retry` promises, oldest first.
  const waiters = useRef<(() => void)[]>([])
  const mounted = useRef(true)
  const release = useCallback((count = Infinity) => {
    for (const resolve of waiters.current.splice(0, count)) resolve()
  }, [])
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      release()
    }
  }, [release])

  // `attempt` only re-runs the fetch (retry, events, focus); nothing here reads it.
  useOnChange(
    [key, id, attempt, enabled],
    () => {
      let live = true
      setFailed(false)
      if (!enabled) {
        setLoaded(null)
        release()
        return
      }
      // A later `retry` call wants a newer fetch than this one, so only these are answered by it.
      const answers = waiters.current.length
      latest.current().then(
        (data) => {
          if (!live) return
          setLoaded({ id, data })
          writePageCache(key, data, id)
          release(answers)
        },
        () => {
          if (!live) return
          setFailed(true)
          release(answers)
        },
      )
      return () => {
        live = false
      }
    },
    { immediate: true },
  )

  const retry = useCallback(() => {
    if (!mounted.current) return Promise.resolve()
    setAttempt((n) => n + 1)
    return new Promise<void>((resolve) => waiters.current.push(resolve))
  }, [])
  useRefetchOnEvents(conn, retry, debounceMs, minRefetchIntervalMs)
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
