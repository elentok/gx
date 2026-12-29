import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Device } from "../useWide"
import type { Window } from "../generated/server"
import type { SpendSession, Sessions } from "../generated/statsspend"
import type { BarRef, FetchSessions, FetchSpend } from "./spend"
import { gatewayWindow, renderSpend, spendOf, spendWindow } from "./spend.testutil"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const MIN = 60_000
const barAt = Math.floor((Date.now() - 30 * MIN) / (15 * MIN)) * 15 * MIN
const bars = [{ at: new Date(barAt).toISOString(), dollars: 25.4, groups: { Chat: 25.4 } }]
const withBar = (over: Partial<Window> = {}) =>
  spendWindow({
    start: new Date(barAt - 15 * MIN).toISOString(),
    bars,
    total: 25.4,
    ...over,
  })

const row = (over: Partial<SpendSession> = {}): SpendSession => ({
  id: "s1",
  name: "Fix the login",
  link: "#/t/gx:login/01",
  group: "Chat",
  dollars: 20,
  latest: new Date(barAt).toISOString(),
  steps: [],
  ...over,
})

const sessionsOf = (
  rows: SpendSession[] = [row(), row({ id: "", name: "", link: "", dollars: 5.4 })],
) =>
  ({
    start: new Date(barAt).toISOString(),
    end: new Date(barAt + 15 * MIN).toISOString(),
    dollars: 25.4,
    count: 61,
    rows,
  }) satisfies Sessions

async function show(
  w: Window,
  { path = "/stats/spend", device = "desktop" as Device, sessions = sessionsOf() } = {},
) {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf([w]))
  const fetchSessions = vi.fn<FetchSessions>(async () => sessions)
  const view = renderSpend(fetchSpend, device, path, fetchSessions)
  const bar = (await screen.findAllByRole("button", { name: /\$25\.40$/ }))[0]
  return { ...view, fetchSessions, bar }
}

test.each(["click", "Enter", "Space"])(
  "%s on a bar opens the dialog with range, dollars and count, with no address change",
  async (how) => {
    const { bar, fetchSessions, router } = await show(withBar())
    const before = window.history.length
    const search = router.state.location.search
    if (how === "click") fireEvent.click(bar)
    else fireEvent.keyDown(bar, { key: how === "Space" ? " " : "Enter" })
    const dialog = await screen.findByRole("dialog")
    await within(dialog).findByText(/ – .* · \$25\.40 · 61 sessions$/)
    expect(fetchSessions).toHaveBeenCalledTimes(1)
    expect(router.state.location.search).toBe(search)
    expect(window.history.length).toBe(before)
  },
)

const rangeSpend = (harness = "Claude") =>
  withBar({ harness, limit_id: "", show_dollars: false, bar_minutes: 15 })

test.each<[string, () => Window, string, Partial<BarRef>]>([
  [
    "5-hour",
    () => withBar({ limit_id: "five" }),
    "/stats/spend",
    { harness: "Claude", limitId: "five" },
  ],
  [
    "weekly",
    () => withBar({ limit_id: "week", bar_minutes: 60 }),
    "/stats/spend",
    { harness: "Claude", limitId: "week" },
  ],
  [
    "gateway period",
    () => gatewayWindow({ bars, start: new Date(barAt - 15 * MIN).toISOString() }),
    "/stats/spend",
    { harness: "Claude", limitId: "gateway" },
  ],
  [
    "custom range",
    () => rangeSpend(),
    "/stats/spend?from=2026-12-01&to=2026-12-03",
    { harness: "Claude", limitId: "", range: { from: "2026-12-01", to: "2026-12-03" } },
  ],
  [
    "Codex",
    () => withBar({ harness: "Codex", limit_id: "codex-week", bar_minutes: 60 }),
    "/stats/spend",
    { harness: "Codex", limitId: "codex-week" },
  ],
])("the %s card opens the dialog and the read names its bar", async (_, make, path, want) => {
  const { bar, fetchSessions } = await show(make(), { path })
  fireEvent.click(bar)
  await screen.findByRole("dialog")
  expect(fetchSessions).toHaveBeenCalledTimes(1)
  expect(fetchSessions.mock.calls[0][0]).toMatchObject({ ...want, at: barAt / 1000 })
})

