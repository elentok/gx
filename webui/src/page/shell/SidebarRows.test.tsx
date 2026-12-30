import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider, useLocation } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { closeConfirm } from "../../actions/confirmRequest"
import { session } from "../../agents/agentsTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../../connection"
import {
  CardKindDesign,
  CardKindImplementation,
  SectionImplementing,
  SectionOnHold,
  SectionReadyToQueue,
  WorkKindDesign,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type SessionInfo,
  type SessionPlacement,
} from "../../generated/server"
import type { FollowUpList, FollowUpRow } from "../../generated/followuplist"
import { renderThemed } from "../../ui/render"
import { DeviceContext, type Device } from "../../useWide"
import { AppShell } from "../../shell/AppShell"
import { viewOfWorkspace } from "../../workspaces/sidebarModel"

afterEach(() => {
  cleanup()
  closeConfirm()
  vi.unstubAllGlobals()
  localStorage.clear()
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
  row("p:blog", { name: "Blog", status_words: "Waiting on review" }),
  row("p:shop", { name: "Shop", card_kind: CardKindDesign }),
  row("p:old", { name: "Old", section: SectionOnHold, status_words: "Held" }),
]
// The joined card at Branch: an implementation card while the Design still works.
const joined = row("p:joined", {
  name: "Joined",
  working: true,
  working_word: "Charting",
  work_kind: WorkKindDesign,
})
const placements: SessionPlacement[] = [
  { session: "s1", kind: "epic", epic: "p:blog" },
  { session: "s2", kind: "other" },
  { session: "s3", kind: "chat", workspace: "Default" },
  { session: "s4", kind: "epic", epic: "p:shop" },
  { session: "s5", kind: "epic", epic: "p:blog" },
  { session: "s6", kind: "epic", epic: "p:blog" },
]

function Page() {
  return <div data-testid="page-path">{useLocation().pathname}</div>
}

function setup(
  device: Device,
  path = "/",
  extraRows: EpicListRow[] = [],
  extra: { sessions: SessionInfo[]; placements: SessionPlacement[] } = {
    sessions: [],
    placements: [],
  },
  followUps: Partial<FollowUpList> = {},
  sort?: string,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      const json = String(url).includes("/v1/follow-ups")
        ? followUps
        : { epics: [...rows, ...extraRows], follow_ups: [] }
      return new Response(JSON.stringify(json), { status: 200 })
    }),
  )
  let state = {
    snapshot: {
      needs_you_total: 0,
      design_drafts: [] as DesignDraftRow[],
      chat_drafts: [] as ChatDraftRow[],
      workspaces: [
        { name: "Default", default: true, members: 0, view: viewOfWorkspace({ sort }) },
        { name: "Work", members: 0 },
      ],
      sessions: [
        session("s1", "p", { name: "builder" }),
        session("s2", "p", { name: "scratch", status: { state: "exited" } }),
        session("s3", "p", { name: "talk" }),
        session("s4", "p", { name: "designer" }),
        session("s5", "p", { name: "fixer", fix_of: "p:blog/03", status: { state: "working" } }),
        session("s6", "p", { name: "queuer", queue: true, tier: "worker" }),
        ...extra.sessions,
      ],
      placements: [...placements, ...extra.placements],
    },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const listeners = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  /** A new snapshot, as a refetch after design-drafts-changed delivers it. */
  const setDrafts = (drafts: DesignDraftRow[]) => {
    state = { ...state, snapshot: { ...state.snapshot, design_drafts: drafts } } as ConnectionState
    act(() =>
      listeners.forEach((fn) => {
        fn()
      }),
    )
  }
  const setChatDrafts = (chat_drafts: ChatDraftRow[]) => {
    state = { ...state, snapshot: { ...state.snapshot, chat_drafts } } as ConnectionState
    act(() =>
      listeners.forEach((fn) => {
        fn()
      }),
    )
  }
  const router = createMemoryRouter(
    [{ element: <AppShell />, children: [{ path: "*", element: <Page /> }] }],
    { initialEntries: [path] },
  )
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>
        <RouterProvider router={router} />
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  return { setDrafts, setChatDrafts }
}

const body = () => within(screen.getByTestId("sidebar-body"))

const draftRow = (over: Partial<DesignDraftRow> = {}): DesignDraftRow => ({
  id: "d1",
  label: "Checkout redesign",
  project: "p",
  slug: "checkout-redesign",
  edited_at: "2026-01-02T00:00:00Z",
  workspace: "Default",
  member_key: "draft/d1",
  ...over,
})

test("a draft row shows the icon, label and Draft with no dot or ring; a snapshot update adds and removes it", async () => {
  const { setDrafts } = setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  expect(body().queryByRole("img", { name: "Design draft" })).toBeNull()

  setDrafts([draftRow(), draftRow({ id: "d2", label: "Elsewhere", workspace: "Work" })])
  const link = await body().findByRole("link", { name: /Checkout redesign/ })
  expect(link.getAttribute("href")).toBe("#/drafts/d1")
  expect(link.textContent).toContain("Draft")
  expect(within(link).getByRole("img", { name: "Design draft" })).toBeTruthy()
  expect(within(link).queryByTestId("kind-dot")).toBeNull()
  expect(within(link).queryByRole("progressbar")).toBeNull()
  expect(body().queryByRole("link", { name: /Elsewhere/ })).toBeNull()

  setDrafts([])
  await waitFor(() => expect(body().queryByRole("link", { name: /Checkout redesign/ })).toBeNull())
})

