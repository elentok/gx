import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { renderThemed } from "../ui/render"
import { SidebarFooter } from "./SidebarFooter"

afterEach(cleanup)

const startNewDesign = vi.hoisted(() => vi.fn())
const startNewChatDraft = vi.hoisted(() => vi.fn())
vi.mock("../design/newDesign", () => ({ startNewDesign, startNewChatDraft }))

const meter = (state: string) => ({ level: 1, state, read_at: "" })

function setup(
  snapshot: Record<string, unknown> = {},
  connected = true,
  onNewWorkspace?: () => void,
) {
  const state = { snapshot, connected, loadedOnce: true, tick: 0 } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const router = createMemoryRouter([
    { path: "/", element: <SidebarFooter onNewWorkspace={onNewWorkspace} /> },
  ])
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
}

const status = () => document.querySelector<HTMLElement>('[data-part="status"]')

test("the status button hides while connected and running, even with bad health", () => {
  setup({
    mode: "running",
    health: { cpu: meter("high"), memory: meter("critical"), disk: meter("critical") },
  })
  expect(status()).toBeNull()
  expect(screen.getByRole("link", { name: "Stats and health" })).toBeTruthy()
})

test("the status button lists every problem and opens a menu saying why", async () => {
  setup(
    {
      mode: "paused",
      health: { cpu: meter("normal"), memory: meter("normal"), disk: meter("normal") },
    },
    false,
  )
  const button = status()!
  expect(screen.queryByRole("link", { name: "Stats and health" })).toBeNull()
  expect(button.getAttribute("title")).toContain("Server queue is paused")
  expect(button.getAttribute("title")).toContain("Disconnected from the server")
  fireEvent.click(button)
  expect(await screen.findByText(/No new tickets start/)).toBeTruthy()
  expect(screen.getByRole("menuitem", { name: "Stats and health" })).toBeTruthy()
})

test("Dev mode alone adds no indicator to the footer", () => {
  setup({ mode: "running", dev: { state: "running", has_checkout: true } })
  expect(status()).toBeNull()
  expect(document.querySelector('[data-part="dev-pill"]')).toBeNull()
})

test("the + New menu's New design item calls the action once", async () => {
  startNewDesign.mockClear()
  setup()
  fireEvent.click(screen.getByRole("button", { name: "+ New" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "New design" }))
  await waitFor(() => expect(startNewDesign).toHaveBeenCalledTimes(1))
})

test("the + New menu lists the three items and New workspace calls its prop", async () => {
  const onNewWorkspace = vi.fn()
  setup({}, true, onNewWorkspace)
  fireEvent.click(screen.getByRole("button", { name: "+ New" }))
  await screen.findByRole("menuitem", { name: "New design" })
  expect(screen.getAllByRole("menuitem").map((el) => el.textContent)).toEqual([
    "New design",
    "New chat",
    "New chat draft",
    "New workspace…",
  ])
  fireEvent.click(screen.getByRole("menuitem", { name: "New chat draft" }))
  await waitFor(() => expect(startNewChatDraft).toHaveBeenCalledTimes(1))
  fireEvent.click(screen.getByRole("button", { name: "+ New" }))
  fireEvent.click(screen.getByRole("menuitem", { name: "New workspace…" }))
  await waitFor(() => expect(onNewWorkspace).toHaveBeenCalled())
})

test("the Epics badge shows the server total and is absent at zero", () => {
  setup({ needs_you_total: 3 })
  expect(screen.getByRole("button", { name: "Epics · 3 need you" })).toBeTruthy()
  cleanup()
  setup({ needs_you_total: 0 })
  expect(screen.getByRole("button", { name: "Epics" })).toBeTruthy()
})

test("the Epics icon opens a menu with Epics and Archive, and Archive navigates to /archive", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  expect(await screen.findByRole("menuitem", { name: "Epics" })).toBeTruthy()
  fireEvent.click(screen.getByRole("menuitem", { name: "Archive" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/archive"))
})

test("the Epics menu's Closed chats item navigates to /closed-chats", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Closed chats" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/closed-chats"))
})

test("the Epics menu lists Backlog and Initiatives before the one separator and Scheduled prompts after it, and it navigates to /schedules", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  const menu = await screen.findByRole("menu")
  await waitFor(() => expect(menu.querySelectorAll('[role="separator"]').length).toBe(1))
  const names = Array.from(menu.querySelectorAll('[role="menuitem"],[role="separator"]')).map(
    (el) => (el.getAttribute("role") === "separator" ? "---" : el.textContent?.replace(/\d+$/, "")),
  )
  expect(names).toEqual([
    "Epics",
    "Archive",
    "Closed chats",
    "Backlog",
    "One-offs",
    "Presentations",
    "Initiatives",
    "Projects",
    "---",
    "Scheduled prompts",
  ])
  fireEvent.click(screen.getByRole("menuitem", { name: "Scheduled prompts" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/schedules"))
})

test("the One-offs menu item navigates to /one-offs", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "One-offs" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/one-offs"))
})

test("the Presentations menu item navigates to /presentations", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Presentations" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/presentations"))
})

test("the Projects menu item navigates to /projects", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Projects" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/projects"))
})

test("the Initiatives menu item navigates to /initiatives", async () => {
  const router = setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Initiatives" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/initiatives"))
})

