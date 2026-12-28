import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, onTestFinished, test, vi } from "vitest"
import { closeConfirm } from "../actions/confirmRequest"
import { setViMode } from "../vimode"
import {
  askCard,
  detailOf,
  map,
  onPhone,
  progress,
  progressRegion,
  render,
  roundChat,
  session,
  sheet,
  STEPS,
  stepsAt,
  ticketRow,
} from "./DesignPage.testutil"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  // A refused confirm stays open by design; the store outlives the render.
  closeConfirm()
})

type Slices = NonNullable<ReturnType<typeof detailOf>["slices"]>
const implSlices = (retro?: Slices[number]["retro"]): Slices => [
  { address: "gx:a-impl", exists: true, archived: false, retro },
]

const metaText = async () => {
  await screen.findByTestId("page-header-separator")
  return screen.queryByTestId("page-header-meta")?.textContent ?? ""
}
const agentBlock = async () =>
  within((await screen.findByText("Agent")).parentElement as HTMLElement)

test("the meta line holds no model and no epic link; the menu's Agent block has the tier and no Model row", async () => {
  render(
    [map("a")],
    [session("a", { harness: "codex", tier: "worker", model: "gpt-5.3-codex", effort: "medium" })],
  )
  expect(await metaText()).toBe("")
  expect(screen.queryByRole("link", { name: /Design epic/ })).toBeNull()
  await openMenu()
  const block = await agentBlock()
  expect(block.queryByText("Model")).toBeNull()
  expect(block.queryByText(/GPT-5.3-Codex/)).toBeNull()
  expect(block.getByText("Tier").nextSibling?.textContent).toBe("Worker")
  expect(block.queryByText("Effort")).toBeNull()
})

test("the header shows Milestone N of the Initiative when the detail has it", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ milestone: 3, initiative: "Launch", initiative_address: "gx:launch" }),
  )
  const line = await screen.findByTestId("back-link")
  expect(line.textContent).toBe("Milestone 3 of Launch")
  expect(within(line).getByRole("link").getAttribute("href")).toBe("#/initiatives/gx:launch")
})

test("the header shows no back-link when the loaded detail has no Initiative", async () => {
  render([map("a")], [])
  // The meta line renders before the detail; the ring shows only once it has loaded.
  await screen.findByText("0%")
  expect(screen.queryByTestId("back-link")).toBeNull()
})

test("on a phone the Agent block shows Effort and Tier, and no model", () =>
  onPhone(async () => {
    render([map("a")], [session("a", { tier: "worker", model: "sonnet", effort: "medium" })])
    await openMenu()
    const block = await agentBlock()
    expect(block.queryByText("Model")).toBeNull()
    expect(block.getByText("Effort").nextSibling?.textContent).toBe("medium")
    expect(block.getByText("Tier").nextSibling?.textContent).toBe("Worker")
  }))

test("a switched model adds the by-hand row", async () => {
  render(
    [map("a")],
    [session("a", { tier: "worker", model: "opus", effort: "max", model_switched: true })],
  )
  await openMenu()
  expect((await agentBlock()).getByText("switched by hand")).toBeTruthy()
})

