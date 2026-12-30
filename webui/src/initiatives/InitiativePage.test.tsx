import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { App } from "../App"
import type { InitiativeMilestone, InitiativePage, InitiativeSlice } from "../generated/server"
import type { Snapshot } from "../snapshot"
import { renderThemed } from "../ui/render"

const snapshot = {
  seq: 1,
  budget: {
    day: "",
    total: 0,
    soft_limit: 0,
    hard_limit: 0,
    budget_paused: false,
    hard_latched: false,
  },
  health: {
    cpu: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    memory: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    disk: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
  },
  tickets: [],
  pending: [],
  sessions: [],
  epics: [],
  recently_finished: [],
} as unknown as Snapshot

const ms = (over: Partial<InitiativeMilestone>): InitiativeMilestone => ({
  number: 1,
  slug: "m",
  name: "M",
  goal: "goal",
  state: "sketch",
  broken: false,
  design: "",
  design_address: "",
  slices: [],
  design_archived: false,
  ...over,
})

const page: InitiativePage = {
  address: "gx:payments-rewrite",
  project: "gx",
  slug: "payments-rewrite",
  state: "active",
  stopped_at: 0,
  unshaped: false,
  session_id: "",
  start_error: "",
  destination: "Charge customers.\n\nRefund them too.",
  milestones: [
    ms({
      number: 1,
      name: "Payment core",
      goal: "Charge one card",
      state: "implementing",
      design: "pay-core",
      design_address: "gx:pay-core",
      slices: [{ address: "gx:pay-core-impl", exists: true, archived: false, merged: false }],
    }),
    ms({ number: 2, name: "Refunds", goal: "Refund a charge" }),
    ms({
      number: 3,
      name: "Invoices",
      goal: "Monthly",
      state: "designing",
      design: "inv",
      design_address: "gx:inv",
      slices: [{ address: "gx:inv-impl", exists: false, archived: false, merged: false }],
    }),
    ms({
      number: 4,
      name: "Old",
      goal: "Archived",
      state: "merged",
      design: "old",
      design_address: "gx:old",
      slices: [{ address: "gx:old-impl", exists: true, archived: true, merged: true }],
      design_archived: true,
    }),
    ms({ number: 5, name: "Lost", goal: "Missing", state: "broken", broken: true, design: "gone" }),
  ],
  assumptions: [
    { n: 1, text: "Keys work", tested_by: "pay-core", state: "confirmed", evidence: "PR 812" },
    { n: 2, text: "Ordered", tested_by: "refunds", state: "broken", evidence: "seen twice" },
  ],
  deferred: [
    { item: "Retry queue", to: "refunds", why: "sandbox", from: "pay-core", state: "open" },
    { item: "Receipts", to: "unplaced", why: "no fit", from: "pay-core", state: "taken" },
  ],
  gate_notes: [
    {
      slug: "pay-core",
      outcome: "continue",
      assumptions: [{ n: 1, state: "confirmed", evidence: "PR 812" }],
      taught: ["Keys work"],
      placed: ["Retry queue to refunds"],
    },
  ],
  unparsed: [],
}

function renderPage(
  answer: (url: string) => Response,
  address = "gx:payments-rewrite",
  openStream: () => Promise<AsyncIterable<string>> = () => new Promise(() => {}),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => answer(String(url))),
  )
  window.location.hash = `#/initiatives/${address}`
  renderThemed(
    <App
      deps={{
        cache: { load: () => snapshot, save: () => {} },
        fetchSnapshot: async () => snapshot,
        openStream,
      }}
    />,
  )
}

const ok = (p: InitiativePage) => () => new Response(JSON.stringify(p))

afterEach(() => {
  vi.unstubAllGlobals()
  window.location.hash = ""
})

test("the sections come in order in one column, under a header with the slug and state pill", async () => {
  renderPage(ok(page))

  expect(await screen.findByText("Active")).toBeTruthy()
  expect(screen.getByRole("heading", { name: "payments-rewrite" })).toBeTruthy()
  const names = ["Destination", "Milestones", "Assumptions", "Deferred", "Gate notes"]
  const sections = screen
    .getAllByRole("region")
    .map((r) => r.getAttribute("aria-label") ?? "")
    .filter((n) => names.includes(n))
  expect(sections).toEqual(names)
  expect(screen.getByText("Refund them too.")).toBeTruthy()
})

