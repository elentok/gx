import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { COMMITS, filesForCommits, renderDiff } from "./renderDiff.testutil"

afterEach(cleanup)

vi.mock("@pierre/diffs/react", () => ({
  PatchDiff: (p: Record<string, unknown>) => (
    <div data-testid="pierre" data-patch={p.patch as string} />
  ),
}))

const noEpic = async () => ({ kind: "not-found" as const })
const EPIC = {
  kind: "ok" as const,
  detail: { slice_of: "gx:e", rows: [{ address: "gx:e-impl/03", title: "Add the thing" }] },
}

function open(truncated = false) {
  const fetchFiles = vi.fn(filesForCommits)
  const router = renderDiff("/diff?project=gx&base=main&tip=dev&epic=gx:e-impl", {
    diffFiles: fetchFiles,
    diffPatch: async () => "p",
    diffCommits: async () => ({ commits: COMMITS, truncated }),
    diffCommitPatches: async () => [],
    epic: (async () => EPIC) as never,
    archivedEpic: noEpic,
  })
  return { fetchFiles, router }
}
test("changing epic to one that has not answered drops the old titles and the Design row", async () => {
  const fetchEpic = async (address: string) =>
    address === "gx:e-impl" ? EPIC : new Promise<never>(() => {})
  const router = renderDiff("/diff?project=gx&base=main&tip=dev&epic=gx:e-impl", {
    diffFiles: filesForCommits,
    diffPatch: async () => "p",
    diffCommits: async () => ({ commits: COMMITS, truncated: false }),
    diffCommitPatches: async () => [],
    epic: fetchEpic as never,
    archivedEpic: noEpic,
  })
  await disclosure()
  fireEvent.click(toggle())
  await screen.findByText(/Add the thing/)
  expect(screen.getByText("Design")).toBeTruthy()
  await router.navigate("/diff?project=gx&base=main&tip=dev&epic=gx:other-impl")
  await screen.findByText(/Ticket 03/)
  expect(screen.queryByText(/Add the thing/)).toBeNull()
  expect(screen.queryByText("Design")).toBeNull()
})

test("removing epic drops the old titles and the Design row", async () => {
  const { router } = open()
  await disclosure()
  fireEvent.click(toggle())
  await screen.findByText(/Add the thing/)
  expect(screen.getByText("Design")).toBeTruthy()
  await router.navigate("/diff?project=gx&base=main&tip=dev")
  await screen.findByText(/Ticket 03/)
  expect(screen.queryByText(/Add the thing/)).toBeNull()
  expect(screen.queryByText("Design")).toBeNull()
})

const disclosure = () => screen.findByTestId("commits-disclosure")
const paths = () => screen.queryAllByTestId("tree-file").map((n) => n.textContent)
const toggle = () =>
  within(screen.getByTestId("commits-disclosure")).getByRole("button", { expanded: false })
const pick = (name: string | RegExp) =>
  fireEvent.click(within(screen.getByTestId("commits-disclosure")).getByRole("button", { name }))

const current = () =>
  within(screen.getByTestId("commits-disclosure")).getByRole("button", { current: true })

test("collapsed it reads 5 commits; opened it starts with All commits highlighted", async () => {
  open()
  const d = await disclosure()
  const header = toggle()
  expect(header.textContent).toContain("5 commits")
  expect(screen.queryByTestId("commits-narrowing")).toBeNull()
  expect(screen.queryByTestId("narrow-chip")).toBeNull()
  fireEvent.click(header)
  const rows = within(d).getAllByRole("button").slice(1)
  expect(rows[0].textContent).toBe("All commits5")
  expect(rows[1].textContent).toContain("Add the thing")
  expect(current().textContent).toBe("All commits5")
})

test("the row reads 1 commit for a single commit", async () => {
  renderDiff("/diff?project=gx&base=main&tip=dev", {
    diffFiles: filesForCommits,
    diffPatch: async () => "p",
    diffCommits: async () => ({ commits: COMMITS.slice(0, 1), truncated: false }),
    diffCommitPatches: async () => [],
    epic: noEpic as never,
    archivedEpic: noEpic,
  })
  await disclosure()
  expect(toggle().textContent).toContain("1 commit")
  expect(toggle().textContent).not.toContain("1 commits")
})