test("with no session the menu has no Agent block, and Open design epic is its first item and opens the epic page", async () => {
  const router = render([map("a")], [])
  await openMenu()
  expect(screen.queryByText("Agent")).toBeNull()
  expect((await screen.findAllByRole("menuitem"))[0].textContent).toBe("Open design epic")
  fireEvent.click(screen.getByRole("menuitem", { name: "Open design epic" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/e/gx:a"))
})

test("Copy ID copies the address, with no session", async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal("navigator", { clipboard: { writeText } })
  try {
    render([map("a")], [], "/d/gx:a", detailOf())
    await openMenu()
    const item = await screen.findByRole("menuitem", { name: /^Copy ID/ })
    expect(deleteItem()).toBeNull()
    fireEvent.click(item)
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("gx:a"))
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a Starred Design shows a non-button star after the title and lists Unstar; an unstarred one shows none", async () => {
  render([map("a", { starred: true, workspace: "Default" })], [])
  const mark = await screen.findByTestId("title-star")
  expect(mark.closest("button, a")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  expect(await screen.findByRole("menuitem", { name: "Unstar" })).toBeTruthy()
  expect(screen.queryByRole("menuitem", { name: "Star" })).toBeNull()
  cleanup()
  render([map("a", { workspace: "Default" })], [])
  await screen.findByRole("button", { name: "More actions" })
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("the title row holds the Design name and More actions, with no picker or state label", async () => {
  render([map("a"), map("b")], [session("a", { status: { state: "working" } })])
  await screen.findByRole("button", { name: "More actions" })
  const title = screen.getByRole("heading", { level: 1 })
  expect(title.textContent).toBe("a")
  expect(within(title).queryByRole("button")).toBeNull()
  expect(screen.queryByRole("link", { name: /^←/ })).toBeNull()
  const more = screen.getByRole("button", { name: "More actions" })
  // The ⋯ is the header slot's last child, not a part of the session strip.
  const slot = screen.getByTestId("page-header-actions")
  expect(slot.lastElementChild?.contains(more)).toBe(true)
  expect(within(slot).getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  expect(screen.queryByRole("button", { name: "Restart" })).toBeNull()
  expect(screen.queryByRole("button", { name: /live/ })).toBeNull()
  expect(screen.queryByLabelText("Filter Designs")).toBeNull()
  expect(screen.queryByRole("link", { name: /^b/ })).toBeNull()
  expect(screen.queryByText(/designing|working/i)).toBeNull()
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.getByRole("region", { name: "Progress" })).toBeTruthy()
})

const ringOf = () => document.querySelector("[data-kind][data-tone]") as HTMLElement

test.each([
  ["done", { steps: stepsAt(8) }, [], "done", false],
  [
    "a live session with an Actionable",
    {},
    [session("a", { actionable: { reason: "question" } })],
    "waiting",
    false,
  ],
  ["the working flag", { working: true }, [], "running", true],
  [
    "a working session but no working flag",
    {},
    [session("a", { status: { state: "working" } })],
    "running",
    false,
  ],
  ["an idle live session", {}, [session("a")], "running", false],
  ["only an Exited session", {}, [session("a", { status: { state: "exited" } })], "muted", false],
  ["no session", {}, [], "muted", false],
])("a Design page with %s", async (_n, over, sessions, tone, comet) => {
  render([map("a")], sessions, "/d/gx:a", detailOf({ ...over, ring_progress: 40 }))
  expect(await screen.findByText("40%")).toBeTruthy()
  expect(ringOf().getAttribute("data-kind")).toBe("design")
  expect(ringOf().getAttribute("data-tone")).toBe(tone)
  expect(!!screen.queryByTestId("comet")).toBe(comet)
})

test("a working Design draws the purple arc", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ working: true, ring_progress: 40 }))
  await screen.findByText("40%")
  expect(ringOf().getAttribute("data-arc")).toBe("kind.design.fg")
})

test("a session changing state or background mark refetches the detail", async () => {
  const epic = vi.fn(async () => ({ kind: "ok" as const, detail: deletable }))
  const router = render([map("a")], [session("a")], "/d/gx:a", deletable, { epic })
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(1))
  router.setSessions([session("a", { status: { state: "working" } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(2))
  router.setSessions([session("a", { status: { state: "working", background: true } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(3))
})

test("the ring sits in the header actions after the title at 56px, and at 44px on a phone", async () => {
  render([map("a")], [])
  await screen.findByText("0%")
  const title = screen.getByRole("heading", { level: 1 })
  expect(title.compareDocumentPosition(ringOf()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(ringOf().querySelector("svg")?.getAttribute("viewBox")).toBe("0 0 56 56")
  cleanup()
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render([map("a")], [])
    await screen.findByText("0%")
    expect(ringOf().querySelector("svg")?.getAttribute("viewBox")).toBe("0 0 44 44")
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a tablet-width Design page gives the chat the full width, leaving the footer room", async () => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: query === "(min-width: 40em)",
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render([map("a")], [])
    await screen.findByText("0%")
    const grid = screen.getByRole("region", { name: "Chat" }).parentElement!
    expect(getComputedStyle(grid).gridTemplateColumns).not.toContain("300px")
    expect(screen.queryByRole("region", { name: "Progress" })).toBeNull()
  } finally {
    vi.unstubAllGlobals()
  }
})

test("the countdown keeps running after Close dialog", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response("{}", { status: 200 }))
  render(
    [map("a")],
    [
      session("a", {
        status: { state: "blocked" },
        failure: { kind: "blocked", why: "dialog", label: "Waiting at a prompt in the terminal" },
        auto_advance_at: new Date(Date.now() + 30000).toISOString(),
      }),
    ],
    "/d/gx:a",
    detailOf(),
    {
      chat: async () => ({
        kind: "ok",
        detail: { conversation_id: "c1", messages: [], questions: [], links: [] },
      }),
    },
  )
  fireEvent.click(await screen.findByRole("button", { name: "Close dialog" }))
  await waitFor(() =>
    expect(fetchSpy).toHaveBeenCalledWith(
      "/v1/sessions/keys",
      expect.objectContaining({ method: "POST" }),
    ),
  )
  expect(fetchSpy).not.toHaveBeenCalledWith("/v1/sessions/auto-advance/cancel", expect.anything())
  expect(await screen.findByText(/Continuing in \d+s/)).toBeTruthy()
  fetchSpy.mockRestore()
})

test.each([
  ["wide", (body: () => Promise<void>) => body()],
  ["phone", onPhone],
])("a due auto-advance waiting for the login says so with no countdown, %s", (_n, onLayout) =>
  onLayout(async () => {
    const waiting = session("a", { auto_advance_waiting: true })
    render([map("a")], [waiting], "/d/gx:a", detailOf(), roundChat(null))
    const line = await screen.findByText("Auto-advance is waiting for the Claude login.")
    expect(screen.queryByText(/Continuing in/)).toBeNull()
    expect(within(line.parentElement!).queryByRole("button")).toBeNull()
  }),
)

test("without a session the title row offers to start one", async () => {
  render([map("a")], [])
  expect(await screen.findByRole("button", { name: "Start design session" })).toBeTruthy()
})

const failedStart = { pathname: "/d/gx:a", state: { startFailure: "agent binary missing" } }

test.each([
  ["design", { epic: "gx:a", model: "gpt-6.1-sol" }],
  ["worker", { epic: "gx:a" }],
])(
  "after a v1 start refusal of the %s model the Start button opens with %o",
  async (role, body) => {
    vi.stubGlobal("fetch", async () =>
      Response.json({
        models: [
          { id: "gpt-6.1-sol", family: "sol", version: { major: 6, minor: 1 }, efforts: ["high"] },
        ],
        aliases: [],
        refreshing: false,
      }),
    )
    onTestFinished(() => void vi.unstubAllGlobals())
    const openDesign = vi.fn(async () => ({}))
    const startRefused = { role, model: "old-model", message: "old-model is v1" }
    render(
      [map("a")],
      [],
      { pathname: "/d/gx:a", state: { startFailure: "old-model is v1", startRefused } },
      detailOf(),
      { openDesign },
    )
    fireEvent.click(await screen.findByRole("button", { name: "Start design session" }))
    if (role === "design") {
      const picker = within(await screen.findByRole("dialog", { name: "Choose model" }))
      expect(picker.getByRole("alert").textContent).toContain("old-model is v1")
      expect(openDesign).not.toHaveBeenCalled()
      fireEvent.click(await picker.findByRole("radio", { name: /gpt-6.1-sol/i }))
      fireEvent.click(picker.getByRole("button", { name: "Use model" }))
    }
    await waitFor(() => expect(openDesign).toHaveBeenCalledWith(body))
  },
)

test("a live session makes the page forget a failed v1 start", async () => {
  const openDesign = vi.fn(async () => ({}))
  const startRefused = { role: "design", model: "old-model", message: "old-model is v1" }
  const router = render(
    [map("a")],
    [],
    {
      pathname: "/d/gx:a",
      state: { startFailure: "old-model is v1", startRefused, other: "kept" },
    },
    detailOf({ steps: stepsAt(5) }),
    { openDesign },
  )
  await screen.findByRole("button", { name: "Start design session" })
  router.setSessions([session("a")])
  router.setSessions([session("a", { status: { state: "exited" } })])
  fireEvent.click(await screen.findByRole("button", { name: "Continue" }))
  await waitFor(() => expect(openDesign).toHaveBeenCalledWith({ epic: "gx:a" }))
  expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull()
  expect(screen.queryByText("old-model is v1")).toBeNull()
  expect(router.state.location.state).toEqual({ other: "kept" })
})

test("a failed start's reason shows above Start design session when the map has no session", async () => {
  render([map("a")], [], failedStart)
  const button = await screen.findByRole("button", { name: "Start design session" })
  const alert = screen.getByRole("alert")
  expect(alert.textContent).toBe("agent binary missing")
  expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("a failed start's reason stays under the header when an exited session exists", async () => {
  render([map("a")], [session("a", { status: { state: "exited" } })], failedStart)
  const button = await screen.findByRole("button", { name: "More actions" })
  const alert = screen.getByRole("alert")
  expect(alert.textContent).toBe("agent binary missing")
  expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("a chart-step map with an exited session shows the session header, never the New Design form", async () => {
  render(
    [map("a")],
    [session("a", { status: { state: "exited" } })],
    "/d/gx:a",
    detailOf({ steps: stepsAt(0) }),
  )
  await openMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: /New session/ }))
  expect(screen.queryByRole("form", { name: "New Design" })).toBeNull()
  expect(screen.queryByLabelText("Epic slug")).toBeNull()
})

test("a Design with no map yet and no session still offers Start design session", async () => {
  render([], [])
  expect(await screen.findByRole("button", { name: "Start design session" })).toBeTruthy()
  expect(screen.queryByRole("form", { name: "New Design" })).toBeNull()
})

const starting = { pathname: "/d/gx:a", state: { startingSession: "s-a" } }
const startButton = () => screen.queryByRole("button", { name: "Start design session" })

test("a just started session shows a spinner for the Start button until it is listed", async () => {
  const router = render([map("a")], [], starting)
  expect(await screen.findByText("Starting design session...")).toBeTruthy()
  expect(startButton()).toBeNull()
  router.setSessions([session("a")])
  await waitFor(() => expect(router.state.location.state).toEqual({}))
  expect(screen.queryByText("Starting design session...")).toBeNull()
  // A later exit does not bring the spinner back.
  router.setSessions([])
  expect(screen.queryByText("Starting design session...")).toBeNull()
  expect(startButton()).toBeTruthy()
})

test("a started session that never shows gives the Start button back after 30s", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  render([map("a")], [], starting)
  await screen.findByText("Starting design session...")
  await act(async () => void vi.advanceTimersByTime(30_000))
  expect(startButton()).toBeTruthy()
  expect(screen.queryByText("Starting design session...")).toBeNull()
})

const exited = session("a", { status: { state: "exited" }, auto_advance: false })
const continueButton = () => screen.queryByRole("button", { name: "Continue" })

test("once the session ends at Create tickets, Continue resumes the Design", async () => {
  const openDesign = vi.fn(async () => ({}))
  const router = render(
    [map("a")],
    [session("a", { auto_advance: false })],
    "/d/gx:a",
    detailOf({ steps: stepsAt(5) }),
    { openDesign },
  )
  await progress()
  expect(continueButton()).toBeNull()
  router.setSessions([exited])
  expect(continueButton()).not.toBeNull()
  fireEvent.click(continueButton()!)
  await waitFor(() => expect(openDesign).toHaveBeenCalledWith({ epic: "gx:a" }))
})

test("a stopped session at another step offers no Continue", async () => {
  render([map("a")], [exited], "/d/gx:a", detailOf({ steps: stepsAt(4) }))
  await progress()
  expect(continueButton()).toBeNull()
})

test("Progress shows the eight steps with their marks and the server's labels", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(2) }))
  const p = await progress()
  await p.findByText("Spec")
  const steps = p.getAllByRole("listitem").filter((li) => li.hasAttribute("data-step"))
  expect(steps.map((li) => li.textContent)).toEqual([
    "✓Chart",
    "✓Resolve tickets",
    "▶Spec",
    "○Review",
    "○Grill findings",
    "○Create tickets",
    "○Branch",
    "○Done",
  ])
})

test("while Resolve tickets is current its tickets show: closed folded, current highlighted, blocked locked", async () => {
  const rows = [
    ticketRow("01", "Chart it", { rendered_status: "done" }),
    ticketRow("02", "Cancelled one", { rendered_status: "cancelled" }),
    ticketRow("03", "Chat content", { current: true }),
    ticketRow("04", "Later one", { blocked: true }),
  ]
  render([map("a")], [], "/d/gx:a", detailOf({ rows, total: 4, done: 2 }))
  const p = await progress()
  expect(await p.findByText("2 closed · 1 cancelled")).toBeTruthy()
  expect(p.queryByText("Chart it")).toBeNull()
  const current = (await p.findByText("Chat content")).closest("[data-current]")
  expect(current).toBeTruthy()
  expect(
    within(p.getByText("Later one").parentElement as HTMLElement).getByLabelText("Blocked"),
  ).toBeTruthy()
  expect(within(current as HTMLElement).queryByLabelText("Blocked")).toBeNull()
})

// Run order differs from id order, with closed rows between the open ones. The current row is 3rd
// here, but 4th by id and 2nd among the open rows.
const runOrderRows = () => [
  ticketRow("05", "Open five"),
  ticketRow("04", "Done four", { rendered_status: "done" }),
  ticketRow("03", "Current three", { current: true }),
  ticketRow("01", "Dropped one", { rendered_status: "cancelled" }),
  ticketRow("02a", "Fork of two", { parent: "gx:a/02" }),
  ticketRow("02", "Open two"),
]

test("the tickets show one closed line, then the open ones flat in the order given", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
  const p = await progress()
  const closed = await p.findByText("2 closed · 1 cancelled")
  const links = p.getAllByRole("link")
  expect(links.map((l) => l.textContent)).toEqual([
    "Open five",
    "Current three",
    "Fork of two",
    "Open two",
  ])
  expect(closed.compareDocumentPosition(links[0]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(p.getAllByText(/\d+ closed/)).toHaveLength(1)
  expect(p.queryByText(/Not started/)).toBeNull()
})

test("the desktop counter takes the current ticket's position in the rows given", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
  expect((await screen.findByTestId("page-header-subtitle")).textContent).toMatch(
    /^Resolve tickets · 03 Current three \(3 of 6\)/,
  )
})

test("the phone counter takes the current ticket's position in the rows given", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
    expect(await screen.findByRole("button", { name: /^Resolve tickets · 3 of 6/ })).toBeTruthy()
  }))

