import { fireEvent, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { renderThemed } from "../ui/render"
import { installAgentChatHooks } from "./agentChatTestKit"
import { chat, chatOf, session } from "./agentsTestKit"
import { ChatBody } from "./ChatBody"

installAgentChatHooks()
beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("{}")),
  )
})
afterEach(() => vi.unstubAllGlobals())

const listed = session("s-1", "p", {
  progress: { steps: [{ name: "Write code", state: "current", detail: "editing" }] },
})

function renderBody(condensed: boolean) {
  const state = {
    snapshot: { sessions: [listed] },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
    refresh: () => {},
  } as unknown as Connection
  const router = createMemoryRouter([
    {
      path: "/",
      element: (
        <ChatBody
          session={listed}
          fetchChat={chatOf(chat()).chat}
          condensed={condensed}
          header={({ links, progress }) => (
            <header>
              {links}
              {progress}
            </header>
          )}
        />
      ),
    },
  ])
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
}

const header = () => within(screen.getByRole("banner"))
const stepLine = () => document.querySelector<HTMLElement>('[data-mock-part="step-strip"]')
const column = () => document.querySelector('[data-mock-part="panel"]')

test("condensed at desktop width keeps the step list in the line and its sheet", async () => {
  renderBody(true)
  await screen.findByText("hello there")
  expect(header().getByRole("button", { name: "Links" })).toBeTruthy()
  expect(header().queryByRole("button", { name: "Hide progress" })).toBeNull()
  expect(column()).toBeNull()
  expect(stepLine()?.textContent).toBe("Write codeediting1 of 1")

  fireEvent.click(stepLine()!)
  expect(screen.getByRole("dialog").textContent).toContain("Write code")
  expect(column()).toBeNull()
})

test("not condensed keeps the Progress column and button", async () => {
  renderBody(false)
  await screen.findByText("hello there")
  expect(header().getByRole("button", { name: "Hide progress" })).toBeTruthy()
  expect(column()).toBeTruthy()
  expect(stepLine()).toBeNull()
})
