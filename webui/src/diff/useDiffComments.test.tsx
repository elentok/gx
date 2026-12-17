import { act, renderHook, waitFor } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import { RESYNC_EVENT, type Connection } from "../connection"
import type { DiffComment, DiffComments } from "../generated/diffwire"
import { useDiffComments } from "./useDiffComments"

type Listener = (address: string | undefined, type: string, data: Record<string, unknown>) => void

function fakeConn() {
  let streams = 0
  const events = new Set<Listener>()
  const states = new Set<() => void>()
  const conn = {
    getState: () => ({ streams }),
    subscribe: (l: () => void) => {
      states.add(l)
      return () => states.delete(l)
    },
    onEvent: (l: Listener) => {
      events.add(l)
      return () => events.delete(l)
    },
  } as unknown as Connection
  return {
    conn,
    emit: (a: string | undefined, type: string) => {
      for (const l of events) l(a, type, {})
    },
    setStreams: (n: number) => {
      streams = n
      for (const l of states) l()
    },
    listeners: () => events.size + states.size,
  }
}

const answer = (text: string): DiffComments => ({
  targets: [{ key: "epic:e", label: "e", comments: [{ id: text, text } as DiffComment] }],
})

const target = { target: "epic:e" }

test("a change event of the project refetches, one of another project does not", async () => {
  const c = fakeConn()
  const fetcher = vi.fn(async () => answer("a"))
  const { result } = renderHook(() => useDiffComments(c.conn, "p", target, fetcher))
  await waitFor(() => expect(result.current.comments).toHaveLength(1))
  expect(fetcher).toHaveBeenCalledTimes(1)

  act(() => c.emit("other", "diff-comments-changed"))
  expect(fetcher).toHaveBeenCalledTimes(1)

  act(() => c.emit("p", "diff-comments-changed"))
  expect(fetcher).toHaveBeenCalledTimes(2)
})

test("resync and a reconnect refetch", async () => {
  const c = fakeConn()
  const fetcher = vi.fn(async () => answer("a"))
  renderHook(() => useDiffComments(c.conn, "p", target, fetcher))
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1))

  act(() => c.emit(undefined, RESYNC_EVENT))
  expect(fetcher).toHaveBeenCalledTimes(2)

  act(() => c.setStreams(1)) // first stream: nothing missed
  expect(fetcher).toHaveBeenCalledTimes(2)
  act(() => c.setStreams(2))
  expect(fetcher).toHaveBeenCalledTimes(3)
})

test("an older answer that arrives last is dropped", async () => {
  const c = fakeConn()
  const resolvers: ((d: DiffComments) => void)[] = []
  const fetcher = vi.fn(() => new Promise<DiffComments>((r) => resolvers.push(r)))
  const { result } = renderHook(() => useDiffComments(c.conn, "p", target, fetcher))
  act(() => c.emit("p", "diff-comments-changed"))
  await act(async () => resolvers[1](answer("new")))
  await act(async () => resolvers[0](answer("old")))
  expect(result.current.comments.map((x) => x.text)).toEqual(["new"])
})

test("the listeners are removed on unmount", () => {
  const c = fakeConn()
  const { unmount } = renderHook(() =>
    useDiffComments(c.conn, "p", target, async () => answer("a")),
  )
  expect(c.listeners()).toBe(2)
  unmount()
  expect(c.listeners()).toBe(0)
})