test("the Epics menu entry shows the epic count", async () => {
  const epics = [{ address: "gx:a" }, { address: "gx:b" }, { address: "gx:c" }]
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ epics, follow_ups: [] }))),
  )
  setupWithRouter()
  fireEvent.click(screen.getByRole("button", { name: "Epics" }))
  const item = await screen.findByRole("menuitem", { name: /^Epics/ })
  await waitFor(() => expect(item.textContent).toBe("Epics3"))
  vi.unstubAllGlobals()
})

function stubUsage(ok: boolean) {
  const summary = {
    epics: [],
    follow_ups: [],
    mode: "limits",
    limits: {
      five_hour: {
        used_percentage: 10,
        resets_at: Date.now() / 1000 + 3600,
        received_at: Date.now() / 1000,
      },
    },
  }
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      ok ? new Response(JSON.stringify(summary)) : new Response("", { status: 500 }),
    ),
  )
}

test("the limits tray renders without a health snapshot, and nothing renders without usage", async () => {
  stubUsage(true)
  setup({ mode: "running" })
  expect(await screen.findByRole("button", { name: "Usage limits" })).toBeTruthy()
  cleanup()
  stubUsage(false)
  setup({ mode: "running" })
  await waitFor(() => expect(vi.mocked(fetch)).toHaveBeenCalled())
  expect(screen.queryByRole("button", { name: "Usage limits" })).toBeNull()
  vi.unstubAllGlobals()
})

const followUps = (over: Record<string, unknown>) => ({
  project: "gx",
  open: 3,
  bugs: 2,
  ideas: 1,
  other: 0,
  ...over,
})

function stubList(follow_ups: unknown[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ epics: [], follow_ups }))),
  )
}

function setupWithRouter(snapshot: Record<string, unknown> = {}) {
  const state = {
    snapshot,
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const router = createMemoryRouter([
    { path: "/", element: <SidebarFooter /> },
    { path: "/epics", element: <div>epics page</div> },
    { path: "/archive", element: <div>archive page</div> },
  ])
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}

const openEpicsMenu = async () => {
  fireEvent.click(await screen.findByRole("button", { name: /^Epics/ }))
  return screen.findByRole("menu")
}

test("the Epics menu ends with a Follow-ups section: a second separator, a heading and a line per project", async () => {
  stubList([
    followUps({ open: 12, bugs: 8, ideas: 4 }),
    followUps({ project: "webapp", open: 4, bugs: 3, ideas: 1 }),
  ])
  setupWithRouter()
  const menu = await openEpicsMenu()
  expect(await screen.findByRole("menuitem", { name: /gx.*8 bugs · 4 ideas/ })).toBeTruthy()
  expect(screen.getByRole("menuitem", { name: /webapp.*3 bugs · 1 idea/ })).toBeTruthy()
  expect(menu.querySelectorAll('[role="separator"]').length).toBe(2)
  const text = menu.textContent ?? ""
  expect(text.indexOf("Scheduled prompts")).toBeLessThan(text.indexOf("Follow-ups"))
  expect(text.indexOf("Follow-ups")).toBeLessThan(text.indexOf("gx"))
  expect(screen.queryByRole("button", { name: /^Follow-ups/ })).toBeNull()
  vi.unstubAllGlobals()
})

test("the Follow-ups section is hidden when there are no open follow-ups", async () => {
  stubList([])
  setupWithRouter()
  const menu = await openEpicsMenu()
  await screen.findByRole("menuitem", { name: "Scheduled prompts" })
  expect(menu.querySelectorAll('[role="separator"]').length).toBe(1)
  expect(menu.textContent).not.toMatch(/Follow-ups|No follow-ups/)
  vi.unstubAllGlobals()
})

test("every line opens the Epics page with the card focus", async () => {
  stubList([followUps({}), followUps({ project: "webapp" })])
  const router = setupWithRouter()
  await openEpicsMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: /webapp.*2 bugs/ }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  expect(router.state.location.state).toEqual({ focus: "follow-ups:webapp" })
  vi.unstubAllGlobals()
})

test("the Epics badge counts needs-you only; follow-ups add nothing", async () => {
  stubList([followUps({ open: 9 })])
  setupWithRouter({ needs_you_total: 2 })
  const epics = await screen.findByRole("button", { name: "Epics · 2 need you" })
  expect(epics.querySelector("[data-part=badge]")!.textContent).toBe("2")
  cleanup()
  setupWithRouter({ needs_you_total: 0 })
  const none = await screen.findByRole("button", { name: "Epics" })
  expect(none.querySelector("[data-part=badge]")).toBeNull()
  vi.unstubAllGlobals()
})

test("the health button and the gear carry a title tooltip", () => {
  setup({
    mode: "running",
    health: { cpu: meter("normal"), memory: meter("normal"), disk: meter("normal") },
  })
  expect(screen.getByRole("button", { name: /^System health:/ }).getAttribute("title")).toMatch(
    /^System health:/,
  )
  expect(screen.getByRole("button", { name: "Menu" }).getAttribute("title")).toBe("Menu")
})

test("every footer box is present with its label", () => {
  setup(
    {
      mode: "paused",
      needs_you_total: 1,
      health: { cpu: meter("normal"), memory: meter("critical"), disk: meter("normal") },
    },
    false,
  )
  expect(screen.getByRole("button", { name: /^Epics/ })).toBeTruthy()
  expect(screen.queryByRole("button", { name: /^Follow-ups/ })).toBeNull()
  expect(screen.getByRole("button", { name: "Menu" })).toBeTruthy()
  expect(status()).not.toBeNull()
})
