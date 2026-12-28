import { act, renderHook, waitFor } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import type { Connection } from "./connection"
import { deferred } from "./restart/restart.testutil"
import { markReady } from "./routeSpans"
import { ROUTE_NAMES } from "./routeNames"
import { useFetched } from "./useFetched"
import { useDetailReady, useFetchedReady } from "./useReady"

vi.mock("./routeSpans", () => ({ markReady: vi.fn() }))

beforeEach(() => {
  sessionStorage.clear()
  vi.mocked(markReady).mockClear()
})

function useWired(
  key: string,
  fetcher: () => Promise<unknown>,
  empty: (d: unknown) => boolean = () => false,
) {
  const state = useFetched(key, fetcher)
  useFetchedReady(state, state.data !== null && empty(state.data))
  return state
}

test("a network paint ends the span as ready from the network", async () => {
  renderHook(() =>
    useWired(
      "n1",
      () => Promise.resolve("x"),
      () => false,
    ),
  )
  await waitFor(() => expect(markReady).toHaveBeenCalledWith("ready", "network"))
  expect(markReady).toHaveBeenCalledTimes(1)
})

test("a cache paint ends the span as ready from the cache, and the network answer adds nothing", async () => {
  sessionStorage.setItem("gx.page.c1", JSON.stringify({ id: "", value: "old" }))
  const { result } = renderHook(() =>
    useWired(
      "c1",
      () => Promise.resolve("new"),
      () => false,
    ),
  )
  expect(markReady).toHaveBeenCalledWith("ready", "cache")
  await waitFor(() => expect(result.current.data).toBe("new"))
  expect(result.current.source).toBe("network")
  // The hook may call again with the network source; the span engine keeps only the first call.
  expect(vi.mocked(markReady).mock.calls[0]).toEqual(["ready", "cache"])
})

test("a failed first fetch ends the span with error", async () => {
  renderHook(() => useWired("e1", () => Promise.reject(new Error("no"))))
  await waitFor(() => expect(markReady).toHaveBeenCalledWith("error", "network"))
})

test("an empty answer ends the span with empty", async () => {
  renderHook(() =>
    useWired(
      "m1",
      () => Promise.resolve([]),
      (d) => (d as unknown[]).length === 0,
    ),
  )
  await waitFor(() => expect(markReady).toHaveBeenCalledWith("empty", "network"))
})

test("an error over cached data stays ready", async () => {
  sessionStorage.setItem("gx.page.e2", JSON.stringify({ id: "", value: "old" }))
  const { result } = renderHook(() =>
    useWired(
      "e2",
      () => Promise.reject(new Error("no")),
      () => false,
    ),
  )
  expect(result.current.failed).toBe(false)
  expect(markReady).toHaveBeenCalledWith("ready", "cache")
  expect(markReady).not.toHaveBeenCalledWith("error", expect.anything())
})

test("nothing fires while the first fetch is pending", () => {
  renderHook(() => useWired("p1", () => new Promise(() => {})))
  expect(markReady).not.toHaveBeenCalled()
})

// Every normalized route needs a decision. Add the new route here when ROUTE_NAMES grows.
const READY_WIRING: Record<
  string,
  "useFetched" | "useDetailReady" | "useReadyWhen" | "useReady" | "redirect"
> = {
  "/epics": "useFetched",
  "/archive": "useFetched",
  "/archive/*": "useDetailReady",
  "/map/*": "useDetailReady",
  "/costs/*": "useReadyWhen",
  "/archive-map/*": "useDetailReady",
  "/agents/*": "useReadyWhen",
  "/stats/:section?": "useFetched",
  "/cleanup": "useFetched",
  "/backlog": "useFetched",
  "/one-offs": "useFetched",
  "/closed-chats": "useFetched",
  "/closed-chats/:chat": "useFetched",
  "/presentations/:address": "useFetched",
  "/follow-ups": "useFetched",
  "/projects": "useFetched",
  "/initiatives": "useFetched",
  "/initiatives/*": "useFetched",
  "/schedules": "useFetched",
  "/schedules/new": "useFetched",
  "/schedules/*": "useFetched",
  "/tips": "useFetched",
  "/settings": "useFetched",
  "/settings/s/:section": "useFetched",
  "/settings/p/:project": "useFetched",
  "/settings/p/:project/s/:section": "useFetched",
  "/settings/logins": "useFetched",
  "/settings/logins/:id": "useFetched",
  "/settings/password": "useFetched",
  "/settings/authenticator": "useFetched",
  "/settings/certificate": "useFetched",
  "/settings/claude": "useReadyWhen",
  "/settings/agents": "redirect",
  "/settings/*": "useReady",
  "/files/*": "useFetched",
  "/d/*": "useDetailReady",
  "/drafts/:id": "useReadyWhen",
  "/chat-drafts/:id": "useReadyWhen",
  "/t/*": "useDetailReady",
  "/answer/*": "useDetailReady",
  "/e/:address/mock-review": "useFetched",
  "/e/*": "useDetailReady",
  "/diff": "useReadyWhen",
  "/presentations": "useFetched",
}

