import { ChakraProvider } from "@chakra-ui/react"
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import {
  SessionNoticeNoComposerMarker,
  SessionNoticeUntrustedRead,
  type SessionInfo,
} from "../generated/server"
import { renderThemed } from "../ui/render"
import { system } from "../ui/theme"
import { noticeText, SessionNotices } from "./SessionNotices"

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const session = (notices: string[]): SessionInfo => ({
  id: "s-a",
  project: "gx",
  dir: "/x",
  harness: "claude",
  status: { state: "idle" },
  status_changed_at: new Date().toISOString(),
  run_started_at: new Date().toISOString(),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
  notices,
})

const both = [SessionNoticeUntrustedRead, SessionNoticeNoComposerMarker]
const untrusted = noticeText[SessionNoticeUntrustedRead]

const stubFetch = (status: number, body: string) => {
  const fetch = vi.fn(async (_url: string, _init?: RequestInit) => new Response(body, { status }))
  vi.stubGlobal("fetch", fetch)
  return fetch
}

const dismissFirst = () => fireEvent.click(screen.getAllByRole("button", { name: "Dismiss" })[0])

test("each kind shows its own fixed text", () => {
  expect(untrusted).not.toBe(noticeText[SessionNoticeNoComposerMarker])
  renderThemed(<SessionNotices session={session(both)} onScreen={() => {}} />)
  expect(screen.getByText(untrusted)).toBeTruthy()
  expect(screen.getByText(noticeText[SessionNoticeNoComposerMarker])).toBeTruthy()
})

test("only the missing input box notice offers Show screen", () => {
  const onScreen = vi.fn()
  renderThemed(<SessionNotices session={session(both)} onScreen={onScreen} />)
  expect(noticeText[SessionNoticeNoComposerMarker]).toContain("see the screen")
  expect(noticeText[SessionNoticeNoComposerMarker]).not.toContain("terminal")
  const buttons = screen.getAllByRole("button", { name: "Show screen" })
  expect(buttons).toHaveLength(1)
  expect(buttons[0].parentElement?.textContent).toContain(noticeText[SessionNoticeNoComposerMarker])
  fireEvent.click(buttons[0])
  expect(onScreen).toHaveBeenCalledTimes(1)
})

test("dismiss posts the id and kind, and the session data decides what shows", async () => {
  const fetch = stubFetch(200, "{}")
  const themed = (notices: string[]) => (
    <ChakraProvider value={system}>
      <SessionNotices session={session(notices)} onScreen={() => {}} />
    </ChakraProvider>
  )
  const view = render(themed(both))
  dismissFirst()
  await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
  const [url, init] = fetch.mock.calls[0]
  expect(url).toContain("/v1/sessions/dismiss-notice")
  expect(JSON.parse(init?.body as string)).toEqual({ id: "s-a", kind: SessionNoticeUntrustedRead })

  view.rerender(themed([SessionNoticeNoComposerMarker]))
  expect(screen.queryByText(untrusted)).toBeNull()
  view.rerender(themed(both))
  expect(screen.getByText(untrusted)).toBeTruthy()
})

test.each([
  ["a failed", 500, "disk full", "disk full"],
  ["a refused", 200, '{"refused":true,"message":"no session s-a"}', "no session s-a"],
])("%s dismiss keeps the notice and says why", async (_name, status, body, why) => {
  stubFetch(status, body)
  renderThemed(<SessionNotices session={session(both)} onScreen={() => {}} />)
  dismissFirst()
  expect((await screen.findByRole("alert")).textContent).toBe(why)
  expect(screen.getByText(untrusted)).toBeTruthy()
})

test("no notices, or an unknown kind, shows nothing", () => {
  renderThemed(<SessionNotices session={session(["from-the-future"])} onScreen={() => {}} />)
  expect(screen.queryByRole("status")).toBeNull()
})
