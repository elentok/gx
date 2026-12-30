// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import {
  MemoryRouter,
  Route,
  Routes,
  useLocation,
  useNavigate,
  useNavigationType,
} from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { useState, type ReactNode } from "react"
import {
  ConnectionContext,
  RESYNC_EVENT,
  type Connection,
  type ConnectionState,
} from "../connection"
import { chat, round, session } from "../agents/agentChatTestKit"
import type { CreateSession, FetchDefaultHarnesses, FetchWorktrees } from "../agents/newSession"
import { LOCKED_TITLE } from "../claude/copy"
import type { FetchCommands } from "../commands/useCommandList"
import type { FetchChat } from "../design/chat"
import { chatOnScreen } from "../design/focus"
import { roundCards } from "../design/roundFixture"
import { ClaudeLoginStateKeychainLocked, ClaudeLoginStateLoggedOut } from "../generated/claudelogin"
import { EventPresentationChanged, type Presentation } from "../generated/presentationlist"
import type { SessionInfo } from "../generated/server"
import { writePageCache } from "../pageCache"
import { WriteError } from "../useWrite"
import { ConfirmHost } from "../shell/ConfirmHost"
import { ShellContext, type Shell } from "../shell/ShellContext"
import { GxMenu } from "../ui/menu/Menu"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
import { DeviceContext, type Device } from "../useWide"
import { PresentationPage } from "./PresentationPage"
import type { FetchPresentation } from "./presentations"

const deck: Presentation = {
  address: "gx:epic",
  project: "gx",
  title: "How gx builds",
  updated_at: new Date(Date.now() - 2 * 3_600_000).toISOString(),
  reason: "",
  slides: [1, 2, 3].map((n) => ({ id: `s${n}`, layout: "opening", title: `Slide title ${n}` })),
}

const state = { tick: 0, connected: true } as unknown as ConnectionState
const conn = {
  subscribe: () => () => {},
  getState: () => state,
  onEvent: () => () => {},
} as unknown as Connection

/** Changes the URL as the browser can, without a control of the page. */
let visit: (to: string) => void = () => {}

function UrlProbe() {
  const { pathname, search } = useLocation()
  visit = useNavigate()
  return (
    <output
      data-testid="url"
      data-navigation={useNavigationType()}
      data-path={pathname}
      data-query={search}
    />
  )
}

type Starts = {
  create?: CreateSession
  fetchTrees?: FetchWorktrees
  fetchDefaults?: FetchDefaultHarnesses
  fetchCommands?: FetchCommands
  workspace?: string
}

let setDevice: (device: Device) => void = () => {}

/** Lets a test change the device of a rendered page. */
function Devices({ initial, children }: { initial?: Device; children: ReactNode }) {
  const [device, set] = useState(initial)
  setDevice = set
  return <DeviceContext.Provider value={device}>{children}</DeviceContext.Provider>
}

function renderPage(
  query = "",
  fetchPresentation: FetchPresentation = async () => deck,
  connection: Connection = conn,
  fetchChat: FetchChat = async () => ({ kind: "ok", detail: chat() }),
  device?: Device,
  { workspace, ...starts }: Starts = {},
) {
  const shell = workspace
    ? ({ workspace, claimHeader: () => () => {}, closeSliding() {} } as unknown as Shell)
    : undefined
  renderThemed(
    <Devices initial={device}>
      <ConnectionContext.Provider value={connection}>
        <MemoryRouter initialEntries={[`/presentations/gx:epic${query}`]}>
          <Routes>
            <Route
              path="/presentations/:address"
              element={
                <ShellContext.Provider value={shell}>
                  <PresentationPage
                    fetchPresentation={fetchPresentation}
                    fetchChat={fetchChat}
                    {...starts}
                  />
                </ShellContext.Provider>
              }
            />
          </Routes>
          <input aria-label="Box" />
          <GxMenu
            trigger={<button type="button">Menu</button>}
            items={[{ value: "a", label: "A", onSelect: () => {} }]}
          />
          <UrlProbe />
        </MemoryRouter>
      </ConnectionContext.Provider>
    </Devices>,
  )
}

/** Renders and waits for the slide. */
async function open(query = "") {
  renderPage(query)
  await screen.findByRole("heading", { name: deck.title })
}

const counter = () => screen.getByTestId("slide-counter").textContent
const url = () => screen.getByTestId("url")
const previous = () =>
  screen.getByRole<HTMLButtonElement>("button", { name: "Previous slide (left or h)" })
const next = () =>
  screen.getByRole<HTMLButtonElement>("button", { name: "Next slide (right or l)" })
const press = (key: string, init: KeyboardEventInit = {}, target: Element = document.body) =>
  fireEvent.keyDown(target, { key, ...init })

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  localStorage.clear()
  vi.unstubAllGlobals()
})

test("shows the spinner while loading", () => {
  renderPage("", () => new Promise(() => {}))
  expect(screen.getByRole("status", { name: "Loading presentation" })).toBeTruthy()
})

test("shows the header, the first slide, the counter and the buttons", async () => {
  const fetchPresentation = vi.fn(async () => deck)
  renderPage("", fetchPresentation)

  await screen.findByRole("heading", { name: deck.title })
  expect(fetchPresentation).toHaveBeenCalledWith("gx:epic")
  const list = screen.getByRole("link", { name: "Presentations" })
  expect(list.getAttribute("href")).toBe("#/presentations")
  expect(list.parentElement?.textContent).toBe("Presentations · gx · changed 2h ago")
  expect(screen.getByRole("heading", { name: "Slide title 1" })).toBeTruthy()
  expect(document.querySelector('[data-mock-part="slide-1"]')).toBeTruthy()
  expect(counter()).toBe("1 / 3")
  expect(previous().disabled).toBe(true)
  expect(next().disabled).toBe(false)
  expect(previous().title).toBe("Previous slide (left or h)")
  expect(next().title).toBe("Next slide (right or l)")
  expect(screen.getByRole("button", { name: "Full screen" }).title).toBe("Full screen")
  expect(document.title).toBe("How gx builds · Presentations · gx")
  expect(document.activeElement).toBe(document.body)
})

test.each([
  ["?n=2", "2 / 3"],
  ["?n=3", "3 / 3"],
  ["?n=9", "3 / 3"],
  ["?n=0", "1 / 3"],
  ["?n=-2", "1 / 3"],
  ["?n=1.5", "1 / 3"],
  ["?n=two", "1 / 3"],
  ["?n=", "1 / 3"],
])("%s opens slide %s", async (query, want) => {
  await open(query)
  expect(counter()).toBe(want)
})

test("the buttons move one slide, replace the history entry and pass focus at the ends", async () => {
  await open("?n=2")

  next().focus()
  fireEvent.click(next())
  expect(counter()).toBe("3 / 3")
  expect(url().dataset.query).toBe("?n=3")
  expect(url().dataset.navigation).toBe("REPLACE")
  expect(document.querySelector('[data-mock-part="slide-3"]')).toBeTruthy()
  expect(next().disabled).toBe(true)
  expect(document.activeElement).toBe(previous())

  fireEvent.click(previous())
  fireEvent.click(previous())
  expect(counter()).toBe("1 / 3")
  expect(document.activeElement).toBe(next())
})

test.each([
  ["l", "h"],
  ["ArrowRight", "ArrowLeft"],
])("%s and %s move one slide and stop at the ends", async (forward, back) => {
  await open()

  press(back)
  expect(counter()).toBe("1 / 3")
  press(forward)
  expect(counter()).toBe("2 / 3")
  expect(url().dataset.navigation).toBe("REPLACE")
  press(forward)
  press(forward)
  expect(counter()).toBe("3 / 3")
  press(back)
  expect(counter()).toBe("2 / 3")
  press("Escape")
  expect(counter()).toBe("2 / 3")
})

test.each(["altKey", "ctrlKey", "metaKey", "shiftKey"])("a key with %s is ignored", async (mod) => {
  await open()
  press("l", { [mod]: true })
  expect(counter()).toBe("1 / 3")
})

