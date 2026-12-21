import { act, cleanup, renderHook } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Connection } from "../connection"
import { useTabVisibleReport } from "./focus"

afterEach(() => {
  cleanup()
  Object.defineProperty(document, "visibilityState", { value: "visible", configurable: true })
})

const conn = { clientId: "web-1" } as Connection

test("reports the tab's visibility as a tab-level report", () => {
  const post = vi.fn().mockResolvedValue(undefined)
  renderHook(() => useTabVisibleReport(conn, 1, post))
  expect(post).toHaveBeenLastCalledWith(expect.objectContaining({ client: "web-1", focused: true, tab: true }))
  Object.defineProperty(document, "visibilityState", { value: "hidden", configurable: true })
  act(() => {
    document.dispatchEvent(new Event("visibilitychange"))
  })
  expect(post).toHaveBeenLastCalledWith(expect.objectContaining({ focused: false, tab: true }))
})

test("reports nothing before an event stream is open", () => {
  const post = vi.fn().mockResolvedValue(undefined)
  renderHook(() => useTabVisibleReport(conn, 0, post))
  expect(post).not.toHaveBeenCalled()
})
