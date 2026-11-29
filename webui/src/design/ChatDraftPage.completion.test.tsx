import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import type { FetchWorktrees } from "../agents/newSession"
import { clearCommandListCache, type FetchCommands } from "../commands/useCommandList"
import {
  EventChatDraftsChanged,
  type ChatDraft,
  type SessionCommandEntry,
} from "../generated/server"
import { expectViEditor } from "../ui/expandable-text/testing"
import { WriteError } from "../useWrite"
import { setViMode } from "../vimode"
import { brief, fakeDrafts, mount, pick, stubBriefLayout } from "./ChatDraftPage.testutil"

let layout: ReturnType<typeof stubBriefLayout>

beforeEach(() => {
  layout = stubBriefLayout()
})

afterEach(() => {
  cleanup()
  layout.restore()
  clearCommandListCache()
  vi.useRealTimers()
})

const entry = (name: string): SessionCommandEntry => ({
  name,
  aliases: [],
  arg_hint: "",
  // A row's text runs together, so the description must not continue the name.
  description: "(test)",
  source: "project",
})

/** Each harness lists its own commands, so a row shows which lookup answered. */
const lists: Record<string, string[]> = {
  claude: ["review", "release", "build"],
  codex: ["codex-skill"],
}

function commands(over: { degraded?: boolean } = {}) {
  return vi.fn<FetchCommands>(async (target) => {
    const harness = "harness" in target ? target.harness : ""
    return { entries: lists[harness].map(entry), degraded: over.degraded ?? false }
  })
}

async function open(
  over: Partial<ChatDraft> = {},
  page: {
    fetchCommands?: FetchCommands
    fetchTrees?: FetchWorktrees
    wide?: boolean
    viMode?: boolean
  } = {},
) {
  const fake = fakeDrafts({ brief: "", folder: "source", dir: "/r/gx-wt/feature-x", ...over })
  const { wide, viMode, ...rest } = page
  const fetchCommands = page.fetchCommands ?? commands()
  const mounted = await mount(fake, viMode, undefined, wide, { ...rest, fetchCommands })
  return { ...mounted, fake, fetchCommands }
}

/** Types with the value and the caret together, as a browser does. */
const typeAt = (text: string, cursor = text.length) =>
  act(async () => {
    fireEvent.change(brief(), {
      target: { value: text, selectionStart: cursor, selectionEnd: cursor },
    })
  })

/** False when the menu or the field took the key. */
const press = async (key: string, mods: { metaKey?: boolean; ctrlKey?: boolean } = {}) => {
  let notPrevented = true
  await act(async () => {
    notPrevented = fireEvent.keyDown(brief(), { key, ...mods })
  })
  return notPrevented
}

const options = () => screen.queryAllByRole("option", { name: /^[/$]/ })
const rowNames = () => options().map((o) => o.textContent?.match(/^[/$][\w-]+/)?.[0])
const selectedName = () =>
  options().find((o) => o.getAttribute("aria-selected") === "true")?.textContent
const menu = () => screen.queryByRole("listbox", { name: "Commands" })

describe("opening", () => {
  test("/ at the start of a Claude brief lists the saved folder's Claude commands", async () => {
    const { fetchCommands } = await open()
    await typeAt("/")
    expect(rowNames()).toEqual(["/build", "/release", "/review"])
    expect(fetchCommands).toHaveBeenCalledWith(
      { project: "gx", dir: "/r/gx-wt/feature-x", harness: "claude" },
      "/",
    )
  })

  test("/ after other text opens no menu", async () => {
    await open()
    await typeAt("see /")
    expect(menu()).toBeNull()
  })

  test("$ opens mid-text on a Codex draft", async () => {
    await open({ harness: "codex" })
    await typeAt("run $")
    expect(rowNames()).toEqual(["$codex-skill"])
  })

  test("$ is plain text on a Claude draft", async () => {
    const { fetchCommands } = await open()
    await typeAt("run $")
    expect(menu()).toBeNull()
    expect(fetchCommands).not.toHaveBeenCalled()
  })

  test("moving the cursor off the command closes the menu", async () => {
    await open()
    await typeAt("/rev")
    await act(async () => {
      brief().setSelectionRange(0, 0)
      fireEvent.select(brief())
    })
    expect(menu()).toBeNull()
  })
})

