import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { Window } from "../generated/server"
import { renderThemed } from "../ui/render"
import { DeviceContext } from "../useWide"
import { SpendChart, thinTicks } from "./SpendChart"
import { spendWindow } from "./spend.testutil"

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
