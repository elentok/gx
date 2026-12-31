import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider, useLocation } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import {
  CardKindDesign,
  CardKindImplementation,
  SectionFinished,
  SectionImplementing,
  SectionNeedsYou,
  SectionOnHold,
  SectionReadyToDesign,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type SessionInfo,
  type SessionPlacement,
  type Workspace,
} from "../generated/server"
import { closeConfirm, currentConfirm } from "../actions/confirmRequest"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
import { buildPalette, JumpPalette } from "./JumpPalette"
import { FindTextWindow } from "../findtext/FindTextWindow"
import { CoarsePointerContext } from "../useWide"

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const row = (name: string, over: Partial<EpicListRow>): EpicListRow =>
  ({
    address: `p:${name}`,
    project: "p",
    name,
    kind: "loop",
    state: "idle",
    done: 1,
    total: 4,
    queued: false,
    queueable: false,
    workspace: "Default",
    card_kind: CardKindImplementation,
    section: SectionImplementing,
    status_words: "Idle",
    ...over,
  }) as EpicListRow

const rows = [
  row("blog", {}),
  row("shop", { card_kind: CardKindDesign }),
  row("away", { workspace: "Work" }),
  row("away-waiting", { workspace: "Work", section: SectionNeedsYou, state_pill: "Question" }),
  row("frozen", { section: SectionOnHold }),
  row("frozen-away", { workspace: "Work", section: SectionOnHold }),
  row("unstarted", { card_kind: CardKindDesign, section: SectionReadyToDesign }),
  row("shipped", { section: SectionFinished }),
]
const placements: SessionPlacement[] = [
  { session: "chat1", kind: "chat", workspace: "Default" },
  { session: "chat2", kind: "chat", workspace: "Work" },
  { session: "a1", kind: "epic", epic: "p:blog" },
  { session: "a2", kind: "other" },
  { session: "a3", kind: "other" },
]
const sessions = [
  session("chat1", "p", { name: "my-chat" }),
  session("chat2", "p", { name: "far-chat" }),
  session("a1", "p", { name: "builder" }),
  session("a2", "p", { name: "waiting-oneoff", actionable: { reason: "asks" } }),
  session("a3", "p", { name: "quiet-oneoff" }),
]

const draft = (id: string, label: string, workspace: string, project = "p"): DesignDraftRow => ({
  id,
  label,
  project,
  slug: "",
  edited_at: "2026-01-01T00:00:00Z",
  workspace,
  member_key: `draft/${id}`,
})
const drafts = [
  draft("d1", "Kitchen sketch", "Default", "homes"),
  draft("d2", "Far sketch", "Work"),
]

function Where() {
  return <div data-testid="where">{useLocation().pathname}</div>
}

const chatDrafts = [
  { ...draft("c1", "Chat sketch", "Default", "homes"), harness: "claude" },
  { ...draft("c2", "Far chat sketch", "Work"), harness: "claude" },
].map((d) => ({ ...d, member_key: `chat-draft/${d.id}` }))