test("the tickets show only while Resolve tickets is current", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ steps: stepsAt(2), rows: [ticketRow("03", "Chat content", { current: true })] }),
  )
  const p = await progress()
  await p.findByText("Spec")
  expect(p.queryByText("Chat content")).toBeNull()
})

test("the implementation epic link shows only at Branch and Done, once the epic exists", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6) }))
  await progress()
  expect(screen.queryByRole("link", { name: /Open implementation epic/ })).toBeNull()
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(5), slices: implSlices() }))
  await progress()
  expect(screen.queryByRole("link", { name: /Open implementation epic/ })).toBeNull()
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices: implSlices() }))
  const link = await screen.findByRole("link", { name: /Open implementation epic/ })
  expect(link.getAttribute("href")).toBe("#/e/gx:a-impl")
  expect(
    within(screen.getByRole("region", { name: "Chat" })).getByRole("link", {
      name: /Open implementation epic/,
    }),
  ).toBeTruthy()
})

test("on a phone the step line sits under the name and opens the steps sheet", () =>
  onPhone(async () => {
    const rows = [
      ticketRow("02", "Done one", { rendered_status: "done" }),
      ticketRow("03", "Chat content", { current: true }),
      ticketRow("04", "Last"),
    ]
    render([map("a")], [], "/d/gx:a", detailOf({ rows, slices: implSlices(), ring_progress: 40 }))
    const line = await screen.findByRole("button", { name: /^Resolve tickets · 2 of 3/ })
    expect(
      screen.getByRole("heading", { level: 1 }).compareDocumentPosition(line) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(screen.queryByRole("progressbar")).toBeNull()
    expect(screen.queryByRole("region", { name: "Progress" })).toBeNull()
    expect(sheet()).toBeNull()
    fireEvent.click(line)
    const modal = within(sheet() as HTMLElement)
    expect(modal.getByText("Progress · 40%")).toBeTruthy()
    expect(modal.getByText("Grill findings")).toBeTruthy()
    expect(modal.getByText("Chat content")).toBeTruthy()
  }))

test("on a phone the header ring opens the same sheet", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ ring_progress: 40 }))
    fireEvent.click(await screen.findByRole("button", { name: "Show progress steps" }))
    expect(within(sheet() as HTMLElement).getByText("Progress · 40%")).toBeTruthy()
  }))

