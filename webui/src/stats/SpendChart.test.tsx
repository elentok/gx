import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { Window } from "../generated/server"
import { renderThemed } from "../ui/render"
import { DeviceContext } from "../useWide"
import { SpendChart, thinTicks } from "./SpendChart"
import { gatewayWindow, spendWindow } from "./spend.testutil"

afterEach(cleanup)

const MIN = 60_000
const t0 = Date.parse("2026-12-13T10:00:00Z")

function win(harness: string, groups: Record<string, number>[]): Window {
  const bars = groups.map((g, i) => ({
    at: new Date(t0 + i * 15 * MIN).toISOString(),
    dollars: Object.values(g).reduce((a, v) => a + v, 0),
    groups: g,
  }))
  return spendWindow({
    harness,
    start: new Date(t0).toISOString(),
    end: new Date(t0 + 300 * MIN).toISOString(),
    percent: 10,
    total: bars.reduce((a, b) => a + b.dollars, 0),
    bars,
    show_dollars: false,
    dollars: 0,
  })
}

test("a range chart has dollars only: no limit axis, line, reading or legend entry", () => {
  const w = win("Claude", [{ Chat: 2 }, { Chat: 1, Queue: 3 }])
  w.now = true
  w.end = new Date(t0 + 300 * MIN).toISOString()
  const now = t0 + 30 * MIN
  renderThemed(<SpendChart w={w} now={now} range />)
  expect(screen.queryByText("100%")).toBeNull()
  expect(screen.queryByText(/Limit used/)).toBeNull()
  expect(screen.queryByTestId("spend-limit-line")).toBeNull()
  expect(screen.queryByTestId("spend-after-now")).toBeNull()
  expect(screen.getByText("Now")).toBeTruthy()
  const legend = within(screen.getByTestId("spend-legend"))
  expect(legend.getByText("Chat").parentElement?.textContent).toContain("$3.00")
  expect(legend.getByText("Queue").parentElement?.textContent).toContain("$3.00")
  fireEvent.mouseEnter(screen.getAllByTestId("spend-bar-slot")[1])
  const tip = within(screen.getByRole("tooltip"))
  expect(tip.getByText("Total $4.00")).toBeTruthy()
  expect(screen.queryByText(/^Limit /)).toBeNull()
})

test("a daily range bar is named by its day in the tooltip and marks a partial last bar", () => {
  const w = win("Codex", [{ Chat: 2 }])
  w.bar_minutes = 1440
  w.bars = w.bars.map((b) => ({ ...b, partial: true }))
  renderThemed(<SpendChart w={w} now={t0 - MIN} range />)
  fireEvent.mouseEnter(screen.getByTestId("spend-bar-slot"))
  expect(screen.getByRole("tooltip").textContent).not.toMatch(/ – /)
  expect(screen.getByTestId("spend-chart").querySelector("[data-partial]")).toBeTruthy()
})

const inWindow = t0 + 60 * MIN
const spent: Record<string, number>[] = [
  { Chat: 1, "Queue implement": 2, Other: 3 },
  {},
  { Chat: 4 },
]

test("the legend names Chat and the finer Queue groups, with dollars and no Triage", () => {
  renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  const legend = within(screen.getByTestId("spend-legend"))
  expect(legend.getByText("Chat").nextSibling?.textContent).toBe("$5.00")
  expect(legend.getByText("Queue implement")).toBeTruthy()
  expect(legend.getByText("Other")).toBeTruthy()
  expect(legend.queryByText("Triage")).toBeNull()
  expect(legend.queryByText("Interactive")).toBeNull()
})

test("the Codex legend reads Outside gx for Other, and Triage shows once it spent", () => {
  renderThemed(<SpendChart w={win("Codex", [{ Other: 3, Triage: 1 }])} now={inWindow} />)
  const legend = within(screen.getByTestId("spend-legend"))
  expect(legend.getByText("Outside gx")).toBeTruthy()
  expect(legend.queryByText("Other")).toBeNull()
  expect(legend.getByText("Triage")).toBeTruthy()
})

test("hovering a bar shows its range, groups, total and a dash for the limit", () => {
  renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  fireEvent.mouseEnter(screen.getAllByTestId("spend-bar-slot")[0])
  const tip = within(screen.getByRole("tooltip"))
  expect(tip.getByText(/ – /)).toBeTruthy()
  expect(tip.getByText("Chat $1.00")).toBeTruthy()
  expect(tip.getByText("Queue implement $2.00")).toBeTruthy()
  expect(tip.getByText("Total $6.00")).toBeTruthy()
  expect(tip.getByText("Limit —")).toBeTruthy()
  fireEvent.mouseLeave(screen.getAllByTestId("spend-bar-slot")[0])
  expect(screen.queryByRole("tooltip")).toBeNull()
})

