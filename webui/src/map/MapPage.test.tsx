import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { EpicDetail, EpicListRow, SessionImageResult, SessionInfo } from "../generated/server"
import { archiveRoutes } from "../archive/archiveRoutes"
import { epicRoutes } from "../epic/epicRoutes"
import { epicsRoutes } from "../epics/epicsRoutes"
import type { RouteFetchers } from "../routes"
import { shellRoutes } from "../shell/shellRoutes"
import { mapRoutes } from "./mapRoutes"
import { renderThemed } from "../ui/render"

const { archive, unarchive } = vi.hoisted(() => ({ archive: vi.fn(), unarchive: vi.fn() }))
// The stub sits at the POST that Archive and Unarchive make.
vi.mock("../design/open", async (orig) => ({
  ...(await orig<object>()),
  postTargetsTo: (path: string, body: { targets: string[]; dry_run?: boolean }) =>
    path === "/v1/epics/archive" ? archive(body) : unarchive(body.targets),
}))

afterEach(() => {
  cleanup()
  window.location.hash = ""
  archive.mockReset()
  unarchive.mockReset()
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

const prompt =
  "Show a map.\n\nImages:\n/data/tickets/demo/m/images/1.png\n/data/tickets/demo/m/images/2.png\n"
const links =
  "- [Pick](demo:m/01)\n- [Keep](issues/02-keep.md)\n- [Guide](https://example.com/guide)"

const map = (over: Partial<EpicDetail> = {}): EpicDetail => ({
  address: "demo:m",
  kind: "map",
  summary: "",
  done: 0,
  total: 1,
  agent_time: 0,
  cost_total: 0,
  stats: {},
  rows: [{ address: "demo:m/01", title: "row title", rendered_status: "done" }],
  queueable: false,
  queued: false,
  sections: [
    { heading: "Initial prompt", markdown: prompt },
    { heading: "Destination", markdown: "A **Map page**." },
    { heading: "Decisions so far", markdown: links },
  ],
  map: { address: "demo:m", archived: false },
  ...over,
})

type Answer = EpicDetail | "not-found" | "pending"

const session = (name: string): SessionInfo => ({
  id: `s-${name}`,
  name: `chat ${name}`,
  project: "demo",
  dir: "/x",
  harness: "claude",
  ticket: "demo:m/01",
  design: true,
  tier: "strongest",
  status: { state: "idle" },
  status_changed_at: "2026-01-01T00:00:00Z",
  run_started_at: "2026-01-01T00:00:00Z",
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
})

function render(
  path: string,
  answers: { live?: Answer; archived?: Answer },
  sessions: SessionInfo[] = [],
  epics: EpicListRow[] = [],
  // A file, which has a size, is no thumbnail.
  images: SessionImageResult[] = [{ id: "1.png" }, { id: "2.png" }],
) {
  let state = {
    snapshot: { sessions, pending: [] },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  type Listener = (address: string, type: string) => void
  const listeners = new Set<Listener>()
  const watchers = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (w: () => void) => {
      watchers.add(w)
      return () => watchers.delete(w)
    },
    onEvent: (l: Listener) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    refresh: () => {},
  } as unknown as Connection
  const fetcher = (side: "live" | "archived") => async () => {
    const a = answers[side] ?? "not-found"
    if (a === "pending") return new Promise<never>(() => {})
    return a === "not-found" ? { kind: "not-found" as const } : { kind: "ok" as const, detail: a }
  }
  const mapImages = vi.fn<NonNullable<RouteFetchers["mapImages"]>>(async () => ({
    kind: "ok",
    detail: images,
  }))
  const router = createMemoryRouter(
    shellRoutes(
      {
        epicList: async () => ({ epics, follow_ups: [] }),
        epic: fetcher("live"),
        archivedEpic: fetcher("archived"),
        mapImages,
      },
      mapRoutes,
      archiveRoutes,
      epicRoutes,
      epicsRoutes,
    ),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  const publish = (address: string) =>
    act(() => {
      for (const l of listeners) l(address, "epic-changed")
    })
  const setSessions = (next: SessionInfo[]) =>
    act(() => {
      state = { ...state, snapshot: { sessions: next, pending: [] } } as unknown as ConnectionState
      for (const w of watchers) w()
    })
  return { router, mapImages, publish, setSessions }
}

const openMenu = async () =>
  fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
const items = async () => (await screen.findAllByRole("menuitem")).map((i) => i.textContent ?? "")
const openButton = (name: string) => screen.queryByRole("button", { name })
// The rule a row sets on its buttons. jsdom ranks it against the button's own rule by insertion
// order, not specificity, so the computed style depends on which tests ran before.
const rowStyle = (b: Element) =>
  Array.from(document.styleSheets)
    .flatMap((s) => Array.from(s.cssRules))
    .filter((r): r is CSSStyleRule => "selectorText" in r)
    .find((r) => r.selectorText.endsWith(" button") && b.matches(r.selectorText))?.style

test("the header shows the map's name, the subtitle Map and the menu", async () => {
  render("/map/demo:m", { live: map() })
  // Only the loaded header renders the subtitle; the loading header shows the same h1.
  expect((await screen.findByTestId("page-header-subtitle")).textContent).toBe("Map")
  expect(screen.getByRole("heading", { level: 1, name: "m" })).toBeTruthy()
  expect(
    within(screen.getByTestId("page-header-actions")).getByRole("button", { name: "More actions" }),
  ).toBeTruthy()
})

test("a Starred map shows a non-button star after the title and lists Unstar; an unstarred one shows neither", async () => {
  const starred = { addresses: ["demo:m"], workspace: "Default", starred: true } as EpicListRow
  render("/map/demo:m", { live: map() }, [], [starred])
  const mark = await screen.findByTestId("title-star")
  expect(within(screen.getByTestId("page-header-actions")).queryByTestId("title-star")).toBeNull()
  expect(mark.closest("button, a")).toBeNull()
  await openMenu()
  const names = await items()
  expect(names).toContain("Unstar")
  expect(names).not.toContain("Star")
  cleanup()
  render("/map/demo:m", { live: map() }, [], [{ ...starred, starred: false }])
  await screen.findByTestId("page-header-subtitle")
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("an archived map shows no star", async () => {
  render(
    "/archive-map/demo:m",
    { archived: map({ archived_at: "2026-01-02T00:00:00Z" }) },
    [],
    [{ addresses: ["demo:m"], workspace: "Default", starred: true } as EpicListRow],
  )
  await screen.findByTestId("page-header-subtitle")
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("the live menu holds the registry actions with no Agent block and no session list", async () => {
  render("/map/demo:m", { live: map() }, [session("a"), session("b")])
  await openMenu()
  const names = (await items()).join("\n")
  for (const label of ["New session", "Stop", "Copy ID"]) expect(names).toContain(label)
  expect(names).not.toContain("View map")
  expect(names).not.toContain("chat a")
  expect(screen.queryByText("Agent")).toBeNull()
  expect(screen.queryByText(/Live sessions/)).toBeNull()
})

test("Delete design follows deletable and the live sessions", async () => {
  const answers = { live: map({ deletable: true }) }
  const { setSessions } = render("/map/demo:m", answers)
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: "Delete design" })).toBeTruthy()
  setSessions([session("a")])
  await waitFor(() => expect(screen.queryByRole("menuitem", { name: "Delete design" })).toBeNull())
})

test("a session change reads the detail again", async () => {
  const answers: { live: EpicDetail } = { live: map() }
  const { setSessions } = render("/map/demo:m", answers)
  await screen.findByRole("heading", { name: "Destination" })
  answers.live = map({ sections: [{ heading: "Notes", markdown: "fresh text" }] })
  setSessions([session("a")])
  await waitFor(() => expect(headings()).toEqual(["Notes"]))
})

test("the archived menu holds Unarchive and Copy ID, and Unarchive opens the active epic", async () => {
  unarchive.mockResolvedValue([{ target: "demo:m", status: "done", new_address: "demo:m-2" }])
  const { router } = render("/archive-map/demo:m", {
    archived: map({ archived_at: "2026-01-02T00:00:00Z" }),
  })
  await openMenu()
  expect((await items()).map((i) => i.replace(/demo:.*$/, ""))).toEqual(["Unarchive", "Copy ID"])
  fireEvent.click(screen.getByRole("menuitem", { name: "Unarchive" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/e/demo:m-2"))
  expect(unarchive).toHaveBeenCalledWith(["demo:m"])
})

// The menu offers Archive only for an epic the list places in a workspace.
const listed = [{ addresses: ["demo:m"], workspace: "Default" } as EpicListRow]

/** Confirms Archive in the live menu and holds the real POST until the returned `finish` runs. */
async function confirmArchive(newAddress: string) {
  const results = [{ target: "demo:m", status: "done", new_address: newAddress }]
  let finish = () => {}
  archive.mockImplementation((body: { dry_run?: boolean }) =>
    body.dry_run
      ? Promise.resolve(results)
      : new Promise((resolve) => (finish = () => resolve(results))),
  )
  // The memory router leaves the window's URL alone; the app's hash router moves it.
  window.location.hash = "/map/demo:m"
  await openMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: "Archive" }))
  const dialog = await screen.findByRole("alertdialog")
  const confirm = within(dialog).getByRole("button", { name: /^Archive/ })
  await waitFor(() => expect(confirm.hasAttribute("disabled")).toBe(false))
  fireEvent.click(confirm)
  await waitFor(() => expect(archive).toHaveBeenCalledTimes(2))
  return () => act(async () => finish())
}

test("Archive on a live map shows the new archive entry", async () => {
  const answers: { live: Answer; archived?: Answer } = { live: map() }
  const { router } = render("/map/demo:m", answers, [], listed)
  const finish = await confirmArchive("demo:m-2")
  expect(router.state.location.pathname).toBe("/map/demo:m")
  answers.archived = map({ map: { address: "demo:m-2", archived: true } })
  await finish()
  await waitFor(() => expect(router.state.location.pathname).toBe("/archive-map/demo:m-2"))
  expect(router.state.historyAction).toBe("REPLACE")
})

test("Archive shows the new entry after the page already fell back to the old one", async () => {
  const answers: { live: Answer; archived?: Answer } = { live: map() }
  const { router, publish } = render("/map/demo:m", answers, [], listed)
  const finish = await confirmArchive("demo:m-2")
  answers.live = "not-found"
  answers.archived = map({ map: { address: "demo:m", archived: true } })
  publish("demo:m")
  await waitFor(() => expect(router.state.location.pathname).toBe("/archive-map/demo:m"))
  window.location.hash = "/archive-map/demo:m"
  await finish()
  await waitFor(() => expect(router.state.location.pathname).toBe("/archive-map/demo:m-2"))
})

test("a person who left the map stays there when Archive returns", async () => {
  const { router } = render("/map/demo:m", { live: map() }, [], listed)
  const finish = await confirmArchive("demo:m-3")
  await act(() => router.navigate("/epics"))
  window.location.hash = "/epics"
  await finish()
  expect(await screen.findByText("Archived m-3")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/epics")
})

test.each([
  ["/map/demo:m", "live", "Open design", "/e/demo:m"],
  ["/map/demo:m", "live", "Open implementation epic", "/e/demo:m-impl"],
  ["/archive-map/demo:m", "archived", "Open design", "/archive/demo:m"],
  ["/archive-map/demo:m", "archived", "Open implementation epic", "/archive/demo:m-impl"],
] as const)("%s (%s): %s goes to %s", async (path, side, name, target) => {
  const { router } = render(path, {
    [side]: map({ slices: [{ address: "demo:m-impl", exists: true, archived: false }] }),
  })
  fireEvent.click(await screen.findByRole("button", { name }))
  await waitFor(() => expect(router.state.location.pathname).toBe(target))
})

const two = [
  { address: "demo:m-impl", exists: true, archived: false },
  { address: "demo:m-impl-2", exists: true, archived: false },
]
const buttons = () =>
  within(document.querySelector<HTMLElement>('[data-mock-part="open-buttons"]')!)
    .getAllByRole("button")
    .map((b) => b.textContent)

test.each([
  ["/map/demo:m", "live", "Open m-impl", "/e/demo:m-impl"],
  ["/map/demo:m", "live", "Open m-impl-2", "/e/demo:m-impl-2"],
  ["/archive-map/demo:m", "archived", "Open m-impl", "/archive/demo:m-impl"],
  ["/archive-map/demo:m", "archived", "Open m-impl-2", "/archive/demo:m-impl-2"],
] as const)("two Slices, %s (%s): %s goes to %s", async (path, side, name, target) => {
  const { router } = render(path, { [side]: map({ slices: two }) })
  const button = await screen.findByRole("button", { name })
  expect(buttons()).toEqual(["Open design", "Open m-impl", "Open m-impl-2"])
  fireEvent.click(button)
  await waitFor(() => expect(router.state.location.pathname).toBe(target))
})

test("a missing Slice of a split has no button and the other keeps its own", async () => {
  render("/map/demo:m", { live: map({ slices: [{ ...two[0], exists: false }, two[1]] }) })
  expect(await screen.findByRole("button", { name: "Open design" })).toBeTruthy()
  expect(buttons()).toEqual(["Open design", "Open m-impl-2"])
})

test("a map with no implementation epic has only Open design", async () => {
  render("/map/demo:m", { live: map() })
  expect(await screen.findByRole("button", { name: "Open design" })).toBeTruthy()
  expect(openButton("Open implementation epic")).toBeNull()
})

test("on a phone the buttons share one row of touch height", async () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  render("/map/demo:m", {
    live: map({ slices: [{ address: "demo:m-impl", exists: true, archived: false }] }),
  })
  const design = await screen.findByRole("button", { name: "Open design" })
  const impl = screen.getByRole("button", { name: "Open implementation epic" })
  expect(impl.parentElement).toBe(design.parentElement)
  for (const b of [design, impl]) {
    const style = rowStyle(b)
    expect(style?.height).toBe("44px")
    expect(style?.flex).toMatch(/^1\b/)
    // jsdom's CSSOM has no camel-case accessor for white-space.
    expect(style?.getPropertyValue("white-space")).toBe("nowrap")
  }
})

const headings = () => screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)
const body = () => document.querySelector<HTMLElement>('[data-mock-part="map-body"]')!
const hrefs = () => Array.from(body().querySelectorAll("a")).map((a) => a.getAttribute("href"))

test.each([
  ["/map/demo:m", "live"],
  ["/archive-map/demo:m", "archived"],
] as const)("%s renders every section in order with no ticket list", async (path, side) => {
  render(path, { [side]: map() })
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
  expect(headings()).toEqual(["Initial prompt", "Destination", "Decisions so far"])
  expect(body().querySelector("strong")?.textContent).toBe("Map page")
  expect(screen.queryByText("row title")).toBeNull()
  expect(document.title).toBe("m · Map · gx")
})

test("thumbnails replace the Images lines and a click opens the viewer at that image", async () => {
  const { mapImages } = render("/map/demo:m", { live: map() })
  const thumbs = await screen.findByRole("group", { name: "Images" })
  expect(body().textContent).toContain("Show a map.")
  expect(body().textContent).not.toContain("Images:")
  expect(body().textContent).not.toContain("/data/tickets")
  expect(mapImages).toHaveBeenCalledWith("demo:m", false)
  expect(within(thumbs).getAllByRole("button")).toHaveLength(2)
  fireEvent.click(within(thumbs).getAllByRole("button")[1])
  const img = await screen.findByAltText("Image 2 of 2")
  expect(img.getAttribute("src")).toBe("/v1/designs/images/read?epic=demo%3Am&id=2.png")
})

test("an archived map loads the archived images", async () => {
  const { mapImages } = render("/archive-map/demo:m", { archived: map() })
  const thumbs = await screen.findByRole("group", { name: "Images" })
  expect(mapImages).toHaveBeenCalledWith("demo:m", true)
  expect(thumbs.querySelector("img")?.getAttribute("src")).toBe(
    "/v1/designs/images/read?epic=demo%3Am&id=1.png&archived=true",
  )
})

const files = [
  { id: "f1", name: "server.log", size: 48 * 1024 },
  { id: "f2", name: "design.pdf", size: 3 },
]
const withFiles = map({
  sections: [
    {
      heading: "Initial prompt",
      markdown: `${prompt}\nFiles:\n/data/tickets/demo/m/.attached-files/f1/server.log\n\nAfter the lists.\n`,
    },
  ],
})

test("file chips follow the thumbnails by name, and a press opens the file page", async () => {
  render("/map/demo:m", { live: withFiles }, [], [], [{ id: "1.png" }, ...files])
  const chip = await screen.findByRole("button", { name: /design\.pdf/ })
  const list = chip.parentElement as HTMLElement
  expect(
    within(list)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["design.pdf3 B", "server.log48 KB"])
  const thumbs = screen.getByRole("group", { name: "Images" })
  expect(thumbs.compareDocumentPosition(list)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  expect(body().textContent).toContain("Show a map.")
  expect(body().textContent).toContain("After the lists.")
  expect(body().textContent).not.toContain("Files:")
  expect(body().textContent).not.toContain("/data/tickets")

  chip.focus()
  fireEvent.click(chip)
  const viewer = await screen.findByRole("dialog", { name: "File" })
  expect(viewer.textContent).toContain("design.pdf")
  fireEvent.keyDown(viewer, { key: "Escape" })
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  expect(document.activeElement).toBe(chip)
})

const promptMap = (markdown: string) => map({ sections: [{ heading: "Initial prompt", markdown }] })
const ownList = "Check these.\n\nFiles:\n/etc/hosts\n"

test("a person's own Files list stays on a map with no files", async () => {
  render("/map/demo:m", { live: promptMap(ownList) }, [], [], [])
  await screen.findByRole("heading", { name: "Initial prompt" })
  expect(body().textContent).toContain("Files:")
  expect(body().textContent).toContain("/etc/hosts")
})

test("a person's own Files list stays and gx's Files block is hidden", async () => {
  const gxList = "Files:\n/data/tickets/demo/m/.attached-files/f1/server.log\n"
  render("/map/demo:m", { live: promptMap(`${ownList}\n${gxList}`) }, [], [], files)
  await screen.findByRole("button", { name: /server\.log/ })
  expect(body().textContent).toContain("Files:")
  expect(body().textContent).toContain("/etc/hosts")
  expect(body().textContent).not.toContain("/data/tickets")
})

test("a map with files and no images shows the chips only", async () => {
  render("/map/demo:m", { live: withFiles }, [], [], files)
  await screen.findByRole("button", { name: /server\.log/ })
  expect(screen.queryByRole("group", { name: "Images" })).toBeNull()
})

test("an archived map asks for the archived files", async () => {
  const { mapImages } = render("/archive-map/demo:m", { archived: withFiles }, [], [], files)
  await screen.findByRole("button", { name: /server\.log/ })
  expect(mapImages).toHaveBeenCalledWith("demo:m", true)
})

test("a live map links both ticket forms to the ticket page", async () => {
  render("/map/demo:m", { live: map() })
  await screen.findByRole("link", { name: "Pick" })
  expect(hrefs()).toEqual(["#/t/demo:m/01", "#/t/demo:m/02", "https://example.com/guide"])
})

test("an archived map shows both ticket forms as plain text", async () => {
  render("/archive-map/demo:m", { archived: map() })
  await screen.findByRole("link", { name: "Guide" })
  expect(hrefs()).toEqual(["https://example.com/guide"])
  expect(body().textContent).toContain("Pick")
  expect(body().textContent).toContain("Keep")
})

test("an event for the epic updates the open page", async () => {
  const answers: { live: Answer } = { live: map() }
  const { publish } = render("/map/demo:m", answers)
  await screen.findByRole("heading", { name: "Destination" })
  answers.live = map({ sections: [{ heading: "Notes", markdown: "fresh text" }] })
  publish("demo:m")
  await waitFor(() => expect(headings()).toEqual(["Notes"]))
})

test("shows the spinner before data", () => {
  render("/map/demo:m", { live: "pending" })
  expect(screen.getByRole("status", { name: "Loading map" })).toBeTruthy()
})

test.each([
  ["an unknown address", "not-found" as const],
  ["an epic with no map", map({ kind: "loop", map: undefined, sections: undefined })],
])("shows not-found for %s", async (_name, answer) => {
  render("/map/demo:m", { live: answer })
  expect(await screen.findByText("Map not found")).toBeTruthy()
})

test.each([
  ["/map/demo:m", "archived", "/archive-map/demo:m"],
  ["/archive-map/demo:m", "live", "/map/demo:m"],
] as const)("%s with only the %s map shows it", async (path, side, target) => {
  const { router } = render(path, {
    [side]: map({ map: { address: "demo:m", archived: side === "archived" } }),
  })
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
  expect(router.state.location.pathname).toBe(target)
  expect(router.state.historyAction).toBe("REPLACE")
})

test.each(["/map/demo:m", "/archive-map/demo:m"])(
  "%s shows not-found when neither side has a map",
  async (path) => {
    render(path, {})
    expect(await screen.findByText("Map not found")).toBeTruthy()
  },
)

test("a live map that is archived while open shows the archived map", async () => {
  const answers: { live: Answer; archived?: Answer } = { live: map() }
  const { router, publish } = render("/map/demo:m", answers)
  await screen.findByRole("heading", { name: "Destination" })
  answers.live = "not-found"
  answers.archived = map({ map: { address: "demo:m", archived: true } })
  publish("demo:m")
  await waitFor(() => expect(router.state.location.pathname).toBe("/archive-map/demo:m"))
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
})

test("an address with no map on its side opens the paired map", async () => {
  const { router } = render("/map/demo:m-impl", {
    live: map({
      address: "demo:m-impl",
      kind: "loop",
      sections: undefined,
      map: { address: "demo:m", archived: true },
    }),
    archived: map(),
  })
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
  expect(router.state.location.pathname).toBe("/archive-map/demo:m")
})