test("a Milestone shows its state, goal and links; a sketch has none and a missing Design is plain text", async () => {
  renderPage(ok(page))

  const region = await screen.findByRole("region", { name: "Milestones" })
  const link = (name: string) => within(region).getByRole("link", { name }).getAttribute("href")
  expect(link("Design: pay-core")).toBe("#/d/gx:pay-core")
  expect(link("Implementation epic: pay-core-impl")).toBe("#/e/gx:pay-core-impl")
  expect(within(region).getByText("1. Payment core")).toBeTruthy()
  expect(within(region).getByText("implementing")).toBeTruthy()
  expect(within(region).getByText("Charge one card")).toBeTruthy()
  expect(within(region).getByText("Sketch only: no Design yet")).toBeTruthy()
  // Designing: only the Design link, the impl epic is not there yet.
  expect(link("Design: inv")).toBe("#/d/gx:inv")
  expect(within(region).queryByRole("link", { name: "Implementation epic: inv-impl" })).toBeNull()
  // Archived epics keep their links, pointing at the Archive page.
  expect(link("Design: old")).toBe("#/archive/gx:old")
  expect(link("Implementation epic: old-impl")).toBe("#/archive/gx:old-impl")
  // Missing Design: marker and slug, no link.
  expect(within(region).getByText("broken link")).toBeTruthy()
  expect(within(region).queryByRole("link", { name: /gone/ })).toBeNull()
  expect(within(region).getByText(/Design: gone/)).toBeTruthy()
})

test("Assumption and Deferred cards show each item's state and details", async () => {
  renderPage(ok(page))

  const assumptions = within(await screen.findByRole("region", { name: "Assumptions" }))
  const cards = assumptions.getAllByRole("article")
  expect(cards.map((card) => within(card).getByRole("heading").textContent)).toEqual(["A1", "A2"])
  for (const [index, assumption] of page.assumptions.entries()) {
    const card = within(cards[index])
    expect(card.getByText(assumption.text)).toBeTruthy()
    expect(card.getByText(`Tested by ${assumption.tested_by}`)).toBeTruthy()
    expect(card.getByText(assumption.state)).toBeTruthy()
    expect(card.getByText("Evidence")).toBeTruthy()
    expect(card.getByText(assumption.evidence)).toBeTruthy()
  }

  const deferred = within(screen.getByRole("region", { name: "Deferred" }))
  const deferredCards = deferred.getAllByRole("article")
  expect(deferredCards).toHaveLength(page.deferred.length)
  for (const [index, item] of page.deferred.entries()) {
    const card = within(deferredCards[index])
    expect(card.getByRole("heading", { name: item.item })).toBeTruthy()
    expect(card.getByText(item.state)).toBeTruthy()
    expect(card.getAllByRole("term").map((term) => term.textContent)).toEqual(["To", "From", "Why"])
    expect(card.getAllByRole("definition").map((definition) => definition.textContent)).toEqual([
      item.to,
      item.from,
      item.why,
    ])
  }
})

test("a gate note shows the outcome, Assumption lines, taught and placements", async () => {
  renderPage(ok(page))

  const region = await screen.findByRole("region", { name: "Gate notes" })
  expect(region.textContent).toContain("pay-core · outcome continue")
  expect(region.textContent).toContain("A1 · confirmed · PR 812")
  expect(region.textContent).toContain("Taught: Keys work")
  expect(region.textContent).toContain("Placements: Retry queue to refunds")
})

test("empty sections show empty-state lines", async () => {
  renderPage(ok({ ...page, destination: "", assumptions: [], deferred: [], gate_notes: [] }))

  expect(await screen.findByText("Nothing deferred.")).toBeTruthy()
  expect(screen.getByText("No Assumptions yet.")).toBeTruthy()
  expect(screen.getByText("No Destination written yet.")).toBeTruthy()
  expect(screen.getByText(/No gate yet/)).toBeTruthy()
})

test("an unparsed line shows verbatim in each section and drops nothing", async () => {
  renderPage(
    ok({
      ...page,
      unparsed: [
        { section: "Milestones", raw: "bad milestone" },
        { section: "Assumptions", raw: "bad assumption" },
        { section: "Deferred", raw: "bad deferred" },
        { section: "Gate notes", raw: "bad gate line" },
      ],
    }),
  )

  await screen.findByRole("region", { name: "Milestones" })
  for (const [name, raw] of [
    ["Milestones", "bad milestone"],
    ["Assumptions", "bad assumption"],
    ["Deferred", "bad deferred"],
    ["Gate notes", "bad gate line"],
  ]) {
    expect(within(screen.getByRole("region", { name })).getByText(raw)).toBeTruthy()
  }
  expect(screen.getByText("1. Payment core")).toBeTruthy()
  expect(
    within(screen.getByRole("region", { name: "Assumptions" })).getByText("Keys work"),
  ).toBeTruthy()
})

