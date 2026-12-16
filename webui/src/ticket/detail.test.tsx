import { act, renderHook, waitFor } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import type { Connection } from "../connection"
import { useDetail, type DetailResult } from "./detail"

type Listener = (address: string | undefined, type: string, data: Record<string, unknown>) => void
let listener: Listener = () => {}
const conn = {
  getState: () => ({ streams: 0 }),
  subscribe: () => () => {},
  onEvent: (fn: Listener) => {
    listener = fn
    return () => {}
  },
} as unknown as Connection

// A fetcher that counts its calls and answers with the next entry of `details`.
function countingFetcher(details: string[]) {
  const fetcher = vi.fn((): Promise<DetailResult<string>> => {
    const detail = details[Math.min(fetcher.mock.calls.length - 1, details.length - 1)]
    return Promise.resolve({ kind: "ok", detail })
  })
  return fetcher
}

test("a refetch kept from the previous address does not drop the fetch of the current one", async () => {
  const fetcher = (address: string): Promise<DetailResult<string>> =>
    Promise.resolve({ kind: "ok", detail: `detail of ${address}` })
  const { result, rerender } = renderHook(({ address }) => useDetail(address, conn, fetcher), {
    initialProps: { address: "a" },
  })
  await waitFor(() => expect(result.current.detail).toBe("detail of a"))
  const staleRefetch = result.current.refetch

  rerender({ address: "b" })
  act(() => staleRefetch())

  await waitFor(() => expect(result.current.detail).toBe("detail of b"))
})

test("a not-found message stays with its address and goes away after an ok result", async () => {
  let answerB: (r: DetailResult<string>) => void = () => {}
  const answers: Record<string, () => Promise<DetailResult<string>>> = {
    a: () => Promise.resolve({ kind: "not-found", message: "no a" }),
    b: () => new Promise((resolve) => (answerB = resolve)),
  }
  const fetcher = (address: string) => answers[address]()
  const { result, rerender } = renderHook(({ address }) => useDetail(address, conn, fetcher), {
    initialProps: { address: "a" },
  })
  await waitFor(() => expect(result.current.message).toBe("no a"))

  rerender({ address: "b" })
  expect(result.current.message).toBeUndefined()

  await act(async () => answerB({ kind: "not-found", message: "no b" }))
  expect(result.current.message).toBe("no b")

  answers.b = () => Promise.resolve({ kind: "ok", detail: "detail of b" })
  act(() => result.current.refetch())
  await waitFor(() => expect(result.current.detail).toBe("detail of b"))
  expect(result.current.message).toBeUndefined()
})

test("a new accepts closure on each render does not fetch again", async () => {
  const fetcher = countingFetcher(["one"])
  const { result, rerender } = renderHook(() =>
    useDetail("a", conn, fetcher, { accepts: () => false }),
  )
  await waitFor(() => expect(result.current.detail).toBe("one"))

  rerender()
  rerender()

  expect(fetcher).toHaveBeenCalledTimes(1)
})

test("an event is checked against the latest accepts and the shown detail", async () => {
  const fetcher = countingFetcher(["one"])
  const seen: (string | null)[] = []
  const { result, rerender } = renderHook(
    ({ tag }) =>
      useDetail("a", conn, fetcher, {
        accepts: (_a, _type, _data, shown) => {
          seen.push(`${tag}:${shown}`)
          return tag === "new"
        },
      }),
    { initialProps: { tag: "old" } },
  )
  await waitFor(() => expect(result.current.detail).toBe("one"))
  rerender({ tag: "new" })

  act(() => listener("other", "ticket-changed", {}))

  expect(seen).toEqual(["new:one"])
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2))
})

test("missing refetches once per distinct key", async () => {
  const fetcher = countingFetcher(["one"])
  const { result, rerender } = renderHook(
    ({ key }) => useDetail("a", conn, fetcher, { missing: () => key }),
    { initialProps: { key: "" } },
  )
  await waitFor(() => expect(result.current.detail).toBe("one"))
  expect(fetcher).toHaveBeenCalledTimes(1)

  rerender({ key: "x" })
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2))
  rerender({ key: "x" })
  rerender({ key: "x" })
  expect(fetcher).toHaveBeenCalledTimes(2)

  rerender({ key: "y" })
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(3))
})