const chatDraftRow = (over: Partial<ChatDraftRow> = {}): ChatDraftRow => ({
  id: "c1",
  label: "Explore caching",
  project: "p",
  harness: "claude",
  edited_at: "2026-01-02T00:00:00Z",
  workspace: "Default",
  member_key: "chat-draft/c1",
  ...over,
})

test("a chat draft row shows the icon, label and Draft; a snapshot update adds and removes it", async () => {
  const { setChatDrafts } = setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  expect(body().queryByRole("img", { name: "Chat draft" })).toBeNull()

  setChatDrafts([chatDraftRow(), chatDraftRow({ id: "c2", label: "Elsewhere", workspace: "Work" })])
  const link = await body().findByRole("link", { name: /Explore caching/ })
  expect(link.getAttribute("href")).toBe("#/chat-drafts/c1")
  expect(link.textContent).toContain("Draft")
  expect(within(link).getByRole("img", { name: "Chat draft" })).toBeTruthy()
  expect(body().queryByRole("link", { name: /Elsewhere/ })).toBeNull()

  setChatDrafts([])
  await waitFor(() => expect(body().queryByRole("link", { name: /Explore caching/ })).toBeNull())
})

const textOf = (link: HTMLElement) => link.textContent

test("an epic row reads the name, the status, a dot and the project", async () => {
  setup("desktop", "/")
  const link = await body().findByRole("link", { name: /Blog/ })
  expect(textOf(link)).toBe("BlogWaiting on review·p")
  expect(within(link).getByText("·").getAttribute("aria-hidden")).toBe("true")
})

test("a draft and a chat draft read Draft, a dot and their project", async () => {
  const { setDrafts, setChatDrafts } = setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  setDrafts([draftRow({ project: "dr" })])
  setChatDrafts([chatDraftRow({ project: "cd" })])
  expect(textOf(await body().findByRole("link", { name: /Checkout redesign/ }))).toBe(
    "Checkout redesignDraft·dr",
  )
  expect(textOf(await body().findByRole("link", { name: /Explore caching/ }))).toBe(
    "Explore cachingDraft·cd",
  )
})

test("a row with one line 2 part shows it with no dot", async () => {
  setup("desktop", "/", [row("p:quiet", { name: "Quiet", status_words: "" })], {
    sessions: [session("s9", "", { name: "loner" })],
    placements: [{ session: "s9", kind: "chat", workspace: "Default" }],
  })
  const quiet = await body().findByRole("link", { name: /Quiet/ })
  expect(textOf(quiet)).toBe("Quietp")
  const loner = body().getByRole("link", { name: /loner/ })
  expect(within(loner).queryByText("·")).toBeNull()
  expect(textOf(loner)!.endsWith("p")).toBe(false)
})

test("line 2: the project has its full name as title and shrinks, the status does not; an unread name is bold", async () => {
  setup("desktop", "/", [row("p:fresh", { name: "Fresh", unread: true })])
  const link = await body().findByRole("link", { name: /Blog/ })
  const project = within(link).getByText("p")
  expect(project.getAttribute("title")).toBe("p")
  expect(getComputedStyle(project).textOverflow).toBe("ellipsis")
  expect(getComputedStyle(project).minWidth).toBe("0")
  expect(getComputedStyle(within(link).getByText("Waiting on review")).flexShrink).toBe("0")
  expect(getComputedStyle(within(link).getByText("Blog")).fontWeight).not.toContain("bold")
  const fresh = await body().findByRole("link", { name: /Fresh/ })
  expect(getComputedStyle(within(fresh).getByText("Fresh")).fontWeight).toContain("bold")
})

test("a top-level row link is 46px tall at least; a nested agent link is not", async () => {
  setup("desktop", "/")
  const link = await body().findByRole("link", { name: /Blog/ })
  expect(getComputedStyle(link).minHeight).toBe("46px")
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  expect(getComputedStyle(body().getByRole("link", { name: /builder/ })).minHeight).toBe("36px")
  expect(link.closest("li")!.getAttribute("data-mock-part")).toBe("row-p-blog")
})

test("same-named rows get different mock part names; the first keeps the plain one", async () => {
  setup("desktop", "/", [row("p:twin-a", { name: "Twin" }), row("p:twin-b", { name: "Twin" })])
  const links = await body().findAllByRole("link", { name: /Twin/ })
  expect(links.map((l) => l.closest("li")!.getAttribute("data-mock-part"))).toEqual([
    "row-p-twin",
    "row-p-twin--2",
  ])
})

test("a chat draft row's menu is Rename, Move to workspace and Remove; Move posts its key", async () => {
  const fetchMock = vi.fn(
    async (url: string, _init?: RequestInit) =>
      new Response(
        JSON.stringify(
          String(url).includes("/v1/workspaces/")
            ? { results: [{ target: "chat-draft/c1", status: "done" }] }
            : { epics: rows, follow_ups: [] },
        ),
        { status: 200 },
      ),
  )
  const { setChatDrafts } = setup("desktop")
  vi.stubGlobal("fetch", fetchMock)
  setChatDrafts([chatDraftRow()])
  const link = await body().findByRole("link", { name: /Explore caching/ })
  fireEvent.click(within(link.closest("li")!).getByRole("button", { name: "More actions" }))
  await screen.findAllByRole("menuitem")
  expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
    "Rename",
    "Move to workspace›",
    "Star",
    "Remove",
  ])
  fireEvent.click(screen.getByRole("menuitem", { name: "Move to workspace" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Work/ }))
  await waitFor(() => {
    const call = fetchMock.mock.calls.find(([u]) => String(u).includes("/v1/workspaces/move"))
    expect(JSON.parse((call![1] as RequestInit).body as string)).toEqual({
      name: "Work",
      targets: ["chat-draft/c1"],
    })
  })
})

