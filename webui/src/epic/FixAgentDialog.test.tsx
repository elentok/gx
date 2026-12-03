import { act, cleanup, screen, waitFor } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { BLOCKED_LOGINS, loginConnection, OPEN_LOGINS } from "../claude/claudeTestKit"
import { ConnectionContext, type Connection } from "../connection"
import type { FixAgentRequest } from "../generated/server"
import { focusTopDialog } from "../ui/modal/layers"
import { renderThemed } from "../ui/render"
import { FixAgentDialog } from "./FixAgentDialog"

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const dialogRouter = (request: FixAgentRequest) =>
  createMemoryRouter(
    [
      {
        path: "/",
        element: (
          <>
            <button type="button">outside</button>
            <FixAgentDialog prompt="fix it" request={request} onClose={() => {}} />
          </>
        ),
      },
    ],
    { initialEntries: ["/"] },
  )

test("focusTopDialog called from outside the dialog moves focus into the FixAgentDialog panel", () => {
  const state = {}
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
    refresh: () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={dialogRouter({})} />
    </ConnectionContext.Provider>,
  )

  const outside = screen.getByRole("button", { name: "outside" })
  outside.focus()
  expect(document.activeElement).toBe(outside)

  focusTopDialog(outside)

  const dialog = screen.getByRole("dialog", { name: "Fix it with an agent" })
  expect(dialog.contains(document.activeElement)).toBe(true)
})

async function renderGated(login: Parameters<typeof loginConnection>[0], harness = "claude") {
  vi.stubGlobal("fetch", async () => Response.json({ default: harness, projects: [] }))
  const conn = loginConnection(login)
  renderThemed(
    <conn.wrapper>
      <RouterProvider router={dialogRouter({ address: "gx:a/01" })} />
    </conn.wrapper>,
  )
  await act(async () => {})
  return conn
}
const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement

test.each(BLOCKED_LOGINS)(
  "%s disables Start gx agent, with the reason and its fix, and keeps Copy",
  async (login, title, fix) => {
    await renderGated(login)
    expect(button("Start gx agent").disabled).toBe(true)
    expect(screen.getByText(title)).toBeTruthy()
    expect(button(fix)).toBeTruthy()
    expect(button("Copy").disabled).toBe(false)
  },
)

test.each(OPEN_LOGINS)("a %s login leaves Start gx agent enabled", async (login) => {
  await renderGated(login)
  expect(button("Start gx agent").disabled).toBe(false)
})

test("a Codex project keeps Start gx agent enabled while Claude is logged out", async () => {
  await renderGated("logged-out", "codex")
  await waitFor(() => expect(button("Start gx agent").disabled).toBe(false))
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

test("Start gx agent turns off when the login blocks while the dialog is open", async () => {
  const conn = await renderGated("logged-in")
  conn.set("logged-out")
  await waitFor(() => expect(button("Start gx agent").disabled).toBe(true))
})