test.each([
  ["Close", () => fireEvent.click(screen.getByRole("button", { name: "Close" }))],
  ["Escape", () => fireEvent.keyDown(document.body, { key: "Escape" })],
  [
    "a backdrop press",
    () => {
      const backdrop = (sheet() as HTMLElement).parentElement as HTMLElement
      fireEvent.mouseDown(backdrop)
      fireEvent.click(backdrop)
    },
  ],
])("%s closes the phone steps sheet", (_n, close) =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(1) }))
    fireEvent.click(await screen.findByRole("button", { name: /^Resolve tickets/ }))
    expect(sheet()).toBeTruthy()
    close()
    expect(sheet()).toBeNull()
  }),
)

const retroStep = (scope: HTMLElement) => scope.querySelector<HTMLElement>('[data-step="retro"]')

test("Progress shows Retro after Done with a linked row per Retro", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({
      steps: stepsAt(7),
      retro: { state: "queued", address: "gx:one-offs/07" },
      slices: implSlices({ state: "needs-you", address: "gx:one-offs/08" }),
    }),
  )
  const region = await progressRegion()
  await within(region).findByText("Retro")
  const steps = region.querySelectorAll("[data-step]")
  expect(steps[steps.length - 1]).toBe(retroStep(region))
  expect(retroStep(region)?.textContent).toBe("▶Retro·Design: queued·Implementation: needs you")
  expect(
    within(region)
      .getAllByRole("link")
      .map((a) => [a.textContent, a.getAttribute("href")]),
  ).toEqual([
    ["Design: queued", "#/t/gx:one-offs/07"],
    ["Implementation: needs you", "#/t/gx:one-offs/08"],
  ])
})