test("a key typed in a text box is ignored", async () => {
  await open()
  press("l", {}, screen.getByRole("textbox", { name: "Box" }))
  expect(counter()).toBe("1 / 3")
})

test("a key another part of the page used is ignored", async () => {
  await open()
  const use = (e: Event) => e.preventDefault()
  document.body.addEventListener("keydown", use)
  press("l")
  document.body.removeEventListener("keydown", use)
  expect(counter()).toBe("1 / 3")
})

test("keys are ignored while a menu is open", async () => {
  await open()
  fireEvent.click(screen.getByRole("button", { name: "Menu" }))
  await screen.findByRole("menu")
  press("l")
  expect(counter()).toBe("1 / 3")
})

const reason = "This presentation was made by a newer gx."

function expectNoSlideControls() {
  expect(screen.queryByTestId("slide-counter")).toBeNull()
  expect(screen.queryByRole("button", { name: "Next slide (right or l)" })).toBeNull()
  press("l")
  press("ArrowRight")
  expect(url().dataset.query).toBe("")
}

const backLink = () => screen.getByRole("link", { name: "Back to Presentations" })

test("an unknown presentation says so and links back", async () => {
  renderPage("", async () => "not found")

  expect(await screen.findByText("This presentation does not exist.")).toBeTruthy()
  expect(backLink().getAttribute("href")).toBe("#/presentations")
  expect(document.querySelector('[data-mock-part="missing"]')).toBeTruthy()
  expectNoSlideControls()
})

test("an answer with a reason shows it and links back", async () => {
  renderPage("", async () => ({ ...deck, reason, slides: [] }))

  expect(await screen.findByText("This presentation cannot be shown")).toBeTruthy()
  expect(screen.getByText(reason)).toBeTruthy()
  expect(backLink().getAttribute("href")).toBe("#/presentations")
  expect(document.querySelector('[data-mock-part="unreadable"]')).toBeTruthy()
  expectNoSlideControls()
})

test("a failed load shows Retry, which loads the slide", async () => {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockRejectedValueOnce(new Error("HTTP 500"))
    .mockResolvedValue(deck)
  renderPage("", fetchPresentation)

  expect(await screen.findByText("Could not load the presentation")).toBeTruthy()
  expectNoSlideControls()
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))

  await screen.findByRole("heading", { name: "Slide title 1" })
  expect(counter()).toBe("1 / 3")
})

// The command palette registers the same layer as a dialog (useIsTopLayer).
test("keys are ignored while a dialog is open", async () => {
  renderThemed(
    <Modal label="Dialog" onClose={() => {}}>
      body
    </Modal>,
  )
  await open()
  press("l")
  expect(counter()).toBe("1 / 3")
})

type Listener = Parameters<Connection["onEvent"]>[0]

function eventConn(sessions?: SessionInfo[]) {
  // One object per change: `useSyncExternalStore` loops on a fresh one every read.
  let current = {
    ...state,
    streams: 1,
    liveSnapshot: !!sessions,
    snapshot: sessions && ({ sessions } as ConnectionState["snapshot"]),
  }
  const events = new Set<Listener>()
  const states = new Set<() => void>()
  const connection = {
    clientId: "c1",
    getState: () => current,
    subscribe: (l: () => void) => {
      states.add(l)
      return () => states.delete(l)
    },
    onEvent: (l: Listener) => {
      events.add(l)
      return () => events.delete(l)
    },
  } as unknown as Connection
  return {
    connection,
    emit: (type: string, address?: string) =>
      act(() => {
        for (const l of events) l(address, type, {})
      }),
    setStreams: (n: number) =>
      act(() => {
        current = { ...current, streams: n }
        for (const l of states) l()
      }),
    set: (patch: Partial<ConnectionState>) =>
      act(() => {
        current = { ...current, ...patch }
        for (const l of states) l()
      }),
    setSessions: (list: SessionInfo[]) =>
      act(() => {
        current = { ...current, snapshot: { sessions: list } as ConnectionState["snapshot"] }
        for (const l of states) l()
      }),
  }
}

/** The deck with these slides, in this order. */
const deckOf = (...numbers: number[]): Presentation => ({
  ...deck,
  slides: numbers.map((n) => ({ id: `s${n}`, layout: "opening", title: `Slide title ${n}` })),
})

/** Opens `before`; every later fetch answers `after`. */
async function openLive(query: string, before: Presentation, after: Presentation) {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(before)
    .mockResolvedValue(after)
  const live = eventConn()
  renderPage(query, fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: deck.title })
  return { ...live, fetchPresentation }
}

const slideHeading = (n: number) => screen.findByRole("heading", { name: `Slide title ${n}` })

test.each<[string, (live: ReturnType<typeof eventConn>) => void]>([
  ["its own event", (live) => live.emit(EventPresentationChanged, deck.address)],
  ["an event with no address", (live) => live.emit(EventPresentationChanged)],
  ["a resync", (live) => live.emit(RESYNC_EVENT)],
  ["a reopened stream", (live) => live.setStreams(2)],
])("%s fetches at once", async (_, send) => {
  const live = await openLive("", deck, deckOf(4))

  send(live)

  expect(live.fetchPresentation).toHaveBeenCalledTimes(2)
  await slideHeading(4)
})

test("another presentation's event, another event and a lost stream do not fetch", async () => {
  const live = await openLive("", deck, deckOf(4))

  live.emit(EventPresentationChanged, "gx:other")
  live.emit("diff-comments-changed", deck.address)
  live.setStreams(0)
  expect(live.fetchPresentation).toHaveBeenCalledTimes(1)

  live.emit(EventPresentationChanged, deck.address)
  expect(live.fetchPresentation).toHaveBeenCalledTimes(2)
  await slideHeading(4)
})

test("a slide added before the current one keeps it, and the person still moves one slide", async () => {
  const live = await openLive("?n=2", deck, deckOf(9, 1, 2, 3))

  live.emit(EventPresentationChanged, deck.address)

  await waitFor(() => expect(counter()).toBe("3 / 4"))
  await slideHeading(2)
  expect(url().dataset.query).toBe("?n=3")
  expect(url().dataset.navigation).toBe("REPLACE")
  press("l")
  expect(counter()).toBe("4 / 4")
  fireEvent.click(previous())
  expect(counter()).toBe("3 / 4")
})

test.each([
  ["moved", "?n=2", deck, deckOf(2, 1, 3), 2, "1 / 3", "?n=1"],
  ["deleted in the middle", "?n=2", deckOf(1, 2, 3, 4), deckOf(1, 3, 4), 3, "2 / 3", "?n=2"],
  ["deleted at the end", "?n=3", deck, deckOf(1, 2), 2, "2 / 2", "?n=2"],
])("the current slide %s", async (_, query, before, after, slide, count, search) => {
  const live = await openLive(query, before, after)

  live.emit(EventPresentationChanged, deck.address)

  await waitFor(() => expect(counter()).toBe(count))
  await slideHeading(slide)
  await waitFor(() => expect(url().dataset.query).toBe(search))
})

const chats = ["Shorter titles", "Other chat"].map((name, i) =>
  session({ id: `s-${i}`, name, design: false, ticket: undefined }),
)
const chatted = (chatId: string, title = deck.title) => ({ ...deck, title, chat_id: chatId })
const column = () => document.querySelector<HTMLElement>('[data-mock-part="chat-column"]')
const inColumn = () => {
  expect(column()).not.toBeNull()
  return within(column()!)
}

/** Opens a presentation the server says `s-0` last changed. */
async function openChatted(list: SessionInfo[] | undefined, fetchChat?: FetchChat) {
  renderPage("", async () => chatted("s-0"), eventConn(list).connection, fetchChat)
  await screen.findByRole("heading", { name: deck.title })
}

test("shows the chat column for the answer's chat and none without one", async () => {
  const live = eventConn(chats)
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(deck)
    .mockResolvedValue(chatted("s-0", "Changed"))
  renderPage("", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: deck.title })
  expect(column()).toBeNull()

  live.emit(EventPresentationChanged, deck.address)

  await screen.findByRole("heading", { name: "Changed" })
  expect(await inColumn().findByText("Shorter titles")).toBeTruthy()
})

