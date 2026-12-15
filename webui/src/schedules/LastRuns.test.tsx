import { cleanup, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { ScheduleRun, ScheduleRunStatus } from "../generated/server"
import { renderThemed } from "../ui/render"
import { LastRuns } from "./LastRuns"

afterEach(cleanup)

const run = (over: Partial<ScheduleRun>): ScheduleRun => ({
  scheduled_for: "2026-11-10T07:00:00Z",
  created_at: "",
  address: "gx:oneoff/1",
  status: "finished",
  result: "done it",
  reason: "",
  reason_text: "",
  attention_address: "",
  output_link: "",
  ...over,
})

test("every status renders its word", () => {
  const words: Record<ScheduleRunStatus, string> = {
    finished: "Finished",
    "ran-late": "Ran late",
    skipped: "Skipped",
    paused: "Paused",
    running: "Running",
    queued: "Queued",
    cancelled: "Cancelled",
    waiting: "Waiting",
    passed: "Passed",
    failed: "Failed",
    interrupted: "Interrupted",
  }
  const statuses = Object.keys(words) as ScheduleRunStatus[]
  renderThemed(<LastRuns runs={statuses.map((status) => run({ status }))} />)
  for (const w of Object.values(words)) expect(screen.getByText(w)).toBeTruthy()
  expect(screen.getByText("Last 10 runs.")).toBeTruthy()
})

test("an empty scheduled time reads Run now and a One-off links its ticket", () => {
  renderThemed(<LastRuns runs={[run({ scheduled_for: "" })]} />)
  expect(screen.getByText("Run now")).toBeTruthy()
  expect(screen.getByRole("link", { name: "gx:oneoff/1" }).getAttribute("href")).toBe(
    "#/t/gx:oneoff/1",
  )
})

test("a shell row shows its exit code, output link and waiting text", () => {
  renderThemed(
    <LastRuns
      runs={[
        run({ status: "failed", address: "", exit_code: 3, output_link: "/out/a.log" }),
        run({
          status: "waiting",
          address: "",
          scheduled_for: "2026-11-10T08:00:00Z",
          reason_text: "Waiting for load below 1.5 per core (now 2.10)",
        }),
      ]}
    />,
  )
  expect(screen.getByText("Exit 3")).toBeTruthy()
  expect(screen.getByRole("link", { name: "Output" }).getAttribute("href")).toBe("/out/a.log")
  expect(screen.getByText("Waiting for load below 1.5 per core (now 2.10)")).toBeTruthy()
})

test("a skip has no ticket link", () => {
  renderThemed(
    <LastRuns
      runs={[
        run({
          status: "skipped",
          address: "",
          reason: "late",
          reason_text: "Past the 2 h Late limit.",
        }),
      ]}
    />,
  )
  expect(screen.getByText("Past the 2 h Late limit.")).toBeTruthy()
  expect(screen.queryByRole("link")).toBeNull()
})

test("a trunk-unchanged skip shows its text, not the code", () => {
  renderThemed(
    <LastRuns
      runs={[
        run({
          status: "skipped",
          reason: "trunk-unchanged",
          reason_text: "Trunk has not changed since the last green run (abc1234).",
        }),
      ]}
    />,
  )
  expect(screen.getByText("Trunk has not changed since the last green run (abc1234).")).toBeTruthy()
  expect(screen.queryByText("trunk-unchanged")).toBeNull()
})

test("a needs-attention skip links the blocking ticket", () => {
  renderThemed(
    <LastRuns
      runs={[
        run({
          status: "skipped",
          address: "",
          reason: "previous-run-needs-attention",
          reason_text: "previous run needs attention",
          attention_address: "gx:epic/3",
        }),
      ]}
    />,
  )
  expect(screen.getByRole("link", { name: "gx:epic/3" }).getAttribute("href")).toBe("#/t/gx:epic/3")
})