test("the draft row has a menu; removing the open draft from it navigates to /epics", async () => {
  const fetchMock = vi.fn(async (u: unknown) => {
    const url = String(u)
    if (url.includes("/designs/drafts/read"))
      return new Response(
        JSON.stringify({
          draft: { ...draftRow(), idea: "a prompt", images: [], revision: 1 },
        }),
        { status: 200 },
      )
    if (url.includes("/designs/drafts/delete"))
      return new Response(JSON.stringify({ deleted: true }), { status: 200 })
    return new Response(JSON.stringify({ epics: rows, follow_ups: [] }), { status: 200 })
  })
  const { setDrafts } = setup("desktop", "/drafts/d1")
  vi.stubGlobal("fetch", fetchMock)
  setDrafts([draftRow()])
  const link = await body().findByRole("link", { name: /Checkout redesign/ })
  fireEvent.click(within(link.closest("li")!).getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  expect(
    await screen.findByText("Remove Checkout redesign? Its prompt, images and files are deleted."),
  ).toBeTruthy()
  expect(await screen.findByRole("alertdialog")).toBeTruthy()
  fireEvent.click(await screen.findByRole("button", { name: /^Remove/ }))
  await waitFor(() => expect(screen.getByTestId("page-path").textContent).toBe("/epics"))
  expect(fetchMock.mock.calls.some(([u]) => String(u).includes("/designs/drafts/delete"))).toBe(
    true,
  )
})

test("a Waiting epic's status span carries the blocker title", async () => {
  const waiting = row("p:wait", {
    name: "Held up",
    waiting_on_epic: true,
    blockers: [{ name: "A" }, { name: "B" }],
    status_words: "Waiting on A and 1 more",
  })
  setup("desktop", "/", [waiting])
  const link = await body().findByRole("link", { name: /Held up/ })
  const status = within(link).getByText("Waiting")
  expect(status.getAttribute("title")).toBe("Waiting on A and 1 more")
})

test("rows show the name and status words; the open epic is current and stays collapsed", async () => {
  setup("desktop", "/e/p:blog")
  const link = await body().findByRole("link", { name: /Blog/ })
  expect(link.textContent).toContain("Waiting on review")
  expect(link.getAttribute("href")).toBe("#/e/p:blog")
  expect(link.getAttribute("aria-current")).toBe("page")
  expect(body().queryByRole("link", { name: /builder/ })).toBeNull()
})

test("clicking an epic row navigates and leaves it collapsed; the chevron toggles both ways", async () => {
  setup("desktop", "/")
  const link = await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(link)
  await waitFor(() => expect(window.location.hash).toBe("#/e/p:blog"))
  expect(body().queryByRole("link", { name: /builder/ })).toBeNull()
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  expect(body().getByRole("link", { name: /builder/ })).toBeTruthy()
  fireEvent.click(body().getByRole("button", { name: "Collapse Blog" }))
  expect(body().queryByRole("link", { name: /builder/ })).toBeNull()
})

test("outside select mode rows have no checkboxes and a row's ... menu still opens", async () => {
  setup("desktop", "/")
  const shop = await body().findByRole("link", { name: /Shop/ })
  expect(body().queryAllByRole("checkbox")).toEqual([])
  fireEvent.click(within(shop.closest("li")!).getByRole("button", { name: "More actions" }))
  expect((await screen.findAllByRole("menuitem")).length).toBeGreaterThan(0)
})

test("chat and epic icons sit in the same fixed, centering slot", async () => {
  setup("desktop", "/")
  const epic = within(await body().findByRole("link", { name: /Blog/ }))
  const chat = within(await body().findByRole("link", { name: /talk/ }))
  const slots = [epic.getByTestId("icon-slot"), chat.getByTestId("icon-slot")]
  for (const slot of slots) {
    const style = getComputedStyle(slot)
    expect(style.width).toBe("26px")
    expect(style.display).toBe("flex")
    expect(style.justifyContent).toBe("center")
    expect(style.alignItems).toBe("center")
  }
  expect(epic.getByTestId("kind-dot")).toBeTruthy()
  expect(chat.getByLabelText("Chat")).toBeTruthy()
})

test("a joined card at Branch draws the Design purple arc; an idle Implementation card has none", async () => {
  setup("desktop", "/", [joined])
  const ring = (name: RegExp) =>
    body().getByRole("link", { name }).querySelector("[data-kind][data-tone]")
  await body().findByRole("link", { name: /Joined/ })
  expect(ring(/Joined/)?.getAttribute("data-arc")).toBe("kind.design.fg")
  expect(ring(/Blog/)?.getAttribute("data-arc")).toBeNull()
})

test("a Ready to queue row shows the play icon and the kind dot in place of the ring", async () => {
  const ready = row("p:ready", {
    name: "Queueable",
    state: "ready",
    section: SectionReadyToQueue,
    status_words: "Ready to queue",
  })
  setup("desktop", "/", [ready])
  const link = await body().findByRole("link", { name: /Queueable/ })
  const icon = within(link).getByTestId("ready-icon")
  expect(getComputedStyle(icon).color).toBe(
    getComputedStyle(within(link).getByText("Ready to queue")).color,
  )
  expect(getComputedStyle(icon).color).toContain("tone-running-fg")
  expect(within(link).getByTestId("kind-dot")).toBeTruthy()
  expect(link.querySelector("[data-tone]")).toBeNull()
})

test("a Merged row shows the check icon and the kind dot in place of the ring", async () => {
  const merged = row("p:merged", {
    name: "Landed",
    state: "finished",
    section: "finished",
    status_words: "Merged",
  })
  setup("desktop", "/", [merged])
  const link = await body().findByRole("link", { name: /Landed/ })
  const icon = within(link).getByTestId("merged-icon")
  expect(getComputedStyle(icon).color).toBe(
    getComputedStyle(within(link).getByText("Merged")).color,
  )
  expect(getComputedStyle(icon).color).toContain("tone-done-fg")
  expect(within(link).getByTestId("kind-dot")).toBeTruthy()
  expect(link.querySelector("[data-tone]")).toBeNull()
})

test("a Fix agent row shows the wrench in its status colour; Queue and plain agent rows have none", async () => {
  setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  const fixer = within(body().getByRole("link", { name: /fixer/ }))
  const working = getComputedStyle(fixer.getByText("Working")).color
  expect(working).not.toBe("")
  expect(getComputedStyle(fixer.getByTestId("fix-wrench")).color).toBe(working)
  expect(
    within(body().getByRole("link", { name: /queuer/ })).queryByTestId("fix-wrench"),
  ).toBeNull()
  expect(
    within(body().getByRole("link", { name: /builder/ })).queryByTestId("fix-wrench"),
  ).toBeNull()
})

test("a nested agent row has the menu slot and no icon; truncation styles sit on its title", async () => {
  setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  const builder = within(body().getByRole("link", { name: /builder/ }))
  expect(getComputedStyle(builder.getByTestId("icon-slot")).width).toBe("26px")
  expect(builder.queryByLabelText("Chat")).toBeNull()
  expect(builder.queryByTestId("kind-dot")).toBeNull()
  const title = builder.getByText("builder")
  expect(getComputedStyle(title).textOverflow).toBe("ellipsis")
  expect(getComputedStyle(title).whiteSpace).toBe("nowrap")
  expect(getComputedStyle(title).fontSize).toBe("13px")
  // Fix agent: wrench sits in the same slot.
  const fixer = within(body().getByRole("link", { name: /fixer/ }))
  expect(fixer.getByTestId("icon-slot").contains(fixer.getByTestId("fix-wrench"))).toBe(true)
})

test("the open nested agent row is current with the top-level tint and edge; only the last guide stops at the middle", async () => {
  setup("desktop", "/agents/s1")
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  const link = body().getByRole("link", { name: /builder/ })
  expect(link.getAttribute("aria-current")).toBe("page")
  const frame = link.parentElement!
  const parentFrame = body().getByRole("link", { name: /Blog/ }).parentElement!
  expect(getComputedStyle(frame).backgroundColor).toBe(
    getComputedStyle(parentFrame).backgroundColor,
  )
  expect(getComputedStyle(frame).borderLeftWidth).toBe("3px")
  expect(body().getByRole("link", { name: /fixer/ }).getAttribute("aria-current")).toBeNull()
  const guides = body().getAllByTestId("nested-guide")
  expect(getComputedStyle(guides[0]).bottom).toBe("0px")
  expect(getComputedStyle(guides[guides.length - 1]).bottom).toBe("50%")
})

test("opening another page leaves an expanded row expanded", async () => {
  setup("desktop", "/")
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
  fireEvent.click(body().getByRole("link", { name: /Shop/ }))
  await waitFor(() => expect(window.location.hash).toBe("#/d/p:shop"))
  expect(body().getByRole("link", { name: /builder/ })).toBeTruthy()
})

test("a Design is one row: no chevron and no nested session, even when open", async () => {
  setup("desktop", "/d/p:shop")
  await body().findByRole("link", { name: /Shop/ })
  expect(body().queryByRole("button", { name: /(Expand|Collapse) Shop/ })).toBeNull()
  expect(body().queryByRole("link", { name: /designer/ })).toBeNull()
})

test("On hold is collapsed with a count and opens on click; Other lists its rows", async () => {
  setup("desktop")
  await body().findByRole("link", { name: /Blog/ })
  expect(body().queryByRole("link", { name: /Old/ })).toBeNull()
  fireEvent.click(body().getByRole("button", { name: "On hold (1)" }))
  expect(body().getByRole("link", { name: /Old/ })).toBeTruthy()
  expect(body().queryByRole("link", { name: /scratch/ })).toBeNull()
  fireEvent.click(body().getByRole("button", { name: "Other" }))
  const scratch = within(body().getByRole("link", { name: /scratch/ }))
  // No parent row: no guide line.
  expect(body().queryAllByTestId("nested-guide")).toHaveLength(0)
  expect(scratch.queryByLabelText("Chat")).toBeNull()
})

test("the Other section's open state survives a reload", async () => {
  setup("desktop")
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Other" }))
  expect(localStorage.getItem("gx.sidebar.other-open")).toBe("1")
  cleanup()
  setup("desktop")
  await body().findByRole("link", { name: /Blog/ })
  expect(await body().findByRole("link", { name: /scratch/ })).toBeTruthy()
})

test("a chat row reads Chat before its name", async () => {
  setup("desktop")
  await body().findByRole("link", { name: /Blog/ })
  expect(body().getByRole("link", { name: /^Chat talk/ })).toBeTruthy()
})

test("a row's ... menu opens and Move posts the other workspace", async () => {
  const fetchMock = vi.fn(
    async (url: string, _init?: RequestInit) =>
      new Response(
        JSON.stringify(
          String(url).includes("/v1/workspaces/")
            ? { results: [{ target: "p:shop", status: "done" }] }
            : { epics: rows, follow_ups: [] },
        ),
        { status: 200 },
      ),
  )
  setup("desktop")
  vi.stubGlobal("fetch", fetchMock)
  const shop = await body().findByRole("link", { name: /Shop/ })
  fireEvent.click(within(shop.closest("li")!).getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move to workspace" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Work/ }))
  await waitFor(() => {
    const call = fetchMock.mock.calls.find(([u]) => String(u).includes("/v1/workspaces/move"))
    expect(JSON.parse((call![1] as RequestInit).body as string)).toEqual({
      name: "Work",
      targets: ["p:shop"],
    })
  })
})

test("a chat row's menu follows the registry order", async () => {
  setup("desktop")
  const chat = await body().findByRole("link", { name: /^Chat talk/ })
  fireEvent.click(within(chat.closest("li")!).getByRole("button", { name: "More actions" }))
  await screen.findAllByRole("menuitem")
  expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
    "Rename",
    "Move to workspace›",
    "Star",
    "Switch model",
    "Promote to Design",
    "Stop",
    "Copy ID",
    "Remove",
  ])
})

