import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createElement } from "react"
import { afterEach, expect, test, vi } from "vitest"
import type { DiffCommit, DiffRange, DiffWorktree } from "../generated/server"
import type { Device } from "../useWide"
import type {
  DiffFilesResult,
  FetchDiffCommitPatches,
  FetchDiffFiles,
  FetchDiffPatch,
  FetchDiffWorktree,
} from "./api"
import type { AddDiffComment } from "./commentsApi"
import { COMMITS, filesForCommits, renderDiff } from "./renderDiff.testutil"

afterEach(() => {
  pierre.hideAnnotations = false
  cleanup()
  vi.restoreAllMocks()
})

const range = (over: Partial<DiffRange> = {}): DiffRange => ({
  first_sha: "a",
  second_sha: "b",
  merge_base: "a",
  ...over,
})
const file = { path: "a.go", status: "M", added: 1, deleted: 0 }
const files = (n: number, over: Partial<DiffRange> = {}): DiffFilesResult => ({
  kind: "files",
  files: { ...range(over), files: Array.from({ length: n }, () => file) },
})

const pierre = vi.hoisted(() => ({
  last: undefined as Record<string, unknown> | undefined,
  /** The real library removes an annotation's row when it is far away. */
  hideAnnotations: false,
}))
// The real package defines the diffs-container element, which jsdom cannot construct.
vi.mock("@pierre/diffs", () => ({ registerCustomCSSVariableTheme: vi.fn() }))
vi.mock("@pierre/diffs/react", () => ({
  useVirtualizer: () => undefined,
  PatchDiff: (p: Record<string, unknown>) => {
    pierre.last = p
    const annotations = (p.lineAnnotations ?? []) as unknown[]
    const render = p.renderAnnotation as (a: unknown) => unknown
    // The real library draws into a shadow root; the page looks up the cursor's row there.
    return createElement(
      "diffs-container",
      {
        "data-testid": "pierre",
        "data-patch": p.patch as string,
        ref: (el: HTMLElement | null) => {
          if (!el || el.shadowRoot) return
          el.attachShadow({ mode: "open" }).innerHTML =
            `<div data-expand-index="1"><div role="button" data-expand-button data-expand-up></div><div role="button" data-expand-button data-expand-down></div></div>` +
            `<div data-additions>${[1, 2, 3, 4, 5].map((n) => `<span data-line="${n}"></span>`).join("")}</div>` +
            `<div data-unified>${[1, 2, 3, 4, 5].map((n) => `<span data-line="${n}" data-line-type="${n === 1 ? "context" : "change-addition"}"></span>`).join("")}</div>`
        },
      },
      pierre.hideAnnotations
        ? null
        : annotations.map((a, i) =>
            createElement("div", { key: i, "data-annotation": "" }, render(a) as never),
          ),
    )
  },
}))
const scrolls: unknown[] = []
HTMLElement.prototype.scrollIntoView = (o?: unknown) => void scrolls.push(o)

const noEpic = async () => ({ kind: "not-found" as const })

function render(
  path: string,
  fetchFiles: FetchDiffFiles,
  device?: Device,
  fetchPatch: FetchDiffPatch = async (_p, _a, _b, path) => `patch of ${path}`,
  extra: Parameters<typeof renderDiff>[1] = {},
) {
  return renderDiff(
    path,
    {
      diffFiles: fetchFiles,
      diffPatch: fetchPatch,
      diffCommits: async () => ({ commits: [], truncated: false }),
      epic: noEpic,
      archivedEpic: noEpic,
      ...extra,
    },
    device,
  )
}

const base = () => screen.findByRole("textbox", { name: "Base ref" }) as Promise<HTMLInputElement>
const tip = () => screen.getByRole("textbox", { name: "Tip ref" }) as HTMLInputElement
const OPEN = "/diff?project=gx&base=main&tip=dev"

const editLink = () => screen.getByRole("button", { name: "Edit refs" })
const openEdit = async () => {
  await screen.findByTestId("range-chip")
  fireEvent.click(editLink())
  return base()
}

test("the chip shows the URL refs; the edit link opens the inputs filled from them", async () => {
  render(
    OPEN,
    vi.fn(async () => files(2)),
  )
  expect((await screen.findByTestId("range-chip")).textContent).toBe("main→dev")
  expect(screen.queryByRole("textbox", { name: "Base ref" })).toBeNull()
  expect((await openEdit()).value).toBe("main")
  expect(tip().value).toBe("dev")
  expect((await screen.findByTestId("diff-counts")).textContent).toBe("2 files +2 −0")
  expect(screen.queryByRole("button", { name: /Apply|Reload/ })).toBeNull()
})

test("Esc and a second click on the edit link close the inputs and drop the typed text", async () => {
  render(OPEN, async () => files(1))
  const input = await openEdit()
  fireEvent.change(input, { target: { value: "typed" } })
  fireEvent.keyDown(input, { key: "Escape" })
  expect(screen.queryByRole("textbox", { name: "Base ref" })).toBeNull()
  expect((await screen.findByTestId("range-chip")).textContent).toBe("main→dev")
  expect((await openEdit()).value).toBe("main")
  fireEvent.change(tip(), { target: { value: "typed" } })
  fireEvent.click(editLink())
  expect(screen.queryByRole("textbox", { name: "Tip ref" })).toBeNull()
  await openEdit()
  expect(tip().value).toBe("dev")
})

test("the header holds the range chip, the signed counts and the toggle; no Prev, Next or subtitle", async () => {
  render(OPEN, async () => files(2))
  const counts = await screen.findByTestId("diff-counts")
  const header = screen.getByTestId("diff-header")
  expect(screen.getByTestId("range-chip").textContent).toBe("main→dev")
  expect(header.contains(screen.getByTestId("range-chip"))).toBe(true)
  expect(header.contains(counts)).toBe(true)
  expect(header.contains(screen.getByTestId("view-toggle"))).toBe(true)
  expect(screen.queryByRole("button", { name: /Prev|Next/ })).toBeNull()
  expect(screen.queryByTestId("page-header-subtitle")).toBeNull()
})

test("Enter writes the URL, asks with the typed refs and closes the inputs; no polling", async () => {
  const fetchFiles = vi.fn(async () => files(1))
  const router = render(OPEN, fetchFiles)
  const input = await openEdit()
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(1))
  fireEvent.change(input, { target: { value: "v1" } })
  expect(fetchFiles).toHaveBeenCalledTimes(1)
  fireEvent.keyDown(input, { key: "Enter" })
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(2))
  expect(fetchFiles).toHaveBeenLastCalledWith("gx", "v1", "dev")
  expect(router.state.location.search).toContain("base=v1")
  expect(screen.queryByRole("textbox", { name: "Base ref" })).toBeNull()
  await new Promise((r) => setTimeout(r, 50))
  expect(fetchFiles).toHaveBeenCalledTimes(2)
})

test("Enter in the tip input applies, and Enter with unchanged refs asks again", async () => {
  const fetchFiles = vi.fn(async () => files(1))
  render(OPEN, fetchFiles)
  await openEdit()
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(1))
  fireEvent.change(tip(), { target: { value: "v2" } })
  fireEvent.keyDown(tip(), { key: "Enter" })
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(2))
  expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "v2")
  await openEdit()
  fireEvent.keyDown(tip(), { key: "Enter" })
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(3))
  expect(screen.queryByRole("textbox", { name: "Tip ref" })).toBeNull()
})

test("nothing is fetched while a ref is empty", async () => {
  const fetchFiles = vi.fn(async () => files(1))
  render("/diff?project=gx&base=main", fetchFiles)
  await base()
  await new Promise((r) => setTimeout(r, 30))
  expect(fetchFiles).not.toHaveBeenCalled()
})

const notice = () => screen.findByTestId("notice")
const editable = () => {
  for (const name of ["Base ref", "Tip ref"]) {
    const input = screen.getByRole("textbox", { name }) as HTMLInputElement
    fireEvent.change(input, { target: { value: "zzz" } })
    expect(input.value).toBe("zzz")
  }
}

test("an unknown ref names the field, marks it invalid and stays editable", async () => {
  render(OPEN, async () => ({ kind: "unknown-ref", side: "second" }))
  const n = await notice()
  expect(n.textContent).toContain('Unknown ref "dev"')
  expect(n.textContent).toContain("Fix the ref with the edit link.")
  expect(n.textContent).not.toContain("Reload")
  expect(tip().getAttribute("aria-invalid")).toBe("true")
  expect((await base()).getAttribute("aria-invalid")).toBeNull()
  editable()
})

test("an empty range says No changes", async () => {
  render("/diff?project=gx&base=main&tip=main", async () => files(0))
  const n = await notice()
  expect(n.textContent).toContain("No changes")
  expect(n.textContent).toContain("Nothing differs between main and main.")
  await openEdit()
  editable()
})

test("no common history is a neutral notice like No changes", async () => {
  render(OPEN, async () => files(0, { no_common_history: true }))
  const n = await notice()
  expect(n.textContent).toContain("No common history")
  expect(n.getAttribute("data-tone")).toBe("muted")
  await openEdit()
  editable()
})

test("an epic with empty refs shows No diff recorded and fetches nothing", async () => {
  const fetchFiles = vi.fn(async () => files(1))
  render("/diff?project=gx&epic=gx:e", fetchFiles)
  const n = await notice()
  expect(n.textContent).toContain("No diff recorded")
  expect(n.textContent).toContain(
    "gx has no exact range for this epic. Type two refs to compare them.",
  )
  expect(n.getAttribute("data-tone")).toBe("waiting")
  expect(fetchFiles).not.toHaveBeenCalled()
  await base()
  editable()
})

test("unavailable commits show an amber notice in the same area", async () => {
  render(OPEN, async () => files(0, { commits_unavailable: true }))
  const n = await notice()
  expect(n.textContent).toContain("Commits not available in this clone")
  expect(n.textContent).toContain("Fetch them, then return to this window.")
  expect(n.textContent).not.toContain("Reload")
  expect(n.getAttribute("data-tone")).toBe("waiting")
  await openEdit()
  editable()
})

test("a failed load shows Could not load the diff; Try again calls the fetch again", async () => {
  const fetchFiles = vi.fn<FetchDiffFiles>(async () => {
    throw new Error("down")
  })
  render(OPEN, fetchFiles)
  const n = await notice()
  expect(n.textContent).toContain("Could not load the diff")
  expect(n.textContent).not.toContain("Reload")
  expect(n.getAttribute("data-tone")).toBe("deadlocked")
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(1))
  fireEvent.click(screen.getByRole("button", { name: "Try again" }))
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(2))
  await openEdit()
  editable()
})