describe("vi editor", () => {
  const view = () => EditorView.findFromDOM(brief())!
  const vimKey = (key: string) => act(() => void Vim.handleKey(getCM(view())!, key, "user"))
  const moveTo = (anchor: number) => act(async () => view().dispatch({ selection: { anchor } }))
  const typeInEditor = (text: string, cursor = text.length) =>
    act(async () => {
      view().dispatch({
        changes: { from: 0, to: view().state.doc.length, insert: text },
        selection: { anchor: cursor },
        userEvent: "input.type",
      })
    })
  const filled = () => [view().state.doc.toString(), view().state.selection.main.head]

  /**
   * Waits for the editor and focuses it. jsdom does not focus a bare contenteditable, and CodeMirror
   * then leaves the DOM selection stale and reads it back on a later frame, which moves the caret.
   */
  async function editorReady() {
    await expectViEditor("Brief")
    view().contentDOM.tabIndex = 0
    await act(async () => view().focus())
  }

  async function openVi(over: Partial<ChatDraft> = {}) {
    const opened = await open(over, { viMode: true })
    await editorReady()
    return opened
  }

  test.each([
    ["claude", "/", ["/build", "/release", "/review"]],
    ["codex", "run $", ["$codex-skill"]],
  ])("a %s draft opens the menu on %s in INSERT", async (harness, text, rows) => {
    await openVi({ harness })
    await typeInEditor(text)
    expect(screen.getByText("INSERT")).toBeTruthy()
    expect(rowNames()).toEqual(rows)
  })

  test.each([
    ["Enter", "/rev tail"],
    ["Tab", "/rev tail"],
    // The fill leaves the text as it was, so only the caret moves.
    ["Enter", "/review tail"],
  ])("%s on %s fills, puts the caret after the command and does not start", async (key, text) => {
    const { fake } = await openVi()
    await typeInEditor(text, 4)
    expect(await press(key)).toBe(false)
    expect(filled()).toEqual(["/review tail", "/review ".length])
    expect(fake.start).not.toHaveBeenCalled()
  })

  test("a click fills a row, puts the caret after it and does not start", async () => {
    const { fake } = await openVi()
    await typeInEditor("/")
    await act(async () => void fireEvent.click(options()[2]))
    expect(filled()).toEqual(["/review ", "/review ".length])
    expect(fake.start).not.toHaveBeenCalled()
  })

  // jsdom is not a Mac, so Mod is Ctrl here; ChatDraftPage.completion.mac.test.tsx covers Cmd.
  test("Ctrl+Enter with the menu open starts the chat once", async () => {
    const { fake } = await openVi()
    await typeInEditor("/")
    expect(menu()).not.toBeNull()
    await press("Enter", { ctrlKey: true })
    expect(fake.start).toHaveBeenCalledTimes(1)
  })

  test("Escape hides the menu, then leaves INSERT, and no menu opens in NORMAL or VISUAL", async () => {
    await openVi()
    await typeInEditor("/rev tail", 4)
    await press("Escape")
    expect(menu()).toBeNull()
    expect(screen.getByText("INSERT")).toBeTruthy()
    // An edit brings the menu back, so NORMAL is what shuts it below.
    // The caret must move, or CodeMirror may leave the DOM selection that jsdom reset to 0 and
    // read it back.
    await typeInEditor("/review tail", 7)
    expect(menu()).not.toBeNull()
    await vimKey("<Esc>")
    expect(screen.getByText("NORMAL")).toBeTruthy()
    expect(menu()).toBeNull()
    await moveTo(9)
    await moveTo(2)
    expect(menu()).toBeNull()
    await vimKey("v")
    expect(screen.getByText("VISUAL")).toBeTruthy()
    expect(menu()).toBeNull()
  })

  const placed = () => menu()?.closest("[data-placement]")
  const side = () => placed()?.getAttribute("data-placement")

  test.each([
    ["below a line near the top", 100, "below"],
    ["above a line near the bottom", 450, "above"],
  ])("a saved command opens the menu %s once the editor mounts", async (_, line, want) => {
    layout.sizes.line = line
    await openVi({ brief: "/rev" })
    expect(side()).toBe(want)
    expect(placed()?.getAttribute("data-mock-part")).toBe("command-menu")
    expect(brief().closest("[data-brief-card]")?.contains(menu())).toBe(true)
    expect(brief().closest('[data-mock-part="brief-text"]')).not.toBeNull()
  })

  test("the menu is placed again when the caret moves", async () => {
    await openVi()
    await typeInEditor("/rev tail", 4)
    expect(side()).toBe("below")
    layout.sizes.line = 450
    await moveTo(3)
    expect(side()).toBe("above")
  })

  const scrollTo = (line: number) =>
    act(async () => {
      layout.sizes.line = line
      fireEvent.scroll(view().scrollDOM)
    })

  test("a line scrolled out of view draws no menu and leaves Enter to the editor, until it shows again", async () => {
    await openVi()
    await typeInEditor("/")
    await scrollTo(-300)
    expect(menu()).toBeNull()
    await press("Enter")
    expect(view().state.doc.toString()).toBe("/\n")
    await typeInEditor("/")
    expect(menu()).toBeNull()
    await scrollTo(100)
    expect(selectedName()).toContain("/build")
  })

  test("switching vi mode on and off keeps the menu working", async () => {
    await open()
    await typeAt("/")
    expect(menu()).not.toBeNull()
    await act(async () => setViMode(true))
    await editorReady()
    await typeInEditor("/r")
    expect(rowNames()).toEqual(["/release", "/review"])
    // Off from NORMAL: the page still remembers that mode.
    await vimKey("<Esc>")
    await act(async () => setViMode(false))
    await typeAt("/rev")
    await press("Enter")
    expect(brief().value).toBe("/review ")
    await act(async () => setViMode(true))
    await editorReady()
    await typeInEditor("/b")
    expect(rowNames()).toEqual(["/build"])
  })
})

