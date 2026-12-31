import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider, useLocation } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import {
  CardActionAnswer,
  CardKindFollowUps,
  CardKindImplementation,
  CardKindOneOff,
  SectionNeedsYou,
  type EpicListRow,
} from "../generated/server"
import { closeConfirm, currentConfirm } from "../actions/confirmRequest"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
import { writePageCache } from "../pageCache"
import { FindTextWindow } from "../findtext/FindTextWindow"
import { CommandPalette } from "./CommandPalette"
import { JumpPalette } from "./JumpPalette"
import { NewItemHost } from "./NewItemHost"
import { closeNewItem } from "./newItemOpen"

const startNewDesign = vi.hoisted(() => vi.fn())
vi.mock("../design/newDesign", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../design/newDesign")>()),
  startNewDesign,
}))
import { closeRename, useRenameRequest } from "./renameOpen"
import { ShellContext, type Shell } from "./ShellContext"

afterEach(() => {
  closeNewItem()
  localStorage.clear()
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function Where() {
  return <div data-testid="where">{useLocation().pathname}</div>
}

function RenameProbe() {
  const request = useRenameRequest()
  return (
    <p data-testid="renaming">
      {request ? ("session" in request ? request.session.id : "draft") : "none"}
    </p>
  )
}

const projects = ["alpha", "beta", "gamma"]

const card = (name: string, day: number, over: Partial<EpicListRow> = {}): EpicListRow =>
  ({
    address: `p:${name}`,
    project: "p",
    name,
    workspace: "Default",
    card_kind: CardKindImplementation,
    section: SectionNeedsYou,
    waiting_since: `2026-01-0${day}T00:00:00Z`,
    ...over,
  }) as EpicListRow

const defaultEpics = [{ address: "beta:feat", project: "beta" }] as EpicListRow[]

const newDraft = {
  id: "",
  project: "",
  slug: "",
  idea: "",
  label: "Untitled design",
  images: [],
  revision: 1,
  edited_at: "",
}

function setup({
  narrow = false,
  mac = false,
  path = "/stats",
  afk = false,
  epics = defaultEpics,
  follow_ups = [] as unknown[],
  sessions = [session("s1", "gamma")],
  workspaces = [] as unknown[],
  design_drafts = [] as unknown[],
  placements = [] as unknown[],
  closeSliding = () => {},
} = {}) {
  vi.spyOn(navigator, "platform", "get").mockReturnValue(mac ? "MacIntel" : "Linux x86_64")
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      const u = String(url)
      const body = u.includes("worktrees")
        ? projects.map((project) => ({ project, root: `/${project}`, worktrees: [], tiers: {} }))
        : u.endsWith("/drafts/save")
          ? { draft: { ...newDraft, id: "d9" } }
          : u.includes("drafts")
            ? []
            : { epics, follow_ups, projects }
      return new Response(JSON.stringify(body), { status: 200 })
    }),
  )
  if (narrow)
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  const state = {
    snapshot: { sessions, placements, workspaces, design_drafts, afk },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const router = createMemoryRouter(
    [
      {
        path: "*",
        element: (
          <>
            <input aria-label="field" />
            <JumpPalette active="Default" />
            <ShellContext.Provider value={{ workspace: "Default", closeSliding } as Shell}>
              <CommandPalette />
            </ShellContext.Provider>
            <NewItemHost />
            <FindTextWindow />
            <RenameProbe />
            <Where />
          </>
        ),
      },
    ],
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
}

const palette = () => screen.queryByRole("dialog", { name: "Commands" })
const jump = () => screen.queryByRole("dialog", { name: "Jump to" })
const names = () =>
  screen.queryAllByRole("option").map((o) => within(o).getAllByText(/./)[0].textContent)
const where = () => screen.getByTestId("where").textContent
const press = (init: KeyboardEventInit, target: Element | Window = window) =>
  fireEvent.keyDown(target, init)

test("Ctrl+P opens off a Mac, Cmd+P does nothing; the reverse on a Mac", () => {
  setup()
  press({ key: "p", metaKey: true })
  expect(palette()).toBeNull()
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeTruthy()
  cleanup()
  setup({ mac: true })
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeNull()
  press({ key: "p", metaKey: true })
  expect(palette()).toBeTruthy()
})

test("opens from a focused text box with the filter focused, and a second press closes", () => {
  setup()
  const field = screen.getByLabelText("field")
  field.focus()
  press({ key: "p", ctrlKey: true, bubbles: true }, field)
  expect(palette()).toBeTruthy()
  expect(document.activeElement).toBe(screen.getByRole("combobox"))
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeNull()
})

const NAV = [
  "New design",
  "New chat",
  "Next question",
  "Find text",
  "Go to Epics",
  "Go to Agents",
  "Go to Stats",
  "Go to Settings",
  "Toggle AFK",
  "Scratchpad",
]
const hintOf = (name: string) =>
  within(screen.getByRole("option", { name: new RegExp(`^${name}`) })).queryByText(/^[a-z]$/)
    ?.textContent

test("a Starred open chat lists Unstar in place of Star", () => {
  setup({
    path: "/agents/s2",
    sessions: [session("s1", "gamma"), session("s2", "gamma")],
    workspaces: [{ name: "Default" }, { name: "Work" }],
    placements: [{ session: "s2", kind: "chat", workspace: "Default", starred: true }],
  })
  press({ key: "p", ctrlKey: true })
  expect(names()).toContain("Unstar")
  expect(names()).not.toContain("Star")
})

test("a chat's page lists its registry actions above the commands, with chord hints, and Rename opens the popup", () => {
  setup({
    path: "/agents/s2",
    sessions: [session("s1", "gamma"), session("s2", "gamma")],
    workspaces: [{ name: "Default" }, { name: "Work" }],
  })
  press({ key: "p", ctrlKey: true })
  const list = names()
  expect(list).toEqual([
    "Rename",
    "Move to workspace",
    "Star",
    "Switch model",
    "Promote to Design",
    "Stop",
    "Copy ID",
    "Remove",
    ...NAV,
  ])
  expect([
    hintOf("Rename"),
    hintOf("Move to workspace"),
    hintOf("Star"),
    hintOf("Switch model"),
    hintOf("Promote to Design"),
    hintOf("Stop"),
    hintOf("Copy ID"),
    hintOf("Remove"),
  ]).toEqual(["r", "w", "s", "m", undefined, undefined, "y", "x"])
  const remove = screen.getByRole("option", { name: /^Remove/ })
  expect(within(remove).getByText("Remove").getAttribute("data-danger")).toBe("true")
  fireEvent.click(screen.getByRole("option", { name: /^Rename/ }))
  expect(screen.getByTestId("renaming").textContent).toBe("s2")
  act(() => closeRename())
})

test("a Remove row closes the palette and opens a modal confirm", async () => {
  setup({ path: "/agents/s2", sessions: [session("s1", "gamma"), session("s2", "gamma")] })
  press({ key: "p", ctrlKey: true })
  fireEvent.click(screen.getByRole("option", { name: /^Remove/ }))
  expect(palette()).toBeNull()
  expect(currentConfirm()?.surface.mode).toBe("modal")
  expect(currentConfirm()?.title).toBe("Remove s2")
  closeConfirm()
})

test.each([
  ["a Queue agent page", "/agents/s1", { queue: true }],
  ["a Fix agent page", "/agents/s1", { fix_of: "gx:e/1" }],
  ["a Ticket agent page", "/agents/s1", { ticket: "gx:e/1" }],
  ["the agents list", "/agents", {}],
  ["the epics page", "/epics", {}],
])("offers no Rename on %s", (_, path, over) => {
  setup({ path, sessions: [session("s1", "gamma", over)] })
  press({ key: "p", ctrlKey: true })
  expect(names()).not.toContain("Rename")
})

test.each([
  ["no live session", [], false],
  ["one live session", ["a"], true],
  // The page's Stop ends the session it shows, so two live sessions still offer it.
  ["two live sessions", ["a", "b"], true],
])("a Design page with %s offers Stop only while its session is live", async (_, ids, stop) => {
  const sessions = ids.map((id) =>
    session(id, "p", { design: true, ticket: "p:design/1", name: id }),
  )
  setup({ path: "/d/p:design", sessions, epics: [card("design", 1, { address: "p:design" })] })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(names()).toContain("Hold"))
  expect(names().includes("Stop")).toBe(stop)
})