const tabRow = () => screen.getByRole("group", { name: "View" })
const tab = (name: RegExp | string) => within(tabRow()).getByRole("button", { name })
const tabNames = () =>
  within(tabRow())
    .getAllByRole("button")
    .map((b) => b.textContent)
const pressed = (name: string) => tab(name).getAttribute("aria-pressed")

/** Opens a chatted presentation below the desktop width. */
async function openTabs(device: Device = "phone", list = chats, fetchChat?: FetchChat) {
  renderPage("?n=2", async () => chatted("s-0"), eventConn(list).connection, fetchChat, device)
  await screen.findByRole("heading", { name: deck.title })
}

test.each<Device>(["tablet", "phone"])(
  "a %s shows Slides and Chat tabs, with the menu beside them",
  async (device) => {
    await openTabs(device)

    expect(tabNames()).toEqual(["Slides", "Chat"])
    expect(pressed("Slides")).toBe("true")
    expect(inColumn().getByRole("button", { name: "More actions" })).toBeTruthy()
    expect(screen.queryByTestId("presentation-chat-header")).toBeNull()
    expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
    await slideHeading(2)
  },
)

test("the Chat tab takes the slides out of the page, and Slides draws the same one again", async () => {
  await openTabs()

  fireEvent.click(tab("Chat"))

  expect(await inColumn().findByRole("textbox", { name: "Message" })).toBeTruthy()
  expect(screen.queryByTestId("slide-counter")).toBeNull()
  expect(screen.queryByRole("heading", { name: "Slide title 2" })).toBeNull()

  fireEvent.click(tab("Slides"))

  expect(counter()).toBe("2 / 3")
  await slideHeading(2)
})

test("an open question card adds Questions to the one tab row", async () => {
  await openTabs("phone", chats, answers(chat({ questions: roundCards(round()) })))
  fireEvent.click(tab("Chat"))
  await waitFor(() => expect(tabNames()).toEqual(["Slides", "Questions (0 of 1)", "Chat"]))

  fireEvent.click(tab(/^Questions/))

  expect(inColumn().getByText("Which way?")).toBeTruthy()
  expect(screen.getAllByRole("group", { name: "View" })).toHaveLength(1)
  fireEvent.click(tab("Chat"))
  expect(screen.getAllByRole("group", { name: "View" })).toHaveLength(1)
})

test("typed chat text stays across the tabs and a change of width", async () => {
  await openTabs()
  fireEvent.click(tab("Chat"))
  await inColumn().findByRole("textbox", { name: "Message" })
  type("Shorter titles")

  fireEvent.click(tab("Slides"))
  fireEvent.click(tab("Chat"))
  expect(messageBox().value).toBe("Shorter titles")

  act(() => setDevice("desktop"))
  expect(screen.queryByRole("button", { name: "Slides" })).toBeNull()
  expect(screen.getByTestId("presentation-chat-header")).toBeTruthy()
  expect(messageBox().value).toBe("Shorter titles")
  expect(counter()).toBe("2 / 3")

  act(() => setDevice("phone"))
  expect(messageBox().value).toBe("Shorter titles")
})

test("New chat of an ended chat opens the draft on the Chat tab", async () => {
  const failed = session({
    ...chats[0],
    status: { state: "exited" },
    failure: { kind: "ended", label: "Session ended" },
  })
  renderPage("", async () => chatted("s-0"), eventConn([failed]).connection, undefined, "phone", {
    fetchTrees: async () => [],
    fetchDefaults: defaultsOf("claude"),
  })
  await screen.findByRole("heading", { name: deck.title })
  fireEvent.click(tab("Chat"))

  fireEvent.click(await inColumn().findByRole("button", { name: "New chat" }))
  await act(async () => {})

  expect(inColumn().getByText(draftText)).toBeTruthy()
  expect(pressed("Chat")).toBe("true")
  expect(screen.queryByRole("button", { name: "Hide chat" })).toBeNull()
  fireEvent.click(tab("Slides"))
  expect(screen.queryByText(draftText)).toBeNull()
  expect(counter()).toBe("1 / 3")
})

test.each(["Slides", "Chat"])(
  "a question card that arrives on %s lights Questions and keeps the tab",
  async (name) => {
    let detail = chat()
    const live = eventConn(chats)
    const fetchChat: FetchChat = async () => ({ kind: "ok", detail })
    renderPage("", async () => chatted("s-0"), live.connection, fetchChat, "phone")
    await screen.findByRole("heading", { name: deck.title })
    fireEvent.click(tab(name))
    await act(async () => {})

    detail = chat({ questions: roundCards(round()) })
    live.emit("session-chat-changed", "s-0")

    await waitFor(() => expect(tabNames()).toContain("Questions (0 of 1)"))
    expect(pressed(name)).toBe("true")
    expect(tab(/^Questions/).hasAttribute("data-waiting")).toBe(true)
  },
)

test("a new version saved off Slides shows on Slides, and is not seen before that", async () => {
  const fetchPresentation = vi.fn<FetchPresentation>().mockResolvedValue(chatted("s-0"))
  const live = eventConn(chats)
  renderPage("?n=2", fetchPresentation, live.connection, undefined, "phone")
  await screen.findByRole("heading", { name: deck.title })
  fireEvent.click(tab("Chat"))

  fetchPresentation.mockResolvedValue(edited(chatted("s-0"), 2))
  live.emit(EventPresentationChanged, deck.address)
  await act(async () => {})
  // Leaves the changed slide while it is off screen, so only a count of it as seen would drop the button.
  act(() => visit("?n=3"))
  fireEvent.click(tab("Slides"))

  expect(counter()).toBe("3 / 3")
  fireEvent.click(changedButton()!)
  expect(await screen.findByRole("heading", { name: "Edited s2" })).toBeTruthy()
  expect(changedButton()).toBeNull()
})

test("with the keyboard open, Chat and Questions hide the page header and keep the tabs", async () => {
  const viewport = Object.assign(new EventTarget(), { height: 800, scale: 1 })
  Object.defineProperty(window, "visualViewport", { value: viewport, configurable: true })
  Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
  const header = () => screen.queryByRole("heading", { name: deck.title })
  try {
    await openTabs("phone", chats, answers(chat({ questions: roundCards(round()) })))
    fireEvent.click(tab("Chat"))
    const box = await inColumn().findByRole("textbox", { name: "Message" })
    act(() => box.focus())
    act(() => {
      viewport.height = 450
      viewport.dispatchEvent(new Event("resize"))
    })

    expect(header()).toBeNull()
    expect(inColumn().getByRole("button", { name: "More actions" })).toBeTruthy()

    fireEvent.click(tab(/^Questions/))
    expect(header()).toBeNull()

    fireEvent.click(tab("Slides"))
    expect(header()).toBeTruthy()

    fireEvent.click(tab("Chat"))
    act(() => setDevice("desktop"))
    expect(header()).toBeTruthy()
  } finally {
    Object.defineProperty(window, "visualViewport", { value: undefined, configurable: true })
  }
})

test("keeps the chat of the server's first answer, not of the cached one or a later one", async () => {
  writePageCache("presentation", chatted("s-0", "Cached"), deck.address)
  let answer: (p: Presentation) => void = () => {}
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)))
    .mockResolvedValue(chatted("s-0", "Saved by another"))
  const live = eventConn(chats)
  renderPage("", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: "Cached" })
  expect(column()).toBeNull()

  await act(async () => answer(chatted("s-1")))
  expect(inColumn().getByText("Other chat")).toBeTruthy()

  live.emit(EventPresentationChanged, deck.address)

  await screen.findByRole("heading", { name: "Saved by another" })
  expect(inColumn().getByText("Other chat")).toBeTruthy()
})