test("identical unparsed lines and repeated paragraphs raise no duplicate-key warning", async () => {
  const errors = vi.spyOn(console, "error").mockImplementation(() => {})
  renderPage(
    ok({
      ...page,
      destination: "same\n\nsame",
      unparsed: [
        { section: "Milestones", raw: "dup line" },
        { section: "Milestones", raw: "dup line" },
      ],
    }),
  )

  await screen.findByRole("region", { name: "Milestones" })
  expect(screen.getAllByText("dup line")).toHaveLength(2)
  expect(errors.mock.calls.flat().join(" ")).not.toContain("same key")
  errors.mockRestore()
})

test("the subtitle shows the project from the wire", async () => {
  renderPage(ok({ ...page, address: "gx:payments-rewrite", project: "other" }))

  expect(await screen.findByText("other · initiative")).toBeTruthy()
})

test("an unparsed line alone keeps its section out of the empty state", async () => {
  renderPage(
    ok({
      ...page,
      assumptions: [],
      deferred: [],
      gate_notes: [],
      unparsed: [{ section: "Gate notes", raw: "bad gate line" }],
    }),
  )

  expect(await screen.findByText("bad gate line")).toBeTruthy()
  expect(screen.queryByText(/No gate yet/)).toBeNull()
})

const gated = (over: Partial<InitiativeMilestone>) =>
  ms({
    state: "gated",
    design_address: `gx:${over.design}`,
    slices: [{ address: `gx:${over.design}-impl`, exists: true, archived: false, merged: true }],
    ...over,
  })

const stopped: InitiativePage = {
  ...page,
  state: "stopped",
  milestones: [
    gated({ number: 1, name: "Core", design: "core" }),
    ms({ number: 2, name: "Refunds", goal: "Refund a charge" }),
    ms({ number: 3, name: "Invoices", goal: "Monthly" }),
  ],
  assumptions: [{ n: 1, text: "Keys work", tested_by: "core", state: "broken", evidence: "twice" }],
  deferred: [{ item: "Receipts", to: "unplaced", why: "no fit", from: "core", state: "dropped" }],
  gate_notes: [
    {
      slug: "core",
      outcome: "stop",
      assumptions: [{ n: 1, state: "broken", evidence: "twice" }],
      taught: ["Keys do not work"],
      placed: ["Receipts dropped"],
    },
  ],
}

const finished: InitiativePage = {
  ...page,
  state: "finished",
  milestones: [
    gated({ number: 1, name: "Core", design: "core" }),
    gated({ number: 2, name: "Refunds", design: "refunds" }),
  ],
  assumptions: [
    { n: 1, text: "Keys work", tested_by: "core", state: "confirmed", evidence: "PR 1" },
    { n: 2, text: "Ordered", tested_by: "refunds", state: "confirmed", evidence: "PR 2" },
  ],
  deferred: [],
  gate_notes: [
    {
      slug: "core",
      outcome: "continue",
      assumptions: [{ n: 1, state: "confirmed", evidence: "PR 1" }],
      taught: ["Keys work"],
      placed: ["none"],
    },
    {
      slug: "refunds",
      outcome: "done",
      assumptions: [{ n: 2, state: "confirmed", evidence: "PR 2" }],
      taught: ["Ordered"],
      placed: ["none"],
    },
  ],
}

test("a stopped Initiative shows the Stopped pill, a gated Milestone with links, bare sketches and the stop note", async () => {
  renderPage(ok(stopped))

  expect(await screen.findByText("Stopped")).toBeTruthy()
  const ms = within(screen.getByRole("region", { name: "Milestones" }))
  expect(ms.getByText("gated")).toBeTruthy()
  expect(ms.getAllByRole("link")).toHaveLength(2)
  expect(ms.getAllByText("Sketch only: no Design yet")).toHaveLength(2)
  const assumptions = within(screen.getByRole("region", { name: "Assumptions" }))
  expect(assumptions.getByText("broken")).toBeTruthy()
  const deferred = within(screen.getByRole("region", { name: "Deferred" }))
  const receipts = within(deferred.getByRole("article", { name: "Receipts" }))
  expect(receipts.getByText("dropped")).toBeTruthy()
  const notes = screen.getByRole("region", { name: "Gate notes" })
  expect(notes.textContent).toContain("core · outcome stop")
  expect(notes.textContent).toContain("A1 · broken · twice")
  expect(notes.textContent).toContain("Placements: Receipts dropped")
})