const named = (...paths: string[]): DiffFilesResult => ({
  kind: "files",
  files: { ...range(), files: paths.map((path) => ({ ...file, path })) },
})
const TREE = () => named("README.md", "src/a.go", "src/b.go") // tree order: a.go, b.go, README.md
const selectedPath = () => screen.getByTestId("diff-area").getAttribute("data-file")
const press = (key: string, target: Element = document.body) => fireEvent.keyDown(target, { key })

test("n and p walk the visible rows with wrap-around and the file goes to the URL", async () => {
  const router = render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  expect(selectedPath()).toBe("src/a.go")
  press("n")
  await waitFor(() => {
    expect(selectedPath()).toBe("src/b.go")
    expect(router.state.location.search).toContain("file=src%2Fb.go")
  })
  press("n")
  await waitFor(() => expect(selectedPath()).toBe("README.md"))
  press("n")
  await waitFor(() => expect(selectedPath()).toBe("src/a.go"))
  press("p")
  await waitFor(() => expect(selectedPath()).toBe("README.md"))
})

test("a key pressed as soon as the diff area exists is handled", async () => {
  // The observer callback runs before React's passive effects, which findByTestId may not.
  const observer = new MutationObserver(() => {
    if (!screen.queryByTestId("diff-area")) return
    observer.disconnect()
    press("n")
  })
  observer.observe(document.body, { childList: true, subtree: true })
  render(OPEN, async () => TREE())
  await waitFor(() => expect(selectedPath()).toBe("src/b.go"))
})

const many = (n: number) => named(...Array.from({ length: n }, (_, i) => `f${i}.go`))
const filterBox = () => screen.queryByTestId("file-filter")

test("no filter and no heading at 15 files, a filter at 16", async () => {
  render(OPEN, async () => many(15))
  await screen.findByTestId("diff-area")
  expect(filterBox()).toBeNull()
  expect(screen.queryByTestId("files-heading")).toBeNull()
  cleanup()
  render(OPEN, async () => many(16))
  await screen.findByTestId("diff-area")
  expect(filterBox()).not.toBeNull()
})

test("/ shows the filter focused without typing a slash, and it stays", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  expect(filterBox()).toBeNull()
  press("/")
  const input = (await screen.findByTestId("file-filter")) as HTMLInputElement
  await waitFor(() => expect(document.activeElement).toBe(input))
  expect(input.value).toBe("")
  expect(screen.getByRole("searchbox", { name: "Filter files" })).toBe(input)
  fireEvent.change(input, { target: { value: "src" } })
  expect(screen.getAllByTestId("tree-file")).toHaveLength(2)
  fireEvent.keyDown(input, { key: "Escape" })
  expect(input.value).toBe("src")
  fireEvent.change(input, { target: { value: "a.go" } })
  expect(filterBox()).not.toBeNull()
})

test("/ in a focused text field shows nothing new, and a modifier does nothing", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  const edit = await openEdit()
  press("/", edit)
  expect(filterBox()).toBeNull()
  fireEvent.keyDown(document.body, { key: "/", ctrlKey: true })
  fireEvent.keyDown(document.body, { key: "/", metaKey: true })
  fireEvent.keyDown(document.body, { key: "/", altKey: true })
  expect(filterBox()).toBeNull()
})

test("the selected row is the only aria-selected one", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  const rows = screen.getAllByTestId("tree-file")
  expect(rows.map((r) => r.getAttribute("aria-selected"))).toEqual(["true", "false", "false"])
})

test("a filter narrows the walk and p/n do nothing while it has focus", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  press("/")
  const input = await screen.findByTestId("file-filter")
  fireEvent.change(input, { target: { value: "src" } })
  expect(screen.getAllByTestId("tree-file")).toHaveLength(2)
  press("n", input)
  expect(selectedPath()).toBe("src/a.go")
  press("n")
  await waitFor(() => expect(selectedPath()).toBe("src/b.go"))
})

test("a filter that matches nothing selects no file and says so", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  press("/")
  fireEvent.change(await screen.findByTestId("file-filter"), { target: { value: "zzzz" } })
  expect(selectedPath()).toBeNull()
  expect(screen.getByTestId("no-files").textContent).toBe("No files in this selection.")
  expect(screen.getByTestId("file-tree").textContent).toBe('No files match "zzzz".')
  expect(screen.queryByTestId("file-path")).toBeNull()
})

test("the selected file is in the URL and a fresh render from that URL picks it", async () => {
  render(`${OPEN}&file=src%2Fb.go`, async () => TREE())
  await screen.findByTestId("diff-area")
  expect(selectedPath()).toBe("src/b.go")
  cleanup()
  render(`${OPEN}&file=nope.go`, async () => TREE())
  await screen.findByTestId("diff-area")
  expect(selectedPath()).toBe("src/a.go")
})

test("on a phone the Files, Diff and Comments tabs show one pane each and picking a file opens Diff", async () => {
  render(OPEN, async () => TREE(), "phone")
  const files = await screen.findByRole("tab", { name: "Files 3" })
  expect(screen.getByRole("tab", { name: "Diff" })).toBeTruthy()
  expect(screen.queryByTestId("diff-area")).toBeNull()
  fireEvent.click(files)
  fireEvent.click(screen.getAllByTestId("tree-file")[1])
  expect(await screen.findByTestId("diff-area")).toBeTruthy()
  expect(screen.queryByTestId("file-tree")).toBeNull()
  expect(screen.getByRole("tab", { name: "Diff" }).getAttribute("aria-selected")).toBe("true")
  fireEvent.click(screen.getByRole("tab", { name: "Files 3" }))
  expect(screen.getByTestId("file-tree")).toBeTruthy()
})

test("desktop has a Files / Comments tablist and no Files / Diff pair", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("diff-area")
  expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual(["Files 3", "Comments 0"])
  expect(screen.queryByRole("tab", { name: "Diff" })).toBeNull()
})

test("the Split/Unified switch is in the header", async () => {
  render(OPEN, async () => files(1))
  await screen.findByTestId("range-chip")
  const toggle = screen.getByTestId("view-toggle")
  expect(screen.getByTestId("diff-header").contains(toggle)).toBe(true)
  expect(screen.getByRole("button", { name: "Unified" }).getAttribute("aria-pressed")).toBe("true")
  fireEvent.click(screen.getByRole("button", { name: "Split" }))
  expect(screen.getByRole("button", { name: "Split" }).getAttribute("aria-pressed")).toBe("true")
})

test("the Wrap switch is in the header, off by default, and turns on Pierre's wrap overflow", async () => {
  localStorage.removeItem("gx.diff.wrap")
  render(OPEN, async () => files(1))
  await screen.findByTestId("range-chip")
  const toggle = screen.getByTestId("wrap-toggle")
  expect(screen.getByTestId("diff-header").contains(toggle)).toBe(true)
  expect(toggle.getAttribute("aria-pressed")).toBe("false")
  const overflow = () => (pierre.last?.options as { overflow: string } | undefined)?.overflow
  await waitFor(() => expect(overflow()).toBe("scroll"))
  fireEvent.click(toggle)
  expect(toggle.getAttribute("aria-pressed")).toBe("true")
  await waitFor(() => expect(overflow()).toBe("wrap"))
  expect(localStorage.getItem("gx.diff.wrap")).toBe("1")
  localStorage.removeItem("gx.diff.wrap")
})

const style = () => (pierre.last?.options as { diffStyle: string } | undefined)?.diffStyle

test("the selected file's patch is fetched alone, by the resolved SHAs", async () => {
  const fetchPatch = vi.fn<FetchDiffPatch>(async (_p, _a, _b, path) => `patch of ${path}`)
  render(OPEN, async () => TREE(), undefined, fetchPatch)
  const body = await screen.findByTestId("pierre")
  expect(body.getAttribute("data-patch")).toBe("patch of src/a.go")
  expect(fetchPatch).toHaveBeenCalledTimes(1)
  expect(fetchPatch).toHaveBeenCalledWith("gx", "a", "b", "src/a.go")
  press("n")
  await waitFor(() =>
    expect(screen.getByTestId("pierre").getAttribute("data-patch")).toBe("patch of src/b.go"),
  )
  expect(fetchPatch).toHaveBeenCalledTimes(2)
  expect(screen.getAllByTestId("file-card")).toHaveLength(1)
})

test("a failed patch shows a retry that fetches again", async () => {
  const fetchPatch = vi
    .fn<FetchDiffPatch>()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValue("ok")
  render(OPEN, async () => files(1), undefined, fetchPatch)
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }))
  expect((await screen.findByTestId("pierre")).getAttribute("data-patch")).toBe("ok")
  expect(fetchPatch).toHaveBeenCalledTimes(2)
})

test("a plain file's path line shows the path only, with no status or counts", async () => {
  render(OPEN, async () => TREE())
  const line = await screen.findByTestId("file-path")
  expect(line.textContent).toBe("src/a.go")
  expect(screen.queryByTestId("file-status")).toBeNull()
})

test("a renamed file shows both paths in its path line", async () => {
  const renamed: DiffFilesResult = {
    kind: "files",
    files: { ...range(), files: [{ ...file, path: "new.go", old_path: "old.go", status: "R" }] },
  }
  render(OPEN, async () => renamed)
  const line = await screen.findByTestId("file-path")
  expect(line.textContent).toBe("old.go → new.go")
})

test("large, generated and binary files get a path line and no body or fetch", async () => {
  const fetchPatch = vi.fn<FetchDiffPatch>(async () => "x")
  const flagged: DiffFilesResult = {
    kind: "files",
    files: { ...range(), files: [{ ...file, path: "big.go", large: true }] },
  }
  render(OPEN, async () => flagged, undefined, fetchPatch)
  expect((await screen.findByTestId("file-path")).textContent).toBe("big.go")
  expect(screen.getByRole("button", { name: "Load diff" })).toBeTruthy()
  expect(screen.queryByTestId("pierre")).toBeNull()
  expect(fetchPatch).not.toHaveBeenCalled()
})

test("unified by default, and the switch changes the view and survives a file change", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  expect(style()).toBe("unified")
  fireEvent.click(screen.getByRole("button", { name: "Split" }))
  await waitFor(() => expect(style()).toBe("split"))
  press("n")
  await waitFor(() =>
    expect(screen.getByTestId("pierre").getAttribute("data-patch")).toBe("patch of src/b.go"),
  )
  expect(style()).toBe("split")
  cleanup()
  localStorage.clear()
  render(OPEN, async () => TREE(), "phone")
  fireEvent.click((await screen.findAllByTestId("tree-file"))[0])
  await screen.findByTestId("pierre")
  expect(style()).toBe("unified")
})

