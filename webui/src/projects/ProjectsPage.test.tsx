import { fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { App } from "../App"
import { readStoredProjects } from "../epics/storedProjects"
import type { ChecksStatus, ProjectChecks } from "../checks/status"
import type { ProjectInfo } from "../generated/server"
import type { Snapshot } from "../snapshot"
import { renderThemed } from "../ui/render"

const snapshot = {
  seq: 1,
  budget: {
    day: "",
    total: 0,
    soft_limit: 0,
    hard_limit: 0,
    budget_paused: false,
    hard_latched: false,
  },
  health: {
    cpu: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    memory: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    disk: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
  },
  tickets: [],
  pending: [],
  sessions: [],
  epics: [],
  recently_finished: [],
} as unknown as Snapshot

const list: ProjectInfo[] = [
  { name: "alpha", repo: "/home/me/alpha", tickets: {} },
  { name: "bravo", tickets: {} },
  { name: "scratch", built_in: true, tickets: {} },
]

const checksFor = (name: string, over: Partial<ProjectChecks> = {}): ProjectChecks => ({
  project: name,
  missing: false,
  trunk: "main",
  save_targets: ["repo", "project.json"],
  error: "",
  has_daily_check: false,
  affected_verify: "full",
  kinds: [],
  ...over,
})

const okStatus = (status: ChecksStatus) => () => new Response(JSON.stringify(status))

function renderProjects(
  answer: () => Response,
  answerChecks: () => Response = okStatus({ projects: [] }),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      if (init?.method === "POST") return new Response("{}")
      return String(url).includes("/checks/status") ? answerChecks() : answer()
    }),
  )
  window.location.hash = "#/projects"
  renderThemed(
    <App
      deps={{
        cache: { load: () => snapshot, save: () => {} },
        fetchSnapshot: async () => snapshot,
        openStream: () => new Promise(() => {}),
      }}
    />,
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
  window.location.hash = ""
})

test("rows show name and path in the server's order, with no path when there is no repo", async () => {
  renderProjects(() => new Response(JSON.stringify(list)))

  const rows = await screen.findAllByRole("button", { name: /alpha|bravo|scratch/ })
  expect(rows.map((r) => r.textContent)).toEqual([
    "alpha/home/me/alpha",
    "bravo",
    "scratchbuilt-in",
  ])
  expect(screen.getAllByText("built-in")).toHaveLength(1)
})

test("a slow load shows the loading state, then the rows", async () => {
  let release: () => void = () => {}
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (String(url).includes("/checks/status")) {
        return new Response(JSON.stringify({ projects: [] }))
      }
      await gate
      return new Response(JSON.stringify(list))
    }),
  )
  window.location.hash = "#/projects"
  renderThemed(
    <App
      deps={{
        cache: { load: () => snapshot, save: () => {} },
        fetchSnapshot: async () => snapshot,
        openStream: () => new Promise(() => {}),
      }}
    />,
  )

  expect(await screen.findByText("Loading projects")).toBeTruthy()
  release()
  expect(await screen.findByRole("button", { name: /alpha/ })).toBeTruthy()
  expect(screen.queryByText("Loading projects")).toBeNull()
})

test("a failed load shows the failure line and Retry loads again", async () => {
  let ok = false
  renderProjects(() =>
    ok ? new Response(JSON.stringify(list)) : new Response("", { status: 500 }),
  )

  expect(await screen.findByText("Could not load the projects")).toBeTruthy()
  ok = true
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(await screen.findByRole("button", { name: /alpha/ })).toBeTruthy()
})

test("a row click stores that one project as the Epics filter and opens /epics", async () => {
  renderProjects(() => new Response(JSON.stringify(list)))

  fireEvent.click(await screen.findByRole("button", { name: /bravo/ }))
  await waitFor(() => expect(window.location.hash).toBe("#/epics"))
  expect(readStoredProjects()).toEqual(["bravo"])
})

const projectsAnswer = () => new Response(JSON.stringify(list))

test("checks missing shows only for a missing project, opens the dialog and keeps /projects", async () => {
  renderProjects(
    projectsAnswer,
    okStatus({
      projects: [
        checksFor("alpha", { missing: true }),
        checksFor("bravo"),
        checksFor("scratch"),
        checksFor("ghost", { missing: true }),
      ],
    }),
  )

  const marks = await screen.findAllByText("checks missing")
  expect(marks).toHaveLength(1)
  expect(screen.getAllByText("built-in")).toHaveLength(1)
  fireEvent.click(marks[0])
  expect(await screen.findByRole("dialog", { name: "Set up checks · alpha" })).toBeTruthy()
  expect(window.location.hash).toBe("#/projects")
})