test("rows: a linked name, plain text, the group swatch and label, dollars and the Unknown row", async () => {
  const { bar } = await show(withBar(), {
    sessions: sessionsOf([
      row(),
      row({ id: "s2", name: "Plain one", link: "", dollars: 3 }),
      row({ id: "", name: "", link: "", dollars: 2.4 }),
    ]),
  })
  fireEvent.click(bar)
  const rows = await screen.findAllByTestId("spend-session-row")
  expect(rows).toHaveLength(3)
  const link = within(rows[0]).getByRole("link", { name: "Fix the login" })
  expect(link.getAttribute("href")).toBe("#/t/gx:login/01")
  expect(within(rows[0]).getByText("Chat")).toBeTruthy()
  expect(rows[0].querySelector('[data-part="group-swatch"]')).toBeTruthy()
  expect(within(rows[0]).getByText("$20.00")).toBeTruthy()
  expect(within(rows[1]).queryByRole("link")).toBeNull()
  expect(within(rows[1]).getByText("Plain one")).toBeTruthy()
  const unknown = within(rows[2]).getByText("Unknown sessions")
  expect(getComputedStyle(unknown).fontStyle).toBe("italic")
  expect(within(rows[2]).queryByRole("link")).toBeNull()
  expect(within(rows[2]).getByText("Claude")).toBeTruthy()
})

test.each(["✕", "scrim", "Esc"])(
  "%s closes the dialog and focus returns to the bar",
  async (how) => {
    const { bar, fetchSessions } = await show(withBar())
    bar.focus()
    fireEvent.click(bar)
    const dialog = await screen.findByRole("dialog")
    await within(dialog).findAllByTestId("spend-session-row")
    expect(dialog.getAttribute("aria-modal")).toBe("true")
    if (how === "✕") fireEvent.click(within(dialog).getByRole("button", { name: "Close" }))
    else if (how === "scrim") {
      const scrim = screen.getByTestId("spend-sessions-scrim")
      fireEvent.mouseDown(scrim)
      fireEvent.click(scrim)
    } else fireEvent.keyDown(window, { key: "Escape" })
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(document.activeElement).toBe(bar)
    // The snapshot read happened once; a new open reads again.
    expect(fetchSessions).toHaveBeenCalledTimes(1)
    fireEvent.click(bar)
    await screen.findByRole("dialog")
    expect(fetchSessions).toHaveBeenCalledTimes(2)
  },
)

test("a click that moves no focus still gets focus back to the bar on close", async () => {
  const { bar } = await show(withBar())
  fireEvent.click(bar)
  const dialog = await screen.findByRole("dialog")
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }))
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  // By identity: a failed element comparison crashes the runner's diff printer.
  expect(document.activeElement === bar).toBe(true)
})

test("the dialog never refreshes while open, even when the page re-renders", async () => {
  const { bar, fetchSessions } = await show(withBar())
  fireEvent.click(bar)
  await screen.findAllByTestId("spend-session-row")
  fireEvent.keyDown(window, { key: "a" })
  expect(fetchSessions).toHaveBeenCalledTimes(1)
})

test("a phone shows the dialog full screen", async () => {
  const { bar } = await show(withBar(), { device: "phone" })
  fireEvent.click(bar)
  expect((await screen.findByRole("dialog")).getAttribute("data-fullscreen")).toBe("true")
})

test("a desktop dialog is not full screen", async () => {
  const { bar } = await show(withBar())
  fireEvent.click(bar)
  expect((await screen.findByRole("dialog")).getAttribute("data-fullscreen")).toBeNull()
})

test("the read passes the active group and step filters", async () => {
  const { bar, fetchSessions } = await show(withBar(), {
    path: "/stats/spend?group=Chat&step_key=implement",
  })
  fireEvent.click(bar)
  await screen.findByRole("dialog")
  expect(fetchSessions.mock.calls[0][0]).toMatchObject({ group: "Chat", stepKey: "implement" })
})

const open = async (rows: SpendSession[], opts: Parameters<typeof show>[1] = {}) => {
  const view = await show(withBar(), { ...opts, sessions: sessionsOf(rows) })
  fireEvent.click(view.bar)
  await screen.findAllByTestId("spend-session-row")
  return view
}
const rowNames = () =>
  screen.getAllByTestId("spend-session-row").map((r) => r.querySelector("a, span")?.textContent)

const three = [
  row({ id: "a", name: "Bravo", dollars: 5, latest: new Date(barAt - 2 * MIN).toISOString() }),
  row({ id: "b", name: "Alpha", dollars: 9, latest: new Date(barAt - 9 * MIN).toISOString() }),
  row({ id: "c", name: "Charlie", dollars: 7, link: "", latest: "0001-01-01T00:00:00Z" }),
  row({ id: "d", name: "Delta", dollars: 8, link: "", latest: "0001-01-01T00:00:00Z" }),
]

test("the card of the opened bar carries the spend-card mock part", async () => {
  await open(three)
  expect(document.querySelectorAll('[data-mock-part="spend-card"]')).toHaveLength(1)
})

test("search matches the session name only", async () => {
  await open([...three, row({ id: "e", name: "Echo", group: "Zulu", dollars: 1 })])
  const box = screen.getByLabelText("Search sessions")
  fireEvent.change(box, { target: { value: "alp" } })
  expect(rowNames()).toEqual(["Alpha"])
  fireEvent.change(box, { target: { value: "zulu" } })
  expect(screen.queryAllByTestId("spend-session-row")).toHaveLength(0)
  expect(screen.getByText("No sessions match")).toBeTruthy()
  fireEvent.change(box, { target: { value: "9.00" } })
  expect(screen.queryAllByTestId("spend-session-row")).toHaveLength(0)
})