test("the column's header has the chat's controls, with no Progress button", async () => {
  const progress = { steps: [{ name: "Write code", state: "current" as const, detail: "" }] }
  await openChatted([{ ...chats[0], progress }])
  const head = within(await screen.findByTestId("presentation-chat-header"))

  expect(head.getByRole("img", { name: "idle" })).toBeTruthy()
  expect(head.getByText("Shorter titles")).toBeTruthy()
  expect(await head.findByRole("button", { name: "Links" })).toBeTruthy()
  expect(head.getByRole("button", { name: "More actions" })).toBeTruthy()
  expect(head.getByRole("button", { name: "Hide chat" })).toBeTruthy()
  expect(head.queryByRole("button", { name: /progress/i })).toBeNull()
})

test("a design chat's column header has no Design link", async () => {
  await openChatted([{ ...chats[0], design: true, ticket: "gx:a/01" }])
  const head = within(await screen.findByTestId("presentation-chat-header"))

  expect(head.queryByRole("link", { name: /design page/ })).toBeNull()
})

test("Hide chat closes the column and focuses Chat, which brings back the typed text", async () => {
  await openChatted(chats)
  const box = () => inColumn().findByRole<HTMLTextAreaElement>("textbox", { name: "Message" })
  fireEvent.change(await box(), { target: { value: "shorter, please" } })

  fireEvent.click(inColumn().getByRole("button", { name: "Hide chat" }))

  expect(column()).toBeNull()
  const show = screen.getByRole("button", { name: "Chat" })
  expect(document.activeElement).toBe(show)

  fireEvent.click(show)

  expect((await box()).value).toBe("shorter, please")
  expect(screen.queryByRole("button", { name: "Chat" })).toBeNull()
})

test.each<[string, SessionInfo[] | undefined]>([
  ["its messages", chats],
  ["the session list", undefined],
])("the column shows a spinner while %s load", async (_, list) => {
  await openChatted(list, () => new Promise(() => {}))

  expect(inColumn().getByRole("progressbar", { name: "Loading chat" })).toBeTruthy()
})

test("a listed chat still being read shows the spinner alone, and the slides still page", async () => {
  await openChatted(chats, () => new Promise(() => {}))

  expect(inColumn().getByRole("progressbar", { name: "Loading chat" })).toBeTruthy()
  expect(screen.queryByTestId("presentation-chat-header")).toBeNull()
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
  fireEvent.click(next())
  expect(counter()).toBe("2 / 3")
})

test("below the desktop width a chat still being read keeps the tab row", async () => {
  await openTabs("phone", chats, () => new Promise(() => {}))
  fireEvent.click(tab("Chat"))

  expect(tabNames()).toEqual(["Slides", "Chat"])
  expect(inColumn().getByRole("progressbar", { name: "Loading chat" })).toBeTruthy()
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
})

test("reports the chat as looked at only while the column shows", async () => {
  const posts: string[] = []
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: { body: string }) => {
      if (url === "/v1/sessions/focus") posts.push(JSON.parse(init!.body).session)
      return new Response("{}")
    }),
  )
  await openChatted(chats)
  await waitFor(() => expect(posts.at(-1)).toBe("s-0"))
  expect(chatOnScreen()).toBe("s-0")

  fireEvent.click(screen.getByRole("button", { name: "Full screen" }))
  expect(posts.at(-1)).toBe("")
  expect(chatOnScreen()).toBeUndefined()
  fireEvent.click(screen.getByRole("button", { name: "Exit full screen" }))
  expect(posts.at(-1)).toBe("s-0")

  fireEvent.click(screen.getByRole("button", { name: "Hide chat" }))
  expect(posts.at(-1)).toBe("")
  expect(chatOnScreen()).toBeUndefined()

  fireEvent.click(screen.getByRole("button", { name: "Chat" }))
  expect(posts.at(-1)).toBe("s-0")
  expect(chatOnScreen()).toBe("s-0")
})

/** Records the body of every POST, by URL. */
function stubPosts() {
  const posts: [string, unknown][] = []
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: { body?: string }) => {
      if (init?.body) posts.push([url, JSON.parse(init.body)])
      return new Response("{}")
    }),
  )
  return posts
}

const answers =
  (detail: ReturnType<typeof chat>): FetchChat =>
  async () => ({ kind: "ok", detail })

const working = { ...chats[0], status: { state: "working" as const } }

/** Types `text` in the column's box, clicks `button` and returns the body it posts. */
async function sendInColumn(posts: [string, unknown][], text: string, button = "Send") {
  const prompts = () => posts.filter(([u]) => u === "/v1/sessions/prompt").map(([, body]) => body)
  const sent = prompts().length
  const box = await inColumn().findByRole<HTMLTextAreaElement>("textbox", { name: "Message" })
  fireEvent.change(box, { target: { value: text } })
  fireEvent.click(inColumn().getByRole("button", { name: button }))
  await waitFor(() => expect(prompts()).toHaveLength(sent + 1))
  await waitFor(() => expect(box.value).toBe(""))
  return prompts()[sent]
}

const slideSent = (number: number) => ({
  presentation: deck.address,
  number,
  id: `s${number}`,
  title: `Slide title ${number}`,
})

test("a send from the column tells the slide on screen, and a slash command does not", async () => {
  const posts = stubPosts()
  const live = eventConn(chats)
  renderPage("?n=3", async () => chatted("s-0"), live.connection)
  await screen.findByRole("heading", { name: deck.title })

  expect(await sendInColumn(posts, "shorten this")).toHaveProperty("slide", slideSent(3))
  expect(inColumn().getByText("Slide 3")).toBeTruthy()

  fireEvent.click(previous())
  live.setSessions([working])
  expect(await sendInColumn(posts, "and this", "Send next")).toHaveProperty("slide", slideSent(2))

  live.setSessions(chats)
  expect(await sendInColumn(posts, "/compact")).not.toHaveProperty("slide")
})

test("a presentation whose slides are gone tells no slide", async () => {
  const posts = stubPosts()
  const live = eventConn(chats)
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(chatted("s-0"))
    .mockResolvedValue({ ...chatted("s-0", "Emptied"), slides: [] })
  renderPage("", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: deck.title })
  expect(await sendInColumn(posts, "one")).toHaveProperty("slide", slideSent(1))

  live.emit(EventPresentationChanged, deck.address)
  await screen.findByRole("heading", { name: "Emptied" })

  expect(await sendInColumn(posts, "two")).not.toHaveProperty("slide")
})

test("an open question card shows its switch in the column and is answered there", async () => {
  const posts = stubPosts()
  await openChatted(chats, answers(chat({ questions: roundCards(round()) })))
  expect(await inColumn().findByText("Which way?")).toBeTruthy()
  expect(inColumn().getByRole("group", { name: "View" })).toBeTruthy()

  fireEvent.click(inColumn().getByRole("button", { name: /Alpha/ }))
  fireEvent.click(inColumn().getByRole("button", { name: "Submit" }))

  await waitFor(() => expect(posts.map(([u]) => u)).toContain("/v1/sessions/answer"))
  expect(posts.find(([u]) => u === "/v1/sessions/answer")![1]).not.toHaveProperty("slide")
})

test("a working chat shows the working state, and Escape asks to stop it", async () => {
  await openChatted([working])
  const box = await inColumn().findByRole("textbox", { name: "Message" })
  expect(column()!.querySelector('[data-mock-part="working-card"]')).not.toBeNull()

  box.focus()
  fireEvent.keyDown(box, { key: "Escape" })

  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
})

test("the progress line opens the steps sheet at desktop width", async () => {
  const progress = { steps: [{ name: "Write code", state: "current" as const, detail: "" }] }
  await openChatted([{ ...chats[0], progress }])
  await inColumn().findByText("Write code")

  fireEvent.click(column()!.querySelector('[data-mock-part="step-strip"]')!)

  expect(await screen.findByRole("dialog", { name: /Shorter titles/ })).toBeTruthy()
})

