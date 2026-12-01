// @vitest-environment jsdom
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { MemoryRouter } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import canned from "../canned-detail.json"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FetchKept, PostFollowUp } from "../followups/followUpWrites"
import type { QueueResult, TicketDetail } from "../generated/server"
import { renderThemed } from "../ui/render"
import { TicketPage } from "./TicketPage"
import type { FetchDetail } from "./detail"

afterEach(cleanup)

const state = {
  connected: true,
  loadedOnce: true,
  tick: 0,
  snapshot: { tickets: [], epics: [] },
} as unknown as ConnectionState
const conn = {
  getState: () => state,
  subscribe: () => () => {},
  onEvent: () => () => {},
} as unknown as Connection

const detailOf = (address: string, status: string): TicketDetail => ({
  ...(canned as TicketDetail),
  title: "Flaky login test",
  address,
  status,
  epic: address.slice(0, address.lastIndexOf("/")),
  related: [],
  runs: [],
  rounds: [],
  chat: [],
  actions: [],
  permission: undefined,
})

const kept = {
  tickets: [
    { address: "gx:follow-ups/1048", title: "Other follow-up" },
    { address: "gx:web-ui/04", title: "Built later" },
  ],
}

function renderPage(
  address: string,
  status: string,
  post: PostFollowUp = async () => ({}) as QueueResult,
  fetchKept: FetchKept = async () => kept,
) {
  const fetchDetail: FetchDetail = async () => ({ kind: "ok", detail: detailOf(address, status) })
  renderThemed(
    <MemoryRouter>
      <ConnectionContext.Provider value={conn}>
        <TicketPage address={address} fetchDetail={fetchDetail} closeWrites={{ post, fetchKept }} />
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
}

const closeButton = () => screen.queryByRole("button", { name: "Close" })

test("Close shows on an open follow-up page only", async () => {
  renderPage("gx:follow-ups/9", "claimed")
  expect(await screen.findByRole("button", { name: "Close" })).toBeTruthy()
  cleanup()
  renderPage("gx:follow-ups/9", "done")
  await screen.findByText("Flaky login test")
  expect(closeButton()).toBeNull()
  cleanup()
  renderPage("gx:follow-ups/9", "cancelled")
  await screen.findByText("Flaky login test")
  expect(closeButton()).toBeNull()
  cleanup()
  renderPage("gx:demo/12", "open")
  await screen.findByText("Flaky login test")
  expect(closeButton()).toBeNull()
})

async function openDialog(post: PostFollowUp, fetchKept?: FetchKept) {
  renderPage("gx:follow-ups/9", "open", post, fetchKept)
  fireEvent.click(await screen.findByRole("button", { name: "Close" }))
  return within(screen.getByRole("dialog", { name: "Close follow-up" }))
}

test.each([
  ["Not worth it", "not-worth-it"],
  ["Already fixed", "fixed"],
  ["Obsolete", "obsolete"],
])("reason %s posts with the note", async (label, token) => {
  const post = vi.fn<PostFollowUp>(async () => ({}) as QueueResult)
  const dialog = await openDialog(post)
  expect(dialog.queryByPlaceholderText("Search tickets")).toBeNull()
  fireEvent.click(dialog.getByRole("radio", { name: label }))
  fireEvent.change(dialog.getByPlaceholderText("Note (optional)"), { target: { value: "why" } })
  fireEvent.click(dialog.getByRole("button", { name: "Close follow-up" }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      address: "gx:follow-ups/9",
      close_reason: token,
      note: "why",
    }),
  )
})

test("Duplicate cannot be sent until a row is picked, then posts its address", async () => {
  const post = vi.fn<PostFollowUp>(async () => ({}) as QueueResult)
  const dialog = await openDialog(post)
  fireEvent.click(dialog.getByRole("radio", { name: "Duplicate" }))
  const send = dialog.getByRole("button", { name: "Close follow-up" }) as HTMLButtonElement
  expect(send.disabled).toBe(true)
  fireEvent.change(await dialog.findByPlaceholderText("Search tickets"), {
    target: { value: "built" },
  })
  expect(dialog.queryByText("Other follow-up")).toBeNull()
  fireEvent.click(await dialog.findByText("Built later"))
  expect(dialog.getByText("web-ui/04")).toBeTruthy()
  expect(send.disabled).toBe(false)
  fireEvent.click(send)
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      address: "gx:follow-ups/9",
      close_reason: "duplicate",
      note: "",
      kept: "gx:web-ui/04",
    }),
  )
})

test("a refusal stays in the dialog", async () => {
  const post: PostFollowUp = async () =>
    ({ refused: true, reason: "not-open", message: "It is already closed." }) as QueueResult
  const dialog = await openDialog(post)
  fireEvent.click(dialog.getByRole("button", { name: "Close follow-up" }))
  expect((await dialog.findByRole("alert")).textContent).toContain("already closed")
  expect(screen.getByRole("dialog", { name: "Close follow-up" })).toBeTruthy()
})
