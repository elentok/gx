import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Window } from "../generated/server"
import type { FetchSpend, Spend } from "./spend"
import { byContent, renderSpend, spendOf, spendWindow } from "./spend.testutil"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const win = (harness: string, bar_minutes: number, total: number, over: Partial<Window> = {}) =>
  spendWindow({ harness, limit_id: `${harness}-${bar_minutes}`, bar_minutes, total, ...over })

const GROUPS = ["Design", "Other", "Queue", "Queue implement"]
const TOTALS: Record<string, number> = { "": 30, Design: 7, Other: 4, Queue: 5 }

// The server filters; the fake does the same for the totals.
const fetchSpend: FetchSpend = async (group = "") =>
  spendOf([win("Claude", 15, TOTALS[group] ?? 0), win("Codex", 60, TOTALS[group] ?? 0)], {
    group,
    groups: GROUPS,
  })

const renderAt = (path: string, fetcher: FetchSpend = fetchSpend) =>
  renderSpend(fetcher, "desktop", path).router

const search = (r: ReturnType<typeof renderAt>) => r.state.location.search

async function openPicker() {
  fireEvent.click(await screen.findByRole("button", { name: /^(All|Design|Merge|Other)$/ }))
  return screen.findAllByRole("menuitem")
}

test("the picker reads All and lists All plus one entry per exact group", async () => {
  renderAt("/stats/spend")
  const items = await openPicker()
  expect(items.map((i) => i.textContent)).toEqual(["All", ...GROUPS])
})

test("picking Design sets the URL, filters the cards and notes the limit line", async () => {
  const router = renderAt("/stats/spend")
  await screen.findByText("Claude · 5-hour window")
  expect(screen.getAllByText("$30.00")).toHaveLength(2)
  const items = await openPicker()
  fireEvent.click(items.find((i) => i.textContent === "Design")!)
  await waitFor(() => expect(search(router)).toBe("?group=Design"))
  await waitFor(() => expect(screen.getAllByText("$7.00")).toHaveLength(2))
  expect(screen.getByRole("button", { name: "Design" })).toBeTruthy()
  expect(screen.getAllByText(/limit line still counts every group/)).toHaveLength(2)
  expect(screen.getAllByText(/\$0\.31 per limit point/)).toHaveLength(2)
})

test("a group with no spend is listed and says so on every card", async () => {
  renderAt("/stats/spend?group=Merge")
  const items = await openPicker()
  expect(items.map((i) => i.textContent)).toContain("Merge")
  fireEvent.keyDown(document.activeElement!, { key: "Escape" })
  await waitFor(() => expect(screen.getAllByText(/No Merge spend in this window/)).toHaveLength(2))
})

test("a Codex card under Queue implement says there is no spend", async () => {
  renderAt("/stats/spend?group=Queue%20implement")
  await waitFor(() =>
    expect(screen.getAllByText(/No Queue implement spend in this window/)).toHaveLength(2),
  )
})

test("Other filters through the read, and All removes the parameter", async () => {
  const seen = vi.fn(fetchSpend)
  const router = renderAt("/stats/spend", seen)
  let items = await openPicker()
  fireEvent.click(items.find((i) => i.textContent === "Other")!)
  await waitFor(() => expect(seen).toHaveBeenCalledWith("Other", [], undefined))
  expect(search(router)).toBe("?group=Other")
  await waitFor(() => expect(screen.queryAllByRole("menuitem")).toHaveLength(0))
  items = await openPicker()
  fireEvent.click(items.find((i) => i.textContent === "All")!)
  await waitFor(() => expect(search(router)).toBe(""))
})

test("the coverage band and the at-least total stay under a filter", async () => {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, "0")
  const today = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
  const partial = async (group = "") =>
    ({
      ...(await fetchSpend(group)),
      windows: [win("Claude", 15, 7, { start: new Date(d.getTime() - 3600_000).toISOString() })],
      coverage: [{ day: today, claude: "partial", codex: "partial" }],
    }) as Spend
  renderAt("/stats/spend?group=Design", partial)
  await screen.findByTestId("spend-partial-overlay")
  expect(screen.getByText(byContent("at least $7.00"))).toBeTruthy()
})
