import { act, cleanup, fireEvent, renderHook, screen } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { AnswerRequest, Group, Repair, Review } from "../generated/mockreview"
import { appRoutes } from "../routes"
import { useIsTopLayer } from "../ui/modal/layers"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"
import type { FetchMockReview, FinishMockReview, SaveMockAnswer, SaveMockMark } from "./fetch"

vi.mock("../webPerf", () => ({ queueSample: vi.fn(), enableQueue: vi.fn(), dropQueue: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
  sessionStorage.clear()
})

const state = {
  connected: true,
  loadedOnce: false,
  liveSnapshot: false,
  streams: 1,
  tick: 0,
} as unknown as ConnectionState
const connection = {
  clientId: "c1",
  getState: () => state,
  subscribe: () => () => {},
  onEvent: () => () => {},
  refresh: () => {},
} as unknown as Connection

const picture = { url: "p.png", width: 200, height: 100 }

const group = (id: string, title: string): Group => ({
  id,
  title,
  reason: `why ${id}`,
  recommendation: "",
  failed: false,
  each: false,
  screens: [
    {
      file: "m.html",
      state: "s",
      width: "390",
      failed: false,
      mock: picture,
      built: picture,
      changes: [],
    },
  ],
  fix_tickets: [],
})

const repair: Repair = {
  id: "r1",
  title: "Message box is wider",
  file: "m.html",
  state: "s",
  width: "1280",
  proofs: [{ part: "message-box", property: "width", proof: "Proof: commit d9994aca8" }],
  before: picture,
  after: picture,
  before_boxes: [],
  after_boxes: [],
  undone: false,
}

// The counts differ from what the groups would add up to, so the page must take the server's.
const review: Review = {
  state: "waiting",
  later_round: true,
  updates: 1,
  answered: 2,
  total: 5,
  fix_tickets: [],
  groups: [
    group("g1", "First group"),
    { ...group("g2", "Second group"), answer: { choice: "keep", note: "" } },
  ],
  repairs: [repair],
}

const onlyUpdates: Review = { ...review, groups: [], answered: 0, total: 0 }

function stubViewport(px: number) {
  vi.stubGlobal("matchMedia", (q: string) => {
    const [, n, unit] = /min-width: (\d+)(px|em)/.exec(q) ?? []
    const min = n ? Number(n) * (unit === "em" ? 16 : 1) : Infinity
    return { matches: px >= min, addEventListener: () => {}, removeEventListener: () => {} }
  })
}

const saves = (answered = 1) => vi.fn<SaveMockAnswer>().mockResolvedValue({ answered, total: 2 })

function open(
  px: number,
  mockReview: FetchMockReview = async () => review,
  mockAnswer: SaveMockAnswer = saves(),
  mockFinish?: FinishMockReview,
  mockMark?: SaveMockMark,
) {
  stubViewport(px)
  const router = createMemoryRouter(appRoutes({ mockReview, mockAnswer, mockFinish, mockMark }), {
    initialEntries: ["/e/gx:bundle/mock-review"],
  })
  renderThemed(
    <ConnectionContext.Provider value={connection}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
}

const row = (name: RegExp) => screen.getByRole("button", { name })
const view = (name: string) => screen.getByRole("button", { name }).getAttribute("aria-pressed")

test("wide shows the list beside the first group, side by side", async () => {
  open(1280)
  expect(await screen.findByText("why g1")).toBeTruthy()
  expect(row(/First group/).getAttribute("aria-current")).toBe("true")
  expect(row(/First group/).textContent).toContain("Not answered")
  expect(row(/Second group/).textContent).toContain("Keep the build")
  expect(row(/Mock updates \(1\)/).textContent).toContain("To check")
  expect(view("Side by side")).toBe("true")
  expect(screen.queryByRole("button", { name: /All groups/ })).toBeNull()

  fireEvent.click(row(/Second group/))
  expect(screen.getByText("why g2")).toBeTruthy()
  expect(screen.queryByText("why g1")).toBeNull()
})

test("narrow shows the list alone, then a group in blink, then the list again", async () => {
  open(390)
  fireEvent.click(await screen.findByRole("button", { name: /First group/ }))
  expect(screen.getByText("why g1")).toBeTruthy()
  expect(view("Blink")).toBe("true")
  expect(screen.queryByRole("button", { name: /Second group/ })).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: /All groups/ }))
  expect(row(/Second group/)).toBeTruthy()
  expect(screen.queryByText("why g1")).toBeNull()
})