test("an epic page lists Hold and Mark as merged, never Take off hold with them", async () => {
  setup({ path: "/e/p:blog", epics: [card("blog", 1, { address: "p:blog" })] })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(names()).toContain("Hold"))
  expect(names()).not.toContain("Take off hold")
  expect(names()).toContain("Mark as merged")
  expect(names().slice(-NAV.length)).toEqual(NAV)
})

test.each([
  ["p:one-offs/01", true],
  ["p:one-offs/02", false],
])("the %s ticket page lists Cancel run only as its last detail allows", (key, cancellable) => {
  writePageCache("ticket", { status: "error", cancellable }, key)
  setup({ path: `/t/${key}` })
  press({ key: "p", ctrlKey: true })
  expect(names()).toContain("Copy ID")
  expect(names().includes("Cancel run")).toBe(cancellable)
})

test.each([
  ["/e/p:blog", "epic"],
  ["/archive/p:blog", "archived-epic"],
])("%s lists View map from the page's last detail", async (path, cacheKey) => {
  writePageCache(cacheKey, { map: { address: "p:chart", archived: false } }, "p:blog")
  setup({ path })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(names()).toContain("View map"))
})

test("does nothing under a Modal", () => {
  setup()
  renderThemed(
    <Modal label="Over" onClose={() => {}}>
      body
    </Modal>,
  )
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeNull()
})

