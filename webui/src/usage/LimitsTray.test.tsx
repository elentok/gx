import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { Connection } from "../connection"
import {
  EventLimitsReadEnded,
  EventLimitsReadStarted,
  UsageModeLimits,
  UsageModeSpending,
  type UsageRefreshResult,
  type UsageSummary,
} from "../generated/server"
import { renderThemed } from "../ui/render"
import { barFill, LimitsTray, type RefreshUsage } from "./LimitsTray"
import type { FetchSummary } from "./useUsageSummary"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const NOW = Date.now()
const win = (used: number) => ({
  used_percentage: used,
  resets_at: NOW / 1000 + 3600,
  received_at: NOW / 1000,
})
const limits = (fiveHour?: number) => ({
  five_hour: fiveHour === undefined ? undefined : win(fiveHour),
})
const summary = (mode: string, claude?: number, codex?: number): UsageSummary =>
  ({
    mode,
    limits: limits(claude),
    codex: codex === undefined ? undefined : limits(codex),
    spend: { today: 4.82, since_sunday: 9, since_first: 20 },
  }) as unknown as UsageSummary

const conn = { onEvent: () => () => {} } as unknown as Connection

async function setup(fetcher: FetchSummary) {
  renderThemed(<LimitsTray conn={conn} fetcher={fetcher} />)
  await act(async () => {})
}

const bar = (letter: string) => document.querySelector(`[data-meter=${letter}]`)!

describe("barFill", () => {
  it.each([
    [79, "done"],
    [80, "waiting"],
    [94.4, "waiting"],
    [100, "deadlocked"],
  ])("%i%% is %s", (pct, tone) => {
    expect(barFill(limits(pct) as never, NOW).tone).toBe(tone)
  })

  it("keeps a sliver at 0% and when the window is missing", () => {
    expect(barFill(limits(0) as never, NOW).percent).toBeGreaterThan(0)
    expect(barFill(undefined, NOW).percent).toBeGreaterThan(0)
  })
})

describe("barFill with a weekly window", () => {
  it("shows the tighter window", () => {
    const l = { five_hour: win(3), seven_day: win(80) }
    expect(barFill(l as never, NOW)).toMatchObject({ whole: 80, which: "weekly", tone: "waiting" })
    const m = { five_hour: win(90), seven_day: win(80) }
    expect(barFill(m as never, NOW)).toMatchObject({ whole: 90, which: "5h" })
  })

  it("ignores a window that already reset", () => {
    const l = { five_hour: win(3), seven_day: { ...win(80), resets_at: NOW / 1000 - 10 } }
    expect(barFill(l as never, NOW)).toMatchObject({ whole: 3, which: "5h" })
  })
})

describe("barFill with a spend limit", () => {
  const spend = (percent: number, waiting = false) =>
    ({ percent, waiting, used: 1, limit: 2, symbol: "$", period_key: 1 }) as never
  it.each([
    [79, "done"],
    [80, "waiting"],
    [95, "deadlocked"],
  ])("%i%% is %s when there is no window", (pct, tone) => {
    expect(barFill({} as never, NOW, spend(pct))).toMatchObject({
      tone,
      whole: pct,
      which: "spend",
    })
  })

  it("fills at most 100%", () => {
    expect(barFill(undefined, NOW, spend(140)).percent).toBe(100)
  })

  it("is empty while waiting", () => {
    expect(barFill(undefined, NOW, spend(90, true))).toMatchObject({ whole: 0, which: "5h" })
  })

  it("lets a window win, even one past its reset", () => {
    const reset = { five_hour: { ...win(3), resets_at: NOW / 1000 - 10 } }
    expect(barFill(reset as never, NOW, spend(90))).toMatchObject({ whole: 0, which: "5h" })
    expect(barFill(limits(3) as never, NOW, spend(90))).toMatchObject({ whole: 3 })
  })
})

describe("LimitsTray spend limit", () => {
  const withSpend = (percent: number, fetchLimits = limits()) =>
    ({
      ...summary(UsageModeLimits),
      limits: fetchLimits,
      spend_limit: { percent, used: 1, limit: 2, symbol: "$", period_key: 1 },
    }) as unknown as UsageSummary

  it("shows the spend percent on the C bar and nothing on the X bar", async () => {
    await setup(async () => withSpend(86))
    expect(bar("C").getAttribute("title")).toBe("Claude spend limit")
    expect(bar("C").getAttribute("data-tone")).toBe("waiting")
    expect(bar("X").getAttribute("data-percent")).toBe("0")
  })

  it("keeps the window rules when a window exists", async () => {
    await setup(async () => withSpend(90, limits(10)))
    expect(bar("C").getAttribute("title")).toBe("Claude 5h limit")
    expect(bar("C").getAttribute("data-percent")).toBe("10")
  })
})

