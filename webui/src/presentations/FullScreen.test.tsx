// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { useState, type ReactNode } from "react"
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from "react-router"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { EventPresentationChanged, type Presentation } from "../generated/presentationlist"
import { CommandPalette } from "../shell/CommandPalette"
import { JumpPalette } from "../shell/JumpPalette"
import { ShellContext, type Shell } from "../shell/ShellContext"
import { NO_SIDEBAR_SWIPE_ATTR } from "../shell/useSidebarSwipe"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
import { showToast, toaster } from "../ui/toaster"
import { PresentationPage } from "./PresentationPage"

const deck: Presentation = {
  address: "gx:epic",
  project: "gx",
  title: "How gx builds",
  updated_at: new Date().toISOString(),
  reason: "",
  slides: [1, 2, 3].map((n) => ({ id: `s${n}`, layout: "opening", title: `Slide title ${n}` })),
}

const state = { tick: 0, connected: true } as unknown as ConnectionState
const conn = {
  subscribe: () => () => {},
  getState: () => state,
  onEvent: () => () => {},
} as unknown as Connection

/** What a test reaches that is not part of the view: the address, a page change and a dialog. */
function Outside() {
  const { pathname, search } = useLocation()
  const navigate = useNavigate()
  const [dialog, setDialog] = useState(false)
  return (
    <>
      <output data-testid="url">{pathname + search}</output>
      <button type="button" onClick={() => void navigate("/elsewhere")}>
        Leave page
      </button>
      <button type="button" onClick={() => setDialog(true)}>
        Open dialog
      </button>
      {dialog && (
        <Modal label="Dialog" onClose={() => setDialog(false)}>
          body
        </Modal>
      )}
    </>
  )
}

/** jsdom has neither full screen method nor `fullscreenElement`. */
let fullscreenElement: Element | null = null
const requestFullscreen = vi.fn(async () => {
  fullscreenElement = document.documentElement
})
const exitFullscreen = vi.fn(async () => {
  fullscreenElement = null
})

beforeEach(() => {
  fullscreenElement = null
  Object.defineProperty(document, "fullscreenElement", {
    configurable: true,
    get: () => fullscreenElement,
  })
  Object.assign(document, { exitFullscreen })
  Object.assign(document.documentElement, { requestFullscreen })
})

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.restoreAllMocks()
  vi.clearAllMocks()
  vi.useRealTimers()
  Reflect.deleteProperty(document, "fullscreenElement")
  Reflect.deleteProperty(document, "exitFullscreen")
  Reflect.deleteProperty(document.documentElement, "requestFullscreen")
})