describe("the typed line", () => {
  const placed = () => menu()?.closest("[data-placement]")

  test.each([
    ["below a line near the top", 100, "below"],
    ["above a line near the bottom", 450, "above"],
  ])("the menu opens %s, inside the brief's card", async (_, line, side) => {
    layout.sizes.line = line
    await open()
    await typeAt("/")
    expect(placed()?.getAttribute("data-placement")).toBe(side)
    expect(placed()?.getAttribute("data-mock-part")).toBe("command-menu")
    expect(brief().closest("[data-brief-card]")?.contains(menu())).toBe(true)
  })

  const scrollTo = (top: number) =>
    act(async () => {
      Object.defineProperty(brief(), "scrollTop", { configurable: true, value: top })
      fireEvent.scroll(brief())
    })

  test("a line scrolled out of view hides the menu and takes no keys, until it shows again", async () => {
    const { fake } = await open()
    await typeAt("/")
    await scrollTo(300)
    expect(menu()).toBeNull()
    for (const key of ["Enter", "Tab", "Escape", "ArrowUp", "ArrowDown"]) {
      expect(await press(key), key).toBe(true)
    }
    expect(brief().value).toBe("/")
    expect(fake.start).not.toHaveBeenCalled()
    await scrollTo(0)
    expect(selectedName()).toContain("/build")
  })
})

describe("picking", () => {
  test("more letters leave only the matching rows", async () => {
    await open()
    await typeAt("/")
    await typeAt("/rel")
    expect(rowNames()).toEqual(["/release"])
  })

  test("Up and Down move the selection, and Enter fills it", async () => {
    await open()
    await typeAt("/")
    await press("ArrowDown")
    await press("ArrowDown")
    await press("ArrowUp")
    expect(selectedName()).toContain("/release")
    await press("Enter")
    expect(brief().value).toBe("/release ")
  })

  test.each(["Enter", "Tab"])(
    "%s fills the command, keeps the caret after it and does not start",
    async (key) => {
      const { fake } = await open()
      brief().focus()
      await typeAt("/rev tail", 4)
      expect(await press(key)).toBe(false)
      expect(brief().value).toBe("/review tail")
      expect(brief().selectionStart).toBe("/review ".length)
      expect(fake.start).not.toHaveBeenCalled()
    },
  )

  test("a click fills a row and does not start", async () => {
    const { fake } = await open()
    await typeAt("/")
    await act(async () => void fireEvent.click(options()[2]))
    expect(brief().value).toBe("/review ")
    expect(fake.start).not.toHaveBeenCalled()
  })

  test("Escape hides the menu until the next edit", async () => {
    await open()
    await typeAt("/r")
    await press("Escape")
    expect(menu()).toBeNull()
    await typeAt("/re")
    expect(menu()).not.toBeNull()
  })

  test.each([
    ["Cmd", { metaKey: true }],
    ["Ctrl", { ctrlKey: true }],
  ])("%s+Enter with the menu open starts the chat once", async (_, mods) => {
    const { fake } = await open()
    await typeAt("/")
    expect(menu()).not.toBeNull()
    await press("Enter", mods)
    expect(fake.start).toHaveBeenCalledTimes(1)
  })
})

