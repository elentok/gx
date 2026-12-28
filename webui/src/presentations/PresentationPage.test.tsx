// @vitest-environment jsdom
import { cleanup, fireEvent, screen } from "@testing-library/react"
import { MemoryRouter, Route, Routes, useLocation, useNavigationType } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { Presentation } from "../generated/presentationlist"
import { GxMenu } from "../ui/menu/Menu"
import { Modal } from "../ui/modal/Modal"
import { renderThemed } from "../ui/render"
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

function UrlProbe() {
  const { search } = useLocation()
  return <output data-testid="url" data-navigation={useNavigationType()} data-query={search} />
}

function renderPage(query = "", fetchPresentation: FetchPresentation = async () => deck) {
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter initialEntries={[`/presentations/gx:epic${query}`]}>
        <Routes>
          <Route
            path="/presentations/:address"
            element={<PresentationPage fetchPresentation={fetchPresentation} />}
          />
        </Routes>
        <input aria-label="Box" />
        <GxMenu
          trigger={<button type="button">Menu</button>}
          items={[{ value: "a", label: "A", onSelect: () => {} }]}
        />
        <UrlProbe />
      </MemoryRouter>
    </ConnectionContext.Provider>,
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