test("the New design row runs the action once and opens no dialog", async () => {
  setup()
  press({ key: "p", ctrlKey: true })
  fireEvent.click(screen.getByRole("option", { name: "New design" }))
  expect(startNewDesign).toHaveBeenCalledTimes(1)
  expect(palette()).toBeNull()
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("on a design draft page the list offers Rename, Move to workspace and Remove, no Start design", () => {
  setup({
    path: "/drafts/d1",
    workspaces: [{ name: "Default" }, { name: "Work" }],
    design_drafts: [
      { id: "d1", label: "far-draft", project: "p", workspace: "Default", member_key: "draft/d1" },
    ],
  })
  press({ key: "p", ctrlKey: true })
  expect(names()).toEqual(["Rename", "Move to workspace", "Star", "Remove", ...NAV])
})

test("never stacks with Cmd+K, in either order", async () => {
  setup()
  press({ key: "p", ctrlKey: true })
  press({ key: "k", ctrlKey: true })
  expect(palette()).toBeTruthy()
  expect(jump()).toBeNull()
  press({ key: "p", ctrlKey: true })
  press({ key: "k", ctrlKey: true })
  expect(await screen.findByRole("dialog", { name: "Jump to" })).toBeTruthy()
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeNull()
})

test("Escape and a click outside close without running anything", () => {
  setup()
  press({ key: "p", ctrlKey: true })
  press({ key: "Escape" })
  expect(palette()).toBeNull()
  press({ key: "p", ctrlKey: true })
  fireEvent.pointerDown(document.body)
  expect(palette()).toBeNull()
  expect(where()).toBe("/stats")
})

test("rows are in fixed order, hold no epic or session rows, and filter fuzzily", () => {
  setup()
  press({ key: "p", ctrlKey: true })
  expect(names()).toEqual([
    "New design",
    "New chat",
    "Next question",
    "Find text",
    "Go to Epics",
    "Go to Agents",
    "Go to Stats",
    "Go to Settings",
    "Toggle AFK",
    "Scratchpad",
  ])
  fireEvent.change(screen.getByRole("combobox"), { target: { value: "go ep" } })
  expect(names()[0]).toBe("Go to Epics")
  fireEvent.change(screen.getByRole("combobox"), { target: { value: "newdes" } })
  expect(names()[0]).toBe("New design")
  fireEvent.change(screen.getByRole("combobox"), { target: { value: "new chat" } })
  expect(names()[0]).toBe("New chat")
})

test.each(["note", "notes"])(
  "typing %s then Enter toggles the Scratchpad and closes the sliding sidebar",
  (filter) => {
    const closeSliding = vi.fn()
    setup({ closeSliding })
    for (const stored of ["1", "0"]) {
      press({ key: "p", ctrlKey: true })
      const box = screen.getByRole("combobox")
      fireEvent.change(box, { target: { value: filter } })
      expect(names()[0]).toBe("Scratchpad")
      fireEvent.keyDown(box, { key: "Enter" })
      expect(palette()).toBeNull()
      expect(sessionStorage.getItem("gx.scratchpad.open")).toBe(stored)
    }
    expect(closeSliding).toHaveBeenCalledTimes(2)
  },
)

const projectSelect = async () =>
  ((await screen.findByRole("combobox", { name: "Project" })) as HTMLSelectElement).value

test("typing ndes then Enter runs the New design action", () => {
  startNewDesign.mockClear()
  setup({ path: "/stats" })
  press({ key: "p", ctrlKey: true })
  const box = screen.getByRole("combobox")
  fireEvent.change(box, { target: { value: "ndes" } })
  fireEvent.keyDown(box, { key: "Enter" })
  expect(palette()).toBeNull()
  expect(startNewDesign).toHaveBeenCalledTimes(1)
})

test.each([
  ["nc", "/stats", "alpha"],
  ["nc", "/agents/s1", "gamma"],
])(
  "typing %s then Enter on %s opens the form on %s over the same page",
  async (filter, path, project) => {
    setup({ path })
    press({ key: "p", ctrlKey: true })
    const box = screen.getByRole("combobox")
    fireEvent.change(box, { target: { value: filter } })
    fireEvent.keyDown(box, { key: "Enter" })
    expect(palette()).toBeNull()
    await waitFor(async () => expect(await projectSelect()).toBe(project))
    expect(where()).toBe(path)
    closeNewItem()
    await waitFor(() => expect(screen.queryByRole("combobox", { name: "Project" })).toBeNull())
    expect(where()).toBe(path)
  },
)

test("Down and Enter run the chosen command", () => {
  setup()
  press({ key: "p", ctrlKey: true })
  const box = screen.getByRole("combobox")
  for (let i = 0; i < 5; i++) fireEvent.keyDown(box, { key: "ArrowDown" })
  fireEvent.keyDown(box, { key: "Enter" })
  expect(where()).toBe("/agents")
  expect(palette()).toBeNull()
})

test.each([
  ["Go to Epics", "/epics"],
  ["Go to Agents", "/agents"],
  ["Go to Stats", "/stats"],
  ["Go to Settings", "/settings"],
])("clicking %s navigates", (title, path) => {
  setup()
  press({ key: "p", ctrlKey: true })
  fireEvent.click(screen.getAllByRole("option").find((o) => o.textContent?.startsWith(title))!)
  expect(where()).toBe(path)
})

test.each([
  [true, "AFK is on", false],
  [false, "AFK is off", true],
])(
  "Toggle AFK with afk=%s says %s and posts on=%s once, then closes",
  async (afk, subtitle, on) => {
    setup({ afk })
    press({ key: "p", ctrlKey: true })
    const row = screen.getAllByRole("option").find((o) => o.textContent?.startsWith("Toggle AFK"))!
    expect(row.textContent).toContain(subtitle)
    fireEvent.click(row)
    expect(palette()).toBeNull()
    const posts = () => vi.mocked(fetch).mock.calls.filter(([u]) => String(u).includes("/v1/afk"))
    await waitFor(() => expect(posts()).toHaveLength(1))
    expect(JSON.parse(String(posts()[0][1]?.body))).toEqual({ on })
  },
)

const nextRow = () =>
  screen.getAllByRole("option").find((o) => o.textContent?.startsWith("Next question"))!

const waiting = [
  card("old", 1),
  card("new", 3, {
    actions: [{ kind: CardActionAnswer, link: "#/answer/new" }] as EpicListRow["actions"],
  }),
  card("mid", 2),
  card("far", 9, { workspace: "Work" }),
]

test("Next question: from a plain page Enter opens the newest card's Answer link", async () => {
  setup({ epics: waiting })
  await waitFor(() => expect(vi.mocked(fetch)).toHaveBeenCalled())
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(nextRow().textContent).toContain("new · 3 waiting"))
  const box = screen.getByRole("combobox")
  fireEvent.change(box, { target: { value: "needs you" } })
  expect(names()).toEqual(["Next question"])
  fireEvent.keyDown(box, { key: "Enter" })
  expect(where()).toBe("/answer/new")
  expect(palette()).toBeNull()
})

test("Next question: from a card's page it goes to the next one, a plain card to its page", async () => {
  setup({ epics: waiting, path: "/e/p:mid" })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(nextRow().textContent).toContain("old · 3 waiting"))
  fireEvent.click(nextRow())
  expect(where()).toBe("/e/p:old")
})

