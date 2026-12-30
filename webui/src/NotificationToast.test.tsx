import { act, cleanup, fireEvent, renderHook, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type EventListener } from "./connection"
import { useChatOnScreen } from "./design/focus"
import { NotificationToast } from "./NotificationToast"
import { setTapRouter } from "./pwa/notificationTap"
import { renderThemed } from "./ui/render"
import { toaster } from "./ui/toaster"

afterEach(() => {
  cleanup()
  toaster.remove()
})

function setup() {
  const listeners = new Set<EventListener>()
  const conn = {
    onEvent: (l: EventListener) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <NotificationToast />
    </ConnectionContext.Provider>,
  )
  return (data: Record<string, unknown>, type = "notification-toast") =>
    act(() => {
      for (const l of listeners) l(undefined, type, data)
    })
}

test("shows the title and the body", async () => {
  const send = setup()
  send({ title: "Ticket paused", body: "Needs a look", path: "/t/p:e/01" })
  expect(await screen.findByText("Ticket paused")).toBeTruthy()
  expect(screen.getByText("Needs a look")).toBeTruthy()
})

test("Open navigates to a valid path", async () => {
  const navigate = vi.fn()
  const unset = setTapRouter({ navigate, state: { location: { pathname: "/" } } })
  const send = setup()
  send({ title: "Ticket paused", body: "b", path: "/t/p:e/01" })
  fireEvent.click(await screen.findByText("Open"))
  expect(navigate).toHaveBeenCalledWith("/t/p:e/01")
  unset()
})

test.each(["//x", "https://x", "", undefined])("path %j gives no Open action", async (path) => {
  const send = setup()
  send({ title: "Ticket paused", body: "b", path })
  expect(await screen.findByText("Ticket paused")).toBeTruthy()
  expect(screen.queryByText("Open")).toBeNull()
})

const routeAt = (pathname: string) =>
  setTapRouter({ navigate: vi.fn(), state: { location: { pathname } } })

test("a toast for the open page shows nothing", () => {
  const unset = routeAt("/agents/s1")
  const send = setup()
  send({ title: "Blocked: question", body: "b", path: "/agents/s1" })
  expect(toaster.getVisibleToasts()).toHaveLength(0)
  unset()
})

test("a toast for another page shows with Open", async () => {
  const unset = routeAt("/agents/s1")
  const send = setup()
  send({ title: "Blocked: question", body: "b", path: "/agents/s2" })
  expect(await screen.findByText("Open")).toBeTruthy()
  unset()
})

test("the open page comparison ignores query and hash", () => {
  const unset = routeAt("/d/x?view=chat")
  const send = setup()
  send({ title: "t", body: "b", path: "/d/x" })
  expect(toaster.getVisibleToasts()).toHaveLength(0)
  unset()
})

test("with no router the location hash is the open page", () => {
  setTapRouter(null)
  window.location.hash = "#/agents/s1?view=chat"
  const send = setup()
  send({ title: "t", body: "b", path: "/agents/s1" })
  expect(toaster.getVisibleToasts()).toHaveLength(0)
  window.location.hash = ""
})

test("a toast for the chat on screen on another route shows nothing", () => {
  const unset = routeAt("/presentations/gx:epic")
  const chat = renderHook(() => useChatOnScreen("s1"))
  const send = setup()

  send({ title: "Done", body: "b", path: "/agents/s1" })
  expect(toaster.getVisibleToasts()).toHaveLength(0)

  send({ title: "Done", body: "b", path: "/agents/s2" })
  expect(toaster.getVisibleToasts()).toHaveLength(1)

  chat.unmount()
  send({ title: "Done", body: "b", path: "/agents/s1" })
  expect(toaster.getVisibleToasts()).toHaveLength(2)
  unset()
})

test("an event with no title shows nothing", () => {
  const send = setup()
  send({ body: "b", path: "/" })
  expect(toaster.getVisibleToasts()).toHaveLength(0)
})

test("another event type shows nothing", () => {
  const send = setup()
  send({ title: "t" }, "ticket")
  expect(toaster.getVisibleToasts()).toHaveLength(0)
})

test("a toast with Open has a Dismiss button that closes it", async () => {
  const send = setup()
  send({ title: "Ticket paused", body: "b", path: "/t/p:e/01" })
  fireEvent.click(await screen.findByText("Dismiss"))
  await waitFor(() => expect(screen.queryByText("Ticket paused")).toBeNull())
})
