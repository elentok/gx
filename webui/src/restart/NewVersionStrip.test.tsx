import { cleanup, fireEvent, renderHook, screen } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { NewVersionStrip, resetBuildBaseline, useBuildChanged } from "./NewVersionStrip"

beforeEach(resetBuildBaseline)
afterEach(cleanup)

test("the baseline survives a remount, so a navigation keeps the strip", () => {
  const first = renderHook(() => useBuildChanged("old"))
  expect(first.result.current).toBe(false)
  first.unmount()
  const second = renderHook(() => useBuildChanged("new"))
  expect(second.result.current).toBe(true)
})

test("the notice is a running strip with no close button, and Reload calls reload", () => {
  const reload = vi.fn()
  renderThemed(<NewVersionStrip reload={reload} />)
  const row = screen.getByRole("status")
  expect(row.getAttribute("data-tone")).toBe("running")
  expect(row.getAttribute("data-mock-part")).toBe("strip-version")
  expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
  const button = screen.getByRole("button", { name: "Reload" })
  expect(button.closest("[data-mock-part]")?.getAttribute("data-mock-part")).toBe("actions-version")
  fireEvent.click(button)
  expect(reload).toHaveBeenCalledOnce()
})

test("an unchanged build never shows the strip", () => {
  renderHook(() => useBuildChanged("old")).unmount()
  expect(renderHook(() => useBuildChanged("old")).result.current).toBe(false)
})
