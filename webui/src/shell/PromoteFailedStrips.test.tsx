import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { UnfinishedPromote } from "../generated/initiative"
import { renderThemed } from "../ui/render"
import { toaster } from "../ui/toaster"
import { PromoteFailedStrips } from "./PromoteFailedStrips"

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.unstubAllGlobals()
})

const row = (name: string, error = "disk full"): UnfinishedPromote => ({
  address: `gx:${name}`,
  error,
  copy_path: `/copies/${name}`,
})

const failed = { reason: "promote-design-deleted", message: "disk full" }

function setup(rows: UnfinishedPromote[], answer: object = failed, path = "/epics") {
  const post = vi.fn(async (_url: string, _init?: RequestInit) => Response.json(answer))
  vi.stubGlobal("fetch", post)
  let state = {
    snapshot: { unfinished_promotes: rows },
    connected: true,
  } as unknown as ConnectionState
  const subs = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      subs.add(fn)
      return () => subs.delete(fn)
    },
  } as unknown as Connection
  const router = createMemoryRouter([{ path: "*", element: <PromoteFailedStrips /> }], {
    initialEntries: [path],
  })
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  const setRows = (next: UnfinishedPromote[]) =>
    act(() => {
      state = { ...state, snapshot: { unfinished_promotes: next } } as unknown as ConnectionState
      for (const fn of subs) fn()
    })
  return { router, post, setRows }
}

const notices = () => screen.queryAllByRole("status")
const tryAgain = (n = 0) =>
  within(notices()[n]).getByRole<HTMLButtonElement>("button", { name: /Try again/ })
const press = (button: HTMLElement) =>
  act(async () => {
    fireEvent.click(button)
  })
const at = ({ router }: ReturnType<typeof setup>) => [
  router.state.location.pathname,
  router.state.historyAction,
]

test("an unfinished promote shows its error, address, copy and Try again", () => {
  setup([row("a")])
  const notice = within(screen.getByRole("status"))
  expect(notice.getByText("disk full")).toBeTruthy()
  expect(notice.getByText("Initiative: gx:a")).toBeTruthy()
  expect(notice.getByText("Saved copy: /copies/a")).toBeTruthy()
  expect(tryAgain()).toBeTruthy()
})

test("each unfinished promote has its own notice", () => {
  setup([row("a"), row("b")])
  expect(notices()).toHaveLength(2)
})

test("a closed notice stays closed until its error changes", () => {
  const { setRows } = setup([row("a")])
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  setRows([row("a")])
  expect(notices()).toHaveLength(0)
  setRows([row("a", "permission denied")])
  expect(screen.getByText("permission denied")).toBeTruthy()
})

test("a finished promote removes its notice", () => {
  const { setRows } = setup([row("a")])
  expect(notices()).toHaveLength(1)
  setRows([])
  expect(notices()).toHaveLength(0)
})

test("Try again posts once and opens the new session", async () => {
  const page = setup([row("a")], { epic_created: true, session: { id: "s1" } })
  await press(tryAgain())
  expect(page.post).toHaveBeenCalledTimes(1)
  expect(page.post.mock.calls[0][0]).toBe("/v1/designs/promote-retry")
  expect(page.post.mock.calls[0][1]?.body).toBe(JSON.stringify({ epic: "gx:a" }))
  expect(at(page)).toEqual(["/agents/s1", "PUSH"])
})

test("a session that did not start opens the Initiative", async () => {
  const page = setup([row("a")], { epic_created: true, start_error: "no harness" })
  await press(tryAgain())
  expect(at(page)).toEqual(["/initiatives/gx:a", "PUSH"])
})

test("on the old Design page, Try again replaces that page", async () => {
  const page = setup([row("a")], { epic_created: true, session: { id: "s1" } }, "/d/gx:a")
  await press(tryAgain())
  expect(at(page)).toEqual(["/agents/s1", "REPLACE"])
})

test("a Try again that fails with the same error leaves the notice", async () => {
  const page = setup([row("a")])
  await press(tryAgain())
  expect(notices()).toHaveLength(1)
  expect(at(page)).toEqual(["/epics", "POP"])
})

test("two quick presses send one request, and another notice is not blocked", async () => {
  const { post } = setup([row("a"), row("b")])
  post.mockImplementation(() => new Promise<Response>(() => {}))
  const first = tryAgain()
  await act(async () => {
    fireEvent.click(first)
    fireEvent.click(first)
  })
  expect(post).toHaveBeenCalledTimes(1)
  await press(tryAgain(1))
  expect(post).toHaveBeenCalledTimes(2)
})
