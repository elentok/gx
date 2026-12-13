import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { Window } from "../generated/server"
import { renderThemed } from "../ui/render"
import { DeviceContext } from "../useWide"
import { SpendChart } from "./SpendChart"
import { renderSpend, spendOf, spendWindow } from "./spend.testutil"

afterEach(cleanup)

const MIN = 60_000
const t0 = Date.parse("2026-12-13T10:00:00Z")
const iso = (m: number) => new Date(t0 + m * MIN).toISOString()
const now = t0 + 150 * MIN

const seg = (pts: [number, number][], end: number) => ({
  points: pts.map(([m, percent]) => ({ at: iso(m), percent })),
  end: iso(end),
})

const win = (over: Partial<Window>): Window =>
  spendWindow({
    start: iso(0),
    end: iso(300),
    percent: 10,
    total: 7,
    bars: [{ at: iso(0), dollars: 1, groups: { Chat: 1 } }],
    show_dollars: false,
    dollars: 0,
    ...over,
  })

test("an outage shows the No limit reading band", () => {
  renderThemed(
    <SpendChart
      w={win({
        segments: [seg([[0, 10]], 60), seg([[200, 20]], 300)],
        outages: [{ from: iso(60), to: iso(200) }],
      })}
      now={now}
    />,
  )
  expect(screen.getByTestId("spend-outage").textContent).toBe("No limit reading")
})

test("on a phone the markers use the short labels", () => {
  renderThemed(
    <DeviceContext.Provider value="phone">
      <SpendChart
        w={win({
          segments: [seg([[0, 60]], 60), seg([[140, 3]], 300)],
          outages: [{ from: iso(60), to: iso(140) }],
          reset_early: [iso(140)],
        })}
        now={now}
      />
    </DeviceContext.Provider>,
  )
  expect(screen.getByTestId("spend-outage").textContent).toBe("No reading")
  expect(screen.getByTestId("spend-reset-early").textContent).toBe("Reset early")
})

test("a reset marker shows Reset early with its day and time; none without", () => {
  const { unmount } = renderThemed(
    <SpendChart
      w={win({ segments: [seg([[0, 60]], 100), seg([[100, 3]], 300)], reset_early: [iso(100)] })}
      now={now}
    />,
  )
  const text = screen.getByTestId("spend-reset-early").textContent ?? ""
  expect(text).toMatch(/^Reset early · .+\d/)
  unmount()
  renderThemed(<SpendChart w={win({ segments: [seg([[0, 10]], 300)] })} now={now} />)
  expect(screen.queryByText(/Reset early/)).toBeNull()
  expect(screen.queryByText(/No limit reading/)).toBeNull()
})

test("a first reading above 5% shows the gap mark and the bars before it", () => {
  const w = win({ gap_mark: true, segments: [seg([[60, 12]], 300)] })
  renderThemed(<SpendChart w={w} now={now} />)
  expect(screen.getByTestId("spend-gap-mark")).toBeTruthy()
  expect(screen.getAllByTestId("spend-bar-slot").length).toBeGreaterThan(0)
  cleanup()
  renderThemed(<SpendChart w={win({ segments: [seg([[0, 5]], 300)] })} now={now} />)
  expect(screen.queryByTestId("spend-gap-mark")).toBeNull()
})

test("the tooltip limit reading matches the line at that bar", () => {
  renderThemed(
    <SpendChart
      w={win({
        bars: [
          { at: iso(0), dollars: 1, groups: { Chat: 1 } },
          { at: iso(120), dollars: 1, groups: { Chat: 1 } },
        ],
        segments: [
          seg(
            [
              [0, 10],
              [100, 25],
            ],
            300,
          ),
        ],
      })}
      now={now}
    />,
  )
  const slots = screen.getAllByTestId("spend-bar-slot")
  fireEvent.mouseEnter(slots[0])
  expect(screen.getByText("Limit 10%")).toBeTruthy()
  fireEvent.mouseEnter(slots[1])
  expect(screen.getByText("Limit 25%")).toBeTruthy()
})

test("the limit line ends in a dot with its percent", () => {
  renderThemed(
    <SpendChart
      w={win({
        segments: [
          seg(
            [
              [0, 10],
              [100, 25],
            ],
            300,
          ),
        ],
      })}
      now={now}
    />,
  )
  const dot = screen.getByTestId("spend-limit-end")
  expect(dot.nextElementSibling?.textContent).toBe("25%")
})

test("the weekly axis reads Tue 8 style, style", () => {
  renderThemed(
    <SpendChart w={win({ bar_minutes: 60, end: iso(7 * 24 * 60), segments: [] })} now={now} />,
  )
  const labels = screen.getAllByTestId("spend-time-tick").map((t) => t.querySelector("text"))
  expect(labels.map((l) => l?.textContent)).toSatisfy((ls: string[]) =>
    ls.every((l) => /^\p{L}+\.? \d+$/u.test(l)),
  )
})

test("a limit pinned at 100% draws a flat line and no bar", () => {
  renderThemed(
    <SpendChart
      w={win({ bars: [], total: 0, percent: 100, segments: [seg([[0, 100]], 300)] })}
      now={now}
    />,
  )
  const pts = screen.getByTestId("spend-limit-line").getAttribute("points") ?? ""
  const ys = pts.split(" ").map((p) => p.split(",")[1])
  expect(new Set(ys).size).toBe(1)
  expect(screen.queryAllByTestId("spend-bar-slot")).toHaveLength(0)
})

test("the card total is the whole window total after a reset", async () => {
  const w = win({
    total: 9.5,
    segments: [seg([[0, 60]], 100), seg([[100, 3]], 300)],
    reset_early: [iso(100)],
  })
  renderSpend(async () => spendOf([w]))
  expect(await screen.findByText("$9.50")).toBeTruthy()
})
