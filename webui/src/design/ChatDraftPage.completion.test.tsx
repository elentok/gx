import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { clearCommandListCache, type FetchCommands } from "../commands/useCommandList"
import type { ChatDraft, SessionCommandEntry } from "../generated/server"
import { brief, fakeDrafts, mount } from "./ChatDraftPage.testutil"

afterEach(() => {
  cleanup()
  clearCommandListCache()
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
  page: { fetchCommands?: FetchCommands; wide?: boolean; viMode?: boolean } = {},
) {
  const fake = fakeDrafts({ brief: "", folder: "source", dir: "/r/gx-wt/feature-x", ...over })
  const fetchCommands = page.fetchCommands ?? commands()
  await mount(fake, page.viMode, undefined, page.wide, { fetchCommands })
  return { fake, fetchCommands }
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

  test("the vi editor shows no menu", async () => {
    const { fetchCommands } = await open({ brief: "/" }, { viMode: true })
    expect(menu()).toBeNull()
    expect(fetchCommands).not.toHaveBeenCalled()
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
