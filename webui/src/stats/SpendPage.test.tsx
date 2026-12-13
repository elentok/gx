import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Window } from "../generated/server"
import { limitLine } from "./SpendPage"
import type { FetchSpend, Spend } from "./spend"
import { renderSpend, spendOf, spendWindow } from "./spend.testutil"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const win = (harness: string, bar_minutes: number, over: Partial<Window> = {}): Window =>
  spendWindow({ harness, limit_id: `${harness}-${bar_minutes}`, bar_minutes, ...over })

const three = [win("Claude", 15), win("Claude", 60), win("Codex", 60)]
const noCodex5h = "Codex has no 5-hour limit on this account, so only the weekly window shows."

test("three windows show titles, bar sizes, totals and the limit line", async () => {
  renderSpend(async () => spendOf(three, { lines: [noCodex5h] }))
  await screen.findByText("Claude · 5-hour window")
  expect(screen.getByText("Claude · weekly window")).toBeTruthy()
  expect(screen.getByText("Codex · weekly window")).toBeTruthy()
  expect(screen.getAllByText(/15-minute bars/)).toHaveLength(1)
  expect(screen.getAllByText(/Hourly bars/)).toHaveLength(2)
  expect(screen.getAllByText("estimated spend in this window")).toHaveLength(3)
  expect(screen.getAllByText("$12.50")).toHaveLength(3)
  expect(
    screen.getAllByText(/^Limit at 40% · resets in .* · \$0\.31 per limit point$/),
  ).toHaveLength(3)
})

const subtitles = {
  phone: "Estimated dollars · all projects · times on your local clock",
  desktop: "Estimated dollars · all projects · times on your local clock",
}

test("the phone gets a shorter subtitle and both keep the cards in order", async () => {
  for (const device of ["phone", "desktop"] as const) {
    cleanup()
    renderSpend(async () => spendOf(three), device)
    await screen.findByText("Claude · 5-hour window")
    expect(screen.getByText(subtitles[device])).toBeTruthy()
    const titles = screen.getAllByText(/ · (5-hour|weekly) window$/).map((e) => e.textContent)
    expect(titles).toEqual([
      "Claude · 5-hour window",
      "Claude · weekly window",
      "Codex · weekly window",
    ])
    const picker = screen.getByRole("button", { name: /^All/ })
    expect(picker.closest('[data-mock-part="group-filter"]')?.textContent).toContain("Agent group")
  }
})

test("the phone limit line is the short one", async () => {
  const w = win("Claude", 60)
  expect(limitLine(w, Date.now(), true, true)).toMatch(/\$0\.31 per point$/)
  renderSpend(async () => spendOf([w]), "phone")
  await screen.findByText(/^Limit at 40% · resets in .* · \$0\.31 per point$/)
})

test("a Codex weekly-only response prints the no 5-hour line and no 5-hour card", async () => {
  renderSpend(async () => spendOf(three, { lines: [noCodex5h] }))
  await screen.findByText(noCodex5h)
  expect(screen.queryByText("Codex · 5-hour window")).toBeNull()
})

test("a Codex 5-hour window gives its card and no such line", async () => {
  renderSpend(async () => spendOf([...three, win("Codex", 15)]))
  await screen.findByText("Codex · 5-hour window")
  expect(screen.queryByText(/no 5-hour limit/)).toBeNull()
})

test("an empty harness shows its line and no card", async () => {
  renderSpend(async () =>
    spendOf([win("Claude", 15)], { lines: ["No limit readings yet for Codex."] }),
  )
  await screen.findByText("No limit readings yet for Codex.")
  expect(screen.queryByText(/^Codex ·/)).toBeNull()
})

test("a 0% window reads Limit at 0% with no per-point part", () => {
  expect(limitLine(win("Claude", 15, { percent: 0 }), Date.now())).toBe("Limit at 0%")
  expect(limitLine(win("Claude", 15, { show_dollars: false }), Date.now())).not.toContain(
    "per limit point",
  )
})

test("a failed first load shows Retry, and a retry loads the cards", async () => {
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValue(spendOf(three))
  renderSpend(fetchSpend)
  await screen.findByText("Could not load spend")
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await screen.findByText("Claude · 5-hour window")
})

test("old numbers stay on screen while a refetch is held", async () => {
  let release: (s: Spend) => void = () => {}
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockResolvedValueOnce(spendOf(three))
    .mockImplementationOnce(() => new Promise<Spend>((res) => (release = res)))
  const { emit } = renderSpend(fetchSpend)
  await screen.findByText("Claude · 5-hour window")
  vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 6 * 60_000 })
  emit()
  vi.useRealTimers()
  await waitFor(() => expect(fetchSpend).toHaveBeenCalledTimes(2))
  expect(screen.getByText("Claude · 5-hour window")).toBeTruthy()
  release(spendOf(three))
})