test("an added or missing element is named by its words", async () => {
  const change = (part: string, property: string, mock_value: string, built_value: string) => {
    const box = { x: 0, y: 0, width: 0, height: 0 }
    return { part, property, mock_value, built_value, mock_box: box, built_box: box }
  }
  const named = group("g1", "First group")
  named.screens[0].changes = [
    change("footer", "button[2] element", "absent", "Archive all"),
    change("footer", "button[1] element", "Delete all", "absent"),
    change("footer", "color", "red", "blue"),
  ]
  open(1280, async () => ({ ...review, groups: [named] }))
  expect(await screen.findByText("Added: Archive all")).toBeTruthy()
  expect(screen.getByText("Missing: Delete all")).toBeTruthy()
  expect(screen.queryByText(/^(Added|Missing): (red|blue)/)).toBeNull()
})

test("the subtitle and ring show the server's count", async () => {
  open(1280)
  expect(await screen.findByText("bundle · second review · 2 of 5 groups answered")).toBeTruthy()
  expect(screen.getByText("2/5")).toBeTruthy()
})

const two = (): Review => {
  const g = group("g1", "First group")
  const screens = [g.screens[0], { ...g.screens[0], width: "1280" }]
  const groups = [{ ...g, screens }]
  return { ...review, updates: 0, repairs: [], answered: 0, total: 1, groups }
}
const phone = { file: "m.html", state: "s", width: "390" }
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }))
const eachSwitch = () => screen.getByRole("switch", { name: "Answer each screen" })
const noteBox = () => screen.queryByRole("textbox", { name: "Note text for group" })
const sent = (save: ReturnType<typeof saves>) => save.mock.calls.map(([req]) => req)
const finish = () => screen.getByRole("button", { name: "Finish review" }) as HTMLButtonElement
const base: AnswerRequest = { address: "gx:bundle", group: "g1" }

test("an answer saved elsewhere shows up in the count without a reload", async () => {
  const listeners: Parameters<Connection["onEvent"]>[0][] = []
  vi.spyOn(connection, "onEvent").mockImplementation((listener) => {
    listeners.push(listener)
    return () => true
  })
  const fetchReview = vi.fn<FetchMockReview>().mockResolvedValueOnce(review)
  fetchReview.mockResolvedValue({ ...review, answered: 3 })
  open(1280, fetchReview)
  await screen.findByText("bundle · second review · 2 of 5 groups answered")

  for (const listener of listeners) listener("gx:bundle/09", "ticket-changed", {})

  await screen.findByText("bundle · second review · 3 of 5 groups answered", {}, { timeout: 2000 })
})

test("a pick answers the group, shows the note box and saves the note", async () => {
  const save = saves()
  open(1280, undefined, save)
  await screen.findByText("why g1")
  expect(noteBox()).toBeNull()
  expect(screen.queryByText("★ recommended")).toBeNull()
  expect(screen.queryByRole("switch")).toBeNull()
  expect(screen.queryByRole("group", { name: "Screen" })).toBeNull()

  press("Fix the build")
  expect(row(/First group/).textContent).toContain("Fix the build")
  fireEvent.change(noteBox()!, { target: { value: "why not" } })
  await vi.waitFor(() =>
    expect(sent(save)).toEqual([
      { ...base, choice: "fix", note: "" },
      { ...base, choice: "fix", note: "why not" },
    ]),
  )
})

const unshownGroup = (widths: string[]): Group => {
  const g = group("g1", "First group")
  const unshown = [{ part: "strip", why: "hidden" }]
  const screens = widths.map((width) => ({ ...g.screens[0], width, unshown }))
  return { ...g, recommendation: "keep", screens }
}
const boxText = () => noteBox()!.getAttribute("placeholder")
const needed = "Note (required): what should the build change?"