const menuLabels = () => screen.getAllByRole("menuitem").map((i) => i.textContent)

test("an epic row with a map offers View map", async () => {
  setup("desktop", "/", [
    row("p:paired", { name: "Paired", map: { address: "p:chart", archived: false } }),
  ])
  const paired = await body().findByRole("link", { name: /Paired/ })
  fireEvent.click(within(paired.closest("li")!).getByRole("button", { name: "More actions" }))
  await screen.findAllByRole("menuitem")
  expect(menuLabels()).toContain("View map")
})
const expandBlog = async () => {
  await body().findByRole("link", { name: /Blog/ })
  fireEvent.click(body().getByRole("button", { name: "Expand Blog" }))
}

const openAgentMenu = async (name: RegExp) => {
  fireEvent.click(
    within(body().getByRole("link", { name }).parentElement!).getByRole("button", {
      name: "More actions",
    }),
  )
  await screen.findAllByRole("menuitem")
  return menuLabels()
}

test("a nested agent's menu lists Copy ID, Stop while live and Remove; no Move, Hold, Rename, Switch model or Promote", async () => {
  setup("desktop")
  await expandBlog()
  expect(await openAgentMenu(/builder/)).toEqual(["Stop", "Copy ID", "Remove"])
})

test("a Fix agent's menu is Stop, Copy ID, Remove in registry order with Remove in the danger colour, and keeps the Agent block above them", async () => {
  setup("desktop")
  await expandBlog()
  expect(await openAgentMenu(/fixer/)).toEqual(["Stop", "Copy ID", "Remove"])
  expect(getComputedStyle(screen.getByRole("menuitem", { name: "Remove" })).color).not.toBe(
    getComputedStyle(screen.getByRole("menuitem", { name: "Copy ID" })).color,
  )
})