test.each([
  ["running", "running", "▶"],
  ["done", "done", "✓"],
] as const)("a lone %s Retro shows its row and mark", async (state, words, mark) => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ slices: implSlices({ state, address: "gx:one-offs/08" }) }),
  )
  const region = await progressRegion()
  const link = await within(region).findByRole("link", { name: `Implementation: ${words}` })
  expect(link.getAttribute("href")).toBe("#/t/gx:one-offs/08")
  expect(retroStep(region)?.textContent).toBe(`${mark}Retro·Implementation: ${words}`)
})

test("a skipped Retro has no link, and done with skipped marks the step done", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({
      retro: { state: "skipped" },
      slices: implSlices({ state: "done", address: "gx:one-offs/08" }),
    }),
  )
  const region = await progressRegion()
  await within(region).findByText("Design: skipped")
  expect(retroStep(region)?.textContent).toBe("✓Retro·Design: skipped·Implementation: done")
  expect(within(region).queryByRole("link", { name: /Design/ })).toBeNull()
})

const IMPL_LINK = /Open implementation epic/
const slice = (n: number, over: Partial<Slices[number]> = {}): Slices[number] => ({
  address: `gx:a-impl-${n}`,
  exists: true,
  archived: false,
  ...over,
})
// The list sits behind the Slices tab, not over the chat.
const openSlices = async () =>
  fireEvent.click(await screen.findByRole("button", { name: /^Slices \(\d+\)$/ }))
const sliceRows = async () => {
  await openSlices()
  return within(await screen.findByRole("list", { name: "Slices" })).getAllByRole("listitem")
}

test("two or more Slices list one row each, in place of the impl link", async () => {
  const slices = [
    slice(1, { title: "Read the list", state: "merged", done: 8, total: 8 }),
    slice(2, { title: "Write it", needs: ["gx:a-impl-1"], state: "running", done: 3, total: 7 }),
    slice(3, { title: "Ship it", needs: ["gx:a-impl-1", "gx:a-impl-2"], state: "queued" }),
    slice(4, { exists: false }),
  ]
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices }))
  const rows = await sliceRows()
  expect(rows.map((r) => r.textContent)).toEqual([
    "1a-impl-1Read the listmerged8/8",
    "2a-impl-2Write itneeds Slice 1running3/7",
    "3a-impl-3Ship itneeds Slices 1, 2queued0/0",
    "4a-impl-40/0",
  ])
  expect(rows.map((r) => within(r).queryByRole("link")?.getAttribute("href"))).toEqual([
    "#/e/gx:a-impl-1",
    "#/e/gx:a-impl-2",
    "#/e/gx:a-impl-3",
    undefined,
  ])
  expect(screen.queryByRole("link", { name: IMPL_LINK })).toBeNull()
})

test.each([
  ["merged", "merged"],
  ["needs-you", "needs you"],
  ["running", "running"],
  ["pr-open", "PR open"],
  ["queued", "queued"],
  ["waiting", "waiting"],
] as const)("a Slice in state %s reads %s", async (state, word) => {
  const slices = [slice(1, { state }), slice(2)]
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices }))
  expect(within((await sliceRows())[0]).getByText(word)).toBeTruthy()
})

test("the Slices list shows only once its tab is picked", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices: [slice(1), slice(2)] }))
  const tab = await screen.findByRole("button", { name: "Slices (2)" })
  expect(screen.queryByRole("list", { name: "Slices" })).toBeNull()
  fireEvent.click(tab)
  expect(await screen.findByRole("list", { name: "Slices" })).toBeTruthy()
  expect(tab.getAttribute("aria-pressed")).toBe("true")
})

test("one Slice keeps the single link and shows no list", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices: implSlices() }))
  await screen.findByRole("link", { name: IMPL_LINK })
  expect(screen.queryByRole("list", { name: "Slices" })).toBeNull()
})