describe("LimitsTray", () => {
  it("renders nothing until a fetch succeeds", async () => {
    await setup(async () => {
      throw new Error("down")
    })
    expect(screen.queryByRole("button", { name: "Usage limits" })).toBeNull()
  })

  it.each([EventLimitsReadStarted, EventLimitsReadEnded])(
    "refetches the summary on %s",
    async (event) => {
      let emit: (address: string, type: string) => void = () => {}
      const live = {
        onEvent: (handler: typeof emit) => {
          emit = handler
          return () => {}
        },
      } as unknown as Connection
      const fetcher = vi.fn<FetchSummary>(async () => summary(UsageModeLimits, 34))
      renderThemed(<LimitsTray conn={live} fetcher={fetcher} />)
      await act(async () => {})
      expect(fetcher).toHaveBeenCalledTimes(1)
      await act(async () => emit("", event))
      expect(fetcher).toHaveBeenCalledTimes(2)
    },
  )

  it("a refresh button in the popover posts one reading", async () => {
    const refresh = vi.fn<RefreshUsage>(async () => ({}) as UsageRefreshResult)
    renderThemed(
      <LimitsTray
        conn={conn}
        fetcher={async () => summary(UsageModeLimits, 34)}
        refresh={refresh}
      />,
    )
    await act(async () => {})
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    fireEvent.click(await screen.findByRole("button", { name: "Refresh Claude usage" }))
    await act(async () => {})
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(document.querySelector('[data-mock-part="panel"]')).toBeTruthy()
  })

  it("turns just now into the age one minute after the read, between two refreshes", async () => {
    vi.useFakeTimers()
    let emit: (address: string, type: string) => void = () => {}
    const live = {
      onEvent: (handler: typeof emit) => {
        emit = handler
        return () => {}
      },
    } as unknown as Connection
    let readAt: number | undefined
    const fetcher: FetchSummary = async () => {
      const s = summary(UsageModeLimits, 34)
      return { ...s, limits: { ...s.limits, read_at: readAt } }
    }
    renderThemed(<LimitsTray conn={live} fetcher={fetcher} />)
    await act(async () => {})
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    // The read lands after the mount, so the first interval refetch sees it under a minute old.
    await act(() => vi.advanceTimersByTimeAsync(5_000))
    readAt = Date.now() / 1000
    await act(async () => emit("", EventLimitsReadEnded))
    const readTime = () => document.querySelector('[data-mock-part="claude-read-time"]')!
    expect(readTime().textContent).toBe("just now")

    await act(() => vi.advanceTimersByTimeAsync(61_000))
    expect(readTime().textContent).toBe("1m ago")
    expect(readTime().getAttribute("data-tone")).toBeNull()
  })

  it("shows C and X bars that follow each provider's usage", async () => {
    await setup(async () => summary(UsageModeLimits, 34, 85))
    expect(bar("C").textContent).toBe("C")
    expect(bar("X").textContent).toBe("X")
    expect(bar("C").getAttribute("data-tone")).toBe("done")
    expect(bar("X").getAttribute("data-tone")).toBe("waiting")
  })

  it("opens a popover with the limits and mounts no popover body while closed", async () => {
    await setup(async () => summary(UsageModeLimits, 34, 85))
    expect(screen.queryByText("Claude limits")).toBeNull()
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    expect(await screen.findByText("Claude limits")).toBeTruthy()
    expect(screen.getByText("Codex limits")).toBeTruthy()
  })

  it("in spending mode the bars show limits and the popover shows spend", async () => {
    const fetcher = vi.fn<FetchSummary>(async () => summary(UsageModeSpending, 90))
    await setup(fetcher)
    expect(bar("C").getAttribute("data-tone")).toBe("waiting")
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    expect(await screen.findByText(/GX spend \(est\.\)/)).toBeTruthy()
  })

  it("the open popover shows a higher spend after the 60 s tick refetches", async () => {
    vi.useFakeTimers()
    let today = 4.82
    const fetcher = vi.fn<FetchSummary>(async () => ({
      ...summary(UsageModeSpending, 90),
      spend: { today, since_sunday: 9, since_first: 20 },
    }))
    await setup(fetcher)
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    await act(async () => {})
    const todayRow = () => screen.getByRole("group", { name: "Today" })
    expect(todayRow().textContent).toContain("$4.82")

    today = 7.82
    await act(() => vi.advanceTimersByTimeAsync(60_000))
    expect(todayRow().textContent).toContain("$7.82")
  })

  it.each([
    {
      name: "spending mode with no windows",
      data: summary(UsageModeSpending),
      titles: [],
      separators: 0,
    },
    {
      name: "spending mode with Codex windows only",
      data: summary(UsageModeSpending, undefined, 85),
      titles: ["Codex limits"],
      separators: 1,
    },
    {
      name: "limits mode with both providers",
      data: summary(UsageModeLimits, 34, 85),
      titles: ["Claude limits", "Codex limits"],
      separators: 1,
    },
  ])("draws only titles and separators that have rows: $name", async (c) => {
    await setup(async () => c.data)
    fireEvent.click(screen.getByRole("button", { name: "Usage limits" }))
    await screen.findByRole("dialog")
    expect(screen.queryAllByText(/(Claude|Codex) limits/).map((e) => e.textContent)).toEqual(
      c.titles,
    )
    expect(screen.queryAllByRole("separator")).toHaveLength(c.separators)
    expect(screen.queryAllByText(/GX spend \(est\.\)/)).toHaveLength(
      c.data.mode === UsageModeSpending ? 1 : 0,
    )
  })
})