test("an open window shows Now and the shaded rest; an ended one shows neither", () => {
  const { unmount } = renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  expect(screen.getByText("Now")).toBeTruthy()
  expect(screen.getByTestId("spend-after-now")).toBeTruthy()
  unmount()
  renderThemed(<SpendChart w={win("Claude", spent)} now={t0 + 400 * MIN} />)
  expect(screen.queryByText("Now")).toBeNull()
  expect(screen.queryByTestId("spend-after-now")).toBeNull()
})

test("a gateway period draws daily bars; only the current one shows Now and the shaded rest", () => {
  const day = 1440 * MIN
  const w = gatewayWindow({
    start: new Date(t0 - 2 * day).toISOString(),
    end: new Date(t0 + 28 * day).toISOString(),
    bars: [0, 1].map((i) => ({
      at: new Date(t0 - (2 - i) * day).toISOString(),
      dollars: 3,
      groups: { Chat: 3 },
    })),
  })
  const { unmount } = renderThemed(<SpendChart w={w} now={t0} />)
  expect(screen.getByTestId("spend-chart").getAttribute("data-bar-minutes")).toBe("1440")
  expect(screen.getAllByTestId("spend-bar-slot")).toHaveLength(2)
  expect(screen.getAllByTestId("spend-time-tick").length).toBeGreaterThan(0)
  expect(screen.getByText("Now")).toBeTruthy()
  expect(screen.getByTestId("spend-after-now")).toBeTruthy()
  unmount()
  renderThemed(<SpendChart w={w} now={t0 + 40 * day} />)
  expect(screen.queryByText("Now")).toBeNull()
  expect(screen.queryByTestId("spend-after-now")).toBeNull()
})

test("a phone keeps fewer axis labels than a desktop, never two neighbours", () => {
  const { unmount } = renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  const desktop = screen.getAllByTestId("spend-time-tick").length
  unmount()
  renderThemed(
    <DeviceContext.Provider value="phone">
      <SpendChart w={win("Claude", spent)} now={inWindow} />
    </DeviceContext.Provider>,
  )
  expect(screen.getAllByTestId("spend-time-tick").length).toBeLessThan(desktop)
  const kept = [...thinTicks(5, true)]
  expect(kept.every((v, i) => i === 0 || v - kept[i - 1] > 1)).toBe(true)
})

test("axes show dollars on the left and limit percent on the right", () => {
  renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  expect(screen.getByText("0%")).toBeTruthy()
  expect(screen.getByText("100%")).toBeTruthy()
  expect(screen.getAllByText(/^\$/).length).toBeGreaterThan(0)
})

test("the legend ends with the limit entry and keeps the filtered group at $0.00", () => {
  renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} group="Design" />)
  const legend = within(screen.getByTestId("spend-legend"))
  expect(legend.getByText("Design").nextSibling?.textContent).toBe("$0.00")
  expect(legend.getByText("Limit used (right axis)")).toBeTruthy()
})

test("a 5-hour window labels its hour marks on the time axis", () => {
  renderThemed(<SpendChart w={win("Claude", spent)} now={inWindow} />)
  expect(screen.getAllByTestId("spend-time-tick").length).toBeGreaterThanOrEqual(5)
})

test("with the step split the legend, tooltip and label name steps with dollars", () => {
  const w = win("Claude", [{ b: 1, a: 2 }])
  const labels = { a: "Spec grilling", b: "Merge" }
  renderThemed(<SpendChart w={w} now={t0} split="step" labels={labels} />)
  const legend = within(screen.getByTestId("spend-legend"))
  expect(legend.getByText("Spec grilling").parentElement?.textContent).toContain("$2.00")
  expect(legend.getByText("Merge").parentElement?.textContent).toContain("$1.00")
  fireEvent.mouseEnter(screen.getAllByTestId("spend-bar-slot")[0])
  expect(within(screen.getByRole("tooltip")).getByText("Merge $1.00")).toBeTruthy()
  expect(screen.getByRole("img").getAttribute("aria-label")).toBe("Claude spend by step")
})

const NOW_AFTER = t0 + 120 * MIN

/** Bars 0 and 1 have spend, bar 2 is empty, bar 3 has spend but starts after now. */
function spikeWin(harness = "Claude") {
  const w = win(harness, [{ Chat: 2 }, { Chat: 25.4 }, {}, { Chat: 1 }])
  w.bars[1] = { ...w.bars[1], spike: true }
  w.usual_bar = 2
  return w
}

