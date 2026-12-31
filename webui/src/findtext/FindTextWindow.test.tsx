// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { Result, Row } from "../generated/findtext"
import { ChordHost } from "../shell/ChordHost"
import { CommandPalette } from "../shell/CommandPalette"
import { JumpPalette } from "../shell/JumpPalette"
import { tick } from "../shell/press.testutil"
import { renderThemed } from "../ui/render"
import { WideContext } from "../useWide"
import { FindTextWindow } from "./FindTextWindow"
import { setFindOpen } from "./open"

type Call = {
  url: string
  signal: AbortSignal
  answer: (result: Result) => Promise<void>
  fail: () => Promise<void>
}

let calls: Call[] = []

// Ignores the abort signal on purpose, so a test can deliver a late answer.
function fakeFetch(url: string, init?: RequestInit) {
  return new Promise<Response>((resolve, reject) => {
    calls.push({
      url,
      signal: init!.signal!,
      answer: (result) =>
        act(async () => {
          resolve(new Response(JSON.stringify(result)))
        }),
      fail: () =>
        act(async () => {
          reject(new TypeError("Failed to fetch"))
        }),
    })
  })
}

beforeEach(() => {
  calls = []
  vi.stubGlobal("fetch", fakeFetch)
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function row(extra: Partial<Row> = {}): Row {
  return {
    kind: "ticket",
    name: "Add the route",
    project: "gx",
    address: "gx:epic/01",
    line: "",
    ...extra,
  }
}

const answerOf = (rows: Row[], total = rows.length): Result => ({ rows, total })

const state = {
  snapshot: { leader_key: "ctrl+e", sessions: [], placements: [], workspaces: [] },
  connected: true,
  loadedOnce: true,
  tick: 0,
} as unknown as ConnectionState
const conn = {
  getState: () => state,
  subscribe: () => () => {},
  onEvent: () => () => {},
} as unknown as Connection

function open(wide = true, { path = "/stats", extra = null as React.ReactNode } = {}) {
  const router = createMemoryRouter(
    [
      {
        path: "*",
        element: (
          <WideContext.Provider value={wide}>
            <h1 data-main-heading tabIndex={-1}>
              Page
            </h1>
            <button type="button">opener</button>
            <button type="button">outside</button>
            <FindTextWindow />
            {extra}
          </WideContext.Provider>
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
  button("opener").focus()
  act(() => setFindOpen(true))
  return router
}

const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name })
const dialog = () => screen.queryByRole("dialog", { name: "Find text" })
const press = (key: string, init: KeyboardEventInit = {}) =>
  fireEvent.keyDown(document.activeElement!, { key, ...init })
const selected = () => rows().findIndex((r) => r.getAttribute("aria-selected") === "true")
const where = (router: ReturnType<typeof open>) =>
  router.state.location.pathname + router.state.location.search
const three = [
  row({ name: "one", address: "gx:epic/01" }),
  row({ name: "two", address: "gx:epic/02" }),
  row({ name: "three", address: "gx:epic/03" }),
]

async function openWith(found: Row[] = three, options?: Parameters<typeof open>[1], wide = true) {
  const router = open(wide, options)
  type("ro")
  await calls[0].answer(answerOf(found))
  return router
}

const box = () => screen.getByRole<HTMLInputElement>("combobox", { name: "Find text" })
const type = (text: string) => fireEvent.change(box(), { target: { value: text } })
const list = () => screen.getByRole("listbox", { name: "Matches" })
const rows = () => screen.queryAllByRole("option")
const marks = (el: HTMLElement) => [...el.querySelectorAll("mark")].map((m) => m.textContent)

test("opens with an empty focused box and asks for 2 characters", () => {
  open()
  screen.getByRole("dialog", { name: "Find text" })
  expect(box().value).toBe("")
  expect(box().placeholder).toBe("Find text in open items…")
  expect(document.activeElement).toBe(box())
  expect(list().textContent).toBe("Type 2 or more characters")
})

test("the query is empty again on the next opening", () => {
  open()
  type("route")
  act(() => setFindOpen(false))
  expect(screen.queryByRole("dialog")).toBeNull()
  act(() => setFindOpen(true))
  expect(box().value).toBe("")
})

test("sends one request per change of a query of 2 or more characters", () => {
  open()
  type("r")
  type("  r  ")
  // One character in two UTF-16 units.
  type("😀")
  expect(calls).toHaveLength(0)
  type("ro")
  type("ro ")
  type("r&o")
  expect(calls.map((c) => c.url)).toEqual(["/v1/find-text/?q=ro", "/v1/find-text/?q=r%26o"])
  expect(list().textContent).toBe("Searching…")
})

test("aborts the earlier request and ignores its late answer", async () => {
  open()
  type("ro")
  type("rou")
  expect(calls[0].signal.aborted).toBe(true)
  expect(calls[1].signal.aborted).toBe(false)
  await calls[1].answer(answerOf([row({ name: "current" })]))
  await calls[0].answer(answerOf([row({ name: "late" })]))
  expect(rows().map((r) => r.textContent)).toEqual(["currentTicket · gx"])
})

test("keeps the answer, with its own marks, until the next one arrives", async () => {
  open()
  type("ro")
  await calls[0].answer(answerOf([row({ name: "route" })]))
  type("rout")
  expect(marks(rows()[0])).toEqual(["ro"])
  await calls[1].answer(answerOf([]))
  expect(list().textContent).toBe("No match")
})

test("drops the answer below 2 characters", async () => {
  open()
  type("ro")
  await calls[0].answer(answerOf([row()], 60))
  type("r")
  expect(list().textContent).toBe("Type 2 or more characters")
  expect(screen.queryByText(/Showing the first/)).toBeNull()
  type("ro")
  expect(list().textContent).toBe("Searching…")
})

test("a failed request replaces the rows, and Retry sends the same query", async () => {
  open()
  type("ro")
  await calls[0].answer(answerOf([row()]))
  type("rou")
  await calls[1].fail()
  expect(rows()).toHaveLength(0)
  within(list()).getByText("The search failed")
  fireEvent.click(within(list()).getByRole("button", { name: "Retry" }))
  expect(list().textContent).toBe("Searching…")
  expect(calls[2].url).toBe(calls[1].url)
  await calls[2].answer(answerOf([row()]))
  expect(rows()).toHaveLength(1)
})

test("an error status is a failed search", async () => {
  vi.stubGlobal("fetch", async () => new Response("no", { status: 500 }))
  open()
  await act(async () => type("ro"))
  await screen.findByText("The search failed")
})

test("a row shows the name, kind and project, and the matching line with its mark", async () => {
  open()
  type("route")
  await calls[0].answer(
    answerOf([
      row({ kind: "epic", name: "Search", line: "add a Route for the route" }),
      row({ kind: "ticket", address: "a", project: "" }),
      row({ kind: "initiative", address: "b" }),
      row({ kind: "design", address: "c" }),
      row({ kind: "follow_up", address: "d" }),
      row({ kind: "chat_draft", address: "e" }),
      row({ kind: "design_draft", address: "f" }),
      row({ kind: "chat", address: "g" }),
    ]),
  )
  const [first, ...rest] = rows()
  expect(first.textContent).toBe("SearchEpic · gxadd a Route for the route")
  expect(marks(first)).toEqual(["Route"])
  expect(rest.map((r) => r.textContent)).toEqual([
    "Add the routeTicket",
    "Add the routeInitiative · gx",
    "Add the routeDesign · gx",
    "Add the routeFollow-up · gx",
    "Add the routeChat draft · gx",
    "Add the routeDesign draft · gx",
    "Add the routeChat · gx",
  ])
  // A name match marks the name.
  expect(marks(rest[0])).toEqual(["route"])
})

test.each([true, false])(
  "cuts a long line 32 characters before the word (wide=%s)",
  async (wide) => {
    open(wide)
    type("needle")
    const lead = "0123456789".repeat(4)
    await calls[0].answer(answerOf([row({ name: "n", line: `${lead}needle` })]))
    expect(rows()[0].textContent).toBe(`nTicket · gx…${lead.slice(-32)}needle`)
  },
)

test.each([
  [50, 50, null],
  [50, 128, "Showing the first 50 of 128. Type more to narrow."],
  [3, 5, "Showing the first 3 of 5. Type more to narrow."],
])("with %i rows of %i the more-than-fit line is %s", async (count, total, line) => {
  open()
  type("ro")
  const found = Array.from({ length: count }, (_, i) => row({ address: `gx:epic/${i}` }))
  await calls[0].answer(answerOf(found, total))
  expect(screen.queryByText(/Showing the first/)?.textContent ?? null).toBe(line)
})

test("each answer selects the first row, and the arrows wrap", async () => {
  await openWith()
  expect(selected()).toBe(0)
  press("ArrowUp")
  expect(selected()).toBe(2)
  press("ArrowDown")
  expect(selected()).toBe(0)
  press("ArrowDown")
  expect(selected()).toBe(1)
  expect(box().getAttribute("aria-activedescendant")).toBe(rows()[1].id)
  type("rou")
  await calls[1].answer(answerOf(three))
  expect(selected()).toBe(0)
})

test("the selected row is scrolled into view", async () => {
  const scrolled: Element[] = []
  Element.prototype.scrollIntoView = function (this: Element) {
    scrolled.push(this)
  }
  await openWith()
  press("ArrowDown")
  expect(scrolled.at(-1)).toBe(rows()[1])
  delete (Element.prototype as Partial<Element>).scrollIntoView
})

test("hover does not move the selection", async () => {
  await openWith()
  fireEvent.mouseOver(rows()[2])
  fireEvent.mouseMove(rows()[2])
  expect(selected()).toBe(0)
})

test.each([
  ["epic", "gx:search", "/e/gx:search"],
  ["ticket", "gx:epic/01", "/t/gx:epic/01"],
  ["initiative", "gx:big", "/initiatives/gx:big"],
  ["design", "gx:map", "/d/gx:map"],
  ["follow_up", "gx:epic/F1", "/follow-ups?item=gx%3Aepic%2FF1"],
  ["chat_draft", "c1", "/chat-drafts/c1"],
  ["design_draft", "d1", "/drafts/d1"],
  ["chat", "s1", "/agents/s1"],
] as const)("Enter and a click open a %s row at %s", async (kind, address, to) => {
  const found = [row({ kind, address })]
  const router = await openWith(found)
  press("Enter")
  expect(where(router)).toBe(to)
  expect(dialog()).toBeNull()
  await act(() => router.navigate("/stats"))
  act(() => setFindOpen(true))
  type("ro")
  await calls[1].answer(answerOf(found))
  fireEvent.click(rows()[0], { metaKey: true })
  expect(where(router)).toBe(to)
  expect(dialog()).toBeNull()
})

test("Enter opens the row on screen while a newer search loads", async () => {
  const router = await openWith()
  press("ArrowDown")
  type("rou")
  press("Enter")
  expect(where(router)).toBe("/t/gx:epic/02")
})

test("with no rows the arrows and Enter do nothing", async () => {
  const router = await openWith([])
  press("ArrowDown")
  press("ArrowUp")
  press("Enter")
  expect(where(router)).toBe("/stats")
  expect(dialog()).not.toBeNull()
})

test("a pick of the page already shown only closes and returns focus", async () => {
  const router = await openWith(three, { path: "/t/gx:epic/01" })
  const before = router.state.location.key
  press("Enter")
  expect(dialog()).toBeNull()
  expect(router.state.location.key).toBe(before)
  await tick()
  expect(document.activeElement).toBe(button("opener"))
})

test("Escape closes in each list state, also with text in the box", async () => {
  open()
  const closes = async () => {
    press("Escape")
    expect(dialog()).toBeNull()
    await tick()
    expect(document.activeElement).toBe(button("opener"))
    act(() => setFindOpen(true))
  }
  await closes()
  type("ro")
  await closes()
  type("ro")
  await calls.at(-1)!.fail()
  await closes()
  type("ro")
  await calls.at(-1)!.answer(answerOf([]))
  await closes()
  type("ro")
  await calls.at(-1)!.answer(answerOf(three))
  await closes()
})

// A menu trigger such as "+ New" cancels pointerdown, so no mousedown ever follows.
test.each([true, false])("a press outside closes it unless on a phone (wide=%s)", async (wide) => {
  open(wide)
  await tick()
  fireEvent.pointerDown(button("outside"))
  // The browser moves focus after the press.
  button("outside").focus()
  await tick()
  expect(dialog() === null).toBe(wide)
  expect(document.activeElement).toBe(button(wide ? "opener" : "outside"))
})

test("a menu that takes focus from the press keeps it", async () => {
  open()
  await tick()
  const menu = document.body.appendChild(document.createElement("div"))
  menu.setAttribute("role", "menu")
  menu.tabIndex = -1
  fireEvent.pointerDown(button("outside"))
  menu.focus()
  await tick()
  expect(document.activeElement).toBe(menu)
  menu.remove()
})

test("a click while it is closed leaves focus alone", async () => {
  open()
  act(() => setFindOpen(false))
  button("outside").focus()
  fireEvent.pointerDown(button("outside"))
  await tick()
  expect(document.activeElement).toBe(button("outside"))
})

test("a touch scroll outside keeps it open, and a tap closes it", async () => {
  // jsdom has no PointerEvent, so a fired pointer event would lose its pointerType.
  vi.stubGlobal(
    "PointerEvent",
    class extends MouseEvent {
      pointerType: string
      constructor(type: string, init: PointerEventInit = {}) {
        super(type, init)
        this.pointerType = init.pointerType ?? "mouse"
      }
    },
  )
  open()
  await tick()
  const touch = { pointerType: "touch" }
  fireEvent.pointerDown(button("outside"), touch)
  fireEvent.pointerCancel(button("outside"), touch)
  expect(dialog()).toBeTruthy()
  fireEvent.pointerDown(button("outside"), touch)
  fireEvent.pointerUp(button("outside"), touch)
  await tick()
  expect(dialog()).toBeNull()
})

test("only a phone has a Close button, which closes and returns focus", async () => {
  open(true)
  expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
  cleanup()
  act(() => setFindOpen(false))
  open(false)
  fireEvent.click(button("Close"))
  expect(dialog()).toBeNull()
  await tick()
  expect(document.activeElement).toBe(button("opener"))
})

test("focus goes to the main heading when the opener is gone", async () => {
  open()
  act(() => setFindOpen(false))
  const opener = document.body.appendChild(document.createElement("button"))
  opener.focus()
  act(() => setFindOpen(true))
  opener.remove()
  press("Escape")
  await tick()
  expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Page" }))
})

// jsdom has no Tab movement, so the order of the tab stops is read from the document.
const tabStops = () =>
  [...dialog()!.querySelectorAll("input, button")].map((el) => el.textContent || el.tagName)

test("Tab goes from the box to Close on a phone", () => {
  open(false)
  expect(tabStops()).toEqual(["INPUT", "Close"])
})

test("Tab goes from the box to Retry in the failed state", async () => {
  open()
  type("ro")
  await calls[0].fail()
  expect(tabStops()).toEqual(["INPUT", "Retry"])
})

test("the Leader key, Cmd/Ctrl+K and Cmd/Ctrl+P do nothing while open", async () => {
  vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64")
  const emptyList = async () => ({ epics: [], follow_ups: [] })
  open(true, {
    extra: (
      <>
        <JumpPalette fetcher={emptyList} active="Default" />
        <CommandPalette />
        <ChordHost chords={[]} fetchEpicList={emptyList} active="Default" />
      </>
    ),
  })
  await tick()
  press("e", { ctrlKey: true, code: "KeyE" })
  press("k", { ctrlKey: true })
  press("p", { ctrlKey: true })
  expect(screen.queryByRole("menu", { name: "Chords" })).toBeNull()
  expect(screen.getAllByRole("dialog")).toHaveLength(1)
  // The same keys work once it is closed, so the hosts are listening.
  press("Escape")
  press("k", { ctrlKey: true })
  screen.getByRole("dialog", { name: "Jump to" })
})
