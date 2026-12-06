import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { ConnectionContext, type Connection } from "../connection"
import type { UsageSummary } from "../generated/server"
import type { SpendLimit } from "../generated/spendlimit"
import { renderThemed } from "../ui/render"
import { SpendStrips } from "./SpendStrips"

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  localStorage.clear()
})

const limit = (over: Partial<SpendLimit> = {}): SpendLimit => ({
  used: 215.13,
  limit: 250,
  symbol: "$",
  percent: 86,
  period: "monthly",
  resets_at: new Date(2027, 0, 1, 12).getTime() / 1000,
  received_at: 0,
  period_key: 1,
  warning: true,
  ...over,
})

let listener: (type: string) => void = () => {}
const conn = {
  onEvent: (fn: (address: string, type: string) => void) => {
    listener = (type) => fn("", type)
    return () => {}
  },
} as unknown as Connection

async function setup(initial: SpendLimit | undefined) {
  let current = initial
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json({
        mode: "limits",
        limits: {},
        spend_limit: current,
        spend: {},
      } as UsageSummary),
    ),
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <SpendStrips />
    </ConnectionContext.Provider>,
  )
  await act(async () => {})
  return async (next: SpendLimit | undefined) => {
    current = next
    await act(async () => listener("limits-changed"))
  }
}

const strip = () => screen.queryByRole("status")
const close = () => screen.getByRole("button", { name: "Close" })

describe("SpendStrips", () => {
  it("shows the amounts, the symbol and the reset day", async () => {
    await setup(limit())
    expect(strip()?.textContent).toBe(
      "$34.87 left of the $250.00 Claude spend limitAsk for a higher limit now. Resets Jan 1.",
    )
  })

  it("is a waiting strip with a wallet icon and an X close, not a Dismiss", async () => {
    await setup(limit())
    expect(strip()?.getAttribute("data-tone")).toBe("waiting")
    expect(strip()?.querySelector("svg")).not.toBeNull()
    expect(close()).toBeTruthy()
    expect(screen.queryByText("Dismiss")).toBeNull()
  })

  it("leaves out the Resets sentence with no reset time", async () => {
    await setup(limit({ resets_at: undefined }))
    expect(strip()?.textContent).not.toContain("Resets")
  })

  it("shows nothing without the warning mark or a spend limit", async () => {
    await setup(limit({ warning: false }))
    expect(strip()).toBeNull()
    cleanup()
    await setup(undefined)
    expect(strip()).toBeNull()
  })

  it("adds and removes the strip with the mark, with no reload", async () => {
    const update = await setup(limit({ warning: false }))
    expect(strip()).toBeNull()
    await update(limit())
    expect(strip()).not.toBeNull()
    await update(limit({ warning: false }))
    expect(strip()).toBeNull()
  })

  it("stays hidden after a dismissal and a remount", async () => {
    await setup(limit())
    fireEvent.click(close())
    expect(strip()).toBeNull()
    cleanup()
    await setup(limit())
    expect(strip()).toBeNull()
  })

  it("returns on a new limit amount or period key, not on the used amount", async () => {
    const update = await setup(limit())
    fireEvent.click(close())
    await update(limit({ used: 240 }))
    expect(strip()).toBeNull()
    await update(limit({ limit: 300 }))
    expect(strip()).not.toBeNull()
    fireEvent.click(close())
    await update(limit({ limit: 300, period_key: 2 }))
    expect(strip()).not.toBeNull()
  })

  describe("reached", () => {
    const reached = (over: Partial<SpendLimit> = {}) =>
      limit({ used: 250, percent: 100, reached: true, warning: false, ...over })

    it("shows the red paused text with no close", async () => {
      await setup(reached())
      expect(strip()?.getAttribute("data-tone")).toBe("paused")
      expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
      expect(strip()?.textContent).toBe(
        "Claude spend limit reachedgx holds new Claude starts until a reading shows room. Resets Jan 1.",
      )
      expect(screen.queryByText("Dismiss")).toBeNull()
    })

    it("shows the overridden text, and leaves out Resets with no reset time", async () => {
      await setup(reached({ overridden: true, resets_at: undefined }))
      expect(strip()?.textContent).toBe("Claude spend limit reachedThe hold is overridden.")
    })

    it("is not hidden by a stored dismissal of the warning", async () => {
      const first = await setup(limit())
      fireEvent.click(close())
      await first(reached())
      expect(strip()?.textContent).toContain("spend limit reached")
    })

    it("changes with the marks, with no reload, one strip at a time", async () => {
      const update = await setup(reached())
      await update(reached({ overridden: true }))
      expect(screen.getAllByRole("status")).toHaveLength(1)
      expect(strip()?.textContent).toContain("overridden")
      await update(limit({ waiting: true, warning: false }))
      expect(strip()).toBeNull()
    })

    it("shows at warning threshold 0 (no warning mark)", async () => {
      await setup(reached({ warning: false }))
      expect(strip()).not.toBeNull()
    })
  })

  it("shows the strip when the stored value cannot be read", async () => {
    localStorage.setItem("gx.spend-warning.dismissed", "{not json")
    await setup(limit())
    expect(strip()).not.toBeNull()
  })

  it("works with throwing storage, and the X hides until reload", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("denied")
    })
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("denied")
    })
    await setup(limit())
    expect(strip()).not.toBeNull()
    fireEvent.click(close())
    expect(strip()).toBeNull()
  })
})