async function open(
  beside?: ReactNode,
  connection: Connection = conn,
  fetchPresentation = async () => deck,
) {
  renderThemed(
    <ConnectionContext.Provider value={connection}>
      <MemoryRouter initialEntries={["/presentations/gx:epic"]}>
        <Routes>
          <Route
            path="/presentations/:address"
            element={<PresentationPage fetchPresentation={fetchPresentation} />}
          />
          <Route path="*" element={null} />
        </Routes>
        <Outside />
        {beside}
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  await screen.findByRole("heading", { name: deck.title })
}

const fullButton = () => screen.getByRole("button", { name: "Full screen" })
const exitButton = () => screen.queryByRole("button", { name: "Exit full screen" })
const press = (key: string) => fireEvent.keyDown(document.activeElement ?? document.body, { key })
const click = async (name: string) => {
  // act: the browser's answer to the full screen request is a promise.
  await act(async () => void fireEvent.click(screen.getByRole("button", { name })))
}

async function enter(beside?: ReactNode) {
  await open(beside)
  await click("Full screen")
}

function expectClosed() {
  expect(exitButton()).toBeNull()
  expect(fullscreenElement).toBeNull()
  expect(document.activeElement).toBe(fullButton())
}

const toastVisibility = (title: string) => getComputedStyle(screen.getByText(title)).visibility

test("full screen shows no notice, one already on screen or a new one", async () => {
  await open()
  act(() => showToast({ type: "info", title: "Before" }))
  await screen.findByText("Before")

  await click("Full screen")
  act(() => showToast({ type: "info", title: "During" }))
  await screen.findByText("During")
  expect(toastVisibility("Before")).toBe("hidden")
  expect(toastVisibility("During")).toBe("hidden")

  await click("Exit full screen")
  expect(toastVisibility("During")).not.toBe("hidden")
  act(() => toaster.remove())
})

test("Full screen covers the window, asks the browser and focuses Exit full screen", async () => {
  await enter()

  const overlay = document.querySelector('[data-mock-part="full-screen"]')
  expect(overlay?.parentElement).toBe(document.body)
  expect(overlay?.getAttribute(NO_SIDEBAR_SWIPE_ATTR)).toBe("true")
  expect(overlay?.textContent).toContain("Slide title 1")
  expect(overlay?.contains(screen.getByTestId("slide-counter"))).toBe(true)
  expect(requestFullscreen.mock.contexts).toEqual([document.documentElement])
  expect(document.activeElement).toBe(exitButton())
})

test.each([
  ["the button", () => click("Exit full screen")],
  ["Escape", async () => void press("Escape")],
])("%s leaves full screen and puts focus back", async (_, leave) => {
  await enter()

  await leave()

  expect(exitFullscreen).toHaveBeenCalledOnce()
  expectClosed()
})

test("the browser's own exit closes the overlay", async () => {
  await enter()

  fullscreenElement = null
  act(() => void document.dispatchEvent(new Event("fullscreenchange")))

  expectClosed()
})

test.each([
  ["none", () => Reflect.deleteProperty(document.documentElement, "requestFullscreen")],
  ["a refused request", () => requestFullscreen.mockRejectedValueOnce(new TypeError("refused"))],
])("with %s the overlay still opens and closes", async (_, setup) => {
  setup()
  await enter()
  expect(document.activeElement).toBe(exitButton())

  await click("Exit full screen")

  expect(exitFullscreen).not.toHaveBeenCalled()
  expectClosed()
})

test("a page change closes the browser's full screen", async () => {
  await enter()

  await click("Leave page")

  expect(exitButton()).toBeNull()
  expect(exitFullscreen).toHaveBeenCalledOnce()
})

test("a save in full screen updates the slide, and its button shows after leaving", async () => {
  let version = deck
  let emit = () => {}
  const live = {
    ...conn,
    onEvent: (l: Parameters<Connection["onEvent"]>[0]) => {
      emit = () => l(deck.address, EventPresentationChanged, {})
      return () => {}
    },
  } as Connection
  await open(undefined, live, async () => version)
  await click("Full screen")

  version = {
    ...deck,
    slides: deck.slides.map((s) => (s.id === "s2" ? s : { ...s, title: `Edited ${s.id}` })),
  }
  await act(async () => emit())

  const changed = () => screen.queryByRole("button", { name: /changed →$/ })
  expect(screen.getByRole("heading", { name: "Edited s1" })).toBeTruthy()
  expect(changed()).toBeNull()

  press("Escape")

  expect(changed()?.textContent).toBe("Slide 3 changed →")
})

test("a broken version ends full screen and focuses Back to Presentations", async () => {
  let version = deck
  let emit = () => {}
  const live = {
    ...conn,
    onEvent: (l: Parameters<Connection["onEvent"]>[0]) => {
      emit = () => l(deck.address, EventPresentationChanged, {})
      return () => {}
    },
  } as Connection
  await open(undefined, live, async () => version)
  await click("Full screen")

  version = { ...deck, reason: "A slide has no title.", slides: [] }
  await act(async () => emit())

  expect(overlay()).toBeNull()
  expect(exitButton()).toBeNull()
  expect(exitFullscreen).toHaveBeenCalledOnce()
  expect(document.activeElement).toBe(screen.getByRole("link", { name: "Back to Presentations" }))
})

test("a request granted after the page changed is exited", async () => {
  let grant = () => {}
  requestFullscreen.mockImplementationOnce(
    () =>
      new Promise<void>((resolve) => {
        grant = () => {
          fullscreenElement = document.documentElement
          resolve()
        }
      }),
  )
  await enter()
  await click("Leave page")

  await act(async () => grant())

  expect(fullscreenElement).toBeNull()
})

test("a fresh view of the same address is not in full screen", async () => {
  await enter()
  expect(exitButton()).not.toBeNull()
  const address = screen.getByTestId("url").textContent
  cleanup()

  await open()

  expect(screen.getByTestId("url").textContent).toBe(address)
  expect(exitButton()).toBeNull()
})

test("with a dialog open, Escape closes the dialog and the overlay stays", async () => {
  await enter()
  await click("Open dialog")

  press("Escape")

  expect(screen.queryByRole("dialog")).toBeNull()
  expect(exitButton()).not.toBeNull()
  expect(exitFullscreen).not.toHaveBeenCalled()
})

test("the app behind full screen is inert until it closes, and a dialog opened later is not", async () => {
  await enter()
  const app = screen.getByText("Leave page")
  expect(app.closest("[inert]")).not.toBeNull()
  expect(exitButton()!.closest("[inert]")).toBeNull()

  await click("Open dialog")
  expect(screen.getByText("body").closest("[inert]")).toBeNull()

  await click("Exit full screen")
  expect(app.closest("[inert]")).toBeNull()
})

test.each([
  ["Cmd/Ctrl+P", "p"],
  ["Cmd/Ctrl+K", "k"],
])("%s opens no palette in full screen", async (_, key) => {
  await enter(
    <ShellContext.Provider value={{ workspace: "Default", closeSliding() {} } as Shell}>
      <CommandPalette />
      <JumpPalette active="Default" fetcher={async () => ({ epics: [] }) as never} />
    </ShellContext.Provider>,
  )

  await act(async () => void fireEvent.keyDown(document.body, { key, ctrlKey: true }))

  expect(document.querySelector("input")).toBeNull()
})

const overlay = () => document.querySelector('[data-mock-part="full-screen"]')!
const buttonsHidden = () => overlay().querySelector("[data-hidden]") !== null
const wait = (ms: number) => act(() => void vi.advanceTimersByTime(ms))
const counter = () => screen.getByTestId("slide-counter").textContent

/** jsdom cannot tell keyboard focus from the focus a click leaves, so the test says which it is. */
function keyboardFocus(el: Element, visible: boolean) {
  vi.spyOn(el, "matches").mockImplementation((selector) =>
    selector === ":focus-visible" ? visible : Element.prototype.matches.call(el, selector),
  )
}

/** Fake timers start after the deck has loaded: `findByRole` waits on real ones. */
async function enterWithFakeTimers() {
  await open()
  vi.useFakeTimers()
  await click("Full screen")
  // Entered by a click, so the focus on the exit button is not visible.
  keyboardFocus(exitButton()!, false)
}

test.each([
  ["pointer movement", () => fireEvent.pointerMove(overlay())],
  ["a tap", () => fireEvent.click(screen.getByRole("heading", { name: "Slide title 1" }))],
])("the buttons hide after 3 s and %s shows them for 3 s more", async (_, show) => {
  await enterWithFakeTimers()

  expect(buttonsHidden()).toBe(false)
  wait(2999)
  expect(buttonsHidden()).toBe(false)
  wait(1)
  expect(buttonsHidden()).toBe(true)

  show()
  expect(buttonsHidden()).toBe(false)
  wait(3000)
  expect(buttonsHidden()).toBe(true)
})

test("pointer movement restarts the 3 seconds", async () => {
  await enterWithFakeTimers()

  wait(2000)
  fireEvent.pointerMove(overlay())
  wait(2000)

  expect(buttonsHidden()).toBe(false)
  wait(1000)
  expect(buttonsHidden()).toBe(true)
})

test("a slide key does not show hidden buttons", async () => {
  await enterWithFakeTimers()
  wait(3000)

  press("ArrowRight")

  expect(counter()).toBe("2 / 3")
  expect(buttonsHidden()).toBe(true)
})

test("the buttons stay while one has visible keyboard focus, and hide after it goes", async () => {
  await enterWithFakeTimers()
  const next = screen.getByRole("button", { name: "Next slide (right or l)" })
  keyboardFocus(next, true)
  fireEvent.keyDown(document.body, { key: "Tab" })
  act(() => next.focus())

  wait(10_000)
  expect(buttonsHidden()).toBe(false)

  act(() => next.blur())
  wait(3000)
  expect(buttonsHidden()).toBe(true)
})

test("a slide key after a mouse entry does not keep the buttons over a focus ring", async () => {
  await enterWithFakeTimers()
  fireEvent.pointerDown(document.body)
  press("ArrowRight")
  // The browser rings the focus the app gave once any key is pressed.
  keyboardFocus(exitButton()!, true)

  wait(3000)

  expect(buttonsHidden()).toBe(true)
})

test("keyboard focus reaching a hidden button shows the buttons", async () => {
  await enterWithFakeTimers()
  wait(3000)
  expect(buttonsHidden()).toBe(true)
  const next = screen.getByRole("button", { name: "Next slide (right or l)" })
  keyboardFocus(next, true)

  act(() => next.focus())

  expect(buttonsHidden()).toBe(false)
})

test("focus left by a click does not keep the buttons", async () => {
  await enterWithFakeTimers()
  const next = screen.getByRole("button", { name: "Next slide (right or l)" })
  keyboardFocus(next, false)
  act(() => next.focus())

  wait(3000)

  expect(buttonsHidden()).toBe(true)
})

function swipe(dx: number, dy = 0) {
  const slide = screen.getByRole("heading", { name: /^Slide title/ })
  fireEvent.touchStart(slide, { touches: [{ clientX: 200, clientY: 200 }] })
  fireEvent.touchEnd(slide, { changedTouches: [{ clientX: 200 + dx, clientY: 200 + dy }] })
}

describe.each([
  ["on the page", open],
  ["in full screen", () => enter()],
])("a swipe on the slide %s", (_, show) => {
  test("left goes to the next slide and right to the previous one, up to the ends", async () => {
    await show()
    const slide = screen.getByRole("heading", { name: "Slide title 1" })
    expect(slide.closest(`[${NO_SIDEBAR_SWIPE_ATTR}]`)).not.toBeNull()

    swipe(-80, 120)
    swipe(0)
    swipe(80)
    expect(counter()).toBe("1 / 3")
    swipe(-80)
    expect(counter()).toBe("2 / 3")
    swipe(-80)
    swipe(-80)
    expect(counter()).toBe("3 / 3")
    swipe(80)
    expect(counter()).toBe("2 / 3")
    expect(screen.getByTestId("url").textContent).toBe("/presentations/gx:epic?n=2")
  })
})

test("the slide keys work in full screen", async () => {
  await enter()

  press("ArrowRight")

  expect(screen.getByTestId("slide-counter").textContent).toBe("2 / 3")
  expect(screen.getByRole("heading", { name: "Slide title 2" })).toBeTruthy()
  expect(screen.getByTestId("url").textContent).toBe("/presentations/gx:epic?n=2")
  expect(exitButton()).not.toBeNull()
})
