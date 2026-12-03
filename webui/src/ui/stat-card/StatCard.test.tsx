import { fireEvent } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"
import { dayAxis } from "../day-chart/dayAxis"
import { renderThemed } from "../render"
import { PinButton } from "./PinButton"
import { StatCard } from "./StatCard"

const days = ["Mon", "Tue", "Wed", "Thu"]
const one = (values: (number | null)[]) => [
  { key: "a", label: "Tickets", color: "blue" as const, values },
]

describe("StatCard", () => {
  it("shows the sum and averages over days with data only", () => {
    const { getByText, queryByText } = renderThemed(
      <StatCard title="Merged" axis={dayAxis(undefined, days)} series={one([3, 5, 0, 0])} />,
    )
    expect(getByText("Merged")).toBeTruthy()
    expect(getByText("8")).toBeTruthy()
    expect(getByText("2/day")).toBeTruthy()
    expect(queryByText("partial")).toBeNull()
  })

  it("marks the headline partial and skips the no-data day in the average", () => {
    const { getByText } = renderThemed(
      <StatCard title="Merged" axis={dayAxis(undefined, days)} series={one([3, null, 5, 0])} />,
    )
    expect(getByText("partial")).toBeTruthy()
    expect(getByText("2.7/day")).toBeTruthy()
  })

  it("uses an overridden headline and small line", () => {
    const { getByText, queryByText } = renderThemed(
      <StatCard
        title="Cost"
        axis={dayAxis(undefined, days)}
        series={one([3, 5, 0, 0])}
        headline="$1.20"
        small="of $10 budget"
      />,
    )
    expect(getByText("$1.20")).toBeTruthy()
    expect(getByText("of $10 budget")).toBeTruthy()
    expect(queryByText("8")).toBeNull()
  })

  it("overrides the partial badge and renders a footer", () => {
    const { getByText, queryByText } = renderThemed(
      <StatCard
        title="Merged"
        axis={dayAxis(undefined, days)}
        series={one([3, null, 5, 0])}
        partial={false}
        footer={<p>note</p>}
      />,
    )
    expect(queryByText("partial")).toBeNull()
    expect(getByText("note")).toBeTruthy()
  })

  it("forces the partial badge on", () => {
    const { getByText } = renderThemed(
      <StatCard
        title="Merged"
        axis={dayAxis(undefined, days)}
        series={one([3, 5, 5, 0])}
        partial
      />,
    )
    expect(getByText("partial")).toBeTruthy()
  })

  it("lists each series in the legend", () => {
    const series = [
      ...one([1, 1, 1, 1]),
      { key: "b", label: "Epics", color: "pink" as const, values: [1, 1, 1, 1] },
    ]
    const { getByLabelText } = renderThemed(
      <StatCard title="Merged" axis={dayAxis(undefined, days)} series={series} chart="stacked" />,
    )
    expect(
      [...getByLabelText("Legend").querySelectorAll("li")].map((li) => li.textContent),
    ).toEqual(["Tickets", "Epics"])
  })

  it("draws a legend that differs from the series list", () => {
    const { getByLabelText } = renderThemed(
      <StatCard
        title="Launch"
        axis={dayAxis(undefined, days)}
        series={one([3, 5, 0, 0])}
        legend={[
          { label: "Under", color: "green" },
          { label: "Over", color: "red" },
        ]}
      />,
    )
    expect(
      [...getByLabelText("Legend").querySelectorAll("li")].map((li) => [
        li.textContent,
        li.querySelector<HTMLElement>("span")!.style.background,
      ]),
    ).toEqual([
      ["Under", "var(--chakra-colors-chart-green)"],
      ["Over", "var(--chakra-colors-chart-red)"],
    ])
  })

  it("draws no legend for one entry", () => {
    const { queryByLabelText } = renderThemed(
      <StatCard title="Merged" axis={dayAxis(undefined, days)} series={one([3, 5, 0, 0])} />,
    )
    expect(queryByLabelText("Legend")).toBeNull()
  })

  it("draws a line with a point per data day, no segment across a gap and no 0 text", () => {
    const { container } = renderThemed(
      <StatCard
        title="Waiting"
        axis={dayAxis(14, days)}
        series={one([3, null, 5, 0])}
        chart="line"
      />,
    )
    expect(container.querySelectorAll("[data-point]")).toHaveLength(3)
    // Only the third and fourth day are neighbours with data.
    expect(container.querySelectorAll("[data-segment]")).toHaveLength(1)
    expect(container.querySelector("[data-nodata='1']")).not.toBeNull()
    expect(container.querySelector("[data-zero]")).toBeNull()
    expect(container.querySelector("[data-point='3']")!.getAttribute("cy")).toBe(
      container.querySelector("[data-baseline]")!.getAttribute("y1"),
    )
  })

  it("gives the line chart the day labels and the week background", () => {
    const { container } = renderThemed(
      <StatCard
        title="Waiting"
        axis={dayAxis(14, ["2026-11-02", "2026-11-03"], ["2026-11-04"])}
        chart="line"
        series={one([3, 5])}
      />,
    )
    expect([...container.querySelectorAll("[data-day-label]")].map((l) => l.textContent)).toEqual([
      "2",
      "3",
      "4",
    ])
    expect(container.querySelector("[data-today]")!.textContent).toBe("3")
    expect(container.querySelector("[data-week-band]")).not.toBeNull()
  })

  it("draws the title control after the title", () => {
    const { getByText, getByRole } = renderThemed(
      <StatCard
        title="Merged"
        axis={dayAxis(undefined, days)}
        series={one([3, 5, 0, 0])}
        titleControl={<button type="button">control</button>}
      />,
    )
    const after = getByText("Merged").compareDocumentPosition(
      getByRole("button", { name: "control" }),
    )
    expect(after & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it.each([
    [false, "Pin Merged"],
    [true, "Unpin Merged"],
  ])("names the pin button and shows pressed=%s", (pinned, name) => {
    const onToggle = vi.fn()
    const { queryByRole } = renderThemed(
      <PinButton id="merged" title="Merged" pinned={pinned} onToggle={onToggle} />,
    )
    const button = queryByRole("button", { name, pressed: pinned })
    expect(button).not.toBeNull()
    expect(button!.getAttribute("data-pin-id")).toBe("merged")
    fireEvent.click(button!)
    expect(onToggle).toHaveBeenCalledOnce()
  })

  it.each(["bars", "line"] as const)("keeps coming days out of the numbers (%s)", (chart) => {
    const { container, getByText, queryByText } = renderThemed(
      <StatCard
        title="Merged"
        axis={dayAxis(undefined, days, ["Fri", "Sat"])}
        chart={chart}
        series={one([3, 5, 0, 0])}
      />,
    )
    expect(getByText("2/day")).toBeTruthy()
    expect(queryByText("partial")).toBeNull()
    expect(container.querySelectorAll("[data-slot]")).toHaveLength(6)
    expect(container.querySelector("[data-nodata]")).toBeNull()
  })
})