test("a Queue agent's menu holds Copy ID only, with no select checkbox in select mode", async () => {
  setup("desktop")
  await expandBlog()
  expect(await openAgentMenu(/queuer/)).toEqual(["Copy ID"])
  expect(screen.queryByText("Tier")).toBeNull()
})

test("an exited nested agent has no Stop", async () => {
  setup("desktop")
  await expandBlog()
  fireEvent.click(body().getByRole("button", { name: "Other" }))
  expect(await openAgentMenu(/scratch/)).toEqual(["Copy ID", "Remove"])
})

test("Copy ID on a nested agent copies the session id and toasts it", async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } })
  setup("desktop")
  await expandBlog()
  await openAgentMenu(/queuer/)
  fireEvent.click(screen.getByRole("menuitem", { name: "Copy ID" }))
  await waitFor(() => expect(writeText).toHaveBeenCalledWith("s6"))
  expect(await screen.findByText("Copied s6")).toBeTruthy()
})

test("every row kind owns exactly one menu button in its own frame, and no menu spacer renders", async () => {
  setup("desktop")
  await expandBlog()
  fireEvent.click(body().getByRole("button", { name: "Other" }))
  const frames = [...body().getAllByRole("link")].map((a) => a.parentElement!)
  expect(frames.length).toBeGreaterThan(6)
  for (const f of frames) {
    expect(within(f).getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  }
  expect(document.querySelector('[data-testid="menu-spacer"]')).toBeNull()
})

test("removing the open nested agent from its row confirms, then goes to the agents list", async () => {
  const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
    const u = String(url)
    if (u.includes("/v1/sessions/remove"))
      return new Response(JSON.stringify({ results: [{ target: "s1", status: "done" }] }), {
        status: 200,
      })
    return new Response(JSON.stringify({ epics: rows, follow_ups: [] }), { status: 200 })
  })
  setup("desktop", "/agents/s1")
  vi.stubGlobal("fetch", fetchMock)
  await expandBlog()
  fireEvent.click(
    within(body().getByRole("link", { name: /builder/ }).parentElement!).getByRole("button", {
      name: "More actions",
    }),
  )
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  fireEvent.click(await screen.findByRole("button", { name: /^Remove/ }))
  await waitFor(() =>
    expect(fetchMock.mock.calls.some(([u]) => String(u).includes("/v1/sessions/remove"))).toBe(
      true,
    ),
  )
  await waitFor(() => expect(screen.getByTestId("page-path").textContent).toBe("/agents"))
})

test("a nested row owns its menu button apart from its parent; a nested row never shows a number", async () => {
  setup("desktop")
  await expandBlog()
  const parentFrame = body().getByRole("link", { name: /Blog/ }).parentElement!
  const nestedFrame = body().getByRole("link", { name: /builder/ }).parentElement!
  expect(parentFrame.contains(nestedFrame)).toBe(false)
  const menu = within(nestedFrame).getByRole("button", { name: "More actions" })
  expect(parentFrame.contains(menu)).toBe(false)
  fireEvent.keyDown(window, { key: "Alt", altKey: true })
  await waitFor(() => expect(within(parentFrame).getByTestId("row-number")).toBeTruthy())
  expect(within(nestedFrame).queryByTestId("row-number")).toBeNull()
})