test("a finished Initiative shows the Finished pill, both Milestones gated, the empty Deferred line and two gate notes in order", async () => {
  renderPage(ok(finished))

  expect(await screen.findByText("Finished")).toBeTruthy()
  const ms = within(screen.getByRole("region", { name: "Milestones" }))
  expect(ms.getAllByText("gated")).toHaveLength(2)
  expect(ms.getAllByRole("link")).toHaveLength(4)
  const assumptions = within(screen.getByRole("region", { name: "Assumptions" }))
  expect(assumptions.getAllByText("confirmed")).toHaveLength(2)
  expect(screen.getByText("Nothing deferred.")).toBeTruthy()
  const notes = screen.getByRole("region", { name: "Gate notes" }).textContent ?? ""
  expect(notes.indexOf("core · outcome continue")).toBeGreaterThanOrEqual(0)
  expect(notes.indexOf("refunds · outcome done")).toBeGreaterThan(
    notes.indexOf("core · outcome continue"),
  )
})

test("the page has no button", async () => {
  renderPage(ok(page))

  const body = await screen.findByRole("region", { name: "Milestones" })
  expect(within(body).queryAllByRole("button")).toEqual([])
  for (const name of ["Destination", "Assumptions", "Deferred", "Gate notes"]) {
    expect(within(screen.getByRole("region", { name })).queryAllByRole("button")).toEqual([])
  }
})

const unshaped: InitiativePage = { ...page, unshaped: true }
const NOT_STARTED = "The session did not start: no trunk checkout"
const startButton = () => screen.queryByRole("button", { name: "Start session" })
const openLink = () => screen.queryByRole("link", { name: "Open session" })
const startPosts = () =>
  vi.mocked(fetch).mock.calls.filter(([url]) => String(url) === "/v1/initiatives/start-session")

test("an unshaped Initiative with no session offers Start session", async () => {
  renderPage(ok(unshaped))

  expect(await screen.findByText("Not shaped yet.")).toBeTruthy()
  expect(startButton()).toBeTruthy()
  expect(openLink()).toBeNull()
})

test("an unshaped Initiative with a running session links to it and has no button", async () => {
  renderPage(ok({ ...unshaped, session_id: "s-7" }))

  const link = await screen.findByRole("link", { name: "Open session" })
  expect(link.getAttribute("href")).toBe("#/agents/s-7")
  expect(startButton()).toBeNull()
})

test("a shaped Initiative shows no shaping controls, even with a session and a start error", async () => {
  renderPage(ok({ ...page, session_id: "s-7", start_error: "no trunk checkout" }))

  await screen.findByRole("region", { name: "Milestones" })
  expect(screen.queryByText("Not shaped yet.")).toBeNull()
  expect(startButton()).toBeNull()
  expect(openLink()).toBeNull()
  expect(screen.queryByText(NOT_STARTED)).toBeNull()
})

