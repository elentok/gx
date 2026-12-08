import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import { roundCards } from "../design/roundFixture"
import type { SessionResult } from "../generated/server"
import {
  chat,
  installAgentChatHooks,
  pressed,
  render,
  round,
  segment,
  session,
  submitButton,
} from "./agentChatTestKit"

installAgentChatHooks()

test("a switch of views keeps the pick and the refusal message", async () => {
  const post = vi.fn(async () => ({ refused: true, message: "Not now." }) as SessionResult)
  render(session(), chat({ questions: roundCards(round()) }), post)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  await screen.findByRole("alert")
  fireEvent.click(segment("Chat"))
  expect(screen.getByText("hello there")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Submit" })).toBeNull()
  fireEvent.click(segment("Questions (1 of 1)"))
  expect(screen.getByRole("alert").textContent).toBe("Not now.")
  expect(submitButton().disabled).toBe(false)
  expect(screen.queryByText("hello there")).toBeNull()
})

test("a switch of views keeps a send that is in progress", async () => {
  const post = vi.fn(() => new Promise<SessionResult>(() => {}))
  render(session(), chat({ questions: roundCards(round()) }), post)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  fireEvent.click(segment("Chat"))
  fireEvent.click(segment("Questions (1 of 1)"))
  expect(submitButton().disabled).toBe(true)
  fireEvent.click(submitButton())
  expect(post).toHaveBeenCalledTimes(1)
})

test("a pick of Chat holds for its session and card only", async () => {
  const first = roundCards(round())
  const view = render(session(), chat({ questions: first }))
  await screen.findByText("Which way?")
  fireEvent.click(segment("Chat"))
  view.switchTo(session({ id: "s-b" }))
  expect(pressed(/^Questions/)).toBe("true")
  view.switchTo(session())
  expect(pressed("Chat")).toBe("true")
  view.rerender(chat({ questions: roundCards(round("Another way?")) }))
  expect(pressed(/^Questions/)).toBe("true")
  view.rerender(chat())
  expect(screen.queryByRole("group", { name: "View" })).toBeNull()
  expect(screen.getByText("hello there")).toBeTruthy()
})

test("the message list stays the same DOM node while a card arrives, changes and goes", async () => {
  const cards = roundCards(round())
  const view = render(session(), chat({ questions: cards }))
  await screen.findByText("Which way?")
  fireEvent.click(segment("Chat"))
  const message = screen.getByText("hello there")
  // The same card again, as a pick of Chat holds for one card.
  for (const questions of [[...cards], [], cards]) {
    view.rerender(chat({ questions }))
    expect(screen.getByText("hello there")).toBe(message)
  }
  expect(pressed("Chat")).toBe("true")
})

test("a stale refusal shows its message and keeps the draft", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "stale",
        message: "The question changed.",
      }) as SessionResult,
  )
  const refetch = vi.fn()
  render(session(), chat({ questions: roundCards(round()) }), post, refetch)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  expect((await screen.findByRole("alert")).textContent).toBe("The question changed.")
  expect(refetch).toHaveBeenCalled()
  expect(submitButton().disabled).toBe(false)
})

test("a new card id drops the draft", async () => {
  const state = { s: session(), post: vi.fn() }
  const first = roundCards(round())
  const view = render(state.s, chat({ questions: first }))
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  expect(submitButton().disabled).toBe(false)
  view.rerender(chat({ questions: roundCards(round("Another way?")) }))
  await screen.findByText("Another way?")
  expect(submitButton().disabled).toBe(true)
})

test("another chat with the same card id has its own draft", async () => {
  const view = render(session(), chat({ questions: roundCards(round()) }))
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  view.switchTo(session({ id: "s-b" }))
  expect(submitButton().disabled).toBe(true)
  view.switchTo(session())
  expect(submitButton().disabled).toBe(false)
})

test.each([
  ["refused", { refused: true, reason: "not-answerable", message: "too late" }],
  ["accepted", { refused: false }],
])("an older card's send that is %s late leaves the newer card alone", async (_how, result) => {
  let answer: (res: SessionResult) => void = () => {}
  const post = vi.fn(() => new Promise<SessionResult>((resolve) => (answer = resolve)))
  const newer = chat({ questions: roundCards(round("Another way?")) })
  const view = render(session(), chat({ questions: roundCards(round()) }), post)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  view.rerender(newer)
  await act(async () => answer(result as SessionResult))
  expect(screen.queryByRole("alert")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  expect(submitButton().disabled).toBe(false)
  // The pick on the newer card is still saved.
  cleanup()
  render(session(), newer)
  await screen.findByText("Another way?")
  expect(submitButton().disabled).toBe(false)
})