test("a split Design's Retro step has the Design's row and one row per Slice", async () => {
  const slices = [
    slice(1, { retro: { state: "needs-you", address: "gx:one-offs/08" } }),
    slice(2),
    slice(3, { exists: false }),
    slice(4, { retro: { state: "skipped" } }),
  ]
  const retro = { state: "done", address: "gx:one-offs/07" } as const
  render([map("a")], [], "/d/gx:a", detailOf({ retro, slices }))
  const region = await progressRegion()
  await within(region).findByText("Retro")
  const step = retroStep(region) as HTMLElement
  expect(step.textContent).toBe(
    "▶Retro·Design: done·Slice 1: needs you·Slice 2: no Retro yet·Slice 3: no Retro yet·Slice 4: skipped",
  )
  expect(
    within(step)
      .getAllByRole("link")
      .map((l) => l.getAttribute("href")),
  ).toEqual(["#/t/gx:one-offs/07", "#/t/gx:one-offs/08"])
})

const doneRetro = { state: "done", address: "gx:one-offs/09" } as const

test.each([
  ["done and skipped Retros", [{ retro: doneRetro }, { retro: { state: "skipped" } }], "done"],
  ["a Slice with no Retro", [{ retro: doneRetro }, {}], "current"],
  ["an unfinished second Retro", [{ retro: doneRetro }, { retro: { state: "queued" } }], "current"],
] as const)("a split Design's Retro step with %s is %s", async (_, overs, state) => {
  const slices = overs.map((over, i) => slice(i + 1, over))
  render([map("a")], [], "/d/gx:a", detailOf({ slices }))
  const region = await progressRegion()
  await within(region).findByText("Retro")
  expect(retroStep(region)?.getAttribute("data-state")).toBe(state)
})

test("new detail turns a Slice's Retro from needs you to skipped and the Retro step done", async () => {
  const detail = detailOf({
    slices: [
      slice(1, { retro: doneRetro }),
      slice(2, { retro: { state: "needs-you", address: "gx:one-offs/02" } }),
    ],
  })
  const page = render([map("a")], [], "/d/gx:a", detail, {
    epic: async () => ({ kind: "ok", detail: { ...detail } }),
  })
  const region = await progressRegion()
  await within(region).findByText("Slice 2: needs you")
  expect(retroStep(region)?.getAttribute("data-state")).toBe("current")
  detail.slices = [slice(1, { retro: doneRetro }), slice(2, { retro: { state: "skipped" } })]
  page.emit("gx:a-impl-2", "ticket-changed", {})
  await within(region).findByText("Slice 2: skipped")
  expect(retroStep(region)?.getAttribute("data-state")).toBe("done")
})

test("the phone steps sheet follows a second Slice's Retro change", () =>
  onPhone(async () => {
    const detail = detailOf({
      steps: stepsAt(STEPS.length),
      slices: [slice(1, { retro: doneRetro }), slice(2)],
    })
    const page = render([map("a")], [], "/d/gx:a", detail, {
      epic: async () => ({ kind: "ok", detail: { ...detail } }),
    })
    fireEvent.click(await screen.findByRole("button", { name: /^Done/ }))
    const modal = sheet() as HTMLElement
    await within(modal).findByText("Slice 2: no Retro yet")
    detail.slices = [slice(1, { retro: doneRetro }), slice(2, { retro: { state: "skipped" } })]
    page.emit("gx:a-impl-2", "ticket-changed", {})
    expect(await within(modal).findByText("Slice 2: skipped")).toBeTruthy()
  }))

test("with two Slices the list's gate reads the first one", async () => {
  const [first] = implSlices()
  const second = slice(2)
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices: [first, second] }))
  expect(await sliceRows()).toHaveLength(2)
  cleanup()
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ steps: stepsAt(6), slices: [{ ...first, exists: false }, second] }),
  )
  await progressRegion()
  expect(screen.queryByRole("link", { name: IMPL_LINK })).toBeNull()
  expect(screen.queryByRole("list", { name: "Slices" })).toBeNull()
})

test("a Design with no Retro shows no Retro step", async () => {
  render([map("a")], [])
  const region = await progressRegion()
  await within(region).findByText("Spec")
  expect(retroStep(region)).toBeNull()
})

test("a running Retro leaves a finished Design's summary at Done and its ring at 100%", () =>
  onPhone(async () => {
    render(
      [map("a")],
      [],
      "/d/gx:a",
      detailOf({
        steps: stepsAt(STEPS.length),
        ring_progress: 100,
        retro: { state: "running", address: "gx:one-offs/07" },
      }),
    )
    fireEvent.click(await screen.findByRole("button", { name: /^Done/ }))
    const modal = sheet() as HTMLElement
    expect(within(modal).getByText("Progress · 100%")).toBeTruthy()
    expect(retroStep(modal)?.textContent).toBe("▶Retro·Design: running")
  }))

test("a Retro ticket change updates the open Design page", async () => {
  const detail = detailOf({ retro: { state: "queued", address: "gx:one-offs/07" } })
  const page = render([map("a")], [], "/d/gx:a", detail, {
    epic: async () => ({ kind: "ok", detail: { ...detail } }),
  })
  await screen.findByRole("link", { name: "Design: queued" })
  detail.retro = { state: "running", address: "gx:one-offs/07" }
  page.emit("gx:one-offs/07", "ticket-changed", {})
  expect(await screen.findByRole("link", { name: "Design: running" })).toBeTruthy()
})