test("the links list opens from the column header", async () => {
  const link = { url: "https://github.com/acme/web/pull/481", label: "PR #481", starred: true }
  await openChatted(chats, answers(chat({ links: [link] })))
  const head = within(await screen.findByTestId("presentation-chat-header"))

  fireEvent.click(await head.findByRole("button", { name: "Links" }))

  const list = within(await screen.findByRole("dialog", { name: "Links" }))
  expect(list.getByText("PR #481")).toBeTruthy()
})

/** Opens on `s-0`; a later fetch answers with the chat `next`. */
async function openRemovable(next: string) {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(chatted("s-0"))
    .mockResolvedValue(chatted(next))
  const live = eventConn(chats)
  renderPage("", fetchPresentation, live.connection, undefined, undefined, {
    fetchTrees: async () => [],
    fetchDefaults: defaultsOf("claude"),
  })
  await screen.findByRole("heading", { name: deck.title })
  return { ...live, fetchPresentation }
}

test("Remove in the column's menu stays on the presentation and follows the new answer", async () => {
  const posts = stubPosts()
  renderThemed(<ConfirmHost />)
  const live = await openRemovable("s-1")

  fireEvent.click(inColumn().getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  fireEvent.click(await screen.findByRole("button", { name: /^Remove/ }))
  await waitFor(() => expect(posts.map(([u]) => u)).toContain("/v1/sessions/remove"))
  live.setSessions([chats[1]])

  expect(url().dataset.path).toBe("/presentations/gx:epic")
  await waitFor(() => expect(inColumn().getByText("Other chat")).toBeTruthy())
  expect(live.fetchPresentation).toHaveBeenCalledTimes(2)
})

test.each([
  ["another chat", "s-1"],
  ["no chat", ""],
])("a chat removed elsewhere asks again and follows an answer with %s", async (_, next) => {
  const live = await openRemovable(next)

  live.setSessions([chats[1]])

  expect(live.fetchPresentation).toHaveBeenCalledTimes(2)
  await act(async () => {})
  if (next) expect(inColumn().getByText("Other chat")).toBeTruthy()
  else expect(inColumn().getByText(draftText)).toBeTruthy()
  expect(screen.getByRole("heading", { name: deck.title })).toBeTruthy()
})

test("a subagent link returns to the presentation on the same slide", async () => {
  const subagent = { index: 0, call_id: "done-1", description: "Done", state: "finished" as const }
  const message = {
    id: "m1",
    role: "agent" as const,
    kind: "tools" as const,
    text: "",
    at: new Date().toISOString(),
    tool_count: 1,
    calls: ["Agent: Find auth"],
    subagent_calls: [subagent],
  }
  renderPage(
    "?n=3",
    async () => chatted("s-0"),
    eventConn(chats).connection,
    answers(chat({ messages: [message] })),
  )

  const link = await screen.findByRole("link", { name: "Done ↗" })

  const query = new URLSearchParams(link.getAttribute("href")!.split("?")[1])
  expect(query.get("from")).toBe("/presentations/gx%3Aepic?n=3")
})

test("a failed refetch keeps the slides", async () => {
  const live = await openLive("?n=2", deck, deck)
  live.fetchPresentation.mockRejectedValue(new Error("down"))

  live.emit(EventPresentationChanged, deck.address)

  expect(live.fetchPresentation).toHaveBeenCalledTimes(2)
  await act(async () => {})
  expect(counter()).toBe("2 / 3")
  await slideHeading(2)
})

/** `of` with a new title on each slide numbered here. */
const edited = (of: Presentation, ...numbers: number[]): Presentation => ({
  ...of,
  slides: of.slides.map((s) =>
    numbers.some((n) => s.id === `s${n}`) ? { ...s, title: `Edited ${s.id}` } : s,
  ),
})

const changedButton = () => screen.queryByRole("button", { name: /changed →$/ })

async function save(live: Awaited<ReturnType<typeof openLive>>, version: Presentation) {
  live.fetchPresentation.mockResolvedValue(version)
  live.emit(EventPresentationChanged, deck.address)
  await act(async () => {})
}

test.each([
  ["another slide changed", edited(deck, 3), "Slide 3 changed →"],
  ["a new slide", deckOf(1, 2, 3, 4), "Slide 4 changed →"],
  ["a moved slide", deckOf(1, 3, 2), undefined],
  ["a deleted slide", deckOf(1, 2), undefined],
  ["the shown slide changed", edited(deck, 1), undefined],
])("after %s the button names that slide or is absent", async (_, after, want) => {
  const live = await openLive("", deck, deck)

  await save(live, after)

  expect(changedButton()?.textContent).toBe(want)
})

test("changes from several saves add up, and seeing a slide removes its mark", async () => {
  const before = deckOf(1, 2, 3, 4)
  const live = await openLive("", before, before)

  await save(live, edited(before, 4))
  await save(live, edited(before, 2, 4))
  expect(changedButton()?.textContent).toBe("Slide 2 changed →")

  fireEvent.click(next())
  expect(changedButton()?.textContent).toBe("Slide 4 changed →")

  fireEvent.click(changedButton()!)
  expect(counter()).toBe("4 / 4")
  expect(changedButton()).toBeNull()
})

test("the button's number follows its slide", async () => {
  const live = await openLive("", deck, deck)
  await save(live, edited(deck, 3))

  await save(live, edited(deckOf(1, 3, 2), 3))

  expect(changedButton()?.textContent).toBe("Slide 2 changed →")
})

test("a focused button stays focused while it names the next slide", async () => {
  const live = await openLive("", deck, deck)
  await save(live, edited(deck, 2, 3))

  changedButton()!.focus()
  fireEvent.click(changedButton()!)

  expect(changedButton()?.textContent).toBe("Slide 3 changed →")
  expect(document.activeElement).toBe(changedButton())
})

test.each([
  ["Next slide", 2, next],
  ["Previous slide", 3, previous],
])("a focused button that goes away passes focus to %s", async (_, slide, button) => {
  const live = await openLive("", deck, deck)
  await save(live, edited(deck, slide))

  changedButton()!.focus()
  fireEvent.click(changedButton()!)

  expect(changedButton()).toBeNull()
  expect(document.activeElement).toBe(button())
})

const brokenDeck: Presentation = { ...deck, reason, slides: [] }
const cannotShow = () => screen.queryByText("This presentation cannot be shown")

test("a broken version takes the slide area only, and a good one brings the slides back", async () => {
  const good = chatted("s-0")
  const fetchPresentation = vi.fn<FetchPresentation>().mockResolvedValue(good)
  const live = { ...eventConn(chats), fetchPresentation }
  renderPage("?n=2", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: "Slide title 2" })
  await save(live, edited(good, 3))
  const box = await inColumn().findByRole<HTMLTextAreaElement>("textbox", { name: "Message" })
  fireEvent.change(box, { target: { value: "please fix" } })

  // The server has only the file name for a version it cannot read.
  await save(live, { ...good, reason, slides: [], title: "epic" })

  expect(screen.getByRole("heading", { name: deck.title })).toBeTruthy()
  expect(cannotShow()).toBeTruthy()
  expect(screen.getByText(reason)).toBeTruthy()
  expect(backLink().getAttribute("href")).toBe("#/presentations")
  expect(screen.getByRole("link", { name: "Presentations" })).toBeTruthy()
  expect(inColumn().getByRole<HTMLTextAreaElement>("textbox", { name: "Message" }).value).toBe(
    "please fix",
  )
  expect(screen.queryByTestId("slide-counter")).toBeNull()
  expect(screen.queryByRole("button", { name: "Next slide (right or l)" })).toBeNull()
  expect(changedButton()).toBeNull()
  press("l")
  expect(url().dataset.query).toBe("?n=2")

  await save(live, edited(good, 3))

  expect(cannotShow()).toBeNull()
  expect(counter()).toBe("2 / 3")
  expect(changedButton()?.textContent).toBe("Slide 3 changed →")

  fetchPresentation.mockRejectedValue(new Error("HTTP 500"))
  live.emit(EventPresentationChanged, deck.address)
  await act(async () => {})

  expect(counter()).toBe("2 / 3")
  expect(cannotShow()).toBeNull()
})