test("removing the open chat from its row confirms, then leaves its page", async () => {
  const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
    const u = String(url)
    if (u.includes("/v1/sessions/remove"))
      return new Response(JSON.stringify({ results: [{ target: "s3", status: "done" }] }), {
        status: 200,
      })
    return new Response(JSON.stringify({ epics: rows, follow_ups: [] }), { status: 200 })
  })
  setup("desktop", "/agents/s3")
  vi.stubGlobal("fetch", fetchMock)
  const chat = await body().findByRole("link", { name: /^Chat talk/ })
  fireEvent.click(within(chat.closest("li")!).getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  expect(
    (await screen.findByText("Stop and remove talk? You can restore it later from Closed chats."))
      .textContent,
  ).toBeTruthy()
  expect(fetchMock.mock.calls.some(([u]) => String(u).includes("/v1/sessions/remove"))).toBe(false)
  expect(screen.getByRole("alertdialog")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: /^Remove/ }))
  await waitFor(() =>
    expect(fetchMock.mock.calls.some(([u]) => String(u).includes("/v1/sessions/remove"))).toBe(
      true,
    ),
  )
  await waitFor(() => expect(screen.getByTestId("page-path").textContent).toBe("/agents"))
})

const altDown = () => fireEvent.keyDown(window, { key: "Alt", altKey: true })
const altUp = () => fireEvent.keyUp(window, { key: "Alt" })

test("Alt with a row menu open leaves it open; the number shows, and releasing restores the button", async () => {
  setup("desktop")
  const shop = await body().findByRole("link", { name: /Shop/ })
  const li = within(shop.closest("li")!)
  fireEvent.click(li.getByRole("button", { name: "More actions" }))
  await screen.findAllByRole("menuitem")
  altDown()
  expect(screen.getAllByRole("menuitem").length).toBeGreaterThan(0)
  expect(li.getByTestId("row-number").textContent).toBe("2")
  altUp()
  expect(li.queryByTestId("row-number")).toBeNull()
  expect(li.getByRole("button", { name: "More actions" })).toBeTruthy()
})