test("a change of the implementation epic's own record updates the open Design page", async () => {
  const detail = detailOf({
    slices: implSlices({ state: "queued", address: "gx:one-offs/08" }),
  })
  const page = render([map("a")], [], "/d/gx:a", detail, {
    epic: async () => ({ kind: "ok", detail: { ...detail } }),
  })
  await screen.findByRole("link", { name: "Implementation: queued" })
  detail.slices = implSlices({ state: "skipped" })
  page.emit("gx:a-impl", "ticket-changed", {})
  expect(await screen.findByText("Implementation: skipped")).toBeTruthy()
})

test("a queue change of a listed Slice updates the open Design page", async () => {
  const detail = detailOf({
    slices: implSlices({ state: "queued", address: "gx:one-offs/08" }),
  })
  const page = render([map("a")], [], "/d/gx:a", detail, {
    epic: async () => ({ kind: "ok", detail: { ...detail } }),
  })
  await screen.findByRole("link", { name: "Implementation: queued" })
  detail.slices = implSlices({ state: "skipped" })
  page.emit("gx:a-impl", "queue-changed", {})
  expect(await screen.findByText("Implementation: skipped")).toBeTruthy()
})

test("on a phone the implementation epic link sits in the Chat region at Branch", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices: implSlices() }))
    const link = await screen.findByRole("link", { name: /Open implementation epic/ })
    expect(
      within(screen.getByRole("region", { name: "Chat" })).getByRole("link", {
        name: /Open implementation epic/,
      }),
    ).toBe(link)
  }))

const deletable = detailOf({ deletable: true })

const openMenu = async () =>
  fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
const deleteItem = () => screen.queryByRole("menuitem", { name: "Delete design" })

test("Delete design shows only for a deletable Design with no live session, following the sessions live", async () => {
  const router = render([map("a")], [], "/d/gx:a", deletable)
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: "Delete design" })).toBeTruthy()
  router.setSessions([session("a")])
  await waitFor(() => expect(deleteItem()).toBeNull())
  router.setSessions([session("a", { status: { state: "exited" } })])
  await waitFor(() => expect(deleteItem()).toBeTruthy())
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf())
  await screen.findByRole("button", { name: "Start design session" })
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: /^Copy ID/ })).toBeTruthy()
  expect(deleteItem()).toBeNull()
})

test("the long step line on desktop names the ticket", async () => {
  const rows = [
    ticketRow("02", "Done one", { rendered_status: "done" }),
    ticketRow("03", "Chat content", { current: true }),
  ]
  render([map("a")], [], "/d/gx:a", detailOf({ rows }))
  expect((await screen.findByTestId("page-header-subtitle")).textContent).toMatch(
    /^Resolve tickets · 03 Chat content \(2 of 2\)/,
  )
})

test("the detail is fetched once on mount and once more when a session starts or exits", async () => {
  const epic = vi.fn(async () => ({ kind: "ok" as const, detail: deletable }))
  const router = render([map("a")], [], "/d/gx:a", deletable, { epic })
  await screen.findByRole("button", { name: "More actions" })
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(1))
  router.setSessions([session("a")])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(2))
  router.setSessions([session("a", { status: { state: "exited" } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(3))
})

const openDeleteConfirm = async () => {
  await openMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: "Delete design" }))
  return screen.findByRole("alertdialog")
}

test("Cancel returns with Delete design still listed", async () => {
  const deleteDesign = vi.fn(async () => ({}))
  render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  expect(screen.queryByText("Delete this design?")).toBeNull()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Cancel/ }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(deleteDesign).not.toHaveBeenCalled()
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: "Delete design" })).toBeTruthy()
})

test("confirming Delete calls the route and goes to the Epics page", async () => {
  const deleteDesign = vi.fn(async () => ({}))
  const router = render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Delete design/ }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  expect(deleteDesign).toHaveBeenCalledWith({ epic: "gx:a" })
  // The memory router leaves the window's URL alone; the app's hash router moves it.
  window.location.hash = "/epics"
  try {
    await waitFor(() => {
      const heading = document.querySelector("[data-main-heading]")
      expect(heading).toBeTruthy()
      expect(document.activeElement).toBe(heading)
    })
  } finally {
    window.location.hash = ""
  }
})

test("a refused delete shows the reason and keeps the page", async () => {
  const deleteDesign = vi.fn(async () => ({ refused: true, message: "a session is running" }))
  const router = render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Delete design/ }))
  expect(await screen.findByText("a session is running")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/d/gx:a")
})

// A fake visual viewport: `open()` shrinks it 450px under the layout viewport, `close()` restores it.
function withKeyboard(body: (kb: { open: () => void; close: () => void }) => Promise<void>) {
  return onPhone(async () => {
    const vv = Object.assign(new EventTarget(), { height: 800, scale: 1 })
    Object.defineProperty(window, "visualViewport", { value: vv, configurable: true })
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
    const set = (h: number) =>
      act(() => {
        vv.height = h
        vv.dispatchEvent(new Event("resize"))
      })
    try {
      await body({ open: () => set(350), close: () => set(800) })
    } finally {
      Object.defineProperty(window, "visualViewport", { value: undefined, configurable: true })
    }
  })
}

const composer = async () => {
  if (!screen.queryByLabelText("Message"))
    fireEvent.click(await screen.findByRole("button", { name: "Add a note" }))
  return (await screen.findByLabelText("Message")) as HTMLTextAreaElement
}
const focusComposer = async () => {
  const field = await composer()
  act(() => field.focus())
}
const blurComposer = () => act(() => (document.activeElement as HTMLElement).blur())
const tabsRow = () =>
  screen.getByRole("group", { name: "View" }).parentElement?.parentElement as HTMLElement
