import { describe, expect, it } from "vitest"
import {
  chipText,
  chipTooltip,
  exactTime,
  forecastLine,
  isPastReset,
  limitTone,
  readTime,
  resetsIn,
  sinceLabel,
  spendChipText,
  spendChipTooltip,
  spendForecastLine,
  wholePercent,
} from "./format"

describe("spend chip and forecast", () => {
  it("prints the mark and both amounts", () => {
    expect(spendChipText({ today: 8.33, yesterday: 21, direction: "down" }, "$")).toBe(
      "▼ $8.33 vs $21.00",
    )
    expect(spendChipTooltip({ today: 8.33, yesterday: 21, direction: "down" }, "$")).toBe(
      "Spent today $8.33 so far, yesterday $21.00",
    )
  })

  it.each([
    [undefined, undefined],
    [{ status: "none", pace: 0, at_reset: 0 }, undefined],
    [
      { status: "needs_data", pace: 0, at_reset: 0 },
      { text: "Forecast needs 3 days of data", warn: false },
    ],
    [
      { status: "projected", pace: 1, at_reset: 72 },
      { text: "~72% at reset", warn: false },
    ],
    [
      {
        status: "projected",
        pace: 1,
        at_reset: 100,
        runs_out_at: Date.UTC(2026, 11, 28, 12) / 1000,
      },
      { text: "Runs out ~Mon, Dec 28, before the reset", warn: true },
    ],
  ] as const)("forecast %j", (f, want) => {
    expect(spendForecastLine(f as never)).toEqual(want)
  })
})

describe("readTime", () => {
  const now = Date.UTC(2026, 9, 31, 12, 0, 0)
  const ago = (s: number) => now / 1000 - s

  it.each([
    [{ read_at: ago(0) }, false, { text: "just now", tone: "done" }],
    [{ read_at: ago(59) }, false, { text: "just now", tone: "done" }],
    [{ read_at: ago(60) }, false, { text: "1m ago" }],
    [{ read_at: ago(5) }, true, { text: "reading…" }],
    [{ read_at: ago(120), failed: true }, false, { text: "failed · 2m ago", tone: "deadlocked" }],
    [{ read_at: ago(5), failed: true }, false, { text: "failed · <1m ago", tone: "deadlocked" }],
    [{ failed: true }, false, { text: "failed", tone: "deadlocked" }],
    [{}, false, undefined],
  ])("%j reading=%s", (limits, reading, want) => {
    expect(readTime(limits, reading, now)).toEqual(want)
  })
})

describe("forecastLine and chip text", () => {
  it("formats each forecast", () => {
    expect(forecastLine(undefined)).toBeUndefined()
    expect(forecastLine({ status: "none", pace: 0, at_reset: 0 })).toBeUndefined()
    expect(forecastLine({ status: "needs_data", pace: 0, at_reset: 0 })).toEqual({
      text: "Forecast needs 3 days of data",
      warn: false,
    })
    expect(forecastLine({ status: "projected", pace: 5, at_reset: 72 })).toEqual({
      text: "~72% at reset",
      warn: false,
    })
    const at = Math.floor(new Date(2026, 10, 5, 14, 0).getTime() / 1000)
    expect(forecastLine({ status: "projected", pace: 5, at_reset: 130, runs_out_at: at })).toEqual({
      text: "Runs out ~Thu 14:00, before the reset",
      warn: true,
    })
  })

  it("formats the chip and its tooltip", () => {
    expect(chipText({ today: 7, yesterday: 5, direction: "up" })).toBe("▲ 7 vs 5 pts")
    expect(chipText({ today: 3, yesterday: 4, direction: "down" })).toBe("▼ 3 vs 4 pts")
    expect(chipText({ today: 4, yesterday: 4, direction: "equal" })).toBe("= 4 vs 4 pts")
    expect(chipTooltip({ today: 7, yesterday: 5, direction: "up" })).toBe(
      "Burn today 7 pts so far, yesterday 5",
    )
  })

  it("shows a partial-day burn unscaled", () => {
    // Today is half over; 3 pts stay 3, not 6.
    expect(chipText({ today: 3, yesterday: 8, direction: "down" })).toBe("▼ 3 vs 8 pts")
    expect(chipTooltip({ today: 3, yesterday: 8, direction: "down" })).toBe(
      "Burn today 3 pts so far, yesterday 8",
    )
  })
})

const MIN = 60
const HOUR = 60 * MIN
const DAY = 24 * HOUR
const NOW_SEC = 1_800_000_000
const NOW = NOW_SEC * 1000

describe("wholePercent and limitTone", () => {
  it.each([
    [79, 79, "running"],
    [79.4, 79, "running"],
    [79.5, 80, "waiting"],
    [80, 80, "waiting"],
    [94, 94, "waiting"],
    [94.5, 95, "deadlocked"],
    [95, 95, "deadlocked"],
  ] as const)("%s shows %s and is %s", (p, whole, tone) => {
    expect(wholePercent(p)).toBe(whole)
    expect(limitTone(wholePercent(p))).toBe(tone)
  })
})

describe("isPastReset", () => {
  it.each([
    [NOW_SEC + 1, false],
    [NOW_SEC, true],
    [NOW_SEC - 1, true],
  ])("reset at %s is past=%s", (at, past) => {
    expect(isPastReset(at, NOW)).toBe(past)
  })
})

describe("resetsIn", () => {
  it.each([
    [2 * HOUR + 10 * MIN, "resets in 2h 10m"],
    [2 * DAY + 4 * HOUR, "resets in 2d 4h"],
    [45 * MIN, "resets in 45m"],
    [30, "resets in <1m"],
  ])("%ss ahead is %s", (ahead, text) => {
    expect(resetsIn(NOW_SEC + ahead, NOW)).toBe(text)
  })
})

describe("exactTime", () => {
  it("matches the Intl call in the browser zone", () => {
    const expected = new Intl.DateTimeFormat("en-US", {
      weekday: "short",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    }).format(new Date(NOW_SEC * 1000))
    expect(exactTime(NOW_SEC)).toBe(expected)
  })
})

describe("sinceLabel", () => {
  it("names the weekday of the key", () => {
    expect(sinceLabel("2026-10-30")).toBe("since Fri, Oct 30")
  })

  it("does not shift the day in a western zone", () => {
    const old = process.env.TZ
    process.env.TZ = "America/Los_Angeles"
    try {
      expect(sinceLabel("2026-10-30")).toBe("since Fri, Oct 30")
    } finally {
      if (old === undefined) delete process.env.TZ
      else process.env.TZ = old
    }
  })
})