test("a detail ends the span once: cache first, then the network answer adds nothing", () => {
  const { rerender } = renderHook(
    ({ s }) => useDetailReady({ detail: { a: 1 }, notFound: false, source: s }),
    { initialProps: { s: "cache" as "cache" | "network" } },
  )
  rerender({ s: "network" })
  expect(vi.mocked(markReady).mock.calls[0]).toEqual(["ready", "cache"])
})

test("a detail still loading fires nothing, not-found and empty end as empty", () => {
  renderHook(() => useDetailReady({ detail: null, notFound: false, source: "cache" }))
  expect(markReady).not.toHaveBeenCalled()
  renderHook(() => useDetailReady({ detail: null, notFound: true, source: "network" }))
  expect(markReady).toHaveBeenCalledWith("empty", "network")
  vi.mocked(markReady).mockClear()
  renderHook(() => useDetailReady({ detail: { a: 1 }, notFound: false, source: "network" }, true))
  expect(markReady).toHaveBeenCalledWith("empty", "network")
})

test("every normalized route has a readiness case", () => {
  expect(Object.keys(READY_WIRING).sort()).toEqual(Object.keys(ROUTE_NAMES).sort())
})

const focus = () => act(() => void window.dispatchEvent(new Event("focus")))

test("refetchOnFocus refetches when the window regains focus", async () => {
  const fetcher = vi.fn().mockResolvedValueOnce("one").mockResolvedValueOnce("two")
  const { result } = renderHook(() => useFetched("k", fetcher, undefined, { refetchOnFocus: true }))
  await waitFor(() => expect(result.current.data).toBe("one"))
  focus()
  await waitFor(() => expect(result.current.data).toBe("two"))
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("cached data keeps one identity across renders, so effects keyed on it do not loop", () => {
  sessionStorage.setItem("gx.page.cached", JSON.stringify({ id: "", value: { rows: [1] } }))
  const pending = () => new Promise<{ rows: number[] }>(() => {})
  const { result, rerender } = renderHook(() => useFetched("cached", pending))
  const first = result.current.data
  expect(first).toEqual({ rows: [1] })
  rerender()
  expect(result.current.data).toBe(first)
})

const seed = (key: string, value: string) =>
  sessionStorage.setItem(`gx.page.${key}`, JSON.stringify({ id: "", value }))

const useToggled = (key: string, fetcher: () => Promise<string>, enabled: boolean) =>
  useFetched(key, fetcher, undefined, { enabled, refetchOnFocus: true })

test("a disabled fetch never calls the fetcher and shows nothing, even with cached data", () => {
  seed("off", "old")
  const fetcher = vi.fn().mockResolvedValue("new")
  const { result } = renderHook(() => useToggled("off", fetcher, false))
  act(() => void result.current.retry())
  focus()
  expect(fetcher).not.toHaveBeenCalled()
  expect(result.current).toMatchObject({ data: null, source: null, failed: false })
})

test("enabling shows the cached data and then fetches", async () => {
  seed("on", "old")
  const fetcher = vi.fn().mockResolvedValue("new")
  const { result, rerender } = renderHook(({ on }) => useToggled("on", fetcher, on), {
    initialProps: { on: false },
  })
  expect(fetcher).not.toHaveBeenCalled()
  rerender({ on: true })
  expect(result.current).toMatchObject({ data: "old", source: "cache" })
  await waitFor(() => expect(result.current.data).toBe("new"))
  expect(fetcher).toHaveBeenCalledTimes(1)
})

test("disabling hides loaded data, and enabling again starts from the cache", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce("one")
    .mockReturnValue(new Promise(() => {}))
  const { result, rerender } = renderHook(({ on }) => useToggled("again", fetcher, on), {
    initialProps: { on: true },
  })
  await waitFor(() => expect(result.current.data).toBe("one"))
  rerender({ on: false })
  expect(result.current).toMatchObject({ data: null, source: null })
  seed("again", "other")
  rerender({ on: true })
  expect(result.current).toMatchObject({ data: "other", source: "cache" })
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("disabling mid-flight drops the answer and writes no cache", async () => {
  let answer = (_: string) => {}
  const fetcher = () => new Promise<string>((resolve) => (answer = resolve))
  const { result, rerender } = renderHook(({ on }) => useToggled("mid", fetcher, on), {
    initialProps: { on: true },
  })
  rerender({ on: false })
  await act(async () => answer("late"))
  expect(result.current.data).toBeNull()
  expect(sessionStorage.getItem("gx.page.mid")).toBeNull()
})

test("disabling clears a failure", async () => {
  const fetcher = () => Promise.reject(new Error("no"))
  const { result, rerender } = renderHook(({ on }) => useToggled("bad", fetcher, on), {
    initialProps: { on: true },
  })
  await waitFor(() => expect(result.current.failed).toBe(true))
  rerender({ on: false })
  expect(result.current.failed).toBe(false)
})

/** A fetcher whose calls stay open until the test answers them, in call order. */
function heldFetcher() {
  const calls: ReturnType<typeof deferred<string>>[] = []
  const fetcher = () => {
    const call = deferred<string>()
    calls.push(call)
    return call.promise
  }
  return { calls, fetcher }
}

async function renderHeld(key: string) {
  const { calls, fetcher } = heldFetcher()
  const view = renderHook(({ on }) => useToggled(key, fetcher, on), {
    initialProps: { on: true },
  })
  await act(async () => calls[0].resolve("one"))
  return { calls, ...view }
}

/** Calls `retry` and records whether its promise has settled. */
function track(retry: () => Promise<void>) {
  const waiter = { done: false }
  act(() => void retry().then(() => (waiter.done = true)))
  return waiter
}

test("the retry promise stays open until the fresh data is returned", async () => {
  const { calls, result } = await renderHeld("w1")
  const waiter = track(result.current.retry)
  await act(async () => {})
  expect(waiter.done).toBe(false)
  await act(async () => calls[1].resolve("two"))
  expect(waiter.done).toBe(true)
  expect(result.current.data).toBe("two")
})

test("a fetch already in flight does not resolve the retry promise", async () => {
  const { calls, result } = await renderHeld("w2")
  act(() => void result.current.retry())
  const waiter = { done: false }
  // The older fetch answers after the call, but before the render that supersedes it.
  await act(async () => {
    void result.current.retry().then(() => (waiter.done = true))
    calls[1].resolve("older")
  })
  expect(waiter.done).toBe(false)
  await act(async () => calls[2].resolve("newer"))
  expect(waiter.done).toBe(true)
})

test("a superseded retry resolves with the newer attempt", async () => {
  const { calls, result } = await renderHeld("w3")
  const waiter = track(result.current.retry)
  focus()
  await act(async () => calls[1].resolve("stale"))
  expect(waiter.done).toBe(false)
  await act(async () => calls[2].resolve("three"))
  expect(waiter.done).toBe(true)
  expect(result.current.data).toBe("three")
})

test("a failed refetch resolves the retry promise and keeps the last data", async () => {
  const { calls, result } = await renderHeld("w4")
  const waiter = track(result.current.retry)
  await act(async () => calls[1].reject(new Error("no")))
  expect(waiter.done).toBe(true)
  expect(result.current).toMatchObject({ data: "one", failed: false })
})

test("disabling or unmounting releases the retry promise", async () => {
  const disabled = await renderHeld("w5")
  const first = track(disabled.result.current.retry)
  await act(async () => disabled.rerender({ on: false }))
  expect(first.done).toBe(true)

  const unmounted = await renderHeld("w6")
  const { retry } = unmounted.result.current
  const open = track(retry)
  await act(async () => unmounted.unmount())
  const late = track(retry)
  await act(async () => {})
  expect([open.done, late.done]).toEqual([true, true])
})

function eventConn() {
  const listeners = new Set<() => void>()
  const stateListeners = new Set<() => void>()
  let connected = true
  const conn = {
    getState: () => ({ connected }),
    subscribe: (l: () => void) => {
      stateListeners.add(l)
      return () => stateListeners.delete(l)
    },
    onEvent: (l: () => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  const setConnected = (next: boolean) => {
    connected = next
    for (const l of stateListeners) l()
  }
  return {
    conn,
    emit: () =>
      act(() => {
        for (const l of listeners) l()
      }),
    reconnect: () =>
      act(() => {
        setConnected(false)
        setConnected(true)
      }),
  }
}

function setVisibility(state: "visible" | "hidden") {
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(state)
}

const LIMIT = 60_000

async function limited(
  options: { minRefetchIntervalMs?: number } = { minRefetchIntervalMs: LIMIT },
) {
  vi.useFakeTimers()
  const fetcher = vi.fn().mockResolvedValue("one")
  const { conn, emit, reconnect } = eventConn()
  const hook = renderHook(
    ({ id }) => useFetched("lim", fetcher, conn, { id, debounceMs: 10, ...options }),
    { initialProps: { id: "a" } },
  )
  await act(async () => {})
  expect(fetcher).toHaveBeenCalledTimes(1)
  return { fetcher, emit, reconnect, hook }
}

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

test("event refetches wait for the interval and a later event does not push them back", async () => {
  const { fetcher, emit } = await limited()
  emit()
  await act(async () => vi.advanceTimersByTime(30_000))
  emit()
  await act(async () => vi.advanceTimersByTime(LIMIT - 30_000 - 1))
  expect(fetcher).toHaveBeenCalledTimes(1)
  await act(async () => vi.advanceTimersByTime(1))
  expect(fetcher).toHaveBeenCalledTimes(2)
  emit()
  await act(async () => vi.advanceTimersByTime(LIMIT - 1))
  expect(fetcher).toHaveBeenCalledTimes(2)
  await act(async () => vi.advanceTimersByTime(1))
  expect(fetcher).toHaveBeenCalledTimes(3)
})

test("a hidden document starts no event refetch", async () => {
  const { fetcher, emit } = await limited()
  setVisibility("hidden")
  emit()
  await act(async () => vi.advanceTimersByTime(LIMIT * 2))
  expect(fetcher).toHaveBeenCalledTimes(1)
})

test("a refetch due while the document is hidden is dropped", async () => {
  const { fetcher, emit } = await limited()
  emit()
  setVisibility("hidden")
  await act(async () => vi.advanceTimersByTime(LIMIT * 2))
  expect(fetcher).toHaveBeenCalledTimes(1)
})

test("an id change and retry fetch at once under the limit", async () => {
  const { fetcher, hook } = await limited()
  hook.rerender({ id: "b" })
  await act(async () => {})
  expect(fetcher).toHaveBeenCalledTimes(2)
  await act(async () => {
    void hook.result.current.retry()
  })
  expect(fetcher).toHaveBeenCalledTimes(3)
})

test("without the interval option an event refetches after the debounce, hidden or not", async () => {
  const { fetcher, emit } = await limited({})
  setVisibility("hidden")
  emit()
  await act(async () => vi.advanceTimersByTime(10))
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("without the interval option a reconnect refetches at once", async () => {
  const { fetcher, reconnect } = await limited({})
  reconnect()
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("a reconnect waits for the interval", async () => {
  const { fetcher, reconnect } = await limited()
  reconnect()
  await act(async () => vi.advanceTimersByTime(LIMIT - 1))
  expect(fetcher).toHaveBeenCalledTimes(1)
  await act(async () => vi.advanceTimersByTime(1))
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("without refetchOnFocus a focus event does not refetch", async () => {
  const fetcher = vi.fn().mockResolvedValue("one")
  const { result } = renderHook(() => useFetched("k2", fetcher))
  await waitFor(() => expect(result.current.data).toBe("one"))
  focus()
  expect(fetcher).toHaveBeenCalledTimes(1)
})