const moreIn = (el: HTMLElement) => within(el).queryByRole("button", { name: "More actions" })

async function renderRound(round: unknown[] | null = [askCard]) {
  render([map("a")], [session("a")], "/d/gx:a", detailOf(), roundChat(round))
  await screen.findByRole("button", { name: "More actions" })
  if (round) await screen.findByRole("group", { name: "View" })
  else await screen.findByRole("button", { name: "Add a note" })
}

test("with the keyboard open the header goes, the tabs stay and carry the ⋯ menu", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "Chat" }))
    expect(moreIn(tabsRow())).toBeNull()
    await focusComposer()
    kb.open()
    await waitFor(() => expect(moreIn(tabsRow())).toBeTruthy())
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
    blurComposer()
    kb.close()
    await waitFor(() => expect(moreIn(tabsRow())).toBeNull())
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  }))

const composerStrip = () => screen.getByRole("form", { name: "Composer" }).parentElement!

test("with the keyboard open the home-indicator gap under the composer goes and returns after", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "Chat" }))
    await focusComposer()
    expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px")
    kb.open()
    await waitFor(() => expect(getComputedStyle(composerStrip()).paddingBottom).toBe("0px"))
    blurComposer()
    kb.close()
    await waitFor(() => expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px"))
  }))

test("a keyboard gap under 150px or no focused field leaves the composer gap alone", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "Chat" }))
    await composer()
    blurComposer()
    kb.open()
    await new Promise((r) => setTimeout(r, 200))
    expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px")
    kb.close()
    await focusComposer()
    Object.defineProperty(window, "innerHeight", { value: 900, configurable: true })
    window.dispatchEvent(new Event("resize"))
    await new Promise((r) => setTimeout(r, 200))
    expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px")
  }))

test("the composer strip may shrink and never pushes a 320px page wider (min-width 0, jsdom has no layout)", () =>
  withKeyboard(async (kb) => {
    Object.defineProperty(window, "innerWidth", { value: 320, configurable: true })
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "Chat" }))
    expect(getComputedStyle(composerStrip()).minWidth).toBe("0")
    await focusComposer()
    kb.open()
    await waitFor(() => expect(getComputedStyle(composerStrip()).paddingBottom).toBe("0px"))
    expect(getComputedStyle(composerStrip()).minWidth).toBe("0")
    expect(getComputedStyle(composerStrip()).maxWidth).toBe("100%")
  }))

test("vi on: Esc in the note's large editor leaves the editor open and the page on the Questions view", async () => {
  setViMode(true)
  onTestFinished(() => setViMode(false))
  await renderRound()
  fireEvent.click(await screen.findByRole("button", { name: "Note on question 1" }))
  fireEvent.click(screen.getByLabelText("Open the note in a large editor"))
  const editor = await screen.findByRole("textbox", { name: "Note on Q1 - T1 text" })
  fireEvent.keyDown(editor, { key: "Escape" })
  expect(screen.getByRole("dialog")).toBeTruthy()
  expect(screen.getByRole("group", { name: "Questions" })).toBeTruthy()
  expect(
    within(screen.getByRole("group", { name: "View" })).getByRole("button", { name: /^Questions/ }),
  ).toHaveProperty("ariaPressed", "true")
})

test("with no round open the ⋯ goes with the header and returns when the keyboard closes", () =>
  withKeyboard(async (kb) => {
    await renderRound(null)
    await focusComposer()
    kb.open()
    await waitFor(() => expect(screen.queryByRole("button", { name: "More actions" })).toBeNull())
    blurComposer()
    kb.close()
    expect(await screen.findByRole("button", { name: "More actions" })).toBeTruthy()
  }))

test("the tabs-row menu stays open and anchored through focusout and viewport restore, then the layout returns", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    await focusComposer()
    kb.open()
    await waitFor(() => expect(moreIn(tabsRow())).toBeTruthy())
    const more = moreIn(tabsRow()) as HTMLElement
    fireEvent.click(more)
    await screen.findByRole("menuitem", { name: /^Copy ID/ })
    blurComposer()
    kb.close()
    expect(screen.getByRole("menuitem", { name: /^Copy ID/ })).toBeTruthy()
    expect(moreIn(tabsRow())).toBe(more)
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull()
    fireEvent.click(screen.getByRole("menuitem", { name: /^Copy ID/ }))
    await waitFor(() => expect(screen.queryByRole("menuitem", { name: /^Copy ID/ })).toBeNull())
    await waitFor(() => expect(moreIn(tabsRow())).toBeNull())
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
  }))

test.each([
  ["no session", []],
  ["a live session", [session("a")]],
])("a failed promote shows its error with %s", async (_, sessions) => {
  render([map("a")], sessions, "/d/gx:a", detailOf({ promote_error: "worktree is locked" }))
  expect(await screen.findByText("Promote to Initiative failed: worktree is locked")).toBeTruthy()
})

test("a Design with no failed promote shows no promote error", async () => {
  render([map("a")], [], "/d/gx:a", detailOf())
  await progress()
  expect(screen.queryByText(/Promote to Initiative failed/)).toBeNull()
})

test("the title-row menu with the keyboard closed leaves the layout alone", () =>
  withKeyboard(async () => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "More actions" }))
    await screen.findByRole("menuitem", { name: /^Copy ID/ })
    expect(moreIn(tabsRow())).toBeNull()
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  }))