test("a picked view is remembered by the next render, in either direction", async () => {
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  fireEvent.click(screen.getByRole("button", { name: "Split" }))
  await waitFor(() => expect(style()).toBe("split"))
  cleanup()
  pierre.last = undefined
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  expect(style()).toBe("split")
  fireEvent.click(screen.getByRole("button", { name: "Unified" }))
  await waitFor(() => expect(style()).toBe("unified"))
  cleanup()
  pierre.last = undefined
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  expect(style()).toBe("unified")
})

test("a junk stored view renders unified, and nothing is written on mount", async () => {
  localStorage.setItem("gx.diff.view", "sideways")
  const setItem = vi.spyOn(Storage.prototype, "setItem")
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  expect(style()).toBe("unified")
  expect(setItem).not.toHaveBeenCalled()
})

test("an unreadable store renders unified and the switch still works", async () => {
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new Error("blocked")
  })
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("blocked")
  })
  render(OPEN, async () => TREE())
  await screen.findByTestId("pierre")
  expect(style()).toBe("unified")
  fireEvent.click(screen.getByRole("button", { name: "Split" }))
  await waitFor(() => expect(style()).toBe("split"))
})

const NARROW = "/diff?project=gx&base=main&tip=dev&epic=gx:e-impl"
const commitsOf = async () => ({ commits: COMMITS, truncated: false })
const patchesOf = vi.fn<FetchDiffCommitPatches>(async (_p, _a, _b, path, shas) =>
  COMMITS.filter((c) => shas.includes(c.sha) && c.files.includes(path)).map((c) => ({
    sha: c.sha,
    subject: c.subject,
    patch: `${c.sha} of ${path}`,
  })),
)
const narrowedRender = (path: string, over: Parameters<typeof renderDiff>[1] = {}) =>
  render(path, filesForCommits, undefined, undefined, {
    diffCommits: commitsOf,
    diffCommitPatches: patchesOf,
    ...over,
  })

test("a narrowed selected file shows one patch per commit in order, each under its subject, with no expand rows", async () => {
  narrowedRender(`${NARROW}&commits=c2,c4&file=src%2Fa.go`)
  await waitFor(() => expect(screen.getAllByTestId("pierre")).toHaveLength(2))
  expect(screen.getAllByTestId("commit-patch-label").map((l) => l.textContent)).toEqual([
    "Add a",
    "Fix a",
  ])
  expect(screen.getAllByTestId("pierre").map((p) => p.getAttribute("data-patch"))).toEqual([
    "c2 of src/a.go",
    "c4 of src/a.go",
  ])
  expect(pierre.last?.options).not.toHaveProperty("loadDiffFiles")
  expect(patchesOf).toHaveBeenLastCalledWith("gx", "a", "b", "src/a.go", ["c2", "c4"])
})

test("a narrowing that matches no returned commit shows an empty tree and says why", async () => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&commits=zzz`, fetchFiles, undefined, undefined, { diffCommits: commitsOf })
  expect((await screen.findByTestId("narrow-notice")).textContent).toBe(
    "No commits of this ticket in this range",
  )
  expect(screen.queryAllByTestId("tree-file")).toHaveLength(0)
  expect(fetchFiles).not.toHaveBeenCalledWith("gx", "main", "dev", expect.anything())
  cleanup()
  render(`${NARROW}&commits=zzz`, fetchFiles, undefined, undefined, {
    diffCommits: async () => ({ commits: COMMITS, truncated: true }),
  })
  expect((await screen.findByTestId("narrow-notice")).textContent).toBe(
    "Showing the first 500 commits",
  )
})

test("the narrowing survives a render from the URL and the header counts commits", async () => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&commits=c3`, fetchFiles, undefined, undefined, { diffCommits: commitsOf })
  await waitFor(() => expect(screen.getAllByTestId("tree-file")).toHaveLength(1))
  expect(fetchFiles).toHaveBeenCalledWith("gx", "main", "dev", ["c3"])
  expect(screen.queryByTestId("narrow-chip")).toBeNull()
  fireEvent.click(screen.getByRole("button", { expanded: false, name: /commits$/ }))
  expect(screen.getByRole("button", { current: true }).textContent).toContain("Ticket 07")
  expect(screen.getByTestId("diff-counts").textContent).toMatch(/^1 files /)
})

test("a ticket key narrows to that ticket's commits and highlights its row", async () => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&ticket=gx:e-impl/03`, fetchFiles, undefined, undefined, {
    diffCommits: commitsOf,
  })
  await waitFor(() => expect(screen.getAllByTestId("tree-file")).toHaveLength(1))
  expect(fetchFiles).toHaveBeenCalledWith("gx", "main", "dev", ["c2", "c4"])
  fireEvent.click(screen.getByRole("button", { expanded: false, name: /commits$/ }))
  expect(screen.getByRole("button", { current: true }).textContent).toContain("Ticket 03")
})

/** A squash commit of the given tickets of gx:e-impl; `sha` is one `filesForCommits` knows. */
const squashOf = (...ids: string[]): DiffCommit => ({
  ...COMMITS[1],
  ticket: undefined,
  subject: "e-impl: The epic",
  squashed_tickets: ids.map((id) => `gx:e-impl/${id}`),
})

test.each([
  ["a squash commit names it", "03", [squashOf("03", "07")]],
  ["a squash and a later commit name it", "03", [squashOf("03", "07"), COMMITS[3]]],
  ["no line in a squashed range names it", "09", [squashOf("03", "07")]],
  ["a squash with one ticket line names another", "09", [squashOf("03")]],
])("a ticket key shows the whole diff when %s", async (_name, id, commits) => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&ticket=gx:e-impl/${id}`, fetchFiles, undefined, undefined, {
    diffCommits: async () => ({ commits, truncated: false }),
  })
  await waitFor(() => expect(screen.getAllByTestId("tree-file")).toHaveLength(3))
  expect(screen.queryByTestId("narrow-notice")).toBeNull()
  fireEvent.click(screen.getByRole("button", { expanded: false, name: /commits?$/ }))
  expect(screen.getByRole("button", { current: true }).textContent).not.toContain("Ticket")
})