test("a part the mock cannot show can be kept, or fixed with a note", async () => {
  const groups = [unshownGroup(["390"]), group("g2", "Second group")]
  open(1280, async () => ({ ...review, answered: 0, total: 2, groups, repairs: [] }))
  await screen.findByText("why g1")

  expect(screen.getByRole("img", { name: "Mock" })).toBeTruthy()
  expect(screen.getByRole("img", { name: "Build" })).toBeTruthy()
  const keep = screen.getByRole("button", { name: /^Keep the build/ }) as HTMLButtonElement
  expect(keep.disabled).toBe(false)
  expect(keep.textContent).toContain("gx stops checking this part")
  expect(keep.textContent).toContain("★ recommended")
  expect(document.body.textContent).not.toContain("save the mock state again")

  press(/^Keep the build/)
  expect(row(/First group/).textContent).toContain("Keep the build")
  expect(boxText()).toBe("Note (optional)")

  press(/^Fix the build/)
  expect(boxText()).toBe(needed)
  expect(row(/First group/).textContent).toContain("Not answered")
  fireEvent.change(noteBox()!, { target: { value: "  " } })
  expect(row(/First group/).textContent).toContain("Not answered")
  fireEvent.change(noteBox()!, { target: { value: "show the strip" } })
  expect(row(/First group/).textContent).toContain("Fix the build")

  press(/Second group/)
  press(/^Fix the build/)
  expect(boxText()).toBe("Note (optional)")
  expect(row(/Second group/).textContent).toContain("Fix the build")
})

test("answering each screen of an unshowable part needs a note for a fix only", async () => {
  const groups = [unshownGroup(["390", "1280"])]
  open(1280, async () => ({ ...review, answered: 0, total: 1, groups, repairs: [] }))
  await screen.findByText("why g1")

  fireEvent.click(eachSwitch())
  press(/^Keep the build/)
  press("Desktop")
  press(/^Keep the build/)
  expect(row(/First group/).textContent).toContain("Keep the build")
  expect(boxText()).toBe("Note (optional)")
  press(/^Fix the build/)
  expect(boxText()).toBe(needed)
  expect(row(/First group/).textContent).toContain("Not answered")
  fireEvent.change(noteBox()!, { target: { value: "show the strip" } })
  expect(row(/First group/).textContent).toContain("Mixed")
})

test("answering each screen, keep is off only on the screen that did not open", async () => {
  const g = group("g1", "First group")
  const closed = { ...g.screens[0], failed: true, built: undefined }
  const screens = [closed, { ...g.screens[0], width: "1280" }]
  const groups = [{ ...g, failed: true, each: true, screens }]
  open(1280, async () => ({ ...review, answered: 0, total: 1, groups, repairs: [] }))
  await screen.findByText("why g1")

  const keep = () => screen.getByRole("button", { name: /^Keep the build/ }) as HTMLButtonElement
  expect(keep().disabled).toBe(true)
  press("Desktop")
  expect(keep().disabled).toBe(false)
})