test.each([
  ["a slide button", async () => next(), () => backLink()],
  [
    "the chat's box",
    () => inColumn().findByRole("textbox", { name: "Message" }),
    () => screen.getByRole("textbox", { name: "Message" }),
  ],
])("when a broken version comes with focus on %s, focus ends there", async (_, from, to) => {
  const good = chatted("s-0")
  const fetchPresentation = vi.fn<FetchPresentation>().mockResolvedValue(good)
  const live = { ...eventConn(chats), fetchPresentation }
  renderPage("", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: deck.title })
  const focused = await from()
  act(() => focused.focus())

  await save(live, { ...good, reason, slides: [] })

  expect(document.activeElement).toBe(to())
})

test("a page opened on a broken version keeps the header and the chat", async () => {
  const good = chatted("s-0")
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValue({ ...good, reason, slides: [] })
  const live = { ...eventConn(chats), fetchPresentation }
  renderPage("?n=3", fetchPresentation, live.connection)

  expect(await screen.findByRole("heading", { name: deck.title })).toBeTruthy()
  expect(inColumn().getByText("Shorter titles")).toBeTruthy()
  expect(cannotShow()).toBeTruthy()
  expect(url().dataset.query).toBe("?n=3")
  expect(document.activeElement).toBe(document.body)

  await save(live, good)

  expect(counter()).toBe("3 / 3")
  expect(changedButton()).toBeNull()
})

test("a broken version with no good one before it marks no slide", async () => {
  const live = await openLive("", brokenDeck, brokenDeck)

  await save(live, deck)

  expect(counter()).toBe("1 / 3")
  expect(changedButton()).toBeNull()
})

test("a version newer than the cached one marks no slide", async () => {
  writePageCache("presentation", deck, deck.address)
  let answer: (version: Presentation) => void = () => {}
  renderPage("", () => new Promise((resolve) => (answer = resolve)))
  await screen.findByRole("heading", { name: "Slide title 1" })

  await act(async () => answer(edited(deck, 3)))

  expect(changedButton()).toBeNull()
})

const draftText = "Say what to change. Your first message starts a chat about this presentation."
const started = session({ id: "s-9", name: "Fresh chat", design: false, ticket: undefined })
const messageBox = () => inColumn().getByRole<HTMLTextAreaElement>("textbox", { name: "Message" })
const sendButton = () => inColumn().getByRole<HTMLButtonElement>("button", { name: "Send" })
const type = (text: string) => fireEvent.change(messageBox(), { target: { value: text } })

type DraftOptions = {
  create?: CreateSession
  fetchDefaults?: FetchDefaultHarnesses
  fetchPresentation?: FetchPresentation
  fetchCommands?: FetchCommands
  patch?: Partial<ConnectionState>
}

const defaultsOf =
  (harness: string): FetchDefaultHarnesses =>
  async () => ({ default: "claude", projects: [{ project: "gx", harness }] })

/** Opens the draft of a presentation with no chat, on a create that the test answers. */
async function openDraft(
  worktrees = ["/gx/feature", "/gx/main"],
  query = "",
  { patch, ...options }: DraftOptions = {},
) {
  let answer = () => {}
  const create = vi.fn<CreateSession>(
    options.create ??
      (() => new Promise((resolve) => (answer = () => resolve({ session: started })))),
  )
  const live = eventConn([])
  if (patch) live.set(patch)
  const fetchPresentation = options.fetchPresentation ?? (async () => deckOf(1, 2))
  renderPage(query, fetchPresentation, live.connection, undefined, undefined, {
    create,
    fetchTrees: async () => [{ project: "gx", root: "/gx", worktrees, tiers: {} }],
    fetchDefaults: options.fetchDefaults ?? defaultsOf("codex"),
    fetchCommands: options.fetchCommands,
    workspace: "Work",
  })
  fireEvent.click(await screen.findByRole("button", { name: "Chat" }))
  // The default harness is read once the draft is open.
  await act(async () => {})
  return { ...live, create, answer: () => act(async () => answer()) }
}

test("Chat opens a draft, which starts no chat until Send", async () => {
  const { create } = await openDraft()

  expect(inColumn().getByText("New chat")).toBeTruthy()
  expect(inColumn().getByText(draftText)).toBeTruthy()
  expect(messageBox().placeholder).toBe("Message")
  expect(sendButton().disabled).toBe(true)
  expect(screen.queryByRole("button", { name: "Chat" })).toBeNull()

  type("  \n ")
  expect(sendButton().disabled).toBe(true)
  fireEvent.keyDown(messageBox(), { key: "Enter" })
  type("Shorter titles")
  expect(sendButton().disabled).toBe(false)
  fireEvent.click(inColumn().getByRole("button", { name: "Hide chat" }))

  expect(column()).toBeNull()
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Chat" }))
  expect(create).not.toHaveBeenCalled()
})

test("the draft box has no image, model, history or footer controls", async () => {
  await openDraft()

  expect(column()!.querySelector('input[type="file"]')).toBeNull()
  expect(column()!.querySelector("[data-composer-band]")).toBeNull()
  expect(
    inColumn()
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label")),
  ).toEqual(["Hide chat", "Open the note in a large editor", "Send"])
})

test("Send starts one chat with the form's defaults and the open slide, and shows it", async () => {
  const draft = await openDraft(undefined, "?n=2")
  type("Shorter titles ")

  fireEvent.click(sendButton())
  await act(async () => {})
  expect(sendButton().disabled).toBe(true)
  fireEvent.keyDown(messageBox(), { key: "Enter" })
  await draft.answer()

  expect(draft.create.mock.calls).toEqual([
    [
      {
        project: "gx",
        dir: "/gx/main",
        prompt: "Shorter titles ",
        tier: "worker",
        harness: "codex",
        workspace: "Work",
        presentation: deck.address,
        slide: { presentation: deck.address, number: 2, id: "s2", title: "Slide title 2" },
      },
    ],
  ])
  // The session list does not have the new chat yet.
  expect(inColumn().getByRole("progressbar", { name: "Loading chat" })).toBeTruthy()
  expect(inColumn().queryByText(draftText)).toBeNull()

  draft.setSessions([started])

  expect(await inColumn().findByText("Fresh chat")).toBeTruthy()
})

test.each<[string, string[], string]>([
  ["a master worktree", ["/gx/feature", "/gx/master"], "/gx/master"],
  ["no trunk worktree", ["/gx/feature"], "/gx"],
])("Enter sends, and with %s the chat starts there or in the root", async (_, worktrees, dir) => {
  const { create } = await openDraft(worktrees)
  type("Shorter titles")

  fireEvent.keyDown(messageBox(), { key: "Enter", shiftKey: true })
  expect(create).not.toHaveBeenCalled()
  fireEvent.keyDown(messageBox(), { key: "Enter" })
  await act(async () => {})

  expect(create).toHaveBeenCalledTimes(1)
  expect(create.mock.calls[0][0].dir).toBe(dir)
})

const claude = (state: string) => ({
  snapshot: { sessions: [], claude_login: { state } } as unknown as ConnectionState["snapshot"],
})

test.each([
  [ClaudeLoginStateLoggedOut, "Claude is logged out"],
  [ClaudeLoginStateKeychainLocked, LOCKED_TITLE],
])("with Claude %s, a Claude project cannot send and a Codex one can", async (state, note) => {
  await openDraft(undefined, "", { patch: claude(state), fetchDefaults: defaultsOf("claude") })
  type("Shorter titles")

  expect(sendButton().disabled).toBe(true)
  expect(inColumn().getByText(note)).toBeTruthy()

  cleanup()
  sessionStorage.clear()
  await openDraft(undefined, "", { patch: claude(state) })
  type("Shorter titles")

  expect(sendButton().disabled).toBe(false)
  expect(inColumn().queryByText(note)).toBeNull()
})