test("a ticket with only separate commits after another ticket's squash stays narrowed", async () => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&ticket=gx:e-impl/03`, fetchFiles, undefined, undefined, {
    diffCommits: async () => ({ commits: [squashOf("07", "08"), COMMITS[3]], truncated: false }),
  })
  await waitFor(() => expect(screen.getAllByTestId("tree-file")).toHaveLength(1))
  expect(fetchFiles).toHaveBeenCalledWith("gx", "main", "dev", ["c4"])
})

const focus = () => act(() => void window.dispatchEvent(new Event("focus")))
const treePaths = () => screen.getAllByTestId("tree-file").map((n) => n.textContent)

test("focus asks again with the same refs; nothing is fetched without it or while a ref is empty", async () => {
  const fetchFiles = vi.fn(async () => files(1))
  const fetchCommits = vi.fn(async () => ({ commits: [], truncated: false }))
  render(OPEN, fetchFiles, undefined, undefined, { diffCommits: fetchCommits })
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(1))
  await new Promise((r) => setTimeout(r, 30))
  expect(fetchFiles).toHaveBeenCalledTimes(1)
  focus()
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(2))
  expect(fetchFiles).toHaveBeenLastCalledWith("gx", "main", "dev")
  expect(fetchCommits).toHaveBeenCalledTimes(2)
  cleanup()
  const none = vi.fn(async () => files(1))
  render("/diff?project=gx&base=main", none)
  focus()
  await new Promise((r) => setTimeout(r, 30))
  expect(none).not.toHaveBeenCalled()
})

test("a focus refetch keeps the tree node and the open commit list, with no loader", async () => {
  let paths = ["a.go", "b.go"]
  const fetchFiles = vi.fn(async () => named(...paths))
  render(OPEN, fetchFiles, undefined, undefined, { diffCommits: commitsOf })
  await screen.findByTestId("diff-area")
  fireEvent.click(screen.getByRole("button", { expanded: false, name: /commits$/ }))
  const tree = screen.getByTestId("file-tree")
  paths = ["a.go", "b.go", "c.go"]
  focus()
  expect(screen.queryByText("Loading diff")).toBeNull()
  await waitFor(() => expect(treePaths()).toHaveLength(3))
  expect(screen.getByTestId("file-tree")).toBe(tree)
  expect(screen.queryByText("Loading diff")).toBeNull()
  expect(screen.getByRole("button", { expanded: true, name: /commits$/ })).toBeTruthy()
})

test("a refetch keeps the selected file when listed and falls back to the first when gone", async () => {
  let paths = ["a.go", "b.go"]
  render(`${OPEN}&file=b.go`, async () => named(...paths))
  await screen.findByTestId("diff-area")
  expect(selectedPath()).toBe("b.go")
  focus()
  await waitFor(() => expect(selectedPath()).toBe("b.go"))
  paths = ["c.go", "d.go"]
  focus()
  await waitFor(() => expect(selectedPath()).toBe("c.go"))
})

test("a refetch sends the commits= narrowing again and keeps its row highlighted", async () => {
  const fetchFiles = vi.fn(filesForCommits)
  render(`${NARROW}&commits=c3`, fetchFiles, undefined, undefined, { diffCommits: commitsOf })
  await waitFor(() => expect(screen.getAllByTestId("tree-file")).toHaveLength(1))
  fireEvent.click(screen.getByRole("button", { expanded: false, name: /commits$/ }))
  const narrowedCalls = () => fetchFiles.mock.calls.filter((c) => c[3]?.join() === "c3").length
  expect(narrowedCalls()).toBe(1)
  focus()
  await waitFor(() => expect(narrowedCalls()).toBe(2))
  expect(screen.getByRole("button", { current: true }).textContent).toContain("Ticket 07")
})

test("a failed refetch keeps the old tree", async () => {
  const fetchFiles = vi.fn<FetchDiffFiles>().mockResolvedValueOnce(named("a.go", "b.go"))
  render(OPEN, fetchFiles)
  await screen.findByTestId("diff-area")
  fetchFiles.mockRejectedValueOnce(new Error("boom"))
  focus()
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledTimes(2))
  await new Promise((r) => setTimeout(r, 30))
  expect(treePaths()).toHaveLength(2)
  expect(screen.queryByTestId("notice")).toBeNull()
})

test("an older refetch that answers last does not replace the newer list", async () => {
  const answers: Array<(r: DiffFilesResult) => void> = []
  const fetchFiles = vi.fn<FetchDiffFiles>().mockResolvedValueOnce(named("a.go"))
  render(OPEN, fetchFiles)
  await screen.findByTestId("diff-area")
  fetchFiles.mockImplementation(() => new Promise((r) => answers.push(r)))
  focus()
  focus()
  await waitFor(() => expect(answers).toHaveLength(2))
  await act(async () => answers[1](named("new.go")))
  await waitFor(() => expect(treePaths()).toEqual(["new.go+1"]))
  await act(async () => answers[0](named("old.go", "older.go")))
  expect(treePaths()).toEqual(["new.go+1"])
})

const WORKTREE = "/diff?project=p&worktree=ticket:gx:e-impl/03&base=x&tip=y"
const snap = (n: number): DiffWorktree => ({
  base_sha: "base1",
  base_label: "main@base1",
  head_sha: `head${n}`,
  snapshot_sha: `snap${n}`,
  uncommitted: true,
})

test("worktree mode: the chip names target and base, and every call gets the route's SHAs", async () => {
  const fetchWorktree = vi.fn<FetchDiffWorktree>(async () => snap(1))
  const fetchFiles = vi.fn<FetchDiffFiles>(async () => named("a.go"))
  const fetchCommits = vi.fn(async () => ({ commits: [], truncated: false }))
  const fetchPatch = vi.fn<FetchDiffPatch>(async () => "patch")
  render(WORKTREE, fetchFiles, undefined, fetchPatch, {
    diffWorktree: fetchWorktree,
    diffCommits: fetchCommits,
  })
  const chip = await screen.findByTestId("range-chip")
  await waitFor(() => expect(chip.textContent).toBe("Worktree · gx:e-impl/03 since main@base1"))
  expect(screen.queryByRole("textbox")).toBeNull()
  expect(screen.queryByRole("button", { name: "Edit refs" })).toBeNull()
  await screen.findByTestId("diff-area")
  expect(fetchWorktree).toHaveBeenCalledWith("p", "ticket:gx:e-impl/03")
  expect(fetchFiles).toHaveBeenCalledWith("p", "base1", "snap1")
  expect(fetchCommits).toHaveBeenCalledWith("p", "base1", "head1")
  await waitFor(() => expect(fetchPatch).toHaveBeenCalled())
  expect(fetchPatch).toHaveBeenCalledWith("p", "a", "b", "a.go")
})

test("worktree mode: narrowing to Uncommitted changes asks files for HEAD and the snapshot, and a rerender from the URL keeps it", async () => {
  const fetchFiles = vi.fn<FetchDiffFiles>(async (_p, first) =>
    first === "head1" ? named("only-uncommitted.go") : named("a.go", "b.go"),
  )
  render(`${WORKTREE}&commits=uncommitted`, fetchFiles, undefined, undefined, {
    diffWorktree: async () => snap(1),
  })
  await waitFor(() => expect(treePaths()).toEqual(["only-uncommitted.go+1"]))
  expect(fetchFiles).toHaveBeenCalledWith("p", "head1", "snap1")
})

test("worktree mode: skipped untracked files show a notice and the tracked files stay", async () => {
  render(WORKTREE, async () => named("a.go"), undefined, undefined, {
    diffWorktree: async () => ({ ...snap(1), left_out: 3 }),
  })
  const notice = await screen.findByTestId("notice")
  expect(notice.textContent).toContain(
    "Untracked files not shown (3). Add them to .gitignore or commit them.",
  )
  await waitFor(() => expect(treePaths()).toEqual(["a.go+1"]))
})

test("worktree mode: an empty answer says No changes since the base; ref mode keeps its text", async () => {
  render(WORKTREE, async () => files(0), undefined, undefined, {
    diffWorktree: async () => snap(1),
  })
  expect((await screen.findByTestId("notice")).textContent).toContain("No changes since main@base1")
  cleanup()
  render(OPEN, async () => files(0))
  expect((await screen.findByTestId("notice")).textContent).toContain(
    "Nothing differs between main and dev.",
  )
})

test("worktree mode: a no-worktree reason shows an empty state naming the target and fetches nothing", async () => {
  const fetchFiles = vi.fn<FetchDiffFiles>(async () => named("a.go"))
  const fetchCommits = vi.fn(async () => ({ commits: [], truncated: false }))
  render(WORKTREE, fetchFiles, undefined, undefined, {
    diffWorktree: async () => ({ reason: "no_worktree" }),
    diffCommits: fetchCommits,
  })
  const notice = await screen.findByTestId("notice")
  expect(notice.getAttribute("data-kind")).toBe("no-worktree")
  expect(notice.textContent).toContain("gx:e-impl/03")
  await new Promise((r) => setTimeout(r, 30))
  expect(fetchFiles).not.toHaveBeenCalled()
  expect(fetchCommits).not.toHaveBeenCalled()
})

test("worktree mode: the chip and the empty state show the target label, not the id", async () => {
  const chat = "/diff?project=p&worktree=chat:abc123&base=x&tip=y"
  render(
    chat,
    vi.fn<FetchDiffFiles>(async () => named("a.go")),
    undefined,
    undefined,
    {
      diffWorktree: async () => ({ ...snap(1), target_label: "my chat" }),
      diffCommits: async () => ({ commits: [], truncated: false }),
    },
  )
  const chip = await screen.findByTestId("range-chip")
  await waitFor(() => expect(chip.textContent).toBe("Worktree · my chat since main@base1"))
  cleanup()
  render(
    chat,
    vi.fn<FetchDiffFiles>(async () => named("a.go")),
    undefined,
    undefined,
    {
      diffWorktree: async () => ({ reason: "no_worktree", target_label: "my chat" }),
    },
  )
  const notice = await screen.findByTestId("notice")
  expect(notice.textContent).toContain("my chat")
  expect(notice.textContent).not.toContain("abc123")
})

test("worktree mode: focus calls the worktree route again and the files follow the new SHAs", async () => {
  let n = 1
  const fetchWorktree = vi.fn<FetchDiffWorktree>(async () => snap(n))
  const fetchFiles = vi.fn<FetchDiffFiles>(async (_p, _a, second) =>
    second === "snap1" ? named("a.go") : named("a.go", "b.go"),
  )
  render(WORKTREE, fetchFiles, undefined, undefined, { diffWorktree: fetchWorktree })
  await waitFor(() => expect(treePaths()).toHaveLength(1))
  n = 2
  focus()
  await waitFor(() => expect(treePaths()).toHaveLength(2))
  expect(fetchWorktree).toHaveBeenCalledTimes(2)
  expect(fetchFiles).toHaveBeenLastCalledWith("p", "base1", "snap2")
})

test("worktree mode: a refetch with new SHAs keeps the page, the open commits row and the file on screen", async () => {
  let n = 1
  let release: (r: DiffFilesResult) => void = () => {}
  const fetchFiles = vi.fn<FetchDiffFiles>(async (_p, _a, second) =>
    second === "snap1"
      ? named("a.go", "b.go")
      : new Promise<DiffFilesResult>((resolve) => {
          release = resolve
        }),
  )
  render(`${WORKTREE}&file=b.go`, fetchFiles, undefined, undefined, {
    diffWorktree: async () => snap(n),
    diffCommits: commitsOf,
  })
  await waitFor(() => expect(treePaths()).toHaveLength(2))
  fireEvent.click(await screen.findByRole("button", { expanded: false, name: /commits$/ }))
  n = 2
  focus()
  await waitFor(() => expect(fetchFiles).toHaveBeenCalledWith("p", "base1", "snap2"))
  expect(screen.queryByRole("status", { name: "Loading diff" })).toBeNull()
  expect(treePaths()).toHaveLength(2)
  expect(screen.getByRole("button", { expanded: true, name: /commits$/ })).toBeTruthy()
  expect(selectedPath()).toBe("b.go")
  await act(async () => release(named("a.go", "b.go", "c.go")))
  await waitFor(() => expect(treePaths()).toHaveLength(3))
  expect(screen.getByRole("button", { expanded: true, name: /commits$/ })).toBeTruthy()
})

test("the filter counts the unfiltered list: shown when a link narrows 20 files to 3, not for 10", async () => {
  const fetchFiles = vi.fn<FetchDiffFiles>(async (_p, _a, _b, shas) => (shas ? many(3) : many(20)))
  narrowedRender(`${NARROW}&commits=c3`, { diffFiles: fetchFiles })
  await waitFor(() => expect(treePaths()).toHaveLength(3))
  expect(filterBox()).not.toBeNull()
  cleanup()
  render(OPEN, async () => many(10))
  await screen.findByTestId("diff-area")
  expect(filterBox()).toBeNull()
})

// Cursor keys. The diff body is faked, so the page's data attributes and the hint bar are the view.
const PATCH = ["@@ -1,3 +1,4 @@", " ctx1", "-old2", "+new2", "+new3", " ctx4", ""].join("\n")
const cursor = () => screen.getByTestId("diff-area").getAttribute("data-cursor")
const anchor = () => screen.getByTestId("diff-area").getAttribute("data-range-anchor")
const hintMode = () => screen.getByTestId("diff-hints").getAttribute("data-mode")
const withPatch = async () => PATCH
const cursorPage = async (patch: FetchDiffPatch = withPatch, tree = TREE) => {
  const router = render(OPEN, async () => tree(), undefined, patch)
  await screen.findByTestId("diff-hints")
  return router
}

test("j and k and the arrows move the cursor from the first row, and stop at the ends", async () => {
  await cursorPage()
  expect(cursor()).toBe("0:new:1")
  press("j")
  expect(cursor()).toBe("0:old:2")
  press("ArrowDown")
  expect(cursor()).toBe("0:new:2")
  press("k")
  expect(cursor()).toBe("0:old:2")
  press("ArrowUp")
  press("k")
  expect(cursor()).toBe("0:new:1")
  expect(anchor()).toBeNull()
})

test("v starts a range, j and k and Shift+j extend it, Esc and v end it, and the hints follow", async () => {
  await cursorPage()
  expect(hintMode()).toBe("diff")
  expect(screen.getByTestId("diff-hints").textContent).toContain("expand or load")
  const diffHints = screen.getByTestId("diff-hints").textContent ?? ""
  expect(diffHints).toContain("Shift+jShift+kextend")
  expect(diffHints).toContain("previous or next comment")
  press("j")
  press("j")
  press("v")
  expect(hintMode()).toBe("range")
  expect(anchor()).toBe("0:new:2")
  press("j")
  press("J")
  expect(cursor()).toBe("0:new:4")
  press("k")
  expect(cursor()).toBe("0:new:3")
  press("Escape")
  expect(hintMode()).toBe("diff")
  expect(anchor()).toBeNull()
  press("v")
  press("v")
  expect(hintMode()).toBe("diff")
  press("K")
  expect(hintMode()).toBe("range")
  expect(cursor()).toBe("0:new:2")
})

// The body sets what `o` runs in an effect, which can lag the rows. Its scroll to the cursor row
// runs in the same commit's effects, so it shows that `o` is ready.
const gapPage = async (gap: string) => {
  scrolls.length = 0
  await cursorPage(async () => gap)
  await waitFor(() => expect(scrolls).not.toHaveLength(0))
}

test("after o expands a gap, j and k stop on the gap's lines", async () => {
  const gap = ["@@ -1,1 +1,1 @@", " a", "@@ -5,1 +5,1 @@", " e", ""].join("\n")
  await gapPage(gap)
  press("o")
  press("j")
  expect(cursor()).toBe("0:new:2")
  press("j")
  press("j")
  expect(cursor()).toBe("0:new:4")
  press("j")
  expect(cursor()).toBe("0:new:5")
  press("k")
  expect(cursor()).toBe("0:new:4")
})

test("a gap of more than one chunk opens a chunk at a time, and the rows match", async () => {
  const gap = ["@@ -1,1 +1,1 @@", " a", "@@ -251,1 +251,1 @@", " z", ""].join("\n")
  await gapPage(gap)
  press("o")
  press("j")
  expect(cursor()).toBe("0:new:151")
  for (let i = 0; i < 99; i++) press("j")
  expect(cursor()).toBe("0:new:250")
  press("j")
  expect(cursor()).toBe("0:new:251")
})

test("a range stops at a row of the other side", async () => {
  await cursorPage()
  press("v")
  press("j")
  expect(cursor()).toBe("0:new:1")
  expect(hintMode()).toBe("range")
})

test("a range stops at the edge of its part in a narrowed view", async () => {
  const part = ["@@ -1,1 +1,2 @@", " ctx", "+add", ""].join("\n")
  narrowedRender(`${NARROW}&commits=c2,c4&file=src%2Fa.go`, {
    diffCommitPatches: async () => [
      { sha: "c2", subject: "Add a", patch: part },
      { sha: "c4", subject: "Fix a", patch: part },
    ],
  })
  await screen.findByTestId("diff-hints")
  press("v")
  press("j")
  press("j")
  expect(cursor()).toBe("0:new:2")
  press("Escape")
  press("j")
  expect(cursor()).toBe("1:new:1")
})

test("a range stops at 200 rows and the hint bar says so", async () => {
  const long = ["@@ -0,0 +1,250 @@", ...Array.from({ length: 250 }, (_, i) => `+l${i}`), ""].join(
    "\n",
  )
  await cursorPage(async () => long)
  press("v")
  for (let i = 0; i < 199; i++) press("j")
  expect(cursor()).toBe("0:new:200")
  expect(screen.queryByText("Range limit: 200 lines")).toBeNull()
  press("j")
  expect(cursor()).toBe("0:new:200")
  expect(screen.getByText("Range limit: 200 lines")).toBeTruthy()
})

type Selection = { start: number; end: number; side: string; endSide: string }
const dragTo = (start: number, end: number) => {
  const o = pierre.last?.options as { onLineSelectionChange: (r: Selection) => void }
  act(() => o.onLineSelectionChange({ start, end, side: "additions", endSide: "additions" }))
}

test("a mouse drag moves the cursor and the range on every move", async () => {
  await cursorPage()
  dragTo(2, 3)
  expect(anchor()).toBe("0:new:2")
  expect(cursor()).toBe("0:new:3")
  dragTo(2, 4)
  expect(cursor()).toBe("0:new:4")
  expect(hintMode()).toBe("range")
  expect(pierre.last?.options).toMatchObject({
    unsafeCSS: expect.stringContaining('[data-line="4"]'),
  })
})

test("a drag past 200 rows is clamped to 200 and the hint bar says so", async () => {
  const long = ["@@ -0,0 +1,250 @@", ...Array.from({ length: 250 }, (_, i) => `+l${i}`), ""].join(
    "\n",
  )
  await cursorPage(async () => long)
  dragTo(1, 250)
  expect(anchor()).toBe("0:new:1")
  expect(cursor()).toBe("0:new:200")
  expect(screen.getByText("Range limit: 200 lines")).toBeTruthy()
})

test.each([
  ["a binary file", { path: "a.bin", binary: true }],
  ["a collapsed file", { path: "a.go", large: true }],
])("%s has no cursor, no hint bar, and j and k do nothing", async (_n, over) => {
  const flagged: DiffFilesResult = {
    kind: "files",
    files: { ...range(), files: [{ ...file, ...over }] },
  }
  render(OPEN, async () => flagged)
  await screen.findByTestId("file-path")
  press("j")
  press("k")
  expect(cursor()).toBeNull()
  expect(anchor()).toBeNull()
  expect(screen.queryByTestId("diff-hints")).toBeNull()
})

test("keys in a text box, with Ctrl, Meta or Alt, or over a modal move nothing", async () => {
  await cursorPage(withPatch, () => many(16))
  const box = screen.getByTestId("file-filter") as HTMLInputElement
  box.focus()
  press("j", box)
  expect(cursor()).toBe("0:new:1")
  for (const mod of ["ctrlKey", "metaKey", "altKey"])
    fireEvent.keyDown(document.body, { key: "j", [mod]: true })
  expect(cursor()).toBe("0:new:1")
  const modal = document.body.appendChild(document.createElement("div"))
  modal.setAttribute("role", "dialog")
  press("j")
  press("n")
  expect(cursor()).toBe("0:new:1")
  expect(selectedPath()).toBe("f0.go")
  modal.remove()
  press("j")
  expect(cursor()).toBe("0:old:2")
})

test("Enter and Space on a button, a link or a tab move nothing", async () => {
  await cursorPage()
  for (const key of ["Enter", " "]) {
    for (const tag of ["button", "a"]) {
      const el = document.body.appendChild(document.createElement(tag))
      press(key, el)
      el.remove()
    }
  }
  expect(cursor()).toBe("0:new:1")
})

test("a file opened with n or p starts on its first row", async () => {
  await cursorPage()
  press("j")
  press("j")
  press("n")
  await waitFor(() => expect(selectedPath()).toBe("src/b.go"))
  await waitFor(() => expect(cursor()).toBe("0:new:1"))
  press("j")
  press("p")
  await waitFor(() => expect(selectedPath()).toBe("src/a.go"))
  await waitFor(() => expect(cursor()).toBe("0:new:1"))
})

test("the cursor survives a worktree refetch and moves to the nearest row of its side", async () => {
  const two = ["@@ -1,1 +1,4 @@", " ctx", "+n2", "+n3", "+n4", ""].join("\n")
  const one = ["@@ -1,1 +1,2 @@", " ctx", "+n2", ""].join("\n")
  let n = 1
  render(
    WORKTREE,
    async () => ({
      kind: "files",
      files: { ...range({ second_sha: `b${n}` }), files: [{ ...file, path: "a.go" }] },
    }),
    undefined,
    async (_p, _a, second) => (second === "b1" ? two : one),
    { diffWorktree: async () => snap(n) },
  )
  await screen.findByTestId("diff-hints")
  press("j")
  press("j")
  press("j")
  expect(cursor()).toBe("0:new:4")
  n = 2
  focus()
  await waitFor(() => expect(screen.getByTestId("pierre").getAttribute("data-patch")).toBe(one))
  await waitFor(() => expect(cursor()).toBe("0:new:2"))
})

test("a worktree refetch scrolls the cursor row into view, after the new patch has drawn, and then stops scrolling", async () => {
  const two = ["@@ -1,1 +1,4 @@", " ctx", "+n2", "+n3", "+n4", ""].join("\n")
  const one = ["@@ -1,1 +1,2 @@", " ctx", "+n2", ""].join("\n")
  let n = 1
  render(
    WORKTREE,
    async () => ({
      kind: "files",
      files: { ...range({ second_sha: `b${n}` }), files: [{ ...file, path: "a.go" }] },
    }),
    undefined,
    async (_p, _a, second) => (second === "b1" ? two : one),
    { diffWorktree: async () => snap(n) },
  )
  await screen.findByTestId("diff-hints")
  press("j")
  press("j")
  await waitFor(() => expect(cursor()).toBe("0:new:3"))
  scrolls.length = 0
  press("j")
  await waitFor(() => expect(scrolls).toEqual([{ block: "nearest" }]))
  n = 2
  focus()
  await waitFor(() => expect(screen.getByTestId("pierre").getAttribute("data-patch")).toBe(one))
  await waitFor(() => expect(cursor()).toBe("0:new:2"))
  // The cursor row follows the refetch (a pass for the held row, then one for the nearest row),
  // and nothing scrolls again once the cursor has settled.
  await waitFor(() => expect(scrolls.length).toBeGreaterThanOrEqual(2))
  const settled = scrolls.length
  // Only now: waitFor polls on real timers.
  vi.useFakeTimers()
  try {
    await vi.advanceTimersByTimeAsync(100)
    expect(scrolls).toHaveLength(settled)
  } finally {
    vi.useRealTimers()
  }
})

test("the pane pads its scroll by the path line's height, and drops it with the card", async () => {
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(42)
  render(OPEN, async () => TREE())
  const padding = () => getComputedStyle(screen.getByTestId("diff-pane")).scrollPaddingTop
  await waitFor(() => expect(padding()).toBe("42px"))
  press("/")
  fireEvent.change(await screen.findByTestId("file-filter"), { target: { value: "zzzz" } })
  expect(screen.queryByTestId("file-path")).toBeNull()
  expect(padding()).toBe("")
})

// Comment box. The faked library draws the one annotation the page asks for, so the box is the view.
const saved = { kind: "saved" as const, comment: {} as never }
const boxPage = async (add: AddDiffComment = vi.fn(async () => saved)) => {
  render(OPEN, async () => TREE(), undefined, withPatch, { diffAddComment: add })
  await screen.findByTestId("diff-hints")
  return add
}
const boxText = () => screen.getByRole("textbox", { name: /^Comment on/ }) as HTMLTextAreaElement
const typed = (text: string) => fireEvent.change(boxText(), { target: { value: text } })
const ctrlEnter = () => fireEvent.keyDown(boxText(), { key: "Enter", ctrlKey: true })

test("the hint bar shows the writing hints while a draft is open", async () => {
  await boxPage()
  press("j")
  press("c")
  const hints = screen.getByTestId("diff-hints")
  expect(hints.getAttribute("data-mode")).toBe("writing")
  expect(hints.textContent).toContain("Ctrl+Enter")
  fireEvent.keyDown(document.activeElement as Element, { key: "Escape" })
  expect(screen.getByTestId("diff-hints").getAttribute("data-mode")).toBe("diff")
})

test("c and Enter each open a labelled box naming file, side and lines; Esc drops the draft", async () => {
  await boxPage()
  expect(pierre.last?.lineAnnotations).toEqual([])
  expect(screen.queryByTestId("comment-box")).toBeNull()
  press("j")
  press("j")
  press("c")
  expect(screen.getByRole("textbox", { name: "Comment on src/a.go, new side, line 2" })).toBe(
    document.activeElement,
  )
  expect(pierre.last?.lineAnnotations).toEqual([
    { side: "additions", lineNumber: 2, metadata: null },
  ])
  fireEvent.keyDown(document.activeElement as Element, { key: "Escape" })
  expect(screen.queryByTestId("comment-box")).toBeNull()
  press("Enter")
  expect(boxText().labels?.[0]?.textContent).toContain("Comment on src/a.go")
})

test("Ctrl+Enter posts the lines and quoted lines recorded at open; blank text posts nothing", async () => {
  const add = await boxPage()
  press("j")
  press("j")
  press("v")
  press("j")
  press("c")
  typed("  ")
  ctrlEnter()
  expect(add).not.toHaveBeenCalled()
  typed("  looks wrong ")
  ctrlEnter()
  await waitFor(() => expect(screen.queryByTestId("comment-box")).toBeNull())
  expect(add).toHaveBeenCalledTimes(1)
  expect(add).toHaveBeenCalledWith({
    project: "gx",
    target: "refs",
    first: "main",
    second: "dev",
    path: "src/a.go",
    side: "new",
    startLine: 2,
    endLine: 3,
    quoted: ["new2", "new3"],
    text: "looks wrong",
  })
})

test("a refusal shows its reason under the text and keeps the draft", async () => {
  await boxPage(vi.fn(async () => ({ kind: "refused" as const, reason: "comment too long" })))
  press("c")
  typed("hello")
  ctrlEnter()
  await screen.findByText("comment too long")
  expect(boxText().value).toBe("hello")
})

test("a refetch that removes the draft's lines keeps the text, and a save posts the lines recorded at open", async () => {
  const two = ["@@ -1,1 +1,4 @@", " ctx", "+n2", "+n3", "+n4", ""].join("\n")
  const one = ["@@ -1,1 +1,2 @@", " ctx", "+n2", ""].join("\n")
  const add = vi.fn(async () => saved)
  let n = 1
  render(
    WORKTREE,
    async () => ({
      kind: "files",
      files: { ...range({ second_sha: `b${n}` }), files: [{ ...file, path: "a.go" }] },
    }),
    undefined,
    async (_p, _a, second) => (second === "b1" ? two : one),
    { diffWorktree: async () => snap(n), diffAddComment: add },
  )
  await screen.findByTestId("diff-hints")
  press("j")
  press("j")
  press("j")
  press("c")
  typed("keep me")
  n = 2
  focus()
  await waitFor(() => expect(screen.getByTestId("pierre").getAttribute("data-patch")).toBe(one))
  // Line 4 is gone: the box sits at the end of the file's rows and still holds the text.
  await waitFor(() =>
    expect(pierre.last?.lineAnnotations).toEqual([
      { side: "additions", lineNumber: 2, metadata: null },
    ]),
  )
  expect(boxText().value).toBe("keep me")
  ctrlEnter()
  await waitFor(() => expect(add).toHaveBeenCalled())
  expect(add).toHaveBeenCalledWith(
    expect.objectContaining({
      target: "ticket:gx:e-impl/03",
      startLine: 4,
      endLine: 4,
      quoted: ["n4"],
      text: "keep me",
    }),
  )
})

test("a draft stays when its file is switched away and comes back", async () => {
  await boxPage()
  press("c")
  typed("kept")
  press("n", document.body)
  await waitFor(() => expect(selectedPath()).toBe("src/b.go"))
  expect(screen.queryByTestId("comment-box")).toBeNull()
  press("p")
  await waitFor(() => expect(selectedPath()).toBe("src/a.go"))
  await screen.findByTestId("comment-box")
  expect(boxText().value).toBe("kept")
})

test("a mouse-down on the box padding is prevented, a redrawn row focuses the text again, and a textarea's keys miss the page", async () => {
  await boxPage()
  press("c")
  typed("draft")
  expect(fireEvent.mouseDown(screen.getByTestId("comment-box"))).toBe(false)
  expect(fireEvent.mouseDown(boxText())).toBe(true)
  const before = cursor()
  fireEvent.keyDown(boxText(), { key: "j" })
  expect(cursor()).toBe(before)

  pierre.hideAnnotations = true
  press("j")
  await waitFor(() => expect(screen.queryByTestId("comment-box")).toBeNull())
  // With the row away, review keys act on the diff.
  expect(cursor()).not.toBe(before)
  pierre.hideAnnotations = false
  press("c")
  await screen.findByTestId("comment-box")
  expect(boxText().value).toBe("draft")
  expect(boxText()).toBe(document.activeElement)
})

// Saved cards. The Comment answer is stubbed; the faked library draws each annotation the page hands it.
const savedComment = (over: Record<string, unknown> = {}) => ({
  id: "k",
  target: "epic:gx:e-impl",
  path: "src/a.go",
  side: "new",
  startLine: 2,
  endLine: 3,
  quoted: [],
  text: "check this",
  createdAt: "",
  ...over,
})
const cardPage = (path: string, ...comments: Record<string, unknown>[]) =>
  render(path, filesForCommits, undefined, withPatch, {
    diffCommits: commitsOf,
    diffCommitPatches: async (_p, _a, _b, _path, shas) =>
      shas.map((sha) => ({ sha, subject: `s ${sha}`, patch: PATCH })),
    diffComments: async () => ({ targets: [{ key: "k", label: "", comments: comments as never }] }),
  })
const FILE = "&file=src%2Fa.go"
const cards = () => screen.queryAllByTestId("comment-card")
const settle = () => new Promise((r) => setTimeout(r, 50))

test("a commit Comment draws on its commit's part only, never on the whole range", async () => {
  cardPage(`${NARROW}&commits=c2,c4${FILE}`, savedComment({ commit: "c4" }))
  await waitFor(() => expect(cards()).toHaveLength(1))
  const parts = screen.getAllByTestId("commit-patch")
  expect(parts[1].querySelector('[data-testid="comment-card"]')).not.toBeNull()
  expect(parts[0].querySelector('[data-testid="comment-card"]')).toBeNull()
  expect(pierre.last?.lineAnnotations).toEqual([
    { side: "additions", lineNumber: 3, metadata: null },
  ])
  cleanup()
  cardPage(`${NARROW}${FILE}`, savedComment({ commit: "c4" }))
  await screen.findByTestId("pierre")
  await settle()
  expect(cards()).toHaveLength(0)
})

test("a ticket Comment draws only while the page is narrowed to that ticket", async () => {
  const mine = savedComment({ ticket: "gx:e-impl/03" })
  cardPage(
    `${NARROW}&ticket=gx:e-impl/03${FILE}`,
    mine,
    savedComment({ id: "o", ticket: "gx:e-impl/07" }),
  )
  await waitFor(() => expect(cards()).toHaveLength(1))
  cleanup()
  cardPage(`${NARROW}${FILE}`, mine)
  await screen.findByTestId("pierre")
  await settle()
  expect(cards()).toHaveLength(0)
})

test("a Comment without a narrowing draws on the whole range and not on a narrowed part", async () => {
  cardPage(`${NARROW}${FILE}`, savedComment())
  await waitFor(() => expect(cards()).toHaveLength(1))
  cleanup()
  cardPage(`${NARROW}&commits=c2,c4${FILE}`, savedComment())
  await waitFor(() => expect(screen.getAllByTestId("pierre")).toHaveLength(2))
  await settle()
  expect(cards()).toHaveLength(0)
})

function stubClipboard() {
  const writeText = vi.fn(async (_t: string) => {})
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true })
  return writeText
}
const copyBtn = () => screen.getByTestId("copy-prompt") as HTMLButtonElement

test("Copy prompt shows left of Wrap with the y hint and is disabled with no Comment", async () => {
  cardPage(`${NARROW}${FILE}`)
  await screen.findByTestId("wrap-toggle")
  expect(copyBtn().textContent).toContain("y")
  expect(copyBtn().disabled).toBe(true)
  expect(
    copyBtn().compareDocumentPosition(screen.getByTestId("wrap-toggle")) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
})

test("y and the button copy the built prompt; y does nothing with no Comment or in a text box", async () => {
  const writeText = stubClipboard()
  cardPage(`${NARROW}${FILE}`)
  await screen.findByTestId("wrap-toggle")
  fireEvent.keyDown(window, { key: "y" })
  await settle()
  expect(writeText).not.toHaveBeenCalled()
  cleanup()
  cardPage(`${NARROW}${FILE}`, savedComment({ text: "fix it" }))
  await waitFor(() => expect(copyBtn().disabled).toBe(false))
  const input = document.createElement("textarea")
  document.body.append(input)
  fireEvent.keyDown(input, { key: "y" })
  await settle()
  expect(writeText).not.toHaveBeenCalled()
  input.remove()
  fireEvent.keyDown(window, { key: "y" })
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
  const text = writeText.mock.calls[0][0]
  expect(text).toContain("## 1. src/a.go, new side, lines 2-3")
  expect(text).toContain("fix it")
  fireEvent.click(copyBtn())
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(2))
})

test("a worktree page's copied prompt targets the branch, and the label only when the branch is empty", async () => {
  const writeText = stubClipboard()
  const worktreePage = (branch: string) =>
    render(WORKTREE, async () => named("a.go"), undefined, withPatch, {
      diffWorktree: async () => ({ ...snap(1), target_label: "My chat", branch }),
      diffCommits: async () => ({ commits: [], truncated: false }),
      diffComments: async () => ({
        targets: [{ key: "k", label: "", comments: [savedComment({ text: "fix it" })] as never }],
      }),
    })
  worktreePage("ralph-loop/feature")
  await waitFor(() => expect(copyBtn().disabled).toBe(false))
  fireEvent.click(copyBtn())
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
  expect(writeText.mock.calls[0][0]).toContain("Target: ralph-loop/feature")
  cleanup()
  worktreePage("")
  await waitFor(() => expect(copyBtn().disabled).toBe(false))
  fireEvent.click(copyBtn())
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(2))
  expect(writeText.mock.calls[1][0]).toContain("Target: My chat")
})

test("a card shows the side, the lines and the text as plain text with its line breaks", async () => {
  cardPage(`${NARROW}${FILE}`, savedComment({ text: "<b>x</b>\nsecond" }))
  const text = await screen.findByTestId("comment-card-text")
  expect(text.textContent).toBe("<b>x</b>\nsecond")
  expect(text.querySelector("b")).toBeNull()
  expect(getComputedStyle(text).whiteSpace).toBe("pre-wrap")
  expect(screen.getByTestId("comment-card-heading").textContent).toBe("New side, lines 2-3")
})

// The Comments tab. Seam 1 to 5 of the Comments tab ticket.
const listPage = (
  comments: Record<string, unknown>[],
  over: Parameters<typeof renderDiff>[1] = {},
  device?: "phone",
) =>
  render(`${NARROW}${FILE}`, filesForCommits, device, withPatch, {
    diffCommits: commitsOf,
    diffCommitPatches: async (_p, _a, _b, _path, shas) =>
      shas.map((sha) => ({ sha, subject: `s ${sha}`, patch: PATCH })),
    diffComments: async () => ({ targets: [{ key: "k", label: "", comments: comments as never }] }),
    ...over,
  })
const openList = async () => {
  await screen.findByTestId("diff-area")
  press("C")
  return screen.findByTestId("comment-list")
}
const matchOf = () =>
  screen.getAllByTestId("comment-list-item").map((i) => i.getAttribute("data-match"))
const search = (router: ReturnType<typeof render>) => router.state.location.search

test("the Comments tab counts the Comments and C opens it with the list focused", async () => {
  listPage([savedComment({ id: "a" }), savedComment({ id: "b", commit: "c4" })])
  await waitFor(() =>
    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual(["Files 3", "Comments 2"]),
  )
  const list = await openList()
  expect(screen.getByRole("tab", { name: "Comments 2" }).getAttribute("aria-selected")).toBe("true")
  expect(document.activeElement).toBe(list)
  // Wide layout: the one hint bar is the card footer, in list mode.
  const hints = await screen.findByTestId("diff-hints")
  expect(hints.getAttribute("data-mode")).toBe("list")
  expect(hints.textContent).toContain("jump to lines")
  expect(screen.queryByTestId("comment-list-hints")).toBeNull()
  fireEvent.click(screen.getByRole("tab", { name: "Files 3" }))
  expect(screen.queryByTestId("comment-list")).toBeNull()
})

test("an item shows side, lines, file name and the first two lines, and a ticket label on the Epic range", async () => {
  listPage([savedComment({ ticket: "gx:e-impl/03", text: "one\ntwo\nthree" })])
  const list = await openList()
  const item = list.querySelector('[data-testid="comment-list-item"]') as HTMLElement
  expect(item.textContent).toContain("New 2-3")
  expect(item.textContent).toContain("a.go")
  expect(item.textContent).toContain("one")
  expect(item.textContent).toContain("two")
  expect(item.textContent).not.toContain("three")
  expect(screen.getByTestId("comment-list-ticket").textContent).toBeTruthy()
})

test("a Comment no narrowing holds reads Not in this diff, whatever the whole range holds", async () => {
  listPage([
    savedComment({ id: "gone", commit: "ffff" }),
    savedComment({ id: "open", target: "p\x00ticket:gx:e-impl/09" }),
    savedComment({ id: "cancelled", target: "p\x00ticket:gx:e-impl/10" }),
    savedComment({ id: "done", target: "p\x00ticket:gx:e-impl/03" }),
    savedComment({ id: "plain" }),
    savedComment({ id: "uncommitted", commit: "uncommitted" }),
  ])
  await openList()
  // The whole range holds lines 2-3 too, yet a ticket or commit Comment never matches it.
  await waitFor(() =>
    expect(matchOf()).toEqual(["absent", "absent", "absent", "matched", "matched", "absent"]),
  )
  expect(screen.getAllByTestId("comment-list-absent")).toHaveLength(4)
})

test("a pending or failed patch fetch shows no label; a gap line and an unloaded large file count as held", async () => {
  listPage([savedComment()], {
    diffPatch: () => new Promise(() => {}),
  })
  await openList()
  await settle()
  expect(matchOf()).toEqual(["pending"])
  expect(screen.queryByTestId("comment-list-absent")).toBeNull()
  cleanup()
  listPage([savedComment()], {
    diffPatch: async () => {
      throw new Error("boom")
    },
  })
  await openList()
  await settle()
  expect(matchOf()).toEqual(["pending"])
  expect(screen.queryByTestId("comment-list-absent")).toBeNull()
  cleanup()
  const gap = ["@@ -1,2 +1,2 @@", " a", "-b", "+B", "@@ -20,2 +20,2 @@", " x", "-y", "+Y", ""].join(
    "\n",
  )
  listPage([savedComment({ startLine: 10, endLine: 10 })], { diffPatch: async () => gap })
  await openList()
  await waitFor(() => expect(matchOf()).toEqual(["matched"]))
  cleanup()
  listPage([savedComment({ path: "src/big.go", startLine: 900, endLine: 900 })], {
    diffFiles: async (...a) => {
      const r = await filesForCommits(...a)
      if (r.kind !== "files") return r
      return {
        kind: "files",
        files: {
          ...r.files,
          files: [
            ...r.files.files,
            { path: "src/big.go", status: "M", added: 1, deleted: 0, large: true },
          ],
        },
      }
    },
  })
  await openList()
  await waitFor(() => expect(matchOf()).toEqual(["matched"]))
})

test("j and k move the current item, Enter on a held Comment reopens its commit and selects its lines", async () => {
  const router = listPage([
    savedComment({ id: "a", commit: "c4" }),
    savedComment({ id: "b", startLine: 2, endLine: 2 }),
  ])
  const list = await openList()
  await waitFor(() => expect(matchOf()).toEqual(["matched", "matched"]))
  const current = () =>
    screen.getAllByTestId("comment-list-item").findIndex((i) => i.hasAttribute("data-current"))
  expect(current()).toBe(0)
  press("j", list)
  expect(current()).toBe(1)
  press("j", list)
  expect(current()).toBe(1)
  press("k", list)
  expect(current()).toBe(0)
  press("Enter", list)
  await waitFor(() => expect(search(router)).toContain("commits=c4"))
  await waitFor(() => expect(anchor()).not.toBeNull())
  expect(anchor()).toMatch(/:new:2$/)
  expect(cursor()).toMatch(/:new:3$/)
  expect(document.activeElement).toBe(screen.getByTestId("diff-area"))
})

test("a ticket Comment on the Epic range opens it narrowed to the ticket, never the whole range", async () => {
  const router = listPage([savedComment({ ticket: "gx:e-impl/03" })])
  const list = await openList()
  await waitFor(() => expect(matchOf()).toEqual(["matched"]))
  press("Enter", list)
  await waitFor(() => expect(search(router)).toContain("ticket=gx%3Ae-impl%2F03"))
  expect(search(router)).not.toContain("commits=")
})

test("Enter on a Not in this diff Comment does nothing, and Esc returns to the diff without a jump", async () => {
  const router = listPage([savedComment({ commit: "ffff" })])
  const list = await openList()
  await waitFor(() => expect(matchOf()).toEqual(["absent"]))
  const before = search(router)
  press("Enter", list)
  await settle()
  expect(search(router)).toBe(before)
  expect(document.activeElement).toBe(list)
  press("Escape", list)
  expect(document.activeElement).toBe(screen.getByTestId("diff-area"))
  expect(search(router)).toBe(before)
})

test("y copies the Fix prompt from the list", async () => {
  const writeText = stubClipboard()
  listPage([savedComment({ text: "fix it" })])
  const list = await openList()
  press("y", list)
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
})

test("comment-list is read-only without onJump: no buttons or links, Enter does nothing", async () => {
  const { CommentList } = await import("./CommentList")
  const c = savedComment() as never
  const { renderThemed } = await import("../ui/render")
  renderThemed(
    createElement(CommentList, { mode: "readonly", comments: [c], matches: [{ kind: "pending" }] }),
  )
  const list = screen.getByTestId("comment-list")
  expect(list.getAttribute("role")).toBe("list")
  expect(list.getAttribute("tabindex")).toBeNull()
  expect(list.querySelector("button, a, [role=option]")).toBeNull()
  expect(screen.queryByTestId("comment-list-hints")).toBeNull()
  fireEvent.click(screen.getByTestId("comment-list-item"))
  press("Enter", list)
  expect(screen.getByTestId("comment-list-item").hasAttribute("data-current")).toBe(false)
})

test("a focused tab keeps its own Enter, and C in the filter box is ignored", async () => {
  listPage([savedComment()])
  await screen.findByTestId("diff-area")
  const tab = screen.getByRole("tab", { name: "Comments 1" })
  tab.focus()
  press("Enter", tab)
  expect(screen.queryByTestId("comment-box")).toBeNull()
  press("/")
  const filter = await screen.findByTestId("file-filter")
  press("C", filter)
  expect(screen.queryByTestId("comment-list")).toBeNull()
})

// The phone layout of the Comments flow.
const phoneDiff = async () => {
  fireEvent.click(await screen.findByRole("tab", { name: "Diff" }))
  return screen.findByTestId("diff-area")
}

test("on a phone the tabs read Files, Diff, Comments with counts and C opens the Comments tab with the list focused", async () => {
  listPage([savedComment({ id: "a" }), savedComment({ id: "b", commit: "c4" })], {}, "phone")
  await waitFor(() =>
    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual([
      "Files 3",
      "Diff",
      "Comments 2",
    ]),
  )
  await phoneDiff()
  press("C")
  const list = await screen.findByTestId("comment-list")
  expect(screen.getByRole("tab", { name: "Comments 2" }).getAttribute("aria-selected")).toBe("true")
  expect(screen.queryByTestId("diff-area")).toBeNull()
  expect(document.activeElement).toBe(list)
})

test("on a phone the diff hint bar keeps the short set of hints", async () => {
  listPage([savedComment({ id: "a" })], {}, "phone")
  await phoneDiff()
  const text = (await screen.findByTestId("diff-hints")).textContent ?? ""
  expect(text).toContain("copy prompt")
  expect(text).not.toContain("expand or load")
})

test("on a phone Enter in the list returns to Diff with the lines selected and focus on the diff", async () => {
  listPage([savedComment({ id: "a", startLine: 2, endLine: 3 })], {}, "phone")
  await phoneDiff()
  press("C")
  const list = await screen.findByTestId("comment-list")
  await waitFor(() => expect(matchOf()).toEqual(["matched"]))
  press("Enter", list)
  await waitFor(() => expect(anchor()).not.toBeNull())
  expect(anchor()).toMatch(/:new:2$/)
  expect(cursor()).toMatch(/:new:3$/)
  expect(screen.getByRole("tab", { name: "Diff" }).getAttribute("aria-selected")).toBe("true")
  expect(document.activeElement).toBe(screen.getByTestId("diff-area"))
})

test("on a phone Esc in the list returns to Diff without a jump", async () => {
  const router = listPage([savedComment({ id: "a" })], {}, "phone")
  await phoneDiff()
  press("C")
  const list = await screen.findByTestId("comment-list")
  const before = search(router)
  press("Escape", list)
  const area = await screen.findByTestId("diff-area")
  expect(screen.getByRole("tab", { name: "Diff" }).getAttribute("aria-selected")).toBe("true")
  await waitFor(() => expect(document.activeElement).toBe(area))
  expect(search(router)).toBe(before)
  expect(anchor()).toBeNull()
})

test("on a phone Copy prompt sits on its own row under the title row and Wrap stays in the title row", async () => {
  listPage([savedComment()], {}, "phone")
  const row = await screen.findByTestId("copy-prompt-row")
  expect(row.contains(copyBtn())).toBe(true)
  expect(copyBtn().textContent).toContain("y")
  expect(screen.getByTestId("diff-header").contains(screen.getByTestId("wrap-toggle"))).toBe(true)
  expect(row.contains(screen.getByTestId("wrap-toggle"))).toBe(false)
  expect(
    screen.getByTestId("wrap-toggle").compareDocumentPosition(row) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
})

test("on a wide screen Copy prompt stays in the actions with Wrap and there are no phone tabs", async () => {
  listPage([savedComment()])
  await screen.findByTestId("wrap-toggle")
  expect(screen.queryByTestId("copy-prompt-row")).toBeNull()
  expect(screen.queryByRole("tab", { name: "Diff" })).toBeNull()
})

test("on a phone opening the box scrolls it into view", async () => {
  listPage([], {}, "phone")
  await phoneDiff()
  await screen.findByTestId("diff-hints")
  press("j")
  press("j")
  scrolls.length = 0
  press("c")
  await screen.findByRole("textbox", { name: /^Comment on/ })
  expect(scrolls).toContainEqual({ block: "nearest" })
})

// [ and ] walk the Comments in prompt order.
const navComments = () => [
  savedComment({ id: "b", path: "src/b.go", startLine: 2, endLine: 2 }),
  savedComment({ id: "a3", path: "src/a.go", startLine: 3, endLine: 3 }),
  savedComment({ id: "a2", path: "src/a.go", startLine: 2, endLine: 2 }),
  savedComment({ id: "p", path: "docs/p.md", startLine: 2, endLine: 2 }),
]
const landed = async (path: string, line: number) => {
  await waitFor(() => expect(selectedPath()).toBe(path))
  await waitFor(() => expect(anchor()).toMatch(new RegExp(`:new:${line}$`)))
}

test("] and [ walk the Comments by file in Diff page order then start line, and wrap", async () => {
  listPage(navComments())
  await screen.findByTestId("diff-area")
  await waitFor(() => expect(screen.getByRole("tab", { name: "Comments 4" })).toBeTruthy())
  const expected: [string, number][] = [
    ["docs/p.md", 2],
    ["src/a.go", 2],
    ["src/a.go", 3],
    ["src/b.go", 2],
    ["docs/p.md", 2],
  ]
  for (const [path, line] of expected) {
    press("]")
    await landed(path, line)
  }
  press("[")
  await landed("src/b.go", 2)
  press("[")
  await landed("src/a.go", 3)
})

test("[ from the start wraps to the last Comment", async () => {
  listPage(navComments())
  await screen.findByTestId("diff-area")
  press("[")
  await landed("src/b.go", 2)
})

test("the walk skips Not in this diff Comments and does nothing when none is reachable", async () => {
  listPage([
    savedComment({ id: "open", target: "p\x00ticket:gx:e-impl/09" }),
    savedComment({ id: "cancelled", target: "p\x00ticket:gx:e-impl/10" }),
    savedComment({ id: "plain", path: "src/b.go", startLine: 3, endLine: 3 }),
  ])
  await openList()
  await waitFor(() => expect(matchOf()).toEqual(["absent", "absent", "matched"]))
  press("]")
  await landed("src/b.go", 3)
  cleanup()
  const router = listPage([
    savedComment({ commit: "ffff" }),
    savedComment({ ticket: "gx:e-impl/09" }),
  ])
  await openList()
  await waitFor(() => expect(matchOf()).toEqual(["absent", "absent"]))
  const before = search(router)
  press("]")
  press("[")
  await settle()
  expect(search(router)).toBe(before)
  expect(anchor()).toBeNull()
})

test("on a ticket's own worktree page its Comment counts as the whole range and a jump opens no ticket narrowing", async () => {
  const router = render(WORKTREE, async () => named("a.go"), undefined, withPatch, {
    diffWorktree: async () => snap(1),
    diffComments: async () => ({
      targets: [
        {
          key: "k",
          label: "",
          comments: [savedComment({ target: "p\x00ticket:gx:e-impl/03", path: "a.go" })] as never,
        },
      ],
    }),
  })
  await openList()
  await waitFor(() => expect(matchOf()).toEqual(["matched"]))
  fireEvent.click(screen.getByTestId("comment-list-item"))
  await settle()
  expect(search(router)).not.toContain("ticket=")
})

test("with no Comment the keys do nothing", async () => {
  const router = listPage([])
  await screen.findByTestId("diff-area")
  const before = search(router)
  press("]")
  press("[")
  await settle()
  expect(search(router)).toBe(before)
  expect(anchor()).toBeNull()
})

test("a Comment with a pending patch answer is reached once it answers", async () => {
  let release: (p: string) => void = () => {}
  const gate = new Promise<string>((r) => {
    release = r
  })
  listPage([savedComment({ path: "src/b.go", startLine: 2, endLine: 2 })], {
    diffPatch: () => gate,
  })
  await screen.findByTestId("diff-area")
  press("]")
  await settle()
  expect(anchor()).toBeNull()
  release(PATCH)
  await landed("src/b.go", 2)
})

test("[ and ] are ignored in a text box and with a modifier", async () => {
  const router = listPage(navComments())
  await screen.findByTestId("diff-area")
  press("/")
  const filter = await screen.findByTestId("file-filter")
  const before = search(router)
  press("]", filter)
  fireEvent.keyDown(document.body, { key: "]", ctrlKey: true })
  fireEvent.keyDown(document.body, { key: "[", metaKey: true })
  fireEvent.keyDown(document.body, { key: "]", altKey: true })
  await settle()
  expect(search(router)).toBe(before)
  expect(anchor()).toBeNull()
})

// The read-only Comment list under the No worktree notice.
const goneComment = savedComment({ text: "first\nsecond\nthird", quoted: ["old line"] })
const gonePage = (
  worktree: string,
  comments: Record<string, unknown>[],
  device?: "phone",
  label = "Stored label",
) =>
  render(
    `/diff?project=p&worktree=${worktree}&base=x&tip=y`,
    async () => named("a.go"),
    device,
    undefined,
    {
      diffWorktree: async () => ({ reason: "no_worktree", target_label: "Live label" }),
      diffComments: async () => ({ targets: [{ key: "k", label, comments: comments as never }] }),
    },
  )

test.each(["ticket:gx:e-impl/03", "design:gx:e-impl"])(
  "no worktree (%s): the notice keeps and the Comments show read-only, with no quoted lines or absent label",
  async (worktree) => {
    gonePage(worktree, [goneComment])
    const item = await screen.findByTestId("comment-list-item")
    expect(screen.getByTestId("notice").getAttribute("data-kind")).toBe("no-worktree")
    expect(item.textContent).toContain("New 2-3")
    expect(item.textContent).toContain("a.go")
    expect(item.textContent).toContain("first\nsecond")
    expect(item.textContent).not.toContain("third")
    expect(document.body.textContent).not.toContain("old line")
    expect(document.body.textContent).not.toContain("Not in this diff")
    expect(screen.queryByRole("button", { name: /first/ })).toBeNull()
    expect(within(item).queryByRole("link")).toBeNull()
    expect(within(item).queryByRole("button")).toBeNull()
    expect(screen.queryByRole("option")).toBeNull()
    expect(screen.queryByRole("tablist")).toBeNull()
    expect(screen.queryByTestId("comment-list-hints")).toBeNull()
  },
)

test("a gone chat shows the notice and no list; Copy prompt is disabled", async () => {
  gonePage("chat:abc123", [])
  await screen.findByTestId("notice")
  await settle()
  expect(screen.queryByTestId("comment-list")).toBeNull()
  expect(copyBtn().disabled).toBe(true)
  expect(screen.getAllByTestId("copy-prompt")).toHaveLength(1)
})

test("no worktree: y and a click copy the Fix prompt with the stored label; other keys do nothing", async () => {
  const writeText = stubClipboard()
  const router = gonePage("ticket:gx:e-impl/03", [goneComment])
  await screen.findByTestId("comment-list-item")
  const before = router.state.location.search
  for (const key of ["Enter", "[", "]", "j", "k", "C"]) press(key)
  await settle()
  expect(router.state.location.search).toBe(before)
  expect(writeText).not.toHaveBeenCalled()
  press("y")
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1))
  expect(writeText.mock.calls[0][0]).toContain("Target: Stored label")
  expect(writeText.mock.calls[0][0]).toContain("old line")
  fireEvent.click(copyBtn())
  await waitFor(() => expect(writeText).toHaveBeenCalledTimes(2))
})

test("no worktree on a phone: one column under the notice, no tabs, no hint bar", async () => {
  gonePage("ticket:gx:e-impl/03", [goneComment], "phone")
  await screen.findByTestId("comment-list-item")
  expect(screen.queryByRole("tablist")).toBeNull()
  expect(screen.queryByTestId("diff-hints")).toBeNull()
  expect(screen.getAllByTestId("copy-prompt")).toHaveLength(1)
  expect(screen.queryByTestId("copy-prompt-row")).toBeNull()
})