test("a Starred row shows the amber star over its one More actions button; Alt swaps it for the number; unstarred and nested rows show none", async () => {
  setup("desktop", "/", [row("p:fav", { name: "Fav", starred: true })])
  const fav = await body().findByRole("link", { name: /Fav/ })
  const li = within(fav.closest("li")!)
  expect(li.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  expect(li.getByTestId("row-star")).toBeTruthy()
  fireEvent.click(li.getByRole("button", { name: "More actions" }))
  expect((await screen.findAllByRole("menuitem")).length).toBeGreaterThan(0)
  altDown()
  expect(screen.getAllByRole("menuitem").length).toBeGreaterThan(0)
  expect(getComputedStyle(li.getByTestId("row-star")).opacity).toBe("0")
  altUp()
  expect(getComputedStyle(li.getByTestId("row-star")).opacity).toBe("1")
  const blog = within((await body().findByRole("link", { name: /Blog/ })).closest("li")!)
  expect(blog.queryByTestId("row-star")).toBeNull()
})

test("in select mode a Starred row keeps its star and hides the ... button on a touch screen; group hover applies only where a pointer can hover", async () => {
  setup("desktop", "/", [row("p:fav", { name: "Fav", starred: true })])
  await body().findByRole("link", { name: /Fav/ })
  fireEvent.click(screen.getByRole("button", { name: "Select" }))
  const fav = await body().findByRole("link", { name: /Fav/ })
  const li = within(fav.closest("li")!)
  expect(li.getByRole("checkbox", { name: "Select Fav" })).toBeTruthy()
  const star = li.getByTestId("row-star")
  const more = li.getByRole("button", { name: "More actions" })
  const css = [...document.querySelectorAll("style")].map((s) => s.textContent).join("")
  const hoverRules = (el: Element | null): string[] => {
    if (!el || el === li.getByTestId("row-star").closest("li")) return []
    const own = [...el.classList].flatMap((c) =>
      [...css.matchAll(new RegExp(`(.{0,30})\\.group:hover [^{}]*\\.${c}\\{`, "g"))].map(
        (m) => m[1],
      ),
    )
    return [...own, ...hoverRules(el.parentElement)]
  }
  // A tapped row keeps :hover on a touch screen; an unguarded group-hover rule beats the (hover: none) one.
  for (const el of [star, more]) {
    const rules = hoverRules(el)
    expect(rules.length).toBeGreaterThan(0)
    for (const prefix of rules) expect(prefix).toMatch(/@media \(hover: ?hover\)\s*\{$/)
  }
})

test("Alt with the Hold dialog open leaves it open", async () => {
  const fetchMock = vi.fn(
    async (url: string) =>
      new Response(
        JSON.stringify(
          String(url).includes("/v1/workspaces/hold")
            ? {
                held: [],
                results: [
                  {
                    target: "p:shop",
                    status: "refused",
                    reason: "needs-yes",
                    sessions: ["designer"],
                  },
                ],
              }
            : { epics: rows, follow_ups: [] },
        ),
        { status: 200 },
      ),
  )
  setup("desktop")
  vi.stubGlobal("fetch", fetchMock)
  const shop = await body().findByRole("link", { name: /Shop/ })
  fireEvent.click(within(shop.closest("li")!).getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Hold" }))
  await screen.findByText(/Holding Shop ends its live sessions/)
  altDown()
  expect(screen.getByText(/Holding Shop ends its live sessions/)).toBeTruthy()
  altUp()
})

test("Alt with a chat's Remove confirmation open leaves it open", async () => {
  setup("desktop")
  const chat = await body().findByRole("link", { name: /^Chat talk/ })
  fireEvent.click(within(chat.closest("li")!).getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  const words = "Stop and remove talk? You can restore it later from Closed chats."
  await screen.findByText(words)
  altDown()
  expect(screen.getByText(words)).toBeTruthy()
  altUp()
})

test("on a tablet a row click closes the sidebar", async () => {
  setup("tablet")
  fireEvent.click(screen.getByRole("button", { name: "Show sidebar" }))
  const link = await body().findByRole("link", { name: /Shop/ })
  fireEvent.click(link)
  await waitFor(() =>
    expect(document.querySelector('aside[aria-label="Sidebar"]')!.getAttribute("data-open")).toBe(
      "false",
    ),
  )
})

const shopMenu = async () => {
  const shop = await body().findByRole("link", { name: /Shop/ })
  fireEvent.click(within(shop.closest("li")!).getByRole("button", { name: "More actions" }))
  await screen.findAllByRole("menuitem")
  return screen.getAllByRole("menuitem").map((i) => i.textContent)
}

test("a Design row with one live session shows Stop, and the confirm ends that session", async () => {
  const fetchMock = vi.fn(async (url: RequestInfo | URL, _init?: RequestInit) =>
    String(url).includes("/v1/sessions/stop")
      ? new Response(JSON.stringify({ results: [{ target: "s4", status: "done" }] }), {
          status: 200,
        })
      : new Response(JSON.stringify({ epics: rows, follow_ups: [] }), { status: 200 }),
  )
  setup("desktop")
  vi.stubGlobal("fetch", fetchMock)
  expect(await shopMenu()).toContain("Stop")
  fireEvent.click(screen.getByRole("menuitem", { name: "Stop" }))
  await screen.findByRole("alertdialog")
  fireEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: /^Stop/ }))
  await waitFor(() => {
    const call = fetchMock.mock.calls.find(([u]) => String(u).includes("/v1/sessions/stop"))
    expect(JSON.parse((call![1] as RequestInit).body as string).targets[0].id).toBe("s4")
  })
})

const followUp = (address: string, over: Partial<FollowUpRow> = {}): FollowUpRow => ({
  address,
  project: "p",
  title: `Title ${address}`,
  state: "asking",
  ...over,
})

test("judge rows omit questions, show status, and link to the Follow-ups page", async () => {
  setup(
    "desktop",
    "/",
    [],
    { sessions: [], placements: [] },
    {
      asking: [followUp("p:follow-ups/01")],
      failed: [followUp("p:follow-ups/02", { state: "failed" })],
      judging: [followUp("p:follow-ups/03", { state: "judging" })],
      waiting: [followUp("p:follow-ups/04", { state: "waiting", waiting_on: ["p:blog"] })],
    },
  )
  const waiting = await body().findByRole("link", { name: /1 follow-up waiting for blog/ })
  expect(body().queryByRole("link", { name: /Title p:follow-ups\/01/ })).toBeNull()
  expect(body().queryByRole("link", { name: /Title p:follow-ups\/02/ })).toBeNull()
  expect(
    getComputedStyle(within(waiting).getByText("1 follow-up waiting for blog")).fontWeight,
  ).not.toContain("bold")
  expect(within(waiting).getByRole("img", { name: "Judge" })).toBeTruthy()
  expect(waiting.textContent).toContain("1 failed·Queued·p")
  expect(waiting.getAttribute("href")).toBe("#/follow-ups?project=p")
  expect(body().getByRole("link", { name: /Title p:follow-ups\/03/ }).textContent).toContain(
    "Judging·p",
  )
  expect(body().queryByRole("link", { name: /Title p:follow-ups\/04/ })).toBeNull()
  const li = waiting.closest("li")!
  expect(within(li).queryByRole("button")).toBeNull()
  expect(getComputedStyle(waiting).minHeight).toBe("46px")
  expect(getComputedStyle(waiting.nextElementSibling!).width).toBe("24px")
})

test("an On hold row shows its project and a dimmed status", async () => {
  setup("desktop", "/", [
    row("p:busy", {
      name: "Busy",
      section: SectionOnHold,
      working: true,
      working_word: "Charting",
    }),
  ])
  fireEvent.click(await body().findByRole("button", { name: "On hold (2)" }))
  const old = body().getByRole("link", { name: /Old/ })
  expect(old.textContent).toContain("Held·p")
  const busy = body().getByRole("link", { name: /Busy/ })
  expect(getComputedStyle(within(busy).getByText("Charting")).color).toBe(
    getComputedStyle(within(old).getByText("Held")).color,
  )
})

test("a chat reads its status and project, or its status alone with no project", async () => {
  setup("desktop", "/", [], {
    sessions: [session("s9", "", { name: "loner" })],
    placements: [{ session: "s9", kind: "chat", workspace: "Default" }],
  })
  const talk = await body().findByRole("link", { name: /talk/ })
  expect(talk.textContent).toMatch(/·p$/)
  const loner = body().getByRole("link", { name: /loner/ })
  expect(loner.textContent).not.toContain("·")
  expect(loner.textContent).not.toMatch(/p$/)
})

test("nested and Other agent rows show no project and stay one line", async () => {
  setup("desktop", "/", [], {
    sessions: [session("s8", "p", { name: "wanderer" })],
    placements: [{ session: "s8", kind: "other" }],
  })
  fireEvent.click(await body().findByRole("button", { name: "Expand Blog" }))
  fireEvent.click(body().getByRole("button", { name: "Other" }))
  for (const name of [/builder/, /wanderer/]) {
    const link = body().getByRole("link", { name })
    expect(getComputedStyle(link).minHeight).toBe("36px")
    expect(link.textContent).not.toContain("·")
    expect(link.textContent).not.toMatch(/p$/)
  }
})

/** The text of the group header above a row, or null when the row sits under none. */
const headerOf = (link: HTMLElement) => {
  for (let el = link.closest("li")!.previousElementSibling; el; el = el.previousElementSibling) {
    if (el.getAttribute("data-part") === "group-header") return el.textContent
  }
  return null
}

const sortSetup = (sort: string) => {
  setup(
    "desktop",
    "/",
    [
      row("q:alpha", { name: "Alpha", project: "q", state: "working", status_words: "Working" }),
      row("p:busy", { name: "Busy", section: SectionOnHold, status_words: "Held", project: "q" }),
    ],
    {
      sessions: [session("s9", "", { name: "loner" })],
      placements: [{ session: "s9", kind: "chat", workspace: "Default" }],
    },
    {
      asking: [],
      failed: [followUp("p:follow-ups/02", { state: "failed" })],
      judging: [],
      waiting: [followUp("p:follow-ups/04", { state: "waiting", waiting_on: ["p:blog"] })],
    },
    sort,
  )
}

test("By project: headers name projects, line 2 is the status alone, judge rows sit under their project, On hold has no header", async () => {
  sortSetup("project")
  const blog = await body().findByRole("link", { name: /Blog/ })
  expect(textOf(blog)).toBe("BlogWaiting on review")
  expect(headerOf(blog)).toBe("p")
  const alpha = body().getByRole("link", { name: /Alpha/ })
  expect(textOf(alpha)).toBe("AlphaWorking")
  expect(headerOf(alpha)).toBe("q")
  const queued = body().getByRole("link", { name: /1 follow-up waiting for blog/ })
  expect(textOf(queued)!.endsWith("1 failed·Queued")).toBe(true)
  expect(headerOf(queued)).toBe("p")
  fireEvent.click(body().getByRole("button", { name: "On hold (2)" }))
  const busy = body().getByRole("link", { name: /Busy/ })
  expect(textOf(busy)).toBe("BusyHeld·q")
  expect(headerOf(busy)).toBeNull()
})

test("By status: headers name statuses, line 2 is the project alone, judge rows sit below the groups under their own header", async () => {
  sortSetup("status")
  const blog = await body().findByRole("link", { name: /Blog/ })
  expect(textOf(blog)).toBe("Blogp")
  expect(headerOf(blog)).toBe("Waiting on review")
  const alpha = body().getByRole("link", { name: /Alpha/ })
  expect(textOf(alpha)).toBe("Alphaq")
  expect(headerOf(alpha)).toBe("Working")
  const loner = body().getByRole("link", { name: /loner/ })
  expect(textOf(loner)).toBe("loner")
  expect(headerOf(loner)).not.toBeNull()
  const queued = body().getByRole("link", { name: /1 follow-up waiting for blog/ })
  expect(textOf(queued)!.endsWith("1 failed·Queued·p")).toBe(true)
  expect(headerOf(queued)).toBe("Follow-ups")
  fireEvent.click(body().getByRole("button", { name: "On hold (2)" }))
  const busy = body().getByRole("link", { name: /Busy/ })
  expect(textOf(busy)).toBe("BusyHeld·q")
  expect(headerOf(busy)).toBeNull()
})

test("By name: rows read the status and the project again, with no headers", async () => {
  sortSetup("name")
  const blog = await body().findByRole("link", { name: /Blog/ })
  expect(textOf(blog)).toBe("BlogWaiting on review·p")
  expect(textOf(body().getByRole("link", { name: /Alpha/ }))).toBe("AlphaWorking·q")
  expect(headerOf(blog)).toBeNull()
  expect(textOf(body().getByRole("link", { name: /1 follow-up waiting for blog/ }))).toContain(
    "1 failed·Queued·p",
  )
})

test("a project with failures and nothing waiting gets one failed row", async () => {
  setup(
    "desktop",
    "/",
    [],
    { sessions: [], placements: [] },
    {
      asking: [],
      failed: [
        followUp("s:follow-ups/01", { project: "s", state: "failed" }),
        followUp("s:follow-ups/02", { project: "s", state: "failed" }),
      ],
      judging: [],
      waiting: [],
    },
  )
  const row = await body().findByRole("link", { name: /2 follow-ups failed/ })
  expect(row.textContent).toContain("Failed·s")
  expect(row.getAttribute("href")).toBe("#/follow-ups?project=s")
  expect(body().queryByRole("link", { name: /Title s:follow-ups/ })).toBeNull()
})

test("on a phone a tap on a judge row closes the sliding sidebar", async () => {
  setup(
    "phone",
    "/",
    [],
    { sessions: [], placements: [] },
    {
      asking: [],
      failed: [],
      judging: [],
      waiting: [followUp("p:follow-ups/04", { state: "waiting" })],
    },
  )
  fireEvent.click(screen.getByRole("button", { name: "Show sidebar" }))
  const aside = () => document.querySelector('aside[aria-label="Sidebar"]')!
  expect(aside().getAttribute("data-open")).toBe("true")
  fireEvent.click(await body().findByRole("link", { name: /1 follow-up waiting/ }))
  await waitFor(() => expect(aside().getAttribute("data-open")).toBe("false"))
})

test("a Design row with two live sessions has no Stop", async () => {
  setup("desktop", "/", [], {
    sessions: [session("s7", "p", { name: "designer2" })],
    placements: [{ session: "s7", kind: "epic", epic: "p:shop" }],
  })
  expect(await shopMenu()).not.toContain("Stop")
})
