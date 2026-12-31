import { fireEvent } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import { renderThemed } from "../render"
import { DayChart } from "./DayChart"
import { dayAxis } from "./dayAxis"

const days = ["Mon", "Tue", "Wed"]

describe("DayChart", () => {
  it("stacks two series on one day", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="stacked"
        series={[
          { key: "a", label: "A", color: "blue", values: [2, 1, 1] },
          { key: "b", label: "B", color: "purple", values: [2, 1, 1] },
        ]}
      />,
    )
    const first = [...container.querySelectorAll<SVGRectElement>('[data-bar="0"]')]
    expect(first.map((r) => r.dataset.series)).toEqual(["a", "b"])
    const [a, b] = first
    expect(Number(b.getAttribute("y")) + Number(b.getAttribute("height"))).toBe(
      Number(a.getAttribute("y")),
    )
  })

  const one = (values: (number | null)[]) => [
    { key: "a", label: "A", color: "blue" as const, values },
  ]

  it("marks a no-data day on the baseline and leaves a zero day without a bar", () => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(undefined, days)} series={one([3, null, 0])} />,
    )
    expect(container.querySelector("[data-nodata='1']")).not.toBeNull()
    expect(container.querySelector("pattern")).toBeNull()
    expect(container.querySelector('[data-bar="1"]')).toBeNull()
    expect(container.querySelector('[data-bar="2"]')).toBeNull()
    expect(container.querySelector("[data-nodata='2']")).toBeNull()
    expect(container.querySelector('[data-bar="0"]')).not.toBeNull()
  })

  it.each([
    [14, 1],
    [30, 0],
    [undefined, 0],
  ])("writes 0 on a zero day only on range 14 (range %s)", (range, zeros) => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(range, days)} series={one([3, null, 0])} />,
    )
    expect(container.querySelectorAll("[data-zero]")).toHaveLength(zeros)
    if (zeros) expect(container.querySelector("[data-zero='2']")!.textContent).toBe("0")
  })

  it("treats a day with one null and one zero series as neither no-data nor zero", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(14, days)}
        series={[...one([null, 1, 1]), { key: "b", label: "B", color: "pink", values: [0, 1, 1] }]}
      />,
    )
    expect(container.querySelector("[data-nodata]")).toBeNull()
    expect(container.querySelector("[data-zero]")).toBeNull()
  })

  it("gives coming days a place with no bar, mark, 0 or button", () => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(14, days, ["Thu", "Fri"])} series={one([3, null, 0])} />,
    )
    const slots = container.querySelectorAll("[data-slot]")
    expect(slots).toHaveLength(5)
    expect([...slots].slice(3).map((s) => s.childElementCount)).toEqual([0, 0])
    expect(container.querySelectorAll("[data-hit]")).toHaveLength(3)
    expect(container.querySelector("[data-baseline]")).not.toBeNull()
  })

  it.each([
    [14, "0px"],
    [30, "1px"],
    [90, "0px"],
  ])("spaces the slots for range %s", (range, gap) => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(range, days)} series={one([1, 1, 1])} />,
    )
    const rows = [
      container.querySelector<HTMLElement>("[data-slot]")!.parentElement!,
      container.querySelector<HTMLElement>("[data-hit]")!.parentElement!,
    ]
    expect(rows.map((r) => r.style.columnGap)).toEqual([gap, gap])
  })

  // `n` day keys from Monday 2026-11-02 on.
  const keys = (n: number, from = 0) =>
    Array.from({ length: n }, (_, i) =>
      new Date(Date.UTC(2026, 10, 2 + from + i)).toISOString().slice(0, 10),
    )
  const chartOf = (range: number | undefined, n: number, coming = 0) =>
    renderThemed(
      <DayChart axis={dayAxis(range, keys(n), keys(coming, n))} series={one(Array(n).fill(1))} />,
    ).container
  const labels = (container: HTMLElement) =>
    [...container.querySelectorAll<HTMLElement>("[data-day-label]")]
      .filter((l) => l.textContent !== "")
      .map((l) => [Number(l.dataset.dayLabel), l.textContent])
  const todays = (container: HTMLElement) =>
    [...container.querySelectorAll<HTMLElement>("[data-today]")].map((l) => l.textContent)

  it("writes the day of the month under every place of range 14 and marks today", () => {
    const container = chartOf(14, 11, 3)
    expect(labels(container).map(([, text]) => text)).toEqual(
      "2 3 4 5 6 7 8 9 10 11 12 13 14 15".split(" "),
    )
    expect(todays(container)).toEqual(["12"])
    const today = container.querySelector<HTMLElement>("[data-today]")!
    expect([today.style.color, today.style.fontWeight]).toEqual([
      "var(--chakra-colors-text)",
      "700",
    ])
  })

  it("marks the last place as today when no day is coming", () => {
    expect(todays(chartOf(14, 14))).toEqual(["15"])
  })

  it("puts one background behind the last seven of the 14 places", () => {
    const bands = chartOf(14, 11, 3).querySelectorAll<HTMLElement>("[data-week-band]")
    expect(bands).toHaveLength(1)
    expect([bands[0].style.left, bands[0].style.width]).toEqual(["50%", "50%"])
  })

  it.each([
    [
      30,
      [
        [0, "Nov 2"],
        [7, "Nov 9"],
        [14, "Nov 16"],
        [21, "Nov 23"],
        [29, "Today"],
      ],
    ],
    [
      90,
      [
        [0, "Nov 2"],
        [30, "Dec 2"],
        [60, "Jan 1"],
        [89, "Today"],
      ],
    ],
  ])("writes spaced dates and Today on range %s, with no background", (range, want) => {
    const container = chartOf(range, range)
    expect(labels(container)).toEqual(want)
    expect(todays(container)).toEqual([])
    expect(container.querySelector("[data-week-band]")).toBeNull()
  })

  it("draws no labels and no background without a range", () => {
    const container = chartOf(undefined, 14)
    expect(container.querySelector("[data-day-label]")).toBeNull()
    expect(container.querySelector("[data-week-band]")).toBeNull()
  })

  it("draws a small non-zero value at least 2px high", () => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(undefined, days)} series={one([1, 1000, 0])} />,
    )
    expect(container.querySelector('[data-bar="0"]')!.getAttribute("height")).toBe("2")
  })

  const spans = (container: HTMLElement) =>
    [...container.querySelectorAll('[data-bar="0"]')].map((r) => {
      const y = Number(r.getAttribute("y"))
      const height = Number(r.getAttribute("height"))
      return { y, height, end: y + height }
    })

  it("keeps a stack with small segments inside the chart, each still 2px high", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="stacked"
        series={[
          { key: "a", label: "A", color: "blue", values: [1000, 1, 1] },
          { key: "b", label: "B", color: "purple", values: [1, 1, 1] },
          { key: "c", label: "C", color: "pink", values: [1, 1, 1] },
        ]}
      />,
    )
    const [big, ...small] = spans(container)
    expect(small.map((r) => r.height)).toEqual([2, 2])
    for (const r of [big, ...small]) expect(r.y).toBeGreaterThanOrEqual(0)
  })

  it("keeps a tiny removed bar inside the chart below the baseline", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="diverging"
        series={[
          { key: "added", label: "Added", color: "pink", values: [1000, 1, 1] },
          { key: "removed", label: "Removed", color: "cyan", values: [1, 0, 0] },
        ]}
      />,
    )
    const [added, removed] = spans(container)
    expect(removed.height).toBe(2)
    expect(removed.end).toBeLessThanOrEqual(110)
    expect(added.y).toBeGreaterThanOrEqual(0)
  })

  it("draws removed bars below the baseline", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="diverging"
        series={[
          { key: "added", label: "Added", color: "pink", values: [4, 1, 1] },
          { key: "removed", label: "Removed", color: "cyan", values: [2, 1, 1] },
        ]}
      />,
    )
    const baseline = Number(container.querySelector("[data-baseline]")!.getAttribute("y1"))
    const removed = container.querySelector<SVGRectElement>(
      '[data-bar="0"][data-series="removed"]',
    )!
    const added = container.querySelector<SVGRectElement>('[data-bar="0"][data-series="added"]')!
    expect(Number(removed.getAttribute("y"))).toBe(baseline)
    expect(Number(added.getAttribute("y")) + Number(added.getAttribute("height"))).toBe(baseline)
  })

  it("puts side-by-side series next to each other", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="side-by-side"
        series={[
          { key: "a", label: "A", color: "blue", values: [1, 1, 1] },
          { key: "b", label: "B", color: "purple", values: [1, 1, 1] },
        ]}
      />,
    )
    const slot = container.querySelector("[data-slot]")!
    const bars = [...slot.querySelectorAll<SVGRectElement>('[data-bar="0"]')]
    expect(bars.map((r) => r.dataset.series)).toEqual(["a", "b"])
    // Each series has its own column, so the bars cannot overlap.
    expect(bars[0].closest("svg")).not.toBe(bars[1].closest("svg"))
    expect(bars[0].getAttribute("y")).toBe(bars[1].getAttribute("y"))
  })

  it("draws a series in a chart color token", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[{ key: "a", label: "A", color: "blue-green", values: [1, 1, 1] }]}
      />,
    )
    expect(container.querySelector('[data-bar="0"]')!.getAttribute("fill")).toBe(
      "var(--chakra-colors-chart-blue-green)",
    )
  })

  it("draws a day's own color on its bar and popup swatch over the series color", () => {
    const { container, getByRole } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[{ key: "a", label: "A", color: "green", values: [1, 1, 1] }]}
        dayColors={["red", undefined, undefined]}
      />,
    )
    const fill = (i: number) => container.querySelector(`[data-bar="${i}"]`)!.getAttribute("fill")
    expect(fill(0)).toBe("var(--chakra-colors-chart-red)")
    expect(fill(1)).toBe("var(--chakra-colors-chart-green)")
    const swatch = () => getByRole("tooltip").querySelector<HTMLElement>("p span")!.style.background
    fireEvent.mouseEnter(container.querySelector("[data-hit='0']")!)
    expect(swatch()).toBe("var(--chakra-colors-chart-red)")
    fireEvent.mouseEnter(container.querySelector("[data-hit='1']")!)
    expect(swatch()).toBe("var(--chakra-colors-chart-green)")
  })

  it("gives a dim day a lighter fill and a full-color outline on each segment", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="stacked"
        series={[...one([1, 1, 1]), { key: "b", label: "B", color: "pink", values: [1, 1, 1] }]}
        dayStyles={["dim", undefined, undefined]}
      />,
    )
    const looks = (i: number) =>
      [...container.querySelectorAll(`[data-bar="${i}"]`)].map((r) =>
        ["fill-opacity", "stroke", "opacity"].map((a) => r.getAttribute(a)),
      )
    expect(looks(0)).toEqual([
      ["0.45", "var(--chakra-colors-chart-blue)", null],
      ["0.45", "var(--chakra-colors-chart-pink)", null],
    ])
    expect(looks(1)).toEqual([
      [null, null, null],
      [null, null, null],
    ])
    // On an SVG shape a bare inset() clips to the stroke box, which cuts nothing off.
    const clip = container.querySelector<SVGRectElement>('[data-bar="0"]')!.style.clipPath
    expect(clip).toBe("inset(0) fill-box")
  })

  it("draws bars against the scale's gridlines and marks a dot day", () => {
    const { container } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        kind="stacked"
        scaleFormat={(v) => `$${v}`}
        dayStyles={[undefined, "dot", undefined]}
        series={[
          ...one([30, 0.1, 100]),
          { key: "b", label: "B", color: "pink", values: [20, 0, 80] },
        ]}
      />,
    )
    const ticks = [...container.querySelectorAll("[data-tick]")].map((t) => t.textContent)
    expect(ticks).toEqual(["$0", "$50", "$100", "$150", "$200"])
    const at = (sel: string, name: string) =>
      Number(container.querySelector(sel)!.getAttribute(name))
    expect(at('[data-bar="0"][data-series="b"]', "y")).toBeCloseTo(at('[data-gridline="50"]', "y1"))
    // A day too small to see is still drawn.
    expect(at('[data-bar="1"]', "height")).toBeCloseTo(2)
    expect(
      [...container.querySelectorAll("[data-dot]")].map((d) => d.getAttribute("data-dot")),
    ).toEqual(["1"])
    expect(container.querySelector('[data-bar="1"]')!.getAttribute("fill-opacity")).toBeNull()
  })

  it("has no scale or dots unless asked", () => {
    const { container } = renderThemed(
      <DayChart axis={dayAxis(undefined, days)} series={one([1, 2, 3])} />,
    )
    expect(container.querySelector("[data-tick], [data-gridline], [data-dot]")).toBeNull()
  })

  it("writes a series' own day text and lines, and skips it on a day without them", () => {
    const { container, getByRole } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[
          {
            key: "a",
            label: "A",
            color: "blue",
            values: [3, 1, 1],
            tips: [{ value: "$3 (100%)", lines: ["one: $2", "two: $1"] }],
          },
        ]}
      />,
    )
    fireEvent.mouseEnter(container.querySelector("[data-hit='0']")!)
    expect(getByRole("tooltip").textContent).toBe("MonA: $3 (100%)one: $2two: $1")
    fireEvent.mouseEnter(container.querySelector("[data-hit='1']")!)
    expect(getByRole("tooltip").textContent).toBe("Tue")
  })

  it("shows per-day notes and extra rows in the tooltip", () => {
    const { container, getByRole } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[{ key: "a", label: "A", color: "blue", values: [1, 1, 1] }]}
        dayNotes={[["rebuilt from transcripts"], undefined, undefined]}
        extraRows={[[{ label: "Limit", value: "40%" }], undefined, undefined]}
      />,
    )
    fireEvent.mouseEnter(container.querySelector("[data-hit='0']")!)
    expect(getByRole("tooltip").textContent).toBe("MonA: 1Limit: 40%rebuilt from transcripts")
    fireEvent.mouseEnter(container.querySelector("[data-hit='1']")!)
    expect(getByRole("tooltip").textContent).toBe("TueA: 1")
  })

  it("opens a day on the first tap and closes it on the second", () => {
    const { container, queryByRole } = renderThemed(
      <DayChart axis={dayAxis(undefined, days)} series={one([1, 2, 3])} />,
    )
    const hit = container.querySelector("[data-hit='1']")!
    fireEvent.pointerDown(hit)
    fireEvent.mouseEnter(hit)
    fireEvent.click(hit)
    expect(queryByRole("tooltip")).not.toBeNull()
    // The emulated mouse is still over the day, so a second tap sends no mouseenter.
    fireEvent.pointerDown(hit)
    fireEvent.click(hit)
    expect(queryByRole("tooltip")).toBeNull()
  })

  it("makes each day a button that Enter and Space toggle", () => {
    const { getByRole, queryByRole } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[{ key: "a", label: "A", color: "blue", values: [1, 2, 3] }]}
      />,
    )
    const tue = getByRole("button", { name: "Tue" })
    expect(tue.tagName).toBe("BUTTON")
    expect(tue.getAttribute("aria-pressed")).toBe("false")
    fireEvent.keyDown(tue, { key: "Enter" })
    expect(tue.getAttribute("aria-pressed")).toBe("true")
    expect(getByRole("tooltip").textContent).toBe("TueA: 2")
    fireEvent.keyDown(tue, { key: "Enter" })
    expect(queryByRole("tooltip")).toBeNull()
    fireEvent.keyDown(tue, { key: " " })
    expect(getByRole("tooltip").textContent).toBe("TueA: 2")
    fireEvent.keyDown(tue, { key: " " })
    expect(queryByRole("tooltip")).toBeNull()
    expect(tue.getAttribute("aria-pressed")).toBe("false")
  })

  it("shows the date, each value and folded series on hover, and no data for a gap", () => {
    const { container, getByRole, queryByRole } = renderThemed(
      <DayChart
        axis={dayAxis(undefined, days)}
        series={[{ key: "a", label: "Tickets", color: "blue", values: [3, null, 0] }]}
        folded={[{ key: "x", label: "Other: docs", values: [1, null, 0] }]}
      />,
    )
    expect(queryByRole("tooltip")).toBeNull()
    fireEvent.mouseEnter(container.querySelector("[data-hit='0']")!)
    expect(getByRole("tooltip").textContent).toBe("MonTickets: 3Other: docs: 1")
    fireEvent.mouseEnter(container.querySelector("[data-hit='1']")!)
    expect(getByRole("tooltip").textContent).toBe("Tueno data")
  })
})