test.each<[string, FetchDefaultHarnesses]>([
  ["is unfinished", () => new Promise(() => {})],
  ["failed", () => Promise.reject(new Error("no"))],
])("while the default harness read %s, a logged out Claude blocks Send", async (_, read) => {
  const patch = claude(ClaudeLoginStateLoggedOut)
  const { create } = await openDraft(undefined, "", { patch, fetchDefaults: read })
  type("Shorter titles")

  expect(sendButton().disabled).toBe(true)
  expect(inColumn().getByText("Claude is logged out")).toBeTruthy()
  fireEvent.keyDown(messageBox(), { key: "Enter" })
  expect(create).not.toHaveBeenCalled()
})

test("while disconnected, Send is off with the running chat's reason", async () => {
  const draft = await openDraft()
  type("Shorter titles")

  draft.set({ connected: false })

  expect(sendButton().disabled).toBe(true)
  expect(inColumn().getByText("Offline. Send turns on when gx reconnects.")).toBeTruthy()
})

test("a failed start shows the server's reason, keeps the text and can be retried", async () => {
  const reason = "This project has no repo folder."
  const { create } = await openDraft(undefined, "", {
    create: () => Promise.reject(new WriteError(reason)),
  })
  type("Shorter titles")

  fireEvent.click(sendButton())
  await act(async () => {})

  expect(inColumn().getByRole("alert").textContent).toContain(reason)
  expect(messageBox().value).toBe("Shorter titles")
  fireEvent.click(sendButton())
  await act(async () => {})
  expect(create).toHaveBeenCalledTimes(2)
})

test("the box offers the commands of the folder the chat would start in", async () => {
  const entry = { name: "build", arg_hint: "", description: "", source: "skill", aliases: [] }
  const fetchCommands = vi.fn<FetchCommands>(async () => ({ entries: [entry], degraded: false }))
  await openDraft(undefined, "", { fetchCommands, fetchDefaults: defaultsOf("claude") })

  await act(async () => {
    fireEvent.change(messageBox(), { target: { value: "/", selectionStart: 1, selectionEnd: 1 } })
  })

  expect(screen.getByRole("option", { name: /^\/build/ })).toBeTruthy()
  expect(fetchCommands).toHaveBeenCalledWith(
    { project: "gx", dir: "/gx/main", harness: "claude" },
    "/",
  )
})

test("typed text is still there after the draft is hidden and reopened", async () => {
  await openDraft()
  type("Shorter titles")

  fireEvent.click(inColumn().getByRole("button", { name: "Hide chat" }))
  fireEvent.click(screen.getByRole("button", { name: "Chat" }))

  expect(messageBox().value).toBe("Shorter titles")
})

/** A draft whose presentation gets a chat once `save` is called. */
async function openSaved() {
  const fetchPresentation = vi.fn<FetchPresentation>(async () => deckOf(1, 2))
  const draft = await openDraft(undefined, "", { fetchPresentation })
  draft.setSessions([started])
  const save = async () => {
    fetchPresentation.mockResolvedValue({ ...deckOf(1, 2), chat_id: started.id })
    draft.emit(EventPresentationChanged, deck.address)
    await act(async () => {})
  }
  return { ...draft, save }
}

test("a chat brought by a save replaces an empty draft", async () => {
  const draft = await openSaved()

  await draft.save()

  expect(inColumn().getByText("Fresh chat")).toBeTruthy()
  expect(inColumn().queryByText(draftText)).toBeNull()
})

test("a chat brought by a save leaves a draft with text", async () => {
  const draft = await openSaved()
  type("Shorter titles")

  await draft.save()

  expect(inColumn().queryByText("Fresh chat")).toBeNull()
  expect(messageBox().value).toBe("Shorter titles")
})

test("after a send from a focused draft, focus is in the new chat's box", async () => {
  const draft = await openDraft()
  type("Shorter titles")
  messageBox().focus()

  fireEvent.keyDown(messageBox(), { key: "Enter" })
  await act(async () => {})
  await draft.answer()
  draft.setSessions([started])
  await act(async () => {})

  expect(inColumn().getByText("Fresh chat")).toBeTruthy()
  expect(document.activeElement).toBe(messageBox())
})

/** Opens on the chat `s-0`, which failed as `kind`. */
async function openFailed(kind: "ended" | "crashed", fetchPresentation?: FetchPresentation) {
  const failed = session({
    ...chats[0],
    status: { state: "exited" },
    failure: { kind, label: `Session ${kind}` },
  })
  const live = eventConn([failed, chats[1]])
  renderPage(
    "?n=2",
    fetchPresentation ?? (async () => chatted("s-0")),
    live.connection,
    undefined,
    undefined,
    {
      fetchTrees: async () => [],
      fetchDefaults: defaultsOf("claude"),
    },
  )
  await screen.findByRole("heading", { name: deck.title })
  return live
}

const expectDraftInPlace = () => {
  expect(inColumn().getByText(draftText)).toBeTruthy()
  expect(url().dataset.path).toBe("/presentations/gx:epic")
  expect(url().dataset.query).toBe("?n=2")
}

test.each([
  ["ended", "New chat"],
  ["crashed", "Restart"],
] as const)("%s: %s opens the draft on the same page", async (kind, button) => {
  await openFailed(kind)

  fireEvent.click(await inColumn().findByRole("button", { name: button }))
  await act(async () => {})

  expectDraftInPlace()
})

test("New chat opens the draft, not a chat that saved meanwhile, and no later answer swaps it back", async () => {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(chatted("s-0"))
    .mockResolvedValueOnce(chatted("s-1", "Saved"))
    .mockResolvedValue(chatted("s-0", "Saved again"))
  const live = await openFailed("ended", fetchPresentation)
  live.emit(EventPresentationChanged, deck.address)
  await screen.findByRole("heading", { name: "Saved" })

  fireEvent.click(await inColumn().findByRole("button", { name: "New chat" }))
  await act(async () => {})
  expect(inColumn().getByText(draftText)).toBeTruthy()

  live.emit(EventPresentationChanged, deck.address)
  await screen.findByRole("heading", { name: "Saved again" })

  expect(inColumn().getByText(draftText)).toBeTruthy()
})

/** Clicks "New chat" after `s-1` saved, then `s-1` answers again as of `updated_at`. */
async function passOverThenRefetch(updated_at: string) {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(chatted("s-0"))
    .mockResolvedValueOnce(chatted("s-1", "Saved"))
    .mockResolvedValue({ ...chatted("s-1", "Answered again"), updated_at })
  const live = await openFailed("ended", fetchPresentation)
  live.emit(EventPresentationChanged, deck.address)
  await screen.findByRole("heading", { name: "Saved" })
  fireEvent.click(await inColumn().findByRole("button", { name: "New chat" }))
  await act(async () => {})
  expectDraftInPlace()

  live.emit(EventPresentationChanged, deck.address)
  await screen.findByRole("heading", { name: "Answered again" })
}

test("a chat passed over by New chat replaces the empty draft when it saves again", async () => {
  await passOverThenRefetch(new Date(Date.parse(deck.updated_at) + 1000).toISOString())

  expect(inColumn().queryByText(draftText)).toBeNull()
  expect(inColumn().getByText("Other chat")).toBeTruthy()
})

test("a refetch of the version passed over by New chat leaves the draft", async () => {
  await passOverThenRefetch(deck.updated_at)

  expect(inColumn().getByText(draftText)).toBeTruthy()
})

test("a removed chat shows the loading state while asking again, and the slides still work", async () => {
  const fetchPresentation = vi
    .fn<FetchPresentation>()
    .mockResolvedValueOnce(chatted("s-0"))
    .mockImplementation(() => new Promise(() => {}))
  const live = eventConn(chats)
  renderPage("", fetchPresentation, live.connection)
  await screen.findByRole("heading", { name: deck.title })

  live.setSessions([chats[1]])

  expect(inColumn().getByRole("progressbar", { name: "Loading chat" })).toBeTruthy()
  fireEvent.click(next())
  expect(counter()).toBe("2 / 3")
})