test("after a save the status is read again and the mark is gone", async () => {
  let reads = 0
  renderProjects(projectsAnswer, () => {
    reads++
    return new Response(
      JSON.stringify({ projects: [checksFor("alpha", { missing: reads === 1 })] }),
    )
  })

  fireEvent.click(await screen.findByText("checks missing"))
  fireEvent.click(await screen.findByRole("button", { name: "Keep gx defaults" }))
  await waitFor(() => expect(screen.queryByText("checks missing")).toBeNull())
  expect(reads).toBe(2)
})

test("a checks-status-only failure shows the rows with a note and Retry reads both again", async () => {
  let ok = false
  renderProjects(projectsAnswer, () =>
    ok
      ? new Response(JSON.stringify({ projects: [checksFor("alpha", { missing: true })] }))
      : new Response("", { status: 500 }),
  )

  expect(await screen.findByText("Could not load check status")).toBeTruthy()
  expect(screen.getByRole("button", { name: /alpha/ })).toBeTruthy()
  ok = true
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(await screen.findByText("checks missing")).toBeTruthy()
  expect(screen.queryByText("Could not load check status")).toBeNull()
})

test("a status error shows a checks error button and a tap shows the error text", async () => {
  renderProjects(
    projectsAnswer,
    okStatus({ projects: [checksFor("bravo", { error: "no git repo here" })] }),
  )

  const mark = await screen.findByRole("button", { name: "checks error" })
  expect(screen.queryByText("no git repo here")).toBeNull()
  fireEvent.click(mark)
  expect(screen.getByText("no git repo here")).toBeTruthy()
  expect(window.location.hash).toBe("#/projects")
})

test("the rows and marks wrap so a phone has no sideways scroll", async () => {
  renderProjects(projectsAnswer, okStatus({ projects: [checksFor("alpha", { missing: true })] }))

  const mark = await screen.findByText("checks missing")
  const line = mark.closest("button")!.parentElement!
  expect(getComputedStyle(line).flexWrap).toBe("wrap")
})

// The add flow: the list and the status answer from what was added, so a re-read shows it.
function renderAdding(add: ProjectInfo, result: object, missing: boolean) {
  let added = false
  let statusReads = 0
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const u = String(url)
      if (u.includes("/projects/folders"))
        return new Response(JSON.stringify({ home: "/home/me", entries: [] }))
      if (init?.method === "POST") {
        added = true
        return new Response(JSON.stringify(result))
      }
      if (u.includes("/checks/status")) {
        statusReads++
        return new Response(
          JSON.stringify({ projects: added ? [checksFor(add.name, { missing })] : [] }),
        )
      }
      return new Response(JSON.stringify(added ? [...list, add] : list))
    }),
  )
  window.location.hash = "#/projects"
  renderThemed(
    <App
      deps={{
        cache: { load: () => snapshot, save: () => {} },
        fetchSnapshot: async () => snapshot,
        openStream: () => new Promise(() => {}),
      }}
    />,
  )
  return { statusReads: () => statusReads }
}

async function submitAdd() {
  fireEvent.click(await screen.findByRole("button", { name: "Add project" }))
  await waitFor(() =>
    expect((screen.getByLabelText("Folder") as HTMLInputElement).value).toBe("/home/me/"),
  )
  fireEvent.click(screen.getByRole("button", { name: "Add" }))
}

test("a success closes the dialog, reads the list again and opens checks setup when missing", async () => {
  const fresh: ProjectInfo = { name: "fresh", repo: "/home/me/fresh", tickets: {} }
  const { statusReads } = renderAdding(fresh, { name: "fresh" }, true)

  await submitAdd()
  expect(await screen.findByRole("dialog", { name: "Set up checks · fresh" })).toBeTruthy()
  expect(screen.queryByRole("dialog", { name: "Add project" })).toBeNull()
  expect(screen.getByRole("button", { name: /^fresh/ })).toBeTruthy()
  expect(statusReads()).toBeGreaterThan(1)
})

test("a success with checks present opens no dialog", async () => {
  const fresh: ProjectInfo = { name: "fresh", repo: "/home/me/fresh", tickets: {} }
  renderAdding(fresh, { name: "fresh" }, false)

  await submitAdd()
  expect(await screen.findByRole("button", { name: /fresh/ })).toBeTruthy()
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("an already registered repo shows an already-added toast", async () => {
  renderAdding(list[0], { name: "alpha", existing: true }, false)

  await submitAdd()
  expect(await screen.findByText("already added as alpha")).toBeTruthy()
  expect(screen.queryByRole("dialog")).toBeNull()
})