test("sorts: Most $ by default, Latest puts no-time sessions last, Name is alphabetical", async () => {
  await open(three)
  expect(rowNames()).toEqual(["Alpha", "Delta", "Charlie", "Bravo"])
  expect(screen.getByRole("button", { name: "Most $" }).getAttribute("aria-pressed")).toBe("true")
  fireEvent.click(screen.getByRole("button", { name: "Latest" }))
  expect(rowNames()).toEqual(["Bravo", "Alpha", "Delta", "Charlie"])
  fireEvent.click(screen.getByRole("button", { name: "Name" }))
  expect(rowNames()).toEqual(["Alpha", "Bravo", "Charlie", "Delta"])
})

test("the toggle shows step labels and dollars", async () => {
  await open([
    row({
      steps: [
        { key: "q", label: "Queue, no step", dollars: 1.5 },
        { key: "d", label: "Design, no step", dollars: 2 },
        { key: "g", label: "Chat", dollars: 3 },
      ],
    }),
  ])
  const toggle = screen.getByRole("button", { name: /Steps of/ })
  expect(toggle.getAttribute("aria-expanded")).toBe("false")
  expect(screen.queryByText("Queue, no step")).toBeNull()
  fireEvent.click(toggle)
  expect(toggle.getAttribute("aria-expanded")).toBe("true")
  const steps = screen.getAllByTestId("spend-session-step").map((s) => s.textContent)
  expect(steps).toEqual(["Queue, no step$1.50", "Design, no step$2.00", "Chat$3.00"])
  fireEvent.click(toggle)
  expect(screen.queryByText("Queue, no step")).toBeNull()
})

test("reopening the bar starts closed, Most $ and empty search", async () => {
  const { bar } = await open([
    ...three.slice(0, 2),
    row({ steps: [{ key: "q", label: "Q", dollars: 1 }] }),
  ])
  fireEvent.change(screen.getByLabelText("Search sessions"), { target: { value: "a" } })
  fireEvent.click(screen.getByRole("button", { name: "Name" }))
  fireEvent.click(screen.getAllByRole("button", { name: /Steps of/ })[0])
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Close" }))
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  fireEvent.click(bar)
  await screen.findAllByTestId("spend-session-row")
  expect((screen.getByLabelText("Search sessions") as HTMLInputElement).value).toBe("")
  expect(screen.getByRole("button", { name: "Most $" }).getAttribute("aria-pressed")).toBe("true")
  expect(screen.queryAllByTestId("spend-session-step")).toHaveLength(0)
  for (const t of screen.getAllByRole("button", { name: /Steps of/ }))
    expect(t.getAttribute("aria-expanded")).toBe("false")
})

test("an active group filter shows as a chip and a plain bar has no spike chip", async () => {
  const { fetchSessions } = await open([row()], { path: "/stats/spend?group=Chat" })
  expect(screen.getByTestId("spend-filter-chip").textContent).toBeTruthy()
  expect(fetchSessions.mock.calls[0][0]).toMatchObject({ group: "Chat" })
  expect(screen.queryByTestId("spend-spike-chip")).toBeNull()
})

test("a spike bar shows the spike chip with the rounded multiple", async () => {
  const view = await show(withBar({ usual_bar: 5, bars: [{ ...bars[0], spike: true }] }))
  fireEvent.click(view.bar)
  await screen.findAllByTestId("spend-session-row")
  expect(screen.getByTestId("spend-spike-chip").textContent).toBe(
    "▲ Spike · about 5× the usual $5.00 bar",
  )
  expect(screen.queryByTestId("spend-filter-chip")).toBeNull()
})

test("Tab wraps inside the dialog and a release on the scrim after an in-panel press keeps it open", async () => {
  await open([row()])
  const dialog = screen.getByRole("dialog")
  const items = [...dialog.querySelectorAll<HTMLElement>("button, a[href], input")].filter(
    (el) => !el.hasAttribute("data-tab-sentinel"),
  )
  const last = items[items.length - 1]
  last.focus()
  fireEvent.keyDown(last, { key: "Tab" })
  expect(document.activeElement).toBe(items[0])
  expect(dialog.contains(document.activeElement)).toBe(true)

  fireEvent.mouseDown(dialog)
  fireEvent.click(screen.getByTestId("spend-sessions-scrim"))
  expect(screen.queryByRole("dialog")).not.toBeNull()

  fireEvent.mouseDown(screen.getByTestId("spend-sessions-scrim"))
  fireEvent.click(screen.getByTestId("spend-sessions-scrim"))
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
})
