import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { EpicDetail } from "../generated/server"
import { appRoutes, type RouteFetchers } from "../routes"
import { renderThemed } from "../ui/render"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const prompt =
  "Show a map.\n\nImages:\n/data/tickets/demo/m/images/1.png\n/data/tickets/demo/m/images/2.png\n"
const links =
  "- [Pick](demo:m/01)\n- [Keep](issues/02-keep.md)\n- [Guide](https://example.com/guide)"

const map = (over: Partial<EpicDetail> = {}): EpicDetail => ({
  address: "demo:m",
  kind: "map",
  summary: "",
  done: 0,
  total: 1,
  agent_time: 0,
  cost_total: 0,
  stats: {},
  rows: [{ address: "demo:m/01", title: "row title", rendered_status: "done" }],
  queueable: false,
  queued: false,
  sections: [
    { heading: "Initial prompt", markdown: prompt },
    { heading: "Destination", markdown: "A **Map page**." },
    { heading: "Decisions so far", markdown: links },
  ],
  map: { address: "demo:m", archived: false },
  ...over,
})

type Answer = EpicDetail | "not-found" | "pending"

function render(path: string, answers: { live?: Answer; archived?: Answer }) {
  const state = {
    snapshot: { sessions: [], pending: [] },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  type Listener = (address: string, type: string) => void
  const listeners = new Set<Listener>()
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (l: Listener) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    refresh: () => {},
  } as unknown as Connection
  const fetcher = (side: "live" | "archived") => async () => {
    const a = answers[side] ?? "not-found"
    if (a === "pending") return new Promise<never>(() => {})
    return a === "not-found" ? { kind: "not-found" as const } : { kind: "ok" as const, detail: a }
  }
  const mapImages = vi.fn<NonNullable<RouteFetchers["mapImages"]>>(async () => ({
    kind: "ok",
    detail: [{ id: "1.png" }, { id: "2.png" }],
  }))
  const router = createMemoryRouter(
    appRoutes({
      epicList: async () => ({ epics: [], follow_ups: [] }),
      epic: fetcher("live"),
      archivedEpic: fetcher("archived"),
      mapImages,
    }),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  const publish = (address: string) =>
    act(() => {
      for (const l of listeners) l(address, "epic-changed")
    })
  return { router, mapImages, publish }
}

const headings = () => screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)
const body = () => document.querySelector<HTMLElement>('[data-mock-part="map-body"]')!
const hrefs = () => Array.from(body().querySelectorAll("a")).map((a) => a.getAttribute("href"))

test.each([
  ["/map/demo:m", "live"],
  ["/archive-map/demo:m", "archived"],
] as const)("%s renders every section in order with no ticket list", async (path, side) => {
  render(path, { [side]: map() })
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
  expect(headings()).toEqual(["Initial prompt", "Destination", "Decisions so far"])
  expect(body().querySelector("strong")?.textContent).toBe("Map page")
  expect(screen.queryByText("row title")).toBeNull()
  expect(document.title).toBe("m · Map · gx")
})

test("thumbnails replace the Images lines and a click opens the viewer at that image", async () => {
  const { mapImages } = render("/map/demo:m", { live: map() })
  const thumbs = await screen.findByRole("group", { name: "Images" })
  expect(body().textContent).toContain("Show a map.")
  expect(body().textContent).not.toContain("Images:")
  expect(body().textContent).not.toContain("/data/tickets")
  expect(mapImages).toHaveBeenCalledWith("demo:m", false)
  fireEvent.click(within(thumbs).getAllByRole("button")[1])
  const img = await screen.findByAltText("Image 2 of 2")
  expect(img.getAttribute("src")).toBe("/v1/designs/images/read?epic=demo%3Am&id=2.png")
})

test("an archived map loads the archived images", async () => {
  const { mapImages } = render("/archive-map/demo:m", { archived: map() })
  const thumbs = await screen.findByRole("group", { name: "Images" })
  expect(mapImages).toHaveBeenCalledWith("demo:m", true)
  expect(thumbs.querySelector("img")?.getAttribute("src")).toBe(
    "/v1/designs/images/read?epic=demo%3Am&id=1.png&archived=true",
  )
})

test("a live map links both ticket forms to the ticket page", async () => {
  render("/map/demo:m", { live: map() })
  await screen.findByRole("link", { name: "Pick" })
  expect(hrefs()).toEqual(["#/t/demo:m/01", "#/t/demo:m/02", "https://example.com/guide"])
})

test("an archived map shows both ticket forms as plain text", async () => {
  render("/archive-map/demo:m", { archived: map() })
  await screen.findByRole("link", { name: "Guide" })
  expect(hrefs()).toEqual(["https://example.com/guide"])
  expect(body().textContent).toContain("Pick")
  expect(body().textContent).toContain("Keep")
})

test("an event for the epic updates the open page", async () => {
  const answers: { live: Answer } = { live: map() }
  const { publish } = render("/map/demo:m", answers)
  await screen.findByRole("heading", { name: "Destination" })
  answers.live = map({ sections: [{ heading: "Notes", markdown: "fresh text" }] })
  publish("demo:m")
  await waitFor(() => expect(headings()).toEqual(["Notes"]))
})

test("shows the spinner before data", () => {
  render("/map/demo:m", { live: "pending" })
  expect(screen.getByRole("status", { name: "Loading map" })).toBeTruthy()
})

test.each([
  ["an unknown address", "not-found" as const],
  ["an epic with no map", map({ kind: "loop", map: undefined, sections: undefined })],
])("shows not-found for %s", async (_name, answer) => {
  render("/map/demo:m", { live: answer })
  expect(await screen.findByText("Map not found")).toBeTruthy()
})

test("an address with no map on its side opens the paired map", async () => {
  const { router } = render("/map/demo:m-impl", {
    live: map({
      address: "demo:m-impl",
      kind: "loop",
      sections: undefined,
      map: { address: "demo:m", archived: true },
    }),
    archived: map(),
  })
  expect(await screen.findByRole("heading", { name: "Destination" })).toBeTruthy()
  expect(router.state.location.pathname).toBe("/archive-map/demo:m")
})