test.each([
  ["a 5-hour window", () => spikeWin(), false],
  ["a gateway period", () => ({ ...spikeWin(), bar_minutes: 15 }), false],
  ["a custom range", () => spikeWin(), true],
  ["a Codex window", () => spikeWin("Codex"), false],
])("%s: bars with spend are buttons, empty and future bars are not", (_, make, range) => {
  const w = make()
  const seen: number[] = []
  renderThemed(
    <SpendChart w={w} now={t0 + 20 * MIN} range={range} onActivate={(s) => seen.push(s.total)} />,
  )
  const buttons = screen.getAllByRole("button")
  expect(buttons).toHaveLength(2)
  expect(buttons[1].getAttribute("aria-label")).toMatch(/ – .*, \$25\.40$/)
  fireEvent.click(buttons[1])
  fireEvent.keyDown(buttons[1], { key: "Enter" })
  fireEvent.keyDown(buttons[1], { key: " " })
  expect(seen).toEqual([25.4, 25.4, 25.4])
  const slots = screen.getAllByTestId("spend-bar-slot")
  expect(slots).toHaveLength(4)
  for (const inert of [slots[2], slots[3]]) {
    expect(inert.getAttribute("tabindex")).toBeNull()
    expect(inert.getAttribute("aria-label")).toBeNull()
  }
})

test("a spike bar has a triangle and a tooltip line, and keeps its colours", () => {
  renderThemed(<SpendChart w={spikeWin()} now={NOW_AFTER} />)
  expect(
    screen.getAllByTestId("spend-chart")[0].querySelectorAll('[data-part="spend-spike"]'),
  ).toHaveLength(1)
  fireEvent.mouseEnter(screen.getAllByTestId("spend-bar-slot")[1])
  expect(screen.getByRole("tooltip").textContent).toContain(
    "Spike: $25.40, about 13 times the usual $2.00 bar in this window",
  )
  fireEvent.mouseLeave(screen.getAllByTestId("spend-bar-slot")[1])
  fireEvent.mouseEnter(screen.getAllByTestId("spend-bar-slot")[0])
  expect(screen.getByRole("tooltip").textContent).not.toContain("Spike")
})

test("a partial bar carries data-partial and no triangle", () => {
  const w = win("Claude", [{ Chat: 2 }, { Chat: 3 }])
  w.bars[1] = { ...w.bars[1], partial: true }
  renderThemed(<SpendChart w={w} now={t0 + 20 * MIN} />)
  expect(screen.getByTestId("spend-chart").querySelectorAll("[data-partial]")).toHaveLength(1)
  expect(screen.getByTestId("spend-chart").querySelector('[data-part="spend-spike"]')).toBeNull()
})

/** Runs `render` with a ResizeObserver that reports `width` as soon as it observes. */
function withCardWidth(width: number, render: () => void) {
  const original = globalThis.ResizeObserver
  globalThis.ResizeObserver = class {
    constructor(private cb: ResizeObserverCallback) {}
    observe() {
      this.cb([{ contentRect: { width } } as ResizeObserverEntry], this as never)
    }
    unobserve() {}
    disconnect() {}
  }
  try {
    render()
  } finally {
    globalThis.ResizeObserver = original
  }
}

const viewBoxH = () =>
  Number(screen.getByTestId("spend-chart").getAttribute("viewBox")?.split(" ")[3])

test("the desktop plot renders about 210px tall at a measured card width; phone and range keep their height", () => {
  const w = win("Claude", spent)
  withCardWidth(750, () => renderThemed(<SpendChart w={w} now={inWindow} />))
  const plotPx = ((viewBoxH() - 16 - 26) * 750) / 1044
  expect(plotPx).toBeGreaterThan(205)
  expect(plotPx).toBeLessThan(215)
  cleanup()
  renderThemed(<SpendChart w={w} now={inWindow} />)
  expect(viewBoxH()).toBe(250)
  cleanup()
  withCardWidth(750, () => renderThemed(<SpendChart w={w} now={inWindow} range />))
  expect(viewBoxH()).toBe(250)
  cleanup()
  withCardWidth(342, () =>
    renderThemed(
      <DeviceContext.Provider value="phone">
        <SpendChart w={w} now={inWindow} />
      </DeviceContext.Provider>,
    ),
  )
  expect(screen.getByTestId("spend-chart").getAttribute("viewBox")).toBe("0 0 342 193")
})

test("the end label of a limit that stops at Now stays left of the Now marker; elsewhere it keeps its place", () => {
  const labelAt = (endMin: number) => {
    const segments = [
      {
        points: [{ at: new Date(t0).toISOString(), percent: 0 }],
        end: new Date(t0 + endMin * MIN).toISOString(),
      },
    ]
    renderThemed(<SpendChart w={{ ...win("Claude", spent), segments }} now={t0 + 150 * MIN} />)
    const x = Number(screen.getByTestId("spend-limit-end-label").getAttribute("x"))
    const dot = Number(screen.getByTestId("spend-limit-end").getAttribute("cx"))
    cleanup()
    return { x, dot }
  }
  const atNow = labelAt(150)
  expect(atNow.x).toBeLessThanOrEqual(atNow.dot - 14)
  const far = labelAt(60)
  expect(far.x).toBe(far.dot - 8)
})