test("a start error shows above Start session", async () => {
  renderPage(ok({ ...unshaped, start_error: "no trunk checkout" }))

  const error = await screen.findByText(NOT_STARTED)
  const button = screen.getByRole("button", { name: "Start session" })
  expect(error.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("a press posts once and goes to the new session", async () => {
  renderPage((url) =>
    url === "/v1/initiatives/start-session"
      ? new Response(JSON.stringify({ session: { id: "s-9" } }))
      : new Response(JSON.stringify(unshaped)),
  )

  fireEvent.click(await screen.findByRole("button", { name: "Start session" }))

  await waitFor(() => expect(window.location.hash).toBe("#/agents/s-9"))
  expect(startPosts()).toHaveLength(1)
  expect(JSON.parse(String(startPosts()[0][1]?.body))).toEqual({ address: "gx:payments-rewrite" })
})

test.each([
  { kind: "review", label: "Review milestone" },
  { kind: "plan", label: "Plan this milestone" },
])("$label opens the session for the selected Milestone", async ({ kind, label }) => {
  const action = { kind, milestone: "refunds" }
  const detail = {
    ...page,
    milestones: [page.milestones[0], ms({ number: 2, slug: "refunds", name: "Refunds" })],
    milestone_action: action,
  }
  renderPage((url) =>
    url === "/v1/initiatives/start-session"
      ? new Response(JSON.stringify({ session: { id: "s-9" } }))
      : new Response(JSON.stringify(detail)),
  )

  const button = await screen.findByRole("button", { name: label })
  expect(button.closest('[data-mock-part="milestone"]')?.textContent).toContain("2. Refunds")
  fireEvent.click(button)

  await waitFor(() => expect(window.location.hash).toBe("#/agents/s-9"))
  expect(startPosts()).toHaveLength(1)
  expect(JSON.parse(String(startPosts()[0][1]?.body))).toEqual({
    address: page.address,
    milestone_action: action,
  })
})

test("a refused press keeps the page and reads the start error again", async () => {
  let failed = false
  renderPage((url) => {
    if (url !== "/v1/initiatives/start-session") {
      const start_error = failed ? "no trunk checkout" : ""
      return new Response(JSON.stringify({ ...unshaped, start_error }))
    }
    failed = true
    return new Response(JSON.stringify({ refused: true, message: "no trunk checkout" }))
  })

  fireEvent.click(await screen.findByRole("button", { name: "Start session" }))

  expect(await screen.findByText(NOT_STARTED)).toBeTruthy()
  expect(window.location.hash).toBe("#/initiatives/gx:payments-rewrite")
  expect(startButton()).toBeTruthy()
})

test("a server event swaps Start session for Open session without a remount", async () => {
  let sessionId = ""
  let send = () => {}
  const event = new Promise<void>((resolve) => (send = resolve))
  renderPage(
    (url) =>
      url.startsWith("/v1/initiatives/detail")
        ? new Response(JSON.stringify({ ...unshaped, session_id: sessionId }))
        : new Response("", { status: 404 }),
    "gx:payments-rewrite",
    async () =>
      (async function* () {
        await event
        yield "event: session-changed\ndata: {}\n\n"
        await new Promise(() => {})
      })(),
  )

  await screen.findByRole("button", { name: "Start session" })
  const heading = screen.getByRole("heading", { name: "payments-rewrite" })
  sessionId = "s-7"
  send()

  expect(await screen.findByRole("link", { name: "Open session" })).toBeTruthy()
  expect(startButton()).toBeNull()
  expect(screen.getByRole("heading", { name: "payments-rewrite" })).toBe(heading)
})

test("an unknown address shows the not-found state", async () => {
  renderPage(() => new Response("", { status: 404 }), "gx:nope")

  expect(await screen.findByText("Initiative not found")).toBeTruthy()
})

test("a failed load shows the failure line and Retry loads again", async () => {
  let up = false
  renderPage(() => (up ? new Response(JSON.stringify(page)) : new Response("", { status: 500 })))

  expect(await screen.findByText("Could not load the initiative")).toBeTruthy()
  up = true
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(await screen.findByRole("region", { name: "Milestones" })).toBeTruthy()
})

const slice = (name: string, over: Partial<InitiativeSlice> = {}): InitiativeSlice => ({
  address: `gx:${name}`,
  exists: true,
  archived: false,
  merged: false,
  ...over,
})

test("a split Design links every existing Slice in order and marks the merged ones", async () => {
  const slices = [
    slice("pay-impl", { merged: true, archived: true }),
    slice("pay-gone", { exists: false }),
    slice("pay-impl-2"),
  ]
  renderPage(
    ok({
      ...page,
      milestones: [ms({ design: "pay", design_address: "gx:pay", slices })],
    }),
  )
  const region = await screen.findByRole("region", { name: "Milestones" })
  expect(within(region).getByText("Slices:")).toBeTruthy()
  const links = within(region).getAllByRole("link")
  expect(links.map((l) => [l.textContent, l.getAttribute("href")])).toEqual([
    ["Design: pay", "#/d/gx:pay"],
    ["pay-impl", "#/archive/gx:pay-impl"],
    ["pay-impl-2", "#/e/gx:pay-impl-2"],
  ])
  const marked = within(region)
    .getAllByRole("img", { name: "merged" })
    .map((mark) => mark.parentElement?.textContent)
  expect(marked).toEqual(["✓ pay-impl"])
})

test("a one-Slice Design keeps its single implementation epic link and has no Slices line", async () => {
  renderPage(
    ok({
      ...page,
      milestones: [
        ms({
          design: "pay",
          design_address: "gx:pay",
          slices: [slice("pay-impl", { merged: true })],
        }),
      ],
    }),
  )
  const region = await screen.findByRole("region", { name: "Milestones" })
  expect(within(region).getByRole("link", { name: "Implementation epic: pay-impl" })).toBeTruthy()
  expect(within(region).queryByText("Slices:")).toBeNull()
  expect(within(region).queryByRole("img", { name: "merged" })).toBeNull()
})

test("the empty gate text says that the gate runs when every Slice is merged", async () => {
  renderPage(ok({ ...page, gate_notes: [] }))

  const region = await screen.findByRole("region", { name: "Gate notes" })
  expect(region.textContent).toContain("No gate yet. The gate runs when every Slice is merged.")
})