describe("notes", () => {
  test("the footer says the menu only fills", async () => {
    await open()
    await typeAt("/")
    expect(screen.getByText("fills the text, does not send")).toBeTruthy()
  })

  test("a phone shows the rows with no hint footer", async () => {
    await open({}, { wide: false })
    await typeAt("/")
    expect(options()).toHaveLength(3)
    expect(screen.queryByText("fills the text, does not send")).toBeNull()
    expect(screen.queryByText("Esc closes")).toBeNull()
  })

  test("an unknown name shows a no-match line with no send hint, and Enter stays a newline", async () => {
    const { fake } = await open()
    await typeAt("/zzz")
    expect(screen.getByText(/No command matches/).textContent).toBe("No command matches /zzz.")
    expect(await press("Enter")).toBe(true)
    expect(brief().value).toBe("/zzz")
    expect(fake.start).not.toHaveBeenCalled()
  })

  test("a read that has not answered shows the loading line", async () => {
    await open({}, { fetchCommands: () => new Promise(() => {}) })
    await typeAt("/")
    expect(screen.getByText("Loading commands…")).toBeTruthy()
  })

  test("a degraded reply shows the warning with its rows", async () => {
    await open({}, { fetchCommands: commands({ degraded: true }) })
    await typeAt("/")
    expect(screen.getByText(/Skills could not load/)).toBeTruthy()
    expect(options()).toHaveLength(3)
  })

  test("a failed read shows the warning", async () => {
    await open({}, { fetchCommands: () => Promise.reject(new Error("down")) })
    await typeAt("/")
    expect(screen.getByText(/Skills could not load/)).toBeTruthy()
  })
})