test.each([1280, 390])("the build Agent's note follows the error at %i px", async (px) => {
  const g = group("g1", "First group")
  const closed = { ...g.screens[0], failed: true, built: undefined }
  const groups = [
    { ...g, failed: true, screens: [{ ...closed, note: "open the panel first" }] },
    { ...group("g2", "Second group"), failed: true, screens: [closed] },
  ]
  open(px, async () => ({ ...review, answered: 0, total: 2, groups, repairs: [] }))
  if (px < 1280) fireEvent.click(await screen.findByRole("button", { name: /First group/ }))

  const error = await screen.findByText("why g1")
  expect(error.nextElementSibling?.textContent).toBe("The build Agent's note: open the panel first")

  if (px < 1280) fireEvent.click(screen.getByRole("button", { name: /All groups/ }))
  fireEvent.click(screen.getByRole("button", { name: /Second group/ }))
  await screen.findByText("why g2")
  expect(screen.queryByText(/The build Agent's note/)).toBeNull()
})

test("a screen that did not open can only be fixed", async () => {
  const g = group("g1", "First group")
  const screens = [{ ...g.screens[0], failed: true, built: undefined }]
  const failed = { ...g, failed: true, recommendation: "fix", screens }
  const save = saves()
  open(
    1280,
    async () => ({ ...review, answered: 0, total: 1, groups: [failed], repairs: [] }),
    save,
  )
  await screen.findByText("why g1")
  expect(screen.getByText("Did not open")).toBeTruthy()

  const keep = screen.getByRole("button", { name: "Keep the build" }) as HTMLButtonElement
  expect(keep.disabled).toBe(true)
  expect(keep.textContent).toContain("gx cannot picture a screen that does not open")
  fireEvent.click(keep)
  expect(sent(save)).toEqual([])

  press(/^Fix the build/)
  expect(row(/First group/).textContent).toContain("Fix the build")
  await vi.waitFor(() => expect(sent(save)).toEqual([{ ...base, choice: "fix", note: "" }]))
})

test("only the recommended answer is marked", async () => {
  const marked = two()
  marked.groups[0].recommendation = "keep"
  open(1280, async () => marked)
  await screen.findByText("why g1")
  expect(screen.getAllByText("★ recommended")).toHaveLength(1)
  expect(screen.getByRole("button", { name: "Keep the build" }).textContent).toContain("★")
})

test("the screen picker row starts at the left edge", async () => {
  open(1280, async () => two())
  await screen.findByText("why g1")

  const screens = document.querySelector("[data-mock-part=screens]")!
  expect(getComputedStyle(screens).justifyContent).not.toBe("center")
})

test("each screen is answered alone, shows Mixed, and switching off clears", async () => {
  const save = saves()
  open(1280, async () => two(), save)
  await screen.findByText("why g1")
  press("Fix the build")
  fireEvent.click(eachSwitch())
  press("Desktop")
  expect(view("Fix the build")).toBe("true")
  press("Keep the build")
  expect(row(/First group/).textContent).toContain("Mixed")

  fireEvent.click(eachSwitch())
  expect(row(/First group/).textContent).toContain("Not answered")
  expect(view("Fix the build")).toBe("false")
  await vi.waitFor(() =>
    expect(sent(save)).toEqual([
      { ...base, choice: "fix", note: "" },
      { ...base, each: true },
      { ...base, screen: { ...phone, width: "1280" }, choice: "keep", note: "" },
      { ...base, each: false },
    ]),
  )
})

test("a reload shows the saved picks, switch and note", async () => {
  const saved = two()
  saved.groups[0].each = true
  saved.groups[0].screens[0].answer = { choice: "keep", note: "kept" }
  saved.groups[0].screens[1].answer = { choice: "fix", note: "kept" }
  open(1280, async () => saved)
  await screen.findByText("why g1")
  expect(row(/First group/).textContent).toContain("Mixed")
  expect(eachSwitch().getAttribute("aria-checked")).toBe("true")
  expect(view("Keep the build")).toBe("true")
  expect((noteBox() as HTMLTextAreaElement).value).toBe("kept")
})

test("a failed save keeps the pick and note, does not count, and retries", async () => {
  const save = saves().mockRejectedValueOnce(new Error("down"))
  open(1280, async () => two(), save)
  await screen.findByText("why g1")
  press("Keep the build")
  const failed = await screen.findByText("Could not save")
  expect(failed.parentElement?.getAttribute("data-mock-part")).toBe("answers-error")
  expect(view("Keep the build")).toBe("true")
  expect(row(/First group/).textContent).toContain("Not answered")
  expect(screen.getByText("1 left. Answers are kept.")).toBeTruthy()

  press("Try again")
  expect(await screen.findByText("0 left. Answers are kept.")).toBeTruthy()
  expect(screen.queryByText("Could not save")).toBeNull()
  expect(sent(save)[1]).toEqual(sent(save)[0])

  save.mockRejectedValueOnce(new Error("down"))
  fireEvent.change(noteBox()!, { target: { value: "typed" } })
  expect(await screen.findByText("Could not save")).toBeTruthy()
  expect((noteBox() as HTMLTextAreaElement).value).toBe("typed")
})

test("an older save's reply does not overwrite a newer pick", async () => {
  let release = () => {}
  const save = saves().mockImplementationOnce(
    () => new Promise((done) => (release = () => done({ answered: 0, total: 1 }))),
  )
  open(1280, async () => two(), save)
  await screen.findByText("why g1")
  press("Fix the build")
  press("Keep the build")
  // The newer save waits for the older one, so the server gets them in order.
  expect(save).toHaveBeenCalledTimes(1)
  release()
  expect(await screen.findByText("0 left. Answers are kept.")).toBeTruthy()
  expect(view("Keep the build")).toBe("true")
})

test("the finish row follows the server count, also while typing a note", async () => {
  open(390, undefined, saves(5))
  expect(await screen.findByText("3 left. Answers are kept.")).toBeTruthy()
  expect(finish().disabled).toBe(true)
  vi.stubGlobal("visualViewport", Object.assign(new EventTarget(), { height: 300, scale: 1 }))
  press(/First group/)
  press("Fix the build")
  fireEvent.focus(noteBox()!)
  expect(await screen.findByText("0 left. Answers are kept.")).toBeTruthy()
  expect(finish().disabled).toBe(false)
})

test("a finish sends once, reloads the review and shows a refusal", async () => {
  const done = { ...review, answered: 5 }
  const fetchReview = vi.fn<FetchMockReview>().mockResolvedValue(done)
  const finishReview = vi
    .fn<FinishMockReview>()
    .mockRejectedValueOnce(new WriteError("the mock review of gx:bundle is already finished"))
    .mockResolvedValue({ fix_tickets: [] })
  open(1280, fetchReview, saves(), finishReview)
  await screen.findByText("why g1")

  press("Finish review")
  expect(await screen.findByRole("alert")).toHaveProperty(
    "textContent",
    "the mock review of gx:bundle is already finished",
  )

  fetchReview.mockResolvedValue({ ...done, state: "finished" })
  press("Finish review")
  expect(await screen.findByText("Review finished")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Finish review" })).toBeNull()
  expect(screen.queryByRole("alert")).toBeNull()
  expect(finishReview.mock.calls).toEqual([["gx:bundle"], ["gx:bundle"]])
})

test("a finish waits for every answer to be saved", async () => {
  let release = () => {}
  const save = saves()
    .mockImplementationOnce(
      () => new Promise((done) => (release = () => done({ answered: 5, total: 5 }))),
    )
    .mockRejectedValueOnce(new Error("down"))
  open(1280, async () => ({ ...review, answered: 5 }), save)
  await screen.findByText("why g1")
  expect(finish().disabled).toBe(false)

  press("Fix the build")
  expect(finish().disabled).toBe(true)
  release()
  await vi.waitFor(() => expect(finish().disabled).toBe(false))

  press("Keep the build")
  expect(await screen.findByText("Could not save")).toBeTruthy()
  expect(finish().disabled).toBe(true)
})

const marks = () => vi.fn<SaveMockMark>().mockResolvedValue({ answered: 2, total: 5 })
const mark = { address: "gx:bundle", repair: "r1" }

test("a repair shows its proof and pictures, and Undo and Keep are saved", async () => {
  const save = marks()
  open(1280, undefined, undefined, undefined, save)
  fireEvent.click(await screen.findByRole("button", { name: /Mock updates \(1\)/ }))
  expect(screen.getByText("Message box is wider")).toBeTruthy()
  expect(screen.getByText("Proof: commit d9994aca8")).toBeTruthy()
  expect(screen.getByText("Before")).toBeTruthy()
  expect(screen.getByText("After")).toBeTruthy()

  press("Undo update")
  expect(row(/Mock updates/).textContent).toContain("Undone")
  expect(screen.getAllByText("Undone")).toHaveLength(2)
  expect(screen.getByText("2/5")).toBeTruthy()
  expect(screen.getByText("3 left. Answers are kept.")).toBeTruthy()

  press("Keep update")
  expect(row(/Mock updates/).textContent).toContain("To check")
  expect(screen.queryByText("Undone")).toBeNull()
  await vi.waitFor(() =>
    expect(save.mock.calls).toEqual([[{ ...mark, choice: "undo" }], [{ ...mark, choice: "keep" }]]),
  )
})

test("a repair marks its changes on both pictures, and skips an empty box", async () => {
  const box = { x: 0, y: 0, width: 200, height: 100 }
  const boxed = { ...repair, before_boxes: [box], after_boxes: [box, { ...box, width: 0 }] }
  open(1280, async () => ({ ...onlyUpdates, repairs: [boxed] }))

  expect(await screen.findAllByTestId("change-box")).toHaveLength(2)
})

test("a reload shows a saved undo, and a review without repairs has no entry", async () => {
  open(1280, async () => ({ ...onlyUpdates, repairs: [{ ...repair, undone: true }] }))
  expect(await screen.findByRole("button", { name: "Keep update" })).toBeTruthy()
  expect(row(/Mock updates/).textContent).toContain("Undone")
  cleanup()

  open(1280, async () => ({ ...review, updates: 0, repairs: [] }))
  await screen.findByText("why g1")
  expect(screen.queryByRole("button", { name: /Mock updates/ })).toBeNull()
})

test("a review of only mock updates can be finished at once", async () => {
  const finishReview = vi.fn<FinishMockReview>().mockResolvedValue({ fix_tickets: [] })
  open(1280, async () => onlyUpdates, saves(), finishReview)
  expect(await screen.findByText("Proof: commit d9994aca8")).toBeTruthy()
  expect(screen.getByText("Nothing to answer.")).toBeTruthy()
  expect(finish().disabled).toBe(false)

  press("Finish review")
  await vi.waitFor(() => expect(finishReview.mock.calls).toEqual([["gx:bundle"]]))
})

test("a failed undo save keeps the pick, blocks the finish and retries", async () => {
  const save = marks().mockRejectedValueOnce(new Error("down"))
  open(1280, async () => onlyUpdates, saves(), undefined, save)
  fireEvent.click(await screen.findByRole("button", { name: "Undo update" }))
  expect(await screen.findByText("Could not save")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Keep update" })).toBeTruthy()
  expect(finish().disabled).toBe(true)

  press("Try again")
  await vi.waitFor(() => expect(finish().disabled).toBe(false))
  expect(screen.queryByText("Could not save")).toBeNull()
  expect(save.mock.calls[1]).toEqual(save.mock.calls[0])
})

test("a finished review shows its summary and the kept updates, with nothing to press", async () => {
  const fixed = group("g1", "First group")
  const kept = { ...group("g2", "Second group"), answer: { choice: "keep" as const, note: "" } }
  const mixed = group("g3", "Third group")
  const screenOf = (choice: "fix" | "keep") => ({
    ...mixed.screens[0],
    answer: { choice, note: "" },
  })
  open(1280, async () => ({
    ...review,
    state: "finished",
    answered: 3,
    total: 3,
    fix_tickets: ["21", "22", "23", "24"],
    groups: [
      { ...fixed, answer: { choice: "fix", note: "" }, fix_tickets: ["21"] },
      kept,
      { ...mixed, screens: [screenOf("fix"), screenOf("keep")], fix_tickets: ["22", "23"] },
    ],
    repairs: [repair, { ...repair, id: "r2", title: "Undone update", undone: true }],
  }))

  expect(await screen.findByText("Review finished")).toBeTruthy()
  expect(
    screen.getByText(
      "4 fix tickets created, 1 mock update. gx checks every screen again after the fixes.",
    ),
  ).toBeTruthy()
  for (const text of ["Fix the build", "Keep the build", "Mixed", "Fix ticket 21"]) {
    expect(screen.getByText(text)).toBeTruthy()
  }
  expect(screen.getByText("Fix tickets 22, 23")).toBeTruthy()
  expect(screen.getByText("Message box is wider")).toBeTruthy()
  expect(screen.getByRole("img", { name: /Before/ })).toBeTruthy()
  expect(screen.queryByText("Undone update")).toBeNull()
  for (const name of [/Fix the build/, /Keep the build/, /Undo update/, /Finish review/]) {
    expect(screen.queryByRole("button", { name })).toBeNull()
  }
})

test("an epic with no review says none is waiting", async () => {
  open(1280, async () => ({ ...review, state: "none", groups: [], repairs: [] }))
  expect(await screen.findByText("No mock review is waiting.")).toBeTruthy()
})

const pressEsc = () => fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
/** A click moves focus in a browser, but not under fireEvent. */
const use = (el: HTMLElement) => {
  el.focus()
  fireEvent.click(el)
}
const control = (name: string | RegExp) => screen.getByRole("button", { name })
const focused = () => document.activeElement
const sidebarOpen = () =>
  document.querySelector("aside[aria-label=Sidebar]")!.getAttribute("data-open")

test("Escape in the note box only leaves it, and does nothing more on a desktop", async () => {
  open(1280)
  await screen.findByText("why g1")
  press("Fix the build")
  noteBox()!.focus()

  pressEsc()
  expect(focused()).toBe(document.body)
  pressEsc()
  expect(screen.getByText("why g1")).toBeTruthy()
  expect(row(/First group/).getAttribute("aria-current")).toBe("true")
})

test("on a phone Escape goes from a group or the updates to the list, on its row", async () => {
  open(390)
  fireEvent.click(await screen.findByRole("button", { name: /First group/ }))
  press("Fix the build")
  noteBox()!.focus()
  pressEsc()
  expect(screen.getByText("why g1")).toBeTruthy()

  pressEsc()
  expect(screen.queryByText("why g1")).toBeNull()
  expect(focused()).toBe(row(/First group/))
  pressEsc()
  expect(focused()).toBe(row(/First group/))
  expect(row(/Second group/)).toBeTruthy()

  use(row(/Mock updates/))
  pressEsc()
  expect(screen.queryByText("Message box is wider")).toBeNull()
  expect(focused()).toBe(row(/Mock updates/))
})

test("on a phone Escape on the switch goes back to the list", async () => {
  open(390, async () => two())
  fireEvent.click(await screen.findByRole("button", { name: /First group/ }))
  eachSwitch().focus()
  pressEsc()
  expect(focused()).toBe(row(/First group/))
})

test("Escape closes an open layer alone, also one that goes during the key press", async () => {
  let close = () => {}
  const closeOnKey = () => close()
  window.addEventListener("keydown", closeOnKey)
  open(390)
  fireEvent.click(await screen.findByRole("button", { name: /First group/ }))
  const layer = renderHook(() => useIsTopLayer())
  close = () => act(() => layer.unmount())

  pressEsc()
  window.removeEventListener("keydown", closeOnKey)
  expect(screen.getByText("why g1")).toBeTruthy()

  press("Show sidebar")
  expect(sidebarOpen()).toBe("true")
  pressEsc()
  expect(sidebarOpen()).toBe("false")
  expect(screen.getByText("why g1")).toBeTruthy()

  pressEsc()
  expect(screen.queryByText("why g1")).toBeNull()
})

test("an empty page has nothing for Escape beyond the sidebar", async () => {
  open(390, async () => ({ ...review, state: "none", groups: [], repairs: [] }))
  await screen.findByText("No mock review is waiting.")
  press("Show sidebar")
  pressEsc()
  expect(sidebarOpen()).toBe("false")
  pressEsc()
  expect(screen.getByText("No mock review is waiting.")).toBeTruthy()
})

test("opening a group or the updates focuses its title, and its controls keep focus", async () => {
  open(1280, async () => ({ ...two(), updates: 1, repairs: [repair] }))
  await screen.findByText("why g1")
  expect(focused()).toBe(document.body)

  use(row(/First group/))
  expect(focused()?.textContent).toBe("First group")

  for (const name of ["Desktop", "Overlay", "Mark changes", "Zoom in"]) {
    use(control(name))
    expect(focused()).toBe(control(name))
  }
  use(eachSwitch())
  expect(focused()).toBe(eachSwitch())

  use(row(/Mock updates/))
  expect(focused()?.textContent).toBe("Mock updates gx already made (1)")
  use(control("Undo update"))
  expect(focused()).toBe(control("Keep update"))
  use(control("Keep update"))
  expect(focused()).toBe(control("Undo update"))

  use(row(/First group/))
  expect(focused()?.textContent).toBe("First group")
})

test("finishing focuses the summary heading, where Escape does nothing", async () => {
  const done = { ...review, answered: 5 }
  const fetchReview = vi.fn<FetchMockReview>().mockResolvedValue(done)
  const finishReview = vi.fn<FinishMockReview>().mockResolvedValue({ fix_tickets: [] })
  open(390, fetchReview, saves(), finishReview)
  await screen.findByRole("button", { name: /First group/ })

  fetchReview.mockResolvedValue({ ...done, state: "finished" })
  use(finish())
  const heading = await screen.findByRole("heading", { name: "Review finished" })
  await vi.waitFor(() => expect(focused()).toBe(heading))
  pressEsc()
  expect(focused()).toBe(heading)
  expect(screen.getByText("Review finished")).toBeTruthy()
})

test("a failed load shows the error with a retry, not an empty review", async () => {
  const fetchReview = vi.fn<FetchMockReview>().mockRejectedValueOnce(new Error("down"))
  fetchReview.mockResolvedValue(review)
  open(1280, fetchReview)
  expect(await screen.findByText("Could not load the mock review")).toBeTruthy()
  expect(screen.queryByText(/groups answered/)).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(await screen.findByText("why g1")).toBeTruthy()
})