function setup({
  path = "/agents",
  narrow = false,
  coarse = undefined as boolean | undefined,
  extraSessions = [] as SessionInfo[],
  withChatDrafts = false,
  extraRows = [] as EpicListRow[],
} = {}) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async (url: string) =>
        new Response(
          JSON.stringify(
            String(url).includes("/v1/workspaces/")
              ? { results: [{ target: "x", status: "done" }], held: [] }
              : { epics: [...rows, ...extraRows], follow_ups: [] },
          ),
          { status: 200 },
        ),
    ),
  )
  if (narrow)
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  const state = {
    snapshot: {
      sessions: [...sessions, ...extraSessions],
      placements,
      design_drafts: drafts,
      chat_drafts: withChatDrafts ? chatDrafts : [],
      workspaces: [
        { name: "Default", default: true, members: 3 },
        { name: "Work", members: 2 },
      ],
    },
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
          <CoarsePointerContext.Provider value={coarse}>
            <input aria-label="field" />
            <JumpPalette active="Default" />
            <FindTextWindow />
            <Where />
          </CoarsePointerContext.Provider>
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

const open = async () => {
  await waitFor(() => expect(fetch).toHaveBeenCalled())
  fireEvent.keyDown(window, { key: "k", ctrlKey: true })
  return screen.findByRole("dialog", { name: "Jump to" })
}
const names = () =>
  screen.queryAllByRole("option").map((o) => within(o).getAllByText(/./)[0].textContent)
const option = (name: string) =>
  screen.getAllByRole("option").find((o) => o.textContent?.startsWith(name))!
const type = (value: string) =>
  fireEvent.change(screen.getByRole("combobox"), { target: { value } })

test("Ctrl+K and ⌘K toggle the menu on any page, Escape closes it", async () => {
  setup({ path: "/epics" })
  await open()
  fireEvent.keyDown(window, { key: "Escape" })
  expect(screen.queryByRole("dialog")).toBeNull()
  fireEvent.keyDown(window, { key: "k", metaKey: true })
  expect(await screen.findByRole("dialog")).toBeTruthy()
  fireEvent.keyDown(window, { key: "k", metaKey: true })
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("Starred is the first section: active workspace first, old section order, each row once", () => {
  const starredRows = [
    row("s-epic", { starred: true }),
    row("s-design", { card_kind: CardKindDesign, starred: true }),
    row("s-held", { section: SectionOnHold, starred: true }),
    row("s-away", { workspace: "Work", starred: true }),
    row("s-finished", { workspace: "Work", section: SectionFinished, starred: true }),
  ]
  const sections = buildPalette({
    rows: [...rows, ...starredRows],
    sessions,
    placements: placements.map((p) => (p.session === "chat2" ? { ...p, starred: true } : p)),
    drafts: [{ ...drafts[0], starred: true }, drafts[1]],
    chatDrafts: chatDrafts.map((d) => ({ ...d, starred: d.id === "c1" })) as ChatDraftRow[],
    workspaces: [
      { name: "Work", members: 2 },
      { name: "Default", members: 3 },
    ] as Workspace[],
    workspace: "Default",
    current: "",
  })
  expect(sections[0].key).toBe("starred")
  expect(sections[0].hiddenUntilSearch).toBeFalsy()
  expect(sections[0].rows.map((r) => r.key)).toEqual([
    "p:s-design",
    "draft/d1",
    "chat-draft/c1",
    "p:s-epic",
    "p:s-held",
    "p:s-away",
    "chat2",
    "p:s-finished",
  ])
  expect(sections[0].rows.find((r) => r.key === "p:s-away")?.subtitle).toContain("Work")
  const all = sections.flatMap((s) => s.rows.map((r) => r.key))
  expect(new Set(all).size).toBe(all.length)
  expect(sections.find((s) => s.key === "on-hold")?.rows.map((r) => r.key)).not.toContain(
    "p:s-held",
  )
})

test("with nothing Starred there is no Starred section", () => {
  const sections = buildPalette({ rows, sessions, placements, workspace: "Default", current: "" })
  expect(sections.map((s) => s.key)).not.toContain("starred")
})

test("Starred rows show with an empty filter, the filter hides them, and the star opens the menu", async () => {
  setup({ extraRows: [row("pinned", { starred: true })] })
  await open()
  await waitFor(() => expect(names()[0]).toBe("pinned"))
  expect(screen.getAllByRole("group")[0].getAttribute("aria-label")).toBe("Starred")
  expect(within(option("pinned")).getByTestId("row-star")).toBeTruthy()
  fireEvent.click(within(option("pinned")).getByRole("button", { name: "More actions" }))
  expect(await screen.findByRole("menuitem", { name: /Unstar/ })).toBeTruthy()
  expect(screen.getByTestId("where").textContent).toBe("/agents")
  fireEvent.keyDown(window, { key: "Escape" })
  if (!screen.queryByRole("dialog", { name: "Jump to" })) await open()
  type("blog")
  expect(screen.queryByRole("group", { name: "Starred" })).toBeNull()
  expect(names()).not.toContain("pinned")
})

test("Ctrl+K opens from inside a text field", async () => {
  setup()
  await waitFor(() => expect(fetch).toHaveBeenCalled())
  const field = screen.getByLabelText("field")
  field.focus()
  fireEvent.keyDown(field, { key: "k", ctrlKey: true, bubbles: true })
  expect(await screen.findByRole("dialog", { name: "Jump to" })).toBeTruthy()
})

test("Ctrl+K does nothing under a Modal, and Escape closes only the Modal", async () => {
  setup()
  await waitFor(() => expect(fetch).toHaveBeenCalled())
  const onClose = vi.fn()
  const modal = renderThemed(
    <Modal label="Over" onClose={onClose}>
      body
    </Modal>,
  )
  fireEvent.keyDown(window, { key: "k", ctrlKey: true })
  expect(screen.queryByRole("dialog", { name: "Jump to" })).toBeNull()
  modal.unmount()
  await open()
  renderThemed(
    <Modal label="Over" onClose={onClose}>
      body
    </Modal>,
  )
  fireEvent.keyDown(window, { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(screen.getByRole("dialog", { name: "Jump to" })).toBeTruthy()
})

test("the empty menu is the active workspace, then Needs you elsewhere", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual([
    "Designs",
    "Design drafts",
    "Epics",
    "Chats",
    "Needs you elsewhere",
  ])
  expect(names()).toEqual([
    "shop",
    "Kitchen sketch",
    "blog",
    "my-chat",
    "away-waiting",
    "waiting-oneoff",
  ])
  expect(within(option("away-waiting")).getByText("p · Work")).toBeTruthy()
  expect(within(option("waiting-oneoff")).getByText("Needs you")).toBeTruthy()
})

test("a draft of another workspace shows only after a search, under Other workspaces", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  expect(names()).not.toContain("Far sketch")
  type("far sk")
  expect(names()).toEqual(["Far sketch"])
  expect(within(option("Far sketch")).getByText("p · Work")).toBeTruthy()
  expect(screen.getByRole("group").getAttribute("aria-label")).toBe("Other workspaces")
})

test("a draft row shows the label, Draft and a menu with Rename, Move and Remove", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  expect(within(option("Kitchen sketch")).getByText("Draft")).toBeTruthy()
  fireEvent.click(menuOf("Kitchen sketch")!)
  const items = await screen.findAllByRole("menuitem")
  expect(items).toHaveLength(4)
  for (const name of ["Rename", "Move to workspace", "Star", "Remove"])
    expect(screen.getByRole("menuitem", { name: new RegExp(`^${name}`) })).toBeTruthy()
})

test("Enter and a click open the draft's page, a click on its menu does not", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  fireEvent.click(menuOf("Kitchen sketch")!)
  await screen.findAllByRole("menuitem")
  expect(screen.getByTestId("where").textContent).toBe("/agents")
  fireEvent.keyDown(document.body, { key: "Escape" })
  cleanup()
  setup()
  await open()
  type("kitchen")
  fireEvent.keyDown(screen.getByRole("combobox"), { key: "Enter" })
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/drafts/d1"))
  cleanup()
  setup()
  await open()
  type("kitchen")
  fireEvent.click(option("Kitchen sketch"))
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/drafts/d1"))
})

test("searching by the label or the project name finds the draft", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  type("kitchen")
  expect(names()).toEqual(["Kitchen sketch"])
  type("homes")
  expect(names()).toEqual(["Kitchen sketch"])
})

