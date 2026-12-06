import { cleanup, fireEvent, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { LimitWindow, SpendLimit, UsageLimitWindow, UsageSummary } from "../generated/server"
import { UsageModeLimits } from "../generated/server"
import { renderThemed } from "../ui/render"
import { exactTime } from "./format"
import { LimitsBlock } from "./LimitsBlock"

const now = Date.UTC(2026, 9, 31, 12, 0, 0)
const sec = now / 1000
const win = (pct: number, over: Partial<LimitWindow> = {}): LimitWindow => ({
  used_percentage: pct,
  resets_at: sec + 2 * 3600 + 600,
  received_at: sec - 60,
  ...over,
})
const summary = (limits: UsageSummary["limits"]): UsageSummary => ({
  mode: UsageModeLimits,
  limits,
  spend: {} as UsageSummary["spend"],
})
const showSummary = (s: UsageSummary, onRefresh: () => void = () => {}) =>
  renderThemed(<LimitsBlock summary={s} now={now} onRefresh={onRefresh} />)
const show = (limits: UsageSummary["limits"]) => showSummary(summary(limits))

// Both providers, each with a number read `age` seconds ago.
const both = (
  claude: Partial<UsageSummary["limits"]> = {},
  over: Partial<UsageSummary> = {},
  age = 120,
): UsageSummary => ({
  ...summary({ five_hour: win(34), read_at: sec - age, ...claude }),
  codex: { five_hour: win(12), read_at: sec - age },
  ...over,
})
const part = (name: string) => document.querySelector(`[data-mock-part="${name}"]`)!
const readTexts = () =>
  ["claude", "codex"].map((p) => [
    part(`${p}-read-time`).textContent,
    part(`${p}-read-time`).getAttribute("data-tone"),
  ])
const refreshButtons = (v: ReturnType<typeof showSummary>) =>
  ["Refresh Claude usage", "Refresh Codex usage"].map(
    (name) => v.getByRole("button", { name }) as HTMLButtonElement,
  )

describe("LimitsBlock", () => {
  afterEach(cleanup)

  describe("read time and refresh", () => {
    it("idle: each title row shows the age, faint, with a named refresh button", () => {
      const v = showSummary(both())
      expect(readTexts()).toEqual([
        ["2m ago", null],
        ["2m ago", null],
      ])
      const buttons = refreshButtons(v)
      expect(buttons.map((b) => b.title)).toEqual(["Refresh Claude usage", "Refresh Codex usage"])
      expect(buttons.map((b) => b.disabled)).toEqual([false, false])
      expect(document.querySelector("[data-spinning]")).toBeNull()
      expect(part("claude-refresh-button")).toBe(buttons[0])
      expect(part("codex-refresh-button")).toBe(buttons[1])
    })

    it("reading: both texts say reading, both buttons are disabled and spin, numbers stay", () => {
      const onRefresh = vi.fn()
      const v = showSummary(both({ failed: true }, { reading: true }), onRefresh)
      expect(readTexts()).toEqual([
        ["reading…", null],
        ["reading…", null],
      ])
      for (const b of refreshButtons(v)) {
        expect(b.disabled).toBe(true)
        expect(b.querySelector("[data-spinning]")).toBeTruthy()
        fireEvent.click(b)
      }
      expect(onRefresh).not.toHaveBeenCalled()
      expect(v.getByText("34%")).toBeTruthy()
      expect(v.getByText("12%")).toBeTruthy()
    })

    it("done: a reading under a minute old reads just now in green", () => {
      showSummary(both({}, {}, 30))
      expect(readTexts()).toEqual([
        ["just now", "done"],
        ["just now", "done"],
      ])
    })

    it("failed: only that provider turns red, and its button retries once per click", () => {
      const onRefresh = vi.fn()
      const v = showSummary(both({ failed: true }), onRefresh)
      expect(readTexts()).toEqual([
        ["failed · 2m ago", "deadlocked"],
        ["2m ago", null],
      ])
      const [claude] = refreshButtons(v)
      expect(claude.disabled).toBe(false)
      fireEvent.click(claude)
      expect(onRefresh).toHaveBeenCalledTimes(1)
    })

    it("a provider with no window has no title row and no button, even when failed", () => {
      const v = showSummary({ ...summary({ failed: true }), codex: { five_hour: win(12) } })
      expect(v.queryByText("Claude limits")).toBeNull()
      expect(v.queryByRole("button", { name: "Refresh Claude usage" })).toBeNull()
      expect(v.queryByText(/failed/)).toBeNull()
      expect(v.getByRole("button", { name: "Refresh Codex usage" })).toBeTruthy()
    })

    it("a 3-hour-old number says its age once, with no seen text", () => {
      const v = showSummary(both({}, {}, 3 * 3600))
      expect(readTexts()[0]).toEqual(["3h ago", null])
      expect(v.queryByText(/seen/)).toBeNull()
    })
  })

  it("fresh: two rows, weekly amber", () => {
    const v = show({
      five_hour: win(34),
      seven_day: win(81, { resets_at: sec + 2 * 86400 + 4 * 3600 }),
    })
    const five = v.getByRole("group", { name: "5h limit" })
    const week = v.getByRole("group", { name: "Weekly limit" })
    expect(within(five).getByText("34%")).toBeTruthy()
    expect(within(five).getByText("resets in 2h 10m")).toBeTruthy()
    expect(within(week).getByText("81%").getAttribute("data-tone")).toBe("waiting")
    expect(within(week).getByRole("progressbar").getAttribute("data-tone")).toBe("waiting")
    expect(v.queryByText(/seen/)).toBeNull()
  })

  it.each([
    [34, "done", "running"],
    [79, "done", "running"],
    [80, "waiting", "waiting"],
    [81, "waiting", "waiting"],
    [94, "waiting", "waiting"],
    [95, "deadlocked", "deadlocked"],
    [79.5, "waiting", "waiting"],
  ])("tones %d as bar %s and percentage %s", (pct, barTone, textTone) => {
    const v = show({ five_hour: win(pct) })
    expect(v.getByRole("progressbar").getAttribute("data-tone")).toBe(barTone)
    expect(v.getByText(`${Math.round(pct)}%`).getAttribute("data-tone")).toBe(textTone)
  })

  it.each([601, 3 * 3600])("shows no age marker on a number %ds old", (age) => {
    const v = show({ five_hour: win(10, { received_at: sec - age }) })
    expect(v.queryByText(/seen/)).toBeNull()
    expect(v.queryByText(/today so far/)).toBeNull()
  })

  it("past reset: waiting, no bar, no seen, no tooltip", () => {
    const v = show({
      five_hour: win(50, { resets_at: sec - 5, received_at: sec - 6 * 3600 }),
      seven_day: win(52),
    })
    const five = v.getByRole("group", { name: "5h limit" })
    expect(within(five).getByText("waiting")).toBeTruthy()
    expect(within(five).getByText("reset passed · waiting for the next reading")).toBeTruthy()
    expect(within(five).queryByRole("progressbar")).toBeNull()
    expect(within(five).queryByText(/seen/)).toBeNull()
    expect(within(five).queryByRole("button")).toBeNull()
    expect(
      within(v.getByRole("group", { name: "Weekly limit" })).getByRole("progressbar"),
    ).toBeTruthy()
  })

  it("one window shows one row", () => {
    expect(
      show({ seven_day: win(12) })
        .getAllByRole("group")
        .map((g) => g.getAttribute("aria-label")),
    ).toEqual(["Weekly limit"])
  })

  it("holds the exact reset time in a tooltip that opens on focus", async () => {
    const w = win(34)
    const v = show({ five_hour: w })
    const tip = v.getByRole("button", { name: "5h limit reset time" })
    fireEvent.focus(tip)
    expect(await v.findByText(exactTime(w.resets_at))).toBeTruthy()
  })

  it("opens the reset-time tooltip on click, as a tap does", async () => {
    const w = win(34)
    const v = show({ five_hour: w })
    fireEvent.click(v.getByRole("button", { name: "5h limit reset time" }))
    expect(await v.findByText(exactTime(w.resets_at))).toBeTruthy()
  })

  describe("weekly burn", () => {
    const weekly = (over: Partial<UsageLimitWindow>) => ({
      seven_day: { ...win(50, { resets_at: sec + 3 * 86400 }), ...over },
    })

    it.each([
      ["up", 7, 5, "▲ 7 vs 5 pts"],
      ["down", 3, 4, "▼ 3 vs 4 pts"],
      ["equal", 4, 4, "= 4 vs 4 pts"],
    ])("chip %s", (direction, today, yesterday, text) => {
      const v = show(weekly({ chip: { today, yesterday, direction } }))
      expect(within(v.getByRole("group", { name: "Weekly limit" })).getByText(text)).toBeTruthy()
      expect(v.getByText("today so far")).toBeTruthy()
    })

    it("no chip when the server sends none", () => {
      const v = show(weekly({}))
      expect(v.queryByText(/ vs /)).toBeNull()
      expect(v.queryByText("today so far")).toBeNull()
    })

    it("chip tooltip opens on focus", async () => {
      const v = show(weekly({ chip: { today: 7, yesterday: 5, direction: "up" } }))
      fireEvent.focus(v.getByRole("button", { name: "Weekly limit burn" }))
      expect(await v.findByText("Burn today 7 pts so far, yesterday 5")).toBeTruthy()
    })

    it("chip tooltip opens on click, as a tap does", async () => {
      const v = show(weekly({ chip: { today: 7, yesterday: 5, direction: "up" } }))
      fireEvent.click(v.getByRole("button", { name: "Weekly limit burn" }))
      expect(await v.findByText("Burn today 7 pts so far, yesterday 5")).toBeTruthy()
    })

    it.each([
      [{ status: "projected", pace: 10, at_reset: 72 }, "~72% at reset"],
      [{ status: "needs_data", pace: 0, at_reset: 0 }, "Forecast needs 3 days of data"],
    ])("forecast %j", (forecast, text) => {
      expect(show(weekly({ forecast })).getByText(text)).toBeTruthy()
    })

    it("forecast says when the limit runs out", () => {
      const runs_out_at = Math.floor(new Date(2026, 10, 5, 14, 0).getTime() / 1000)
      const v = show(
        weekly({
          forecast: {
            status: "projected",
            pace: 30,
            at_reset: 130,
            runs_out_at,
          },
        }),
      )
      expect(v.getByText("Runs out ~Thu 14:00, before the reset")).toBeTruthy()
    })

    it("none status and past-reset rows show no forecast", () => {
      const f = { status: "none", pace: 0, at_reset: 0 }
      expect(show(weekly({ forecast: f })).container.textContent).not.toMatch(/forecast|at reset/i)
      const p = { status: "projected", pace: 1, at_reset: 60 }
      const past = show(
        weekly({
          forecast: p,
          resets_at: sec - 5,
          chip: { today: 1, yesterday: 1, direction: "equal" },
        }),
      )
      expect(past.container.textContent).not.toMatch(/at reset/)
      expect(past.container.textContent).toMatch(/= 1 vs 1 pts/)
    })

    it("a row at 100% keeps its chip", () => {
      const v = show({
        seven_day: {
          ...win(100, { resets_at: sec + 3 * 86400 }),
          chip: { today: 7, yesterday: 5, direction: "up" },
        },
      })
      expect(v.getByText("▲ 7 vs 5 pts")).toBeTruthy()
    })

    it("an old number keeps today so far and the forecast", () => {
      const v = show(
        weekly({
          received_at: sec - 700,
          forecast: { status: "projected", pace: 10, at_reset: 72 },
        }),
      )
      expect(v.getByText("today so far")).toBeTruthy()
      expect(v.queryByText(/seen/)).toBeNull()
      expect(v.getByText("~72% at reset")).toBeTruthy()
    })
  })

  describe("Codex block", () => {
    it("absent without Codex data", () => {
      const v = show({ five_hour: win(34) })
      expect(v.queryByText("Codex limits")).toBeNull()
    })

    it("present with 5-hour and weekly rows", () => {
      const v = showSummary({
        ...summary({ five_hour: win(34) }),
        codex: { five_hour: win(12), seven_day: win(40) },
      })
      expect(v.getByText("Codex limits")).toBeTruthy()
      expect(within(v.getByRole("group", { name: "Codex 5h limit" })).getByText("12%")).toBeTruthy()
      expect(
        within(v.getByRole("group", { name: "Codex Weekly limit" })).getByText("40%"),
      ).toBeTruthy()
      expect(within(v.getByRole("group", { name: "5h limit" })).getByText("34%")).toBeTruthy()
    })
  })

  it("carries no budget text", () => {
    const v = show({ five_hour: win(34), seven_day: win(81) })
    expect(v.container.textContent).not.toMatch(/budget|\$/i)
  })

  describe("spend limit", () => {
    const spend = (over: Partial<SpendLimit> = {}): SpendLimit => ({
      used: 215.13,
      limit: 250,
      symbol: "$",
      percent: 86,
      period: "monthly",
      resets_at: Date.UTC(2027, 0, 1, 12) / 1000,
      received_at: sec,
      period_key: 1,
      ...over,
    })
    const withSpend = (over: Partial<SpendLimit> = {}, limits: UsageSummary["limits"] = {}) => ({
      ...summary({ read_at: sec - 30, ...limits }),
      spend: { today: 4.82, since_sunday: 9, since_first: 20 },
      spend_limit: spend(over),
    })
    const row = (v: ReturnType<typeof showSummary>) =>
      within(v.getByRole("group", { name: "Spend limit" }))

    it("draws the row with the title row and the GX spend line below it", () => {
      const v = showSummary(withSpend())
      expect(v.getByText("Claude limits")).toBeTruthy()
      expect(row(v).getByText("86%")).toBeTruthy()
      expect(row(v).getByText("$215.13 of $250.00 spent this month")).toBeTruthy()
      expect(row(v).getByText("resets Jan 1, 2027")).toBeTruthy()
      const text = v.container.textContent!
      expect(text.indexOf("Spend limit")).toBeLessThan(text.indexOf("GX spend (est.)"))
      expect(v.getAllByRole("separator")).toHaveLength(1)
    })

    it.each([
      [{ period: undefined, resets_at: undefined }, "$215.13 of $250.00 spent", false],
      [{ period: "daily" as const }, "$215.13 of $250.00 spent today", true],
      [{ period: "weekly" as const }, "$215.13 of $250.00 spent this week", true],
      [{ symbol: "CHF " }, "CHF 215.13 of CHF 250.00 spent this month", true],
      [{ symbol: "CHF" }, "CHF 215.13 of CHF 250.00 spent this month", true],
      [{ symbol: "€", used: 1234.5, limit: 1000 }, "€1,234.50 of €1,000.00 spent this month", true],
    ])("reads %j", (over, line, resets) => {
      const v = showSummary(withSpend(over))
      expect(row(v).getByText(line)).toBeTruthy()
      expect(!!row(v).queryByText(/^resets /)).toBe(resets)
    })

    it("shows a percent above 100 as printed", () => {
      const v = showSummary(withSpend({ percent: 112, used: 280 }))
      expect(row(v).getByText("112%")).toBeTruthy()
    })

    it("shows only waiting once the server marks it waiting", () => {
      const v = showSummary(withSpend({ waiting: true }))
      expect(row(v).getByText("waiting")).toBeTruthy()
      expect(row(v).getByText("reset passed · waiting for the next reading")).toBeTruthy()
      expect(row(v).queryByText(/spent/)).toBeNull()
      expect(row(v).queryByText("86%")).toBeNull()
    })

    it("keeps the numbers when the reading failed", () => {
      const v = showSummary(withSpend({}, { failed: true }))
      expect(v.getByText(/^failed/)).toBeTruthy()
      expect(row(v).getByText("86%")).toBeTruthy()
    })

    describe("chip and forecast", () => {
      it.each([
        ["up", 21, 8.33, "$", "▲ $21.00 vs $8.33"],
        ["down", 8.33, 21, "$", "▼ $8.33 vs $21.00"],
        ["equal", 5, 5, "$", "= $5.00 vs $5.00"],
        ["down", 8.33, 21, "CHF", "▼ CHF 8.33 vs CHF 21.00"],
        ["down", 8.33, 21, "€", "▼ €8.33 vs €21.00"],
      ] as const)("chip %s in %s", (direction, today, yesterday, symbol, text) => {
        const v = showSummary(withSpend({ symbol, chip: { today, yesterday, direction } }))
        expect(row(v).getByText(text)).toBeTruthy()
        expect(row(v).getByText("today so far")).toBeTruthy()
      })

      it("shows no chip and no today so far when the server sends none", () => {
        const v = showSummary(withSpend())
        expect(row(v).queryByText(/ vs /)).toBeNull()
        expect(row(v).queryByText("today so far")).toBeNull()
      })

      it("chip tooltip opens on focus", async () => {
        const v = showSummary(
          withSpend({ chip: { today: 8.33, yesterday: 21, direction: "down" } }),
        )
        fireEvent.focus(v.getByRole("button", { name: "Spend limit burn" }))
        expect(await v.findByText("Spent today $8.33 so far, yesterday $21.00")).toBeTruthy()
      })

      it.each([
        [
          {
            status: "projected",
            pace: 9,
            at_reset: 100,
            runs_out_at: Date.UTC(2026, 11, 28, 12) / 1000,
          },
          "Runs out ~Mon, Dec 28, before the reset",
        ],
        [{ status: "projected", pace: 5, at_reset: 72 }, "~72% at reset"],
        [{ status: "needs_data", pace: 0, at_reset: 0 }, "Forecast needs 3 days of data"],
      ] as const)("forecast %j", (forecast, text) => {
        const v = showSummary(withSpend({ forecast }))
        expect(row(v).getByText(text)).toBeTruthy()
      })

      it("shows a forecast although the percent reads 100", () => {
        const v = showSummary(
          withSpend({ percent: 100, forecast: { status: "projected", pace: 5, at_reset: 100 } }),
        )
        expect(row(v).getByText("~100% at reset")).toBeTruthy()
      })

      it("shows no forecast line when the server says none", () => {
        const v = showSummary(withSpend({ forecast: { status: "none", pace: 0, at_reset: 0 } }))
        expect(row(v).queryByText(/at reset|Runs out|Forecast needs/)).toBeNull()
      })

      it("keeps the chip but no today so far and no forecast once waiting", () => {
        const v = showSummary(
          withSpend({
            waiting: true,
            chip: { today: 8.33, yesterday: 21, direction: "down" },
            forecast: { status: "projected", pace: 5, at_reset: 72 },
          }),
        )
        expect(row(v).getByText("▼ $8.33 vs $21.00")).toBeTruthy()
        expect(row(v).queryByText("today so far")).toBeNull()
        expect(row(v).queryByText(/at reset/)).toBeNull()
      })

      it("keeps the chip and forecast when the reading failed", () => {
        const v = showSummary(
          withSpend(
            {
              chip: { today: 8.33, yesterday: 21, direction: "down" },
              forecast: { status: "projected", pace: 5, at_reset: 72 },
            },
            { failed: true },
          ),
        )
        expect(row(v).getByText("▼ $8.33 vs $21.00")).toBeTruthy()
        expect(row(v).getByText("~72% at reset")).toBeTruthy()
      })

      it("shows the chip and today so far on a row with no reset time", () => {
        const v = showSummary(
          withSpend({
            period: undefined,
            resets_at: undefined,
            chip: { today: 8.33, yesterday: 21, direction: "down" },
          }),
        )
        expect(row(v).getByText("▼ $8.33 vs $21.00")).toBeTruthy()
        expect(row(v).getByText("today so far")).toBeTruthy()
        expect(row(v).queryByText(/^resets /)).toBeNull()
      })
    })

    it("has no spend row or GX spend line without a spend limit block", () => {
      const v = show({ five_hour: win(34) })
      expect(v.queryByRole("group", { name: "Spend limit" })).toBeNull()
      expect(v.queryByText(/GX spend/)).toBeNull()
    })

    it("puts the row after the windows and Codex after the GX spend line", () => {
      const v = showSummary({
        ...withSpend({}, { five_hour: win(34) }),
        codex: { five_hour: win(12) },
      })
      const text = v.container.textContent!
      const at = (s: string) => text.indexOf(s)
      expect(at("5h limit")).toBeLessThan(at("Spend limit"))
      expect(at("GX spend (est.)")).toBeLessThan(at("Codex limits"))
    })
  })
})
