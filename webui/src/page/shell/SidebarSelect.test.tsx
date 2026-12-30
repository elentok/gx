import {
  act,
  cleanup,
  fireEvent,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { closeConfirm } from "../../actions/confirmRequest"
import { session } from "../../agents/agentsTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../../connection"
import {
  CardKindDesign,
  CardKindImplementation,
  SectionImplementing,
  ProgressDone,
  SectionFinished,
  SectionOnHold,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type SessionPlacement,
} from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { DeviceContext } from "../../useWide"
import type { SelectRow } from "../../select/selectModel"
import { AppShell } from "../../shell/AppShell"
import { useSelectApi } from "./SidebarSelect"

const toast = vi.hoisted(() => vi.fn())
vi.mock("../../ui/toaster", async (orig) => ({
  ...(await orig<typeof import("../../ui/toaster")>()),
  showToast: toast,
}))

afterEach(() => {
  closeConfirm()
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
  toast.mockClear()
})

const row = (address: string, over: Partial<EpicListRow>): EpicListRow =>
  ({
    address,
    project: "p",
    name: address,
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
  row("p:blog", { name: "Blog" }),
  row("p:shop", { name: "Shop", card_kind: CardKindDesign }),
  row("p:old", { name: "Old", section: SectionOnHold }),
  row("p:older", { name: "Older", section: SectionOnHold }),
]
const placements: SessionPlacement[] = [
  { session: "s1", kind: "epic", epic: "p:blog" },
  { session: "s2", kind: "other" },
  { session: "s3", kind: "chat", workspace: "Default" },
  { session: "s6", kind: "epic", epic: "p:blog" },
]
const sessions = () => [
  session("s1", "p", { name: "builder", fix_of: "p:blog/1" }),
  session("s2", "p", { name: "scratch", status: { state: "exited" } }),
  session("s3", "p", { name: "talk" }),
  session("s6", "p", { name: "queuer", queue: true, tier: "worker" }),
]

interface Call {
  url: string
  body: { targets?: ({ id: string } | string)[]; id?: string; name?: string }
}

function setup({
  drafts = [],
  chatDrafts = [],
  extraRows = [],
  nested = [],
  filled = false,
}: {
  drafts?: DesignDraftRow[]
  chatDrafts?: ChatDraftRow[]
  extraRows?: EpicListRow[]
  /** Names of extra agent sessions under the Blog epic, with no `queue` or `fix_of` mark. */
  nested?: string[]
  /** The drafts' read answers carry text, so a bulk Remove has to ask. */
  filled?: boolean
} = {}) {
  const calls: Call[] = []
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      // The shell reports the tab's visibility; these tests count only the writes.
      if (/\/sessions\/focus/.test(String(url))) return new Response("{}", { status: 200 })
      if (!/\/v1\/(workspaces|sessions|designs\/drafts|agents\/drafts)\//.test(String(url)))
        return new Response(JSON.stringify({ epics: [...rows, ...extraRows], follow_ups: [] }), {
          status: 200,
        })
      // A draft read: the text the page would show, empty unless `filled`.
      if (/\/read/.test(String(url)))
        return new Response(
          JSON.stringify({
            draft: {
              idea: filled ? "text" : "",
              brief: filled ? "text" : "",
              slug: "",
              images: [],
            },
          }),
          { status: 200 },
        )
      const body = JSON.parse(String(init?.body)) as Call["body"]
      calls.push({ url: String(url), body })
      const reply = body.targets
        ? {
            results: body.targets.map((t) => ({
              target: typeof t === "string" ? t : t.id,
              status: "done",
            })),
          }
        : { deleted: true }
      return new Response(JSON.stringify(reply), { status: 200 })
    }),
  )
  const listeners = new Set<() => void>()
  let state = {
    snapshot: {
      needs_you_total: 0,
      workspaces: [
        { name: "Default", default: true, members: 0 },
        { name: "Work", members: 0 },
      ],
      design_drafts: drafts,
      chat_drafts: chatDrafts,
      sessions: [...sessions(), ...nested.map((name) => session(name, "p", { name }))],
      placements: [
        ...placements,
        ...nested.map((id) => ({ session: id, kind: "epic", epic: "p:blog" })),
      ],
    },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: (cb: () => void) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  const router = createMemoryRouter(
    [{ element: <AppShell />, children: [{ path: "*", element: <div /> }] }],
    { initialEntries: ["/"] },
  )
  renderThemed(
    <DeviceContext.Provider value="desktop">
      <ConnectionContext.Provider value={conn}>
        <RouterProvider router={router} />
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  return {
    calls,
    removeSession(id: string) {
      state = {
        ...state,
        snapshot: {
          ...state.snapshot,
          sessions: state.snapshot!.sessions!.filter((s) => s.id !== id),
          placements: state.snapshot!.placements!.filter((p) => p.session !== id),
        },
      } as ConnectionState
      act(() =>
        listeners.forEach((l) => {
          l()
        }),
      )
    },
  }
}

const body = () => within(screen.getByTestId("sidebar-body"))
const box = (name: string) => body().getByRole("checkbox", { name }) as HTMLInputElement
const enterSelect = async () => {
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(screen.getByRole("button", { name: "Select" }))
}
const count = () => screen.getByTestId("select-count").textContent

test("Select shows a checkbox on every row with a menu, nested agents and Other rows included, and none on a Queue agent", async () => {
  setup()
  await enterSelect()
  expect(box("Select Blog")).toBeTruthy()
  expect(box("Select Shop")).toBeTruthy()
  expect(box("Select talk")).toBeTruthy()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  expect(box("Select builder")).toBeTruthy()
  expect(body().queryByRole("checkbox", { name: "Select queuer" })).toBeNull()
  fireEvent.click(body().getByRole("button", { name: /Other/ }))
  expect(box("Select scratch")).toBeTruthy()
})

test("Space on a Queue agent shows a toast and selects nothing", async () => {
  setup()
  await enterSelect()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  fireEvent.keyDown(body().getByRole("link", { name: /queuer/ }), { key: " " })
  expect(toast).toHaveBeenCalledTimes(1)
  expect(toast.mock.calls[0][0].title).toMatch(/queue/i)
  expect(count()).toBe("0 selected")
})

test("the bar replaces the footer and Done restores it and clears the selection", async () => {
  setup()
  expect(document.querySelector("[data-part='sidebar-footer']")).toBeTruthy()
  await enterSelect()
  expect(document.querySelector("[data-part='sidebar-footer']")).toBeNull()
  fireEvent.click(box("Select Blog"))
  expect(count()).toBe("1 selected")
  fireEvent.click(screen.getByRole("button", { name: "Done" }))
  expect(document.querySelector("[data-part='sidebar-footer']")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Select" }))
  expect(count()).toBe("0 selected")
})

test("a selected row is tinted, and the selection survives navigation", async () => {
  setup()
  await enterSelect()
  fireEvent.click(box("Select Blog"))
  const frame = () => body().getByRole("link", { name: /Blog/ }).parentElement!
  expect(frame().hasAttribute("data-selected")).toBe(true)
  fireEvent.click(body().getByRole("link", { name: /Shop/ }))
  await waitFor(() => expect(window.location.hash).toBe("#/d/p:shop"))
  expect(count()).toBe("1 selected")
  expect(frame().hasAttribute("data-selected")).toBe(true)
})

test("Select all skips a collapsed On hold section; Select none clears", async () => {
  setup()
  await enterSelect()
  fireEvent.click(screen.getByRole("button", { name: "Select all" }))
  expect(count()).toBe("3 selected")
  fireEvent.click(body().getByRole("button", { name: /On hold/ }))
  expect(box("Select Old").checked).toBe(false)
  fireEvent.click(screen.getByRole("button", { name: "Select all" }))
  expect(count()).toBe("5 selected")
  fireEvent.click(screen.getByRole("button", { name: "Select none" }))
  expect(count()).toBe("0 selected")
})

test("section checkboxes select a whole section and show a mixed state", async () => {
  setup()
  await enterSelect()
  fireEvent.click(body().getByRole("button", { name: /On hold/ }))
  const section = box("Select all in On hold (2)")
  fireEvent.click(box("Select Old"))
  expect(section.indeterminate).toBe(true)
  fireEvent.click(section)
  expect(box("Select Older").checked).toBe(true)
  expect(section.indeterminate).toBe(false)
  expect(section.checked).toBe(true)
  fireEvent.click(section)
  expect(count()).toBe("0 selected")
})

test("a collapsed section's checkbox selects its hidden rows and shows all", async () => {
  setup()
  await enterSelect()
  const section = box("Select all in On hold (2)")
  fireEvent.click(section)
  expect(count()).toBe("2 selected")
  expect(section.checked).toBe(true)
})

test("Escape with focus outside the sidebar leaves the sidebar mode alone", async () => {
  setup()
  await enterSelect()
  const outside = document.body.appendChild(document.createElement("button"))
  outside.focus()
  fireEvent.keyDown(outside, { key: "Escape" })
  expect(count()).toBe("0 selected")
  outside.remove()
})

test("Escape with focus on a sidebar control ends the mode", async () => {
  setup()
  await enterSelect()
  const control = screen.getByRole("button", { name: "Select all" })
  control.focus()
  fireEvent.keyDown(control, { key: "Escape" })
  expect(screen.queryByTestId("select-count")).toBeNull()
})

test("`s` with focus on a sidebar button that is not a row enters select mode", async () => {
  setup()
  await body().findByRole("link", { name: /Blog/ })
  const btn = document.querySelector<HTMLElement>("aside button:not([data-nav])")!
  btn.focus()
  fireEvent.keyDown(btn, { key: "s" })
  expect(screen.getByTestId("select-count")).toBeTruthy()
})

test("`.` on a focused row opens its menu, and the menu button is not a Tab stop", async () => {
  setup()
  const link = await body().findByRole("link", { name: /Blog/ })
  const btn = link.parentElement!.querySelector<HTMLElement>(`button[aria-label="More actions"]`)!
  expect(btn.tabIndex).toBe(-1)
  link.focus()
  fireEvent.keyDown(link, { key: "." })
  expect(await screen.findByRole("menu")).toBeTruthy()
})

test("Escape ends the mode", async () => {
  setup()
  await enterSelect()
  fireEvent.keyDown(document.body, { key: "Escape" })
  expect(screen.queryByTestId("select-count")).toBeNull()
  expect(screen.getByRole("button", { name: "Select" })).toBeTruthy()
})

test("a run whose rows leave the list after it ended still ends the mode", () => {
  const key = (k: string): SelectRow => ({ key: k, kind: "epic", visible: true, selectable: true })
  const { result, rerender } = renderHook(({ list }) => useSelectApi(list, new Map(), true), {
    initialProps: { list: [key("p:a")] },
  })
  act(() => result.current.enter())
  act(() => result.current.toggle("p:a"))
  // The call returns before the list learns the row moved, so afterRun still sees p:a.
  act(() => result.current.afterRun())
  expect(result.current.state.on).toBe(true)
  rerender({ list: [] })
  expect(result.current.state.on).toBe(false)
})

test("a row that leaves the list leaves the selection", async () => {
  const ctl = setup()
  await enterSelect()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  fireEvent.click(box("Select builder"))
  fireEvent.click(box("Select talk"))
  expect(count()).toBe("2 selected")
  ctl.removeSession("s1")
  await waitFor(() => expect(count()).toBe("1 selected"))
})

const draft: DesignDraftRow = {
  id: "d1",
  label: "Landing page",
  project: "p",
  slug: "",
  edited_at: "2026-05-01T10:00:00Z",
  workspace: "Default",
  member_key: "draft/d1",
}
const bar = () => within(document.querySelector("[data-part='select-bar']") as HTMLElement)

test("Move on a draft and a Design sends the draft's membership key with the Design's address", async () => {
  const ctl = setup({ drafts: [draft] })
  await enterSelect()
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(box("Select Shop"))
  fireEvent.click(bar().getByRole("button", { name: "Move 2" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Work" }))
  await waitFor(() => expect(ctl.calls).toHaveLength(1))
  expect(ctl.calls[0]!.url).toMatch(/\/v1\/workspaces\/move/)
  expect(ctl.calls[0]!.body).toEqual({ name: "Work", targets: ["draft/d1", "p:shop"] })
})

const chatDraft: ChatDraftRow = {
  id: "c1",
  label: "Quick question",
  project: "p",
  harness: "claude",
  edited_at: "2026-05-01T10:00:00Z",
  workspace: "Default",
  member_key: "chat-draft/c1",
}

test("bulk Remove on one empty draft deletes it with no confirm", async () => {
  const ctl = setup({ drafts: [draft] })
  await enterSelect()
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 1" }))
  await waitFor(() => expect(ctl.calls).toHaveLength(1))
  expect(screen.queryByRole("alertdialog")).toBeNull()
  expect(ctl.calls[0]!.url).toMatch(/drafts\/delete/)
  expect(ctl.calls[0]!.body).toEqual({ id: "d1" })
})

test("a non-empty draft brings the confirm back", async () => {
  const ctl = setup({ drafts: [draft], filled: true })
  await enterSelect()
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 1" }))
  const dialog = await screen.findByRole("alertdialog")
  expect(within(dialog).getByText("Landing page")).toBeTruthy()
  expect(ctl.calls).toHaveLength(0)
})

test("a chat and an agent together say only the chats can be restored", async () => {
  setup()
  await enterSelect()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  fireEvent.click(box("Select talk"))
  fireEvent.click(box("Select builder"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 2" }))
  const dialog = await screen.findByRole("alertdialog")
  expect(dialog.textContent).toContain(
    "You can restore the chats later from Closed chats. The agents are deleted.",
  )
})

test("a nested agent with no queue or fix mark says its agent is deleted too", async () => {
  setup({ nested: ["helper"] })
  await enterSelect()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  fireEvent.click(box("Select helper"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 1" }))
  const dialog = await screen.findByRole("alertdialog")
  expect(dialog.textContent).toContain("Their chats and agents are deleted.")
})

test("a chat and a draft share one confirmation, and Remove calls both removes once", async () => {
  const ctl = setup({ drafts: [draft] })
  await enterSelect()
  fireEvent.click(box("Select talk"))
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 2" }))
  const dialog = await screen.findByRole("alertdialog")
  expect(dialog.textContent).toContain("You can restore them later from Closed chats.")
  expect(dialog.textContent).toContain("A draft's prompt, images and files are deleted.")
  fireEvent.click(within(dialog).getByRole("button", { name: /^Remove 2/ }))
  await waitFor(() => expect(ctl.calls).toHaveLength(2))
  expect(ctl.calls.filter((c) => /sessions\/remove/.test(c.url))).toHaveLength(1)
  expect(ctl.calls.filter((c) => /drafts\/delete/.test(c.url))).toHaveLength(1)
})

test("a chat draft and a design draft are removed with one delete call each", async () => {
  const ctl = setup({ drafts: [draft], chatDrafts: [chatDraft] })
  await enterSelect()
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(box("Select Quick question"))
  fireEvent.click(bar().getByRole("button", { name: "Remove 2" }))
  await waitFor(() => expect(ctl.calls).toHaveLength(2))
  expect(ctl.calls.filter((c) => /\/v1\/agents\/drafts\/delete/.test(c.url))).toHaveLength(1)
  expect(ctl.calls.filter((c) => /\/v1\/designs\/drafts\/delete/.test(c.url))).toHaveLength(1)
  expect(ctl.calls.find((c) => /agents\/drafts\/delete/.test(c.url))!.body).toEqual({ id: "c1" })
})

test("Stop and Archive skip a draft and name it by its label", async () => {
  const finished = row("p:fin", {
    name: "Fin",
    card_kind: CardKindDesign,
    section: SectionFinished,
    progress_step: ProgressDone,
  })
  setup({ drafts: [draft], extraRows: [finished] })
  await enterSelect()
  fireEvent.click(box("Select Landing page"))
  fireEvent.click(box("Select talk"))
  expect(bar().getByRole("button", { name: "Stop 1 of 2" }).title).toBe(
    "Runs on talk\nLanding page: not an agent",
  )
  fireEvent.click(box("Select talk"))
  fireEvent.click(box("Select Fin"))
  expect(bar().getByRole("button", { name: "Archive 1 of 2" }).title).toBe(
    "Runs on Fin\nLanding page: can't be archived",
  )
})