test("an epic and a Design of this workspace read their project on line 2, status words on the right", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  for (const name of ["blog", "shop"]) expect(within(option(name)).getByText("p")).toBeTruthy()
  expect(within(option("blog")).getByText("Idle")).toBeTruthy()
})

test("an agent without an epic reads the project alone, a chat with no project reads only its title", async () => {
  setup({ extraSessions: [session("chat3", "", { name: "loose-chat" })] })
  placements.push({ session: "chat3", kind: "chat", workspace: "Default" })
  try {
    await open()
    await waitFor(() => expect(names()).toContain("loose-chat"))
    expect(within(option("loose-chat")).queryByText("p")).toBeNull()
    expect(within(option("my-chat")).getByText("p")).toBeTruthy()
    type("quiet")
    expect(within(option("quiet-oneoff")).getByText("p")).toBeTruthy()
  } finally {
    placements.pop()
  }
})

test("typing an epic's project name finds the epic", async () => {
  setup({ extraRows: [row("kitchen-epic", { project: "homes", address: "homes:kitchen-epic" })] })
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  type("homes")
  expect(names()).toContain("kitchen-epic")
})

test("holds no commands", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  type("go to")
  expect(names().filter((n) => n?.startsWith("Go to"))).toEqual([])
})

test("typing finds held, Ready to design, Finished items, agents and other workspaces", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  type("frozen")
  expect(names()).toEqual(["frozen", "frozen-away"])
  expect(within(option("frozen")).getByText("p")).toBeTruthy()
  expect(within(option("frozen")).queryByText("On hold")).toBeNull()
  type("unstart")
  expect(names()).toEqual(["unstarted"])
  type("shipped")
  expect(names()).toEqual(["shipped"])
  type("builder")
  expect(names()).toEqual(["builder"])
  expect(within(option("builder")).getByText("p · blog")).toBeTruthy()
  type("away")
  expect(names()).toEqual(["away-waiting", "away", "frozen-away"])
  expect(within(option("away")).getByText("p · Work")).toBeTruthy()
  type("far-chat")
  expect(names()).toEqual(["far-chat"])
  type("quiet")
  expect(names()).toEqual(["quiet-oneoff"])
})

