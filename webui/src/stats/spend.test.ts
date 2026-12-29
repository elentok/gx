import { afterEach, expect, test, vi } from "vitest"
import { fetchSessions, fetchSpend } from "./spend"

afterEach(() => vi.unstubAllGlobals())

function stubFetch(body: unknown = {}) {
  const fetchMock = vi.fn(async (_url: string) => new Response(JSON.stringify(body)))
  vi.stubGlobal("fetch", fetchMock)
  return () => fetchMock.mock.calls[0][0]
}

const filters = {
  group: "Queue implement",
  stepKey: "implement",
  steps: ["five@100", "week@200"],
  range: { from: "2026-12-01", to: "2026-12-03" },
}
const filtersQuery =
  "step_key=implement&step=five%40100&step=week%40200&from=2026-12-01&to=2026-12-03"

test("the page read with no filters has no query string", async () => {
  const url = stubFetch()
  await fetchSpend({ group: "", split: "", stepKey: "", steps: [] })
  expect(url()).toBe("/v1/stats/spend")
})

test("the page read sends every filter", async () => {
  const url = stubFetch()
  await fetchSpend({ ...filters, split: "step" })
  expect(url()).toBe(`/v1/stats/spend?group=Queue+implement&split=step&${filtersQuery}`)
})

test.each([
  ["group", ""],
  ["step", "split=step&"],
])("the sessions read for a %s split bar sends the page filters", async (split, splitQuery) => {
  const url = stubFetch({ sessions: {} })
  await fetchSessions({ ...filters, split, harness: "Claude", limitId: "five", at: 300 })
  expect(url()).toBe(
    `/v1/stats/spend?group=Queue+implement&${splitQuery}${filtersQuery}` +
      "&sessions_harness=claude&sessions_limit=five&sessions_at=300",
  )
})