test("a removed chat leaves a hidden column hidden", async () => {
  const live = await openRemovable("")
  fireEvent.click(inColumn().getByRole("button", { name: "Hide chat" }))

  live.setSessions([chats[1]])
  await act(async () => {})

  expect(column()).toBeNull()
})

test.each([
  ["in the empty box moves to the new chat's box", true],
  ["elsewhere does not move", false],
])("when a save replaces the draft, focus %s", async (_, inBox) => {
  const draft = await openSaved()
  const elsewhere = screen.getByRole("textbox", { name: "Box" })
  const draftBox = messageBox()
  ;(inBox ? draftBox : elsewhere).focus()

  await draft.save()

  expect(inColumn().getByText("Fresh chat")).toBeTruthy()
  expect(messageBox()).not.toBe(draftBox)
  expect(document.activeElement).toBe(inBox ? messageBox() : elsewhere)
})

/** Opens a presentation with no chat below the desktop width, before its "Chat" button is used. */
async function openNoChat(device: Device) {
  const create = vi.fn<CreateSession>(async () => ({ session: started }))
  renderPage("?n=2", async () => deck, eventConn([]).connection, undefined, device, {
    create,
    fetchTrees: async () => [],
    fetchDefaults: defaultsOf("claude"),
  })
  await screen.findByRole("heading", { name: deck.title })
  return { create }
}

async function openPhoneDraft(device: Device = "phone") {
  const opened = await openNoChat(device)
  fireEvent.click(await screen.findByRole("button", { name: "Chat" }))
  await act(async () => {})
  return opened
}

test.each<Device>(["phone", "tablet"])(
  "a %s with no chat shows the slide and a Chat button, then the tabs on the draft",
  async (device) => {
    await openNoChat(device)

    const chatButton = await screen.findByRole("button", { name: "Chat" })
    expect(screen.queryByRole("group", { name: "View" })).toBeNull()
    expect(column()).toBeNull()
    await slideHeading(2)

    fireEvent.click(chatButton)

    expect(tabNames()).toEqual(["Slides", "Chat"])
    expect(pressed("Chat")).toBe("true")
    expect(inColumn().getByText(draftText)).toBeTruthy()
    expect(screen.queryByTestId("slide-counter")).toBeNull()
    expect(screen.queryByRole("button", { name: "Hide chat" })).toBeNull()
  },
)

test("typed draft text stays across the tabs and a change of width", async () => {
  await openPhoneDraft()
  type("Shorter titles")

  fireEvent.click(tab("Slides"))
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
  fireEvent.click(tab("Chat"))
  expect(messageBox().value).toBe("Shorter titles")

  fireEvent.click(tab("Slides"))
  act(() => setDevice("desktop"))
  expect(messageBox().value).toBe("Shorter titles")

  act(() => setDevice("phone"))
  fireEvent.click(tab("Chat"))
  expect(messageBox().value).toBe("Shorter titles")
})

test("Enter in the draft on a phone does not send", async () => {
  const { create } = await openPhoneDraft()
  type("Shorter titles")
  expect(sendButton().disabled).toBe(false)

  // Not cancelled, so the text box adds its new line.
  expect(fireEvent.keyDown(messageBox(), { key: "Enter" })).toBe(true)
  fireEvent.keyDown(messageBox(), { key: "Enter", metaKey: true })
  await act(async () => {})
  expect(create).not.toHaveBeenCalled()

  fireEvent.click(sendButton())
  await act(async () => {})
  expect(create).toHaveBeenCalledTimes(1)
})

const PAGE_KEYS = ["h", "l", "ArrowLeft", "ArrowRight"]
const stopConfirm = () => screen.queryByRole("alertdialog", { name: "Stop the agent?" })
const stopButton = () => inColumn().findByRole("button", { name: "Stop" })

/** Presses every paging key on `target` and returns the counter after each. */
const pageFrom = (target?: Element) =>
  PAGE_KEYS.map((key) => {
    press(key, {}, target)
    return counter()
  })

test("slide keys pressed in the chat column leave the slide, and its buttons still page", async () => {
  renderPage("?n=2", async () => chatted("s-0"), eventConn(chats).connection)
  await screen.findByRole("heading", { name: deck.title })

  const box = await inColumn().findByRole("textbox", { name: "Message" })
  expect(pageFrom(box)).toEqual(Array(4).fill("2 / 3"))
  expect(pageFrom(inColumn().getByRole("button", { name: "Hide chat" }))).toEqual(
    Array(4).fill("2 / 3"),
  )
  press("l", {}, next())
  expect(counter()).toBe("3 / 3")
  fireEvent.click(previous())
  expect(counter()).toBe("2 / 3")
})

test("slide keys do nothing on the Chat tab, and page on the Slides tab", async () => {
  await openTabs()

  press("l", {}, next())
  expect(counter()).toBe("3 / 3")

  fireEvent.click(tab("Chat"))
  // Only the keys that go back, so a page that takes them cannot end where it began.
  press("h")
  press("ArrowLeft")
  fireEvent.click(tab("Slides"))

  expect(counter()).toBe("3 / 3")
})

test("opening moves no focus, each Escape takes one step, and Chat focuses a hidden chat's box", async () => {
  await openChatted([working], answers(chat()))
  await stopButton()
  expect(document.activeElement).toBe(document.body)

  fireEvent.click(inColumn().getByRole("button", { name: "More actions" }))
  const menu = await screen.findByRole("menu")
  // The menu listens for Escape only once it has the focus.
  await waitFor(() => expect(document.activeElement).toBe(menu))
  press("Escape", {}, menu)
  expect(stopConfirm()).toBeNull()
  await waitFor(() => expect(screen.queryByRole("menu")).toBeNull())

  fireEvent.click(screen.getByRole("button", { name: "Full screen" }))
  press("Escape", {}, screen.getByRole("button", { name: "Exit full screen" }))
  expect(screen.queryByRole("button", { name: "Exit full screen" })).toBeNull()
  expect(stopConfirm()).toBeNull()

  press("Escape")
  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
  press("Escape")
  await waitFor(() => expect(stopConfirm()).toBeNull())

  fireEvent.click(inColumn().getByRole("button", { name: "Hide chat" }))
  press("Escape")
  expect(stopConfirm()).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: "Chat" }))
  await focusedBox()
})

test.each(["Slides", "Chat"])(
  "Escape asks nothing below the desktop width, on %s",
  async (name) => {
    await openTabs("tablet", [working, chats[1]])
    fireEvent.click(tab("Chat"))
    expect((await stopButton()).title).toBe("")

    fireEvent.click(tab(name))
    press("Escape")

    expect(stopConfirm()).toBeNull()
  },
)

const focusedBox = () => waitFor(() => expect(document.activeElement).toBe(messageBox()))

test.each<Device>(["desktop", "phone"])(
  "Chat focuses the draft's box on a %s, where Escape does nothing",
  async (device) => {
    await openPhoneDraft(device)
    await focusedBox()

    press("Escape", {}, messageBox())

    expect(column()).not.toBeNull()
    expect(screen.queryByRole("alertdialog")).toBeNull()
  },
)

test.each([
  ["ended", "New chat"],
  ["crashed", "Restart"],
] as const)("%s: %s focuses the draft's box", async (kind, button) => {
  await openFailed(kind)

  fireEvent.click(await inColumn().findByRole("button", { name: button }))

  await focusedBox()
})

test.each([
  ["the previous chat", "s-1"],
  ["the draft", ""],
])("after Remove, focus is in the box of %s", async (_, after) => {
  const posts = stubPosts()
  renderThemed(<ConfirmHost />)
  const live = await openRemovable(after)

  fireEvent.click(inColumn().getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" }))
  fireEvent.click(await screen.findByRole("button", { name: /^Remove/ }))
  await waitFor(() => expect(posts.map(([u]) => u)).toContain("/v1/sessions/remove"))
  await act(async () => {})
  live.setSessions([chats[1]])
  await act(async () => {})

  expect(inColumn().getByText(after ? "Other chat" : draftText)).toBeTruthy()
  await focusedBox()
})