test("a fuzzy query that is not a substring finds an epic", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  type("bg")
  expect(names()[0]).toBe("blog")
})

test("a Waiting epic's trailing status reads Waiting", async () => {
  setup({
    extraRows: [row("held-up", { waiting_on_epic: true, blockers: [{ name: "A" }] })],
  })
  await open()
  await waitFor(() => expect(names()).toContain("held-up"))
  expect(within(option("held-up")).getByText("Waiting")).toBeTruthy()
})

test("Enter opens the cursor row", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  fireEvent.keyDown(screen.getByRole("combobox"), { key: "Enter" })
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/d/p:shop"))
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("a click outside closes the popover, and a phone gets a Close button instead", async () => {
  setup()
  await open()
  fireEvent.pointerDown(document.body)
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("a press inside a menu portal outside the popover does not close it", async () => {
  setup()
  await open()
  const menu = document.body.appendChild(document.createElement("div"))
  menu.setAttribute("role", "menu")
  fireEvent.pointerDown(menu)
  expect(screen.getByRole("dialog", { name: "Jump to" })).toBeTruthy()
  menu.remove()
})

test("on a phone the menu is a full screen with a Close button", async () => {
  setup({ narrow: true })
  await open()
  fireEvent.pointerDown(document.body)
  expect(screen.getByRole("dialog")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  expect(screen.queryByRole("dialog")).toBeNull()
})

const menuOf = (name: string) =>
  within(option(name)).queryByRole("button", { name: "More actions" })
const posts = () => vi.mocked(fetch).mock.calls.filter(([, init]) => init?.method === "POST")

test("Design, epic and chat rows have a row menu; agent and One-off rows do not", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  expect(menuOf("shop")).toBeTruthy()
  expect(menuOf("blog")).toBeTruthy()
  expect(menuOf("my-chat")).toBeTruthy()
  expect(menuOf("waiting-oneoff")).toBeNull()
  type("builder")
  expect(menuOf("builder")).toBeNull()
  type("quiet")
  expect(menuOf("quiet-oneoff")).toBeNull()
})

test("Move from a row posts and does not open the row", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  fireEvent.click(menuOf("blog")!)
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move to workspace" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Work/ }))
  await waitFor(() => expect(posts()).toHaveLength(1))
  expect(String(posts()[0][0])).toContain("/v1/workspaces/move")
  expect(JSON.parse(String(posts()[0][1]?.body))).toEqual({ name: "Work", targets: ["p:blog"] })
  expect(screen.getByTestId("where").textContent).toBe("/agents")
})

test("Hold from a row posts, and a held row offers Take off hold", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  fireEvent.click(menuOf("blog")!)
  fireEvent.click(await screen.findByRole("menuitem", { name: "Hold" }))
  await waitFor(() => expect(posts()).toHaveLength(1))
  expect(String(posts()[0][0])).toContain("/v1/workspaces/hold")
  type("frozen")
  fireEvent.click(menuOf("frozen")!)
  expect(await screen.findByRole("menuitem", { name: "Take off hold" })).toBeTruthy()
})

const menuLabels = async (name: string) => {
  fireEvent.click(menuOf(name)!)
  return (await screen.findAllByRole("menuitem")).map((i) => i.textContent?.replace("›", "") ?? "")
}

test("a chat row's menu offers Move, Switch model, Promote, Stop, Copy ID and Remove", async () => {
  setup()
  await open()
  await waitFor(() => expect(names()).toContain("my-chat"))
  const labels = await menuLabels("my-chat")
  expect(labels).toEqual([
    "Rename",
    "Move to workspace",
    "Star",
    "Switch model",
    "Promote to Design",
    "Stop",
    "Copy ID",
    "Remove",
  ])
})

test.each([
  [1, true],
  [2, false],
])("a Design row with %i live sessions offers Stop: %s", async (n, stop) => {
  const live = Array.from({ length: n }, (_, i) =>
    session(`ds${i}`, "p", { design: true, ticket: "p:shop/1", name: `ds${i}` }),
  )
  setup({ extraSessions: live })
  await open()
  await waitFor(() => expect(names()).toContain("shop"))
  const labels = await menuLabels("shop")
  expect(labels.includes("Stop")).toBe(stop)
})

test("chat drafts show in the active workspace and under Other workspaces, found by label or project", async () => {
  setup({ withChatDrafts: true })
  await open()
  await waitFor(() => expect(names()).toContain("blog"))
  expect(names()).toContain("Chat sketch")
  expect(names()).not.toContain("Far chat sketch")
  expect(within(option("Chat sketch")).getByText("Draft")).toBeTruthy()
  type("far chat")
  expect(names()).toEqual(["Far chat sketch"])
  expect(within(option("Far chat sketch")).getByText("p · Work")).toBeTruthy()
  type("homes")
  expect(names()).toContain("Chat sketch")
  const labels = await menuLabels("Chat sketch")
  expect(labels).toEqual(["Rename", "Move to workspace", "Star", "Remove"])
})

test.each([
  ["a chat row", "my-chat", {}],
  ["a chat draft row", "Chat sketch", { withChatDrafts: true }],
  ["a design draft row", "Kitchen sketch", {}],
])("Remove on %s closes the palette and opens a modal confirm", async (_, name, opts) => {
  setup(opts)
  await open()
  await waitFor(() => expect(names()).toContain(name))
  fireEvent.click(menuOf(name)!)
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Remove/ }))
  await waitFor(() => expect(currentConfirm()?.title).toBe(`Remove ${name}`))
  expect(currentConfirm()?.surface.mode).toBe("modal")
  expect(screen.queryByRole("dialog", { name: "Jump to" })).toBeNull()
  closeConfirm()
})

const findEntry = () => screen.queryByRole("button", { name: "Find text inside items" })

test.each([
  ["a phone", { narrow: true }],
  ["a wide touch screen", { coarse: true }],
])("on %s the Find text button closes the menu and opens an empty window", async (_, opts) => {
  setup(opts)
  await open()
  type("blog")
  fireEvent.click(findEntry()!)
  expect(screen.queryByRole("dialog", { name: "Jump to" })).toBeNull()
  const box = screen.getByRole<HTMLInputElement>("combobox", { name: "Find text" })
  expect(box.value).toBe("")
})

test("a wide mouse screen has no Find text button", async () => {
  setup()
  await open()
  expect(findEntry()).toBeNull()
})

test.each([
  ["a phone", { narrow: true }, ["INPUT", "Close", "Find text inside items"]],
  ["a wide touch screen", { coarse: true }, ["INPUT", "Find text inside items"]],
])("on %s Tab reaches the Find text button in order", async (_, opts, order) => {
  setup(opts)
  const menu = await open()
  // jsdom has no Tab movement, so this reads the order of the first focusable elements.
  const focusable = [...menu.querySelectorAll("input, button")].slice(0, order.length)
  expect(focusable.map((el) => el.textContent || el.tagName)).toEqual(order)
})
