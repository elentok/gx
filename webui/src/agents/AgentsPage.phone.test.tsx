import { act, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import { roundCards } from "../design/roundFixture"
import type { QuestionCard, SessionFailure, SessionRoundCard } from "../generated/server"
import {
  chat,
  chatOf,
  entryOptions,
  render,
  session,
  stubNewSession,
  installAgentsPageHooks,
} from "./agentsTestKit"

installAgentsPageHooks()

test("phone: #/agents never redirects to the last session", () => {
  localStorage.setItem("gx.agents.last", "s-1")
  const r = render([session("s-1", "p")], "/agents", true, {}, false)
  expect(r.router.state.location.pathname).toBe("/agents")
})

test("phone: a session shows its title and project · status", async () => {
  render([session("s-1", "gx", { name: "plain" })], "/agents/s-1", true, {}, false)
  expect(await screen.findByRole("heading", { name: "plain" })).toBeTruthy()
  expect(screen.getByText(/^Chat · gx · Idle · /)).toBeTruthy()
})

test("phone: a design session's header links to its design page", async () => {
  render(
    [session("s-1", "p", { design: true, ticket: "gx:map/01" })],
    "/agents/s-1",
    true,
    {},
    false,
  )
  expect(
    (await screen.findByRole("link", { name: "Open design page →" })).getAttribute("href"),
  ).toBe("#/d/gx:map")
})

test("phone: a plain session's header has no design link", () => {
  render([session("s-2", "p")], "/agents/s-2", true, {}, false)
  expect(screen.queryByRole("link", { name: "Open design page →" })).toBeNull()
})

test("phone: a round shows the sheet beside the banner, with no sideways scroll", async () => {
  const round = [
    {
      label: "1",
      title: "Which?",
      body: "Which?",
      kind: "options",
      options: [{ id: "a", label: "A" }],
    },
  ] as unknown as SessionRoundCard[]
  const failure = { kind: "stalled", label: "Failure stalled", text: "" } as SessionFailure
  render(
    [session("s-1", "p", { failure })],
    "/agents/s-1",
    true,
    chatOf(chat({ questions: roundCards(round) })),
    false,
  )
  expect(await screen.findByRole("group", { name: "Questions" })).toBeTruthy()
  expect(screen.getByText("Failure stalled")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Screen" })).toBeTruthy()
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
    document.documentElement.clientWidth,
  )
})

test("phone: the empty panel's New chat button opens the form as a sheet", async () => {
  stubNewSession()
  render([session("s-1", "gx", { name: "plain" })], "/agents", true, entryOptions, false)
  fireEvent.click(screen.getByRole("button", { name: "New chat" }))
  const form = await screen.findByRole("dialog", { name: "New chat" })
  expect(within(form).queryByTestId("grab-handle")).toBeNull()
})

const STARRED = { url: "https://x.test/pr", label: "PR #481", starred: true }
const listed = (name = "Write code") =>
  session("s-1", "p", { name: "one", progress: { steps: [{ name, state: "current" }] } })

/** Opens a phone's chat that has a step list, and taps the line above the message box. */
async function openSteps(questions: QuestionCard[] = []) {
  // Without matchMedia the device is desktop.
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  // The closed choice belongs to the desktop column, so it must not matter here.
  localStorage.setItem("gx.chatProgress.closed.s-1", "1")
  const view = render(
    [listed()],
    "/agents/s-1",
    true,
    chatOf(chat({ links: [STARRED], questions })),
    false,
  )
  await screen.findByRole(questions.length ? "group" : "button", {
    name: questions.length ? "Questions" : "Links",
  })
  await screen.findByRole("textbox", {
    name: questions.length ? "Answer to question 1" : "Message",
  })
  expect(stepLine()).toBeTruthy()
  fireEvent.click(stepLine()!)
  return view
}
const stepLine = () => document.querySelector<HTMLElement>('[data-mock-part="step-strip"]')
const stepsSheet = () => screen.queryByRole("dialog", { name: "one" })
const focused = (el: () => Element) => waitFor(() => expect(document.activeElement).toBe(el()))

test("phone: the line opens the chat's steps sheet, which follows the list", async () => {
  const { setSessions } = await openSteps()
  const sheet = within(stepsSheet()!)
  expect(sheet.getByText("Progress · 0%")).toBeTruthy()
  expect(sheet.getByRole("listitem").textContent).toBe("▶Write code")
  expect(sheet.getByRole("link", { name: "PR #481" })).toBeTruthy()
  expect(sheet.getByRole("button", { name: "Remove progress" })).toBeTruthy()
  expect(sheet.getByRole("button", { name: "Close" })).toBeTruthy()

  setSessions([listed("Ship it")])
  expect(sheet.getByRole("listitem").textContent).toBe("▶Ship it")
})

test.each([
  ["Close", () => fireEvent.click(screen.getByRole("button", { name: "Close" }))],
  ["Escape", () => fireEvent.keyDown(document.body, { key: "Escape" })],
])("phone: %s closes the steps sheet and focuses the line", async (_name, close) => {
  await openSteps()
  close()
  expect(stepsSheet()).toBeNull()
  await focused(() => stepLine()!)
})

test("phone: the remove confirm leaves the steps sheet open, until the list goes", async () => {
  const { setSessions } = await openSteps()
  const trash = () => screen.getByRole("button", { name: "Remove progress" })
  const ask = async () => {
    fireEvent.click(trash())
    return await screen.findByRole("alertdialog", { name: "Remove progress?" })
  }
  const closed = () => waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())

  await ask()
  fireEvent.keyDown(document.body, { key: "Escape" })
  await closed()
  expect(stepsSheet()).toBeTruthy()

  fireEvent.click(within(await ask()).getByRole("button", { name: /^Cancel/ }))
  await closed()
  expect(stepsSheet()).toBeTruthy()
  await focused(trash)

  await ask()
  setSessions([{ ...listed(), progress: undefined }])
  await closed()
  expect(stepsSheet()).toBeNull()
  await focused(() => screen.getByRole("textbox", { name: "Message" }))
})

test.each<[string, QuestionCard[], () => Element]>([
  ["the message box", [], () => screen.getByRole("textbox", { name: "Message" })],
  [
    "the question card",
    [
      {
        id: "c1",
        source: "round",
        questions: [{ label: "1", title: "Which one?", body: "", kind: "text" }],
      },
    ],
    () => screen.getByRole("textbox", { name: "Answer to question 1" }),
  ],
])("phone: a list that goes closes the sheet and focuses %s", async (_name, cards, target) => {
  const { setSessions } = await openSteps(cards)
  setSessions([{ ...listed(), progress: undefined }])
  expect(stepsSheet()).toBeNull()
  expect(stepLine()).toBeNull()
  await focused(target)

  setSessions([listed()])
  expect(stepsSheet()).toBeNull()
})

test("phone: removing the progress leaves focus on the message box", async () => {
  let answer = () => {}
  const { setSessions } = await openSteps()
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise<Response>((done) => (answer = () => done(new Response("{}"))))),
  )
  fireEvent.click(screen.getByRole("button", { name: "Remove progress" }))
  const confirm = await screen.findByRole("alertdialog", { name: "Remove progress?" })
  fireEvent.click(within(confirm).getByRole("button", { name: /^Remove/ }))
  // The new list can arrive before the request answers, and the confirm returns focus after that.
  setSessions([{ ...listed(), progress: undefined }])
  await act(async () => answer())
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  await focused(() => screen.getByRole("textbox", { name: "Message" }))
})
