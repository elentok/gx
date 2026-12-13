import { cleanup, screen, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { StatsDesignValues } from "../generated/statsdesigns"
import type { Stats } from "./stats"
import { renderStats, statsOf } from "./StatsPage.testutil"

afterEach(cleanup)

const noValues: StatsDesignValues = {
  spec: {},
  claim_check: {},
  review: {},
  ticket_writing: {},
  faults: {},
  quality: {},
}

const designs: Stats["designs"] = {
  rows: [
    {
      project: "gx",
      map: "past",
      before_change: true,
      values: noValues,
    },
    {
      project: "gx",
      map: "alpha",
      gx_version: "v1.2.3",
      values: {
        published_tickets: 2,
        seconds_per_ticket: 100,
        cost_per_ticket: 3,
        spec: { seconds: 45, cost: 1, tokens: 10_000 },
        claim_check: {},
        review: {},
        ticket_writing: {},
        faults: { failed_writers: 1, refused_hand_ins: 0 },
        quality: { paused_share: 0.25, build_cost_per_ticket: 2.5 },
      },
      writers: [{ writer: 1, tickets: 2, peak_context: 90_000, tool_calls: 30 }],
    },
  ],
  medians: { ...noValues, cost_per_ticket: 7 },
  writer_medians: { tool_calls: 12.5 },
  before_change: {
    designs: 4,
    medians: { ...noValues, cost_per_ticket: 9 },
    writer_medians: { tool_calls: 40 },
  },
}

const designEntry = async (section: string, name: string) => {
  const card = await screen.findByRole("group", { name: section })
  return within(card).getByRole("group", { name }).textContent
}

test("the Design section shows each sub-section per Design, with not available for no value", async () => {
  renderStats(async () => statsOf({}, { designs }), "/stats/design")
  const region = await screen.findByRole("region", { name: "Design" })
  expect(region.textContent).not.toContain("No Design data")

  const speed = await designEntry("Speed and cost per ticket", "gx:alpha")
  expect(speed).toContain("published tickets 2")
  expect(speed).toContain("time 2m")
  expect(speed).toContain("cost $3.00")
  const steps = await designEntry("Per step", "gx:alpha")
  expect(steps).toContain("spectime 45scost $1.00tokens 10K")
  expect(steps).toContain("claim checktime not availablecost not availabletokens not available")
  const writers = await designEntry("Per writer", "gx:alpha")
  expect(writers).toContain("writer 1tickets 2time not availablecost not available")
  expect(writers).toContain("peak context 90Ktool calls 30")
  const faults = await designEntry("Process faults", "gx:alpha")
  expect(faults).toContain("failed writers 1")
  expect(faults).toContain("refused hand-ins 0")
  expect(faults).toContain("wrong claims not available")
  const quality = await designEntry("Build quality", "gx:alpha")
  expect(quality).toContain("paused 25%")
  expect(quality).toContain("build cost per ticket $2.50")
  expect(quality).toContain("overrun not available")
  expect(await designEntry("Per writer", "gx:past")).toContain("writers not available")
})

test("past Designs show as before the change, with their own median apart from the new one", async () => {
  renderStats(async () => statsOf({}, { designs }), "/stats/design")
  const section = "Speed and cost per ticket"
  expect(await designEntry(section, "gx:alpha")).toContain("gx v1.2.3")
  expect(await designEntry(section, "gx:past")).toContain("before the change")
  expect(await designEntry(section, "Median")).toContain("cost $7.00")
  const baseline = await designEntry(section, "Median before the change")
  expect(baseline).toContain("cost $9.00")
  expect(baseline).toContain("4 Designs that ran writer subagents, any day")
  expect(await designEntry("Per writer", "Median")).toContain("tool calls 12.5")
  expect(await designEntry("Per writer", "Median before the change")).toContain("tool calls 40")

  const card = screen.getByRole("group", { name: section })
  const names = within(card)
    .getAllByRole("group")
    .map((g) => g.getAttribute("aria-label"))
  expect(names).toEqual(["Median", "gx:alpha", "Median before the change", "gx:past"])
})

test("a before the change median of one Design says Design, not Designs", async () => {
  const one = { ...designs, before_change: { ...designs.before_change, designs: 1 } }
  renderStats(async () => statsOf({}, { designs: one }), "/stats/design")
  const baseline = await designEntry("Speed and cost per ticket", "Median before the change")
  expect(baseline).toContain("1 Design that ran writer subagents, any day")
})

test("the Design section is one muted line with no Design data", async () => {
  renderStats(async () => statsOf(), "/stats/design")
  const region = await screen.findByRole("region", { name: "Design" })
  expect(within(region).getByText("No Design data in this range")).toBeTruthy()
  expect(within(region).queryByRole("group")).toBeNull()
})