describe("folder", () => {
  /** Lists one command named after the looked-up folder, so a row shows whose list is open. */
  const byDir = () =>
    vi.fn<FetchCommands>(async (target) => {
      const dir = "dir" in target ? target.dir : ""
      return { entries: [entry(`in-${dir.split("/").pop()}`)], degraded: false }
    })

  const target = (dir: string, project = "gx") => ({ project, dir, harness: "claude" })

  const saveWait = () => act(async () => void vi.advanceTimersByTime(800))

  /** A source draft on a fake clock with the menu open, whose saves resolve the folder as the server does. */
  async function openSource(over: Partial<ChatDraft> = {}) {
    vi.useFakeTimers()
    const fetchCommands = byDir()
    const opened = await open({ dir: "/r/src", ...over }, { fetchCommands })
    const plain = opened.fake.save.getMockImplementation()!
    opened.fake.save.mockImplementation(async (body) => {
      if (body.folder === "source" || body.project) {
        opened.fake.stored.dir = body.project ? `/r/${body.project}-src` : "/r/src"
      }
      return plain(body)
    })
    await typeAt("/")
    return { ...opened, fetchCommands }
  }

  test("a source draft reads its saved folder, not the project root", async () => {
    const { fetchCommands } = await openSource()
    expect(fetchCommands.mock.calls).toEqual([[target("/r/src"), "/"]])
  })

  test("a source draft does not wait for the project list", async () => {
    await open({}, { fetchCommands: byDir(), fetchTrees: () => new Promise(() => {}) })
    await typeAt("/")
    expect(rowNames()).toEqual(["/in-feature-x"])
  })

  test("a new-worktree draft with no worktree reads the project root", async () => {
    const { fetchCommands } = await open({ folder: "worktree", dir: "" })
    await typeAt("/")
    expect(fetchCommands).toHaveBeenCalledWith(target("/r/gx"), "/")
  })

  test("a made worktree is read, also while the project list loads", async () => {
    await open(
      { folder: "worktree", dir: "", worktree_path: "/work/made" },
      { fetchCommands: byDir(), fetchTrees: () => new Promise(() => {}) },
    )
    await typeAt("/")
    expect(rowNames()).toEqual(["/in-made"])
  })

  test("a failed Start that made the worktree moves the list to it", async () => {
    const { fake } = await open({ folder: "worktree", dir: "" }, { fetchCommands: byDir() })
    fake.start.mockImplementationOnce(async () => {
      fake.stored.worktree_path = "/work/made"
      return { kind: "failed", message: "harness not found" }
    })
    await typeAt("/")
    expect(rowNames()).toEqual(["/in-gx"])
    await press("Enter", { metaKey: true })
    expect(rowNames()).toEqual(["/in-made"])
  })

  test("a picked folder moves the list after the save, and Source folder moves it back", async () => {
    const { fetchCommands } = await openSource()
    pick("Folder", "feature-x")
    expect(fetchCommands).toHaveBeenCalledTimes(1)
    await saveWait()
    expect(fetchCommands).toHaveBeenLastCalledWith(target("/r/gx-wt/feature-x"), "/")
    expect(rowNames()).toEqual(["/in-feature-x"])
    pick("Folder", "Source folder")
    expect(rowNames()).toEqual(["/in-feature-x"])
    await saveWait()
    expect(rowNames()).toEqual(["/in-src"])
  })

  test("a project change moves the list after the save", async () => {
    const { fetchCommands } = await openSource()
    pick("Project", "other")
    expect(fetchCommands).toHaveBeenCalledTimes(1)
    await saveWait()
    expect(fetchCommands).toHaveBeenLastCalledWith(target("/r/other-src", "other"), "/")
    expect(rowNames()).toEqual(["/in-other-src"])
  })

  // A refused save reaches the page as a thrown WriteError too.
  test("a rejected save keeps the old folder", async () => {
    const { fake, fetchCommands } = await openSource()
    fake.save.mockRejectedValue(new WriteError("Draft refused"))
    pick("Folder", "feature-x")
    await saveWait()
    expect(fake.save).toHaveBeenCalled()
    expect(rowNames()).toEqual(["/in-src"])
    expect(fetchCommands).toHaveBeenCalledTimes(1)
  })

  test("a conflict keeps the old folder through a change event, until Load theirs", async () => {
    const { fake, fetchCommands, emit } = await openSource()
    fake.save.mockResolvedValueOnce({ kind: "conflict" })
    pick("Folder", "feature-x")
    await saveWait()
    expect(rowNames()).toEqual(["/in-src"])
    for (const theirs of [
      { project: "other", dir: "/r/theirs" },
      { folder: "worktree", dir: "" },
      { worktree_path: "/work/theirs-made" },
    ]) {
      Object.assign(fake.stored, theirs)
      await emit(EventChatDraftsChanged)
      expect(rowNames()).toEqual(["/in-src"])
    }
    expect(fetchCommands).toHaveBeenCalledTimes(1)
    await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Load theirs" })))
    await typeAt("/")
    expect(rowNames()).toEqual(["/in-theirs-made"])
  })

  test("a conflict still shows the server's worktree in the Start note", async () => {
    const { fake, emit } = await openSource({ start_error: "harness not found" })
    fake.save.mockResolvedValueOnce({ kind: "conflict" })
    pick("Folder", "feature-x")
    await saveWait()
    fake.stored.worktree_path = "/work/theirs-made"
    await emit(EventChatDraftsChanged)
    expect(screen.getByText(/Start made a worktree at \/work\/theirs-made/)).toBeTruthy()
  })

  test.each<[string, FetchWorktrees, RegExp]>([
    ["a loading", () => new Promise(() => {}), /Loading commands/],
    ["a failed", () => Promise.reject(new Error("down")), /Skills could not load/],
    ["a loaded but project-less", async () => [], /Skills could not load/],
  ])(
    "%s project list shows its state on a new-worktree draft and looks nothing up",
    async (_, fetchTrees, line) => {
      const { fetchCommands } = await open({ folder: "worktree", dir: "" }, { fetchTrees })
      await typeAt("/")
      expect(screen.getByText(line)).toBeTruthy()
      expect(options()).toHaveLength(0)
      expect(await press("Enter")).toBe(true)
      await press("Escape")
      expect(menu()).toBeNull()
      expect(fetchCommands).not.toHaveBeenCalled()
    },
  )
})

test("a harness switch opens $ at once, reads Codex's list and leaves the brief", async () => {
  const { fetchCommands } = await open({ brief: "run $" })
  await act(async () => {
    brief().setSelectionRange(5, 5)
    fireEvent.select(brief())
  })
  expect(menu()).toBeNull()
  await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Chat settings" })))
  await act(async () => {
    fireEvent.change(screen.getByLabelText("Harness"), { target: { value: "codex" } })
  })
  expect(rowNames()).toEqual(["$codex-skill"])
  expect(fetchCommands).toHaveBeenCalledWith(
    { project: "gx", dir: "/r/gx-wt/feature-x", harness: "codex" },
    "$",
  )
  expect(brief().value).toBe("run $")
})
