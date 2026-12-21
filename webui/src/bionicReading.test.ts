import { act, renderHook } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { setBionicReading, useBionicReading } from "./bionicReading"

describe("useBionicReading", () => {
  afterEach(() => vi.restoreAllMocks())

  it("is off by default", () => {
    expect(renderHook(() => useBionicReading()).result.current).toBe(false)
  })

  it("follows a change in this tab and keeps it in localStorage", () => {
    const { result } = renderHook(() => useBionicReading())
    act(() => setBionicReading(true))
    expect(result.current).toBe(true)
    expect(localStorage.getItem("gx.bionic-reading")).toBe("on")
    act(() => setBionicReading(false))
    expect(result.current).toBe(false)
    expect(localStorage.getItem("gx.bionic-reading")).toBe("off")
  })

  it("follows a change from another tab", () => {
    const { result } = renderHook(() => useBionicReading())
    act(() => {
      localStorage.setItem("gx.bionic-reading", "on")
      window.dispatchEvent(new StorageEvent("storage", { key: "gx.bionic-reading" }))
    })
    expect(result.current).toBe(true)
  })

  it("reads as off when storage throws", () => {
    localStorage.setItem("gx.bionic-reading", "on")
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked")
    })
    expect(renderHook(() => useBionicReading()).result.current).toBe(false)
  })
})