test("narrowing to a ticket, Design or Other commits filters the tree and highlights the row", async () => {
  const { fetchFiles } = open()
  await disclosure()
  fireEvent.click(toggle())
  pick("Add the thing 2")
  await waitFor(() =>
    expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "dev", ["c2", "c4"]),
  )
  await waitFor(() => expect(paths()).toHaveLength(1))
  expect(screen.queryByTestId("narrow-chip")).toBeNull()
  expect(current().textContent).toContain("Add the thing")
  pick("Design 1")
  await waitFor(() => expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "dev", ["c1"]))
  expect(current().textContent).toContain("Design")
  pick("Other commits 1")
  await waitFor(() => expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "dev", ["c5"]))
  await waitFor(() => expect(paths()).toHaveLength(0))
  expect(current().textContent).toContain("Other commits")
})

test("a single commit narrows to it; the merge commit is labelled", async () => {
  const { fetchFiles } = open()
  await disclosure()
  fireEvent.click(toggle())
  expect(screen.getByText("merge")).toBeTruthy()
  pick("Add b")
  await waitFor(() => expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "dev", ["c3"]))
  expect(current().textContent).toContain("Ticket 07")
})

test("All commits restores the full tree, clears the URL and takes the highlight", async () => {
  const { router } = open()
  await disclosure()
  fireEvent.click(toggle())
  await waitFor(() => expect(paths().length).toBeGreaterThan(1))
  const full = paths().length
  pick("Add b")
  await waitFor(() => expect(paths()).toHaveLength(1))
  expect(router.state.location.search).toContain("commits=")
  pick(/^All commits/)
  await waitFor(() => expect(paths()).toHaveLength(full))
  expect(router.state.location.search).not.toContain("commits=")
  expect(current().textContent).toBe("All commits5")
})

const WT = "/diff?project=gx&worktree=ticket:gx:e-impl/03"
function openWorktree(uncommitted: boolean) {
  const fetchFiles = vi.fn(filesForCommits)
  const router = renderDiff(WT, {
    diffFiles: fetchFiles,
    diffPatch: async () => "p",
    diffCommits: async () => ({ commits: COMMITS, truncated: false }),
    diffCommitPatches: async () => [],
    diffWorktree: async () => ({
      base_sha: "base1",
      base_label: "main@base1",
      head_sha: "head1",
      snapshot_sha: "snap1",
      uncommitted,
    }),
    epic: noEpic,
    archivedEpic: noEpic,
  })
  return { fetchFiles, router }
}
const rows = () => within(screen.getByTestId("commits-disclosure")).getAllByRole("button")

test("the caret points down closed and up open; the open list sits in a raised card", async () => {
  openWorktree(false)
  await disclosure()
  const button = toggle()
  expect(button.textContent).toContain("▾")
  expect(screen.queryByTestId("commits-list")).toBeNull()
  fireEvent.click(button)
  expect(button.textContent).toContain("▴")
  const card = screen.getByTestId("commits-list")
  expect(getComputedStyle(card).borderRadius).toBe("var(--chakra-radii-box)")
  expect(getComputedStyle(card).backgroundColor).toBe(getComputedStyle(button).backgroundColor)
})

test("with uncommitted changes the count includes the Uncommitted changes row, which ends the list", async () => {
  openWorktree(true)
  await disclosure()
  expect(toggle().textContent).toContain("6 commits")
  fireEvent.click(toggle())
  const last = rows()[rows().length - 1]
  expect(last.textContent).toBe("·······Uncommitted changes")
  expect(getComputedStyle(last).color).not.toBe(getComputedStyle(rows()[1]).color)
})

test("without uncommitted changes there is no such row", async () => {
  openWorktree(false)
  await disclosure()
  fireEvent.click(toggle())
  expect(screen.queryByText("Uncommitted changes")).toBeNull()
})

test("picking the row narrows to HEAD..snapshot with the fixed word, and All commits clears it", async () => {
  const { fetchFiles, router } = openWorktree(true)
  await disclosure()
  fireEvent.click(toggle())
  pick(/Uncommitted changes/)
  await waitFor(() => expect(fetchFiles).toHaveBeenLastCalledWith("gx", "head1", "snap1"))
  expect(router.state.location.search).toContain("commits=uncommitted")
  expect(current().textContent).toContain("Uncommitted changes")
  pick(/^All commits/)
  await waitFor(() => expect(router.state.location.search).not.toContain("commits="))
  expect(current().textContent).toBe("All commits5")
})

test("a truncated commit list says so in the disclosure", async () => {
  open(true)
  await disclosure()
  fireEvent.click(toggle())
  expect(screen.getByTestId("commits-truncated").textContent).toBe("Showing the first 500 commits")
})