test.each([
  [
    "a One-off card",
    card("chore", 2, { card_kind: CardKindOneOff, address: "p:t1" }),
    "chore · 1 waiting",
  ],
  [
    "a Follow-ups card",
    card("", 2, { card_kind: CardKindFollowUps, name: "", waiting_since: undefined }),
    "p · 1 waiting",
  ],
])("Next question subtitle names %s", async (_n, row, subtitle) => {
  setup({ epics: [row], follow_ups: [{ project: "p", workspaces: ["Default"] }] })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(nextRow().textContent).toContain(subtitle))
})

test("Next question with nothing waiting stays in place and Enter leaves the route", async () => {
  setup({ epics: [card("away", 1, { workspace: "Work" })] })
  press({ key: "p", ctrlKey: true })
  await waitFor(() => expect(vi.mocked(fetch)).toHaveBeenCalled())
  expect(nextRow().textContent).toContain("Nothing needs you")
  const box = screen.getByRole("combobox")
  fireEvent.change(box, { target: { value: "next" } })
  fireEvent.keyDown(box, { key: "Enter" })
  expect(where()).toBe("/stats")
})

test("full screen at a phone width", () => {
  setup({ narrow: true })
  press({ key: "p", ctrlKey: true })
  expect(palette()).toBeTruthy()
  fireEvent.pointerDown(document.body)
  expect(palette()).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: /close/i }))
  expect(palette()).toBeNull()
})

test("the Find text row has no second line, opens the window, and closing returns focus", async () => {
  setup()
  const field = screen.getByLabelText("field")
  field.focus()
  press({ key: "p", ctrlKey: true, bubbles: true }, field)
  const row = screen.getByRole("option", { name: "Find text" })
  expect(row.textContent).toBe("Find text")
  fireEvent.click(row)
  expect(palette()).toBeNull()
  expect(screen.getByRole("dialog", { name: "Find text" })).toBeTruthy()
  press({ key: "Escape" })
  expect(screen.queryByRole("dialog", { name: "Find text" })).toBeNull()
  await waitFor(() => expect(document.activeElement).toBe(field))
})
