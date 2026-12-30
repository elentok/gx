import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { closeConfirm } from "../actions/confirmRequest"
import { EventChatDraftsChanged } from "../generated/server"
import { PAGE_HEADER_BOTTOM_VAR } from "../page/usePublishHeaderBottom"
import { chatDraftImages } from "./draftImageApi"
import { brief, control, fakeDrafts, mount, pick, tierModels } from "./ChatDraftPage.testutil"
import type { ChatDraftOutcome, ChatStartOutcome } from "./chatDrafts"
import type { ChatDraftPickResult, DraftHistoryEntry } from "../generated/ops"
import type { ListHistory, PickChatHistory } from "../history/api"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  // A test may end with its confirm still up; the open picker would defer to it in the next one.
  closeConfirm()
})

/** Remove draft lives in the header's More actions menu: open it and pick Remove. */
async function removeDraft() {
  await act(async () => void fireEvent.click(screen.getByRole("button", { name: "More actions" })))
  await act(
    async () => void fireEvent.click(await screen.findByRole("menuitem", { name: "Remove" })),
  )
}

const where = () => screen.getByTestId("where").textContent
const typeBrief = (value: string) => fireEvent.change(brief(), { target: { value } })
const wait = (ms: number) => act(async () => void vi.advanceTimersByTime(ms))

const startButton = () => screen.getByRole("button", { name: "Start chat" }) as HTMLButtonElement
const startBlocked = () => startButton().getAttribute("aria-disabled") === "true"
/** The text Start's aria-describedby points at, or null without a reason. */
const startReason = () => {
  const id = startButton().getAttribute("aria-describedby")
  return id ? document.getElementById(id)?.textContent : null
}
const clickStart = () => act(async () => fireEvent.click(startButton()))

test("a Starred chat draft shows the title mark and its menu lists Unstar; an unstarred one shows neither", async () => {
  const spaces = [{ name: "Default", order: 0 }]
  await mount(fakeDrafts(), false, undefined, true, { starred: true }, spaces)
  expect(screen.getByTestId("title-star")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  expect(await screen.findByRole("menuitem", { name: "Unstar" })).toBeTruthy()
  cleanup()
  await mount(fakeDrafts(), false, undefined, true, {}, spaces)
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("the title star comes right after the title, before the Rename button", async () => {
  await mount(fakeDrafts(), false, undefined, true, { starred: true }, [
    { name: "Default", order: 0 },
  ])
  const star = screen.getByTestId("title-star")
  const rename = screen.getByRole("button", { name: "Rename" })
  expect(star.compareDocumentPosition(rename) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("Start posts the draft and goes to the new chat", async () => {
  const fake = fakeDrafts()
  await mount(fake)
  await clickStart()
  expect(fake.start).toHaveBeenCalledWith("c1", undefined)
  expect(where()).toBe("/agents/sess-9 creating")
})

test("Cmd+Enter in the brief starts the chat", async () => {
  const fake = fakeDrafts()
  await mount(fake)
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
  expect(fake.start).toHaveBeenCalledWith("c1", undefined)
  expect(where()).toBe("/agents/sess-9 creating")
  // Back skips the draft.
  expect(screen.getByTestId("where").dataset.how).toBe("REPLACE")
})

test("Ctrl+Enter in the brief starts the chat", async () => {
  const fake = fakeDrafts()
  await mount(fake)
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter", ctrlKey: true }))
  expect(fake.start).toHaveBeenCalledWith("c1", undefined)
})

test("plain Enter and Cmd+Enter on a blank brief do not start", async () => {
  const fake = fakeDrafts({ brief: "   " })
  await mount(fake)
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter" }))
  expect(fake.start).not.toHaveBeenCalled()
})

test("Start is blocked for a blank brief only, never while typing, with no reason text", async () => {
  vi.useFakeTimers()
  await mount(fakeDrafts())
  expect(startBlocked()).toBe(false)
  expect(startButton().getAttribute("disabled")).toBeNull()
  typeBrief("   ")
  expect(startBlocked()).toBe(true)
  expect(startReason()).toBeNull()
  expect(screen.queryByText("Write a brief to start.")).toBeNull()
  typeBrief("Something")
  expect(startBlocked()).toBe(false)
  expect(startReason()).toBeNull()
  expect(screen.getByRole("status").textContent).toBe("")
})

test("Start inside the debounce window sends the typed text with the start and saves nothing", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mount(fake)
  typeBrief("last words")
  await act(async () => fireEvent.click(startButton()))
  expect(fake.start).toHaveBeenCalledTimes(1)
  expect(fake.start).toHaveBeenCalledWith("c1", { brief: "last words" })
  expect(fake.save).not.toHaveBeenCalled()
})

test("Cmd+Enter does nothing while Start is blocked, and a click on blocked Start does not start", async () => {
  const fake = fakeDrafts({ brief: "" })
  await mountOpen(fake)
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
  await act(async () => fireEvent.click(startButton()))
  expect(fake.start).not.toHaveBeenCalled()
})

test("Start does not wrap", async () => {
  await mount(fakeDrafts())
  expect(getComputedStyle(startButton()).whiteSpace).toBe("nowrap")
})

test("a blocked Start with a reason opens a tooltip on focus", async () => {
  const upload = vi.spyOn(chatDraftImages, "upload").mockImplementation(() => new Promise(() => {}))
  await mount(fakeDrafts())
  await act(async () =>
    fireEvent.paste(brief(), { clipboardData: { files: [png()], types: ["Files"] } }),
  )
  await waitFor(() => expect(startReason()).toBe("Uploading images..."))
  await act(async () => startButton().focus())
  expect(await screen.findAllByText("Uploading images...")).not.toHaveLength(0)
  expect(document.querySelector("[role=tooltip]")).toBeTruthy()
  upload.mockRestore()
})

test("a failed Start shows the error, keeps the brief, and Start posts again", async () => {
  const fake = fakeDrafts()
  fake.start.mockImplementationOnce(async () => ({ kind: "failed", message: "harness not found" }))
  await mount(fake)
  await clickStart()
  expect(screen.getByRole("alert").textContent).toContain("harness not found")
  expect(brief().value).toBe("Split the auth work out.")
  expect(fake.remove).not.toHaveBeenCalled()
  await clickStart()
  expect(fake.start).toHaveBeenCalledTimes(2)
  expect(where()).toBe("/agents/sess-9 creating")
})

/** Harness, model and effort live in the model picker; tests that use them mount with it open. */
const modelButton = () => screen.getByTestId("draft-model-button")
const openPicker = () => act(async () => void fireEvent.click(modelButton()))
async function mountOpen(...args: Parameters<typeof mount>) {
  const mounted = await mount(...args)
  await openPicker()
  return mounted
}
const radio = (name: RegExp) => screen.getByRole("radio", { name })
const checkedRows = () =>
  screen
    .getAllByRole("radio")
    .filter((r) => r.getAttribute("aria-checked") === "true")
    .map((r) => r.textContent)
const stepperText = () => screen.getByTestId("effort-stepper").textContent
const step = (name: "Lower effort" | "Higher effort") =>
  act(async () => void fireEvent.click(screen.getByRole("button", { name })))

test("the page publishes its title row's bottom edge for toasts until it unmounts", async () => {
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
    () => ({ bottom: 64 }) as DOMRect,
  )
  const published = () => document.documentElement.style.getPropertyValue(PAGE_HEADER_BOTTOM_VAR)
  await mount(fakeDrafts())
  await screen.findByRole("textbox", { name: "Brief" })
  expect(published()).toBe("64px")
  cleanup()
  expect(published()).toBe("")
  vi.restoreAllMocks()
})

test("the settings and the brief render and Start is enabled", async () => {
  await mountOpen(fakeDrafts())
  expect(control("Project").value).toBe("gx")
  expect(control("Folder").value).toBe("split-auth-abc123")
  expect(screen.getByRole("tab", { name: "Claude" }).getAttribute("aria-selected")).toBe("true")
  expect(checkedRows()).toEqual([expect.stringMatching(/Opus/)])
  expect(stepperText()).toBe("High")
  expect(screen.getByRole("textbox", { name: "Title" })).toBe(control("Title"))
  expect(control("Title").value).toBe("split-auth")
  expect(brief().value).toBe("Split the auth work out.")
  expect(startBlocked()).toBe(false)
})

test("a long Title ends in an ellipsis instead of a hard clip", async () => {
  await mountOpen(fakeDrafts())
  expect(getComputedStyle(control("Title")).textOverflow).toBe("ellipsis")
})

test("the picker lists the Default row with the tier's model dimmed, then the harness's models, with no tier rows", async () => {
  await mountOpen(fakeDrafts({ model: "", effort: "" }))
  const rows = screen.getAllByRole("radio").map((r) => r.textContent)
  expect(rows).toEqual([
    expect.stringMatching(/^Default.*Opus/),
    expect.any(String),
    expect.any(String),
  ])
  expect(rows.slice(1).join(" ")).toMatch(/Opus/)
  expect(rows.slice(1).join(" ")).toMatch(/Sonnet/)
  expect(checkedRows()).toEqual([rows[0]])
})

test.each([
  [
    "a tab",
    () => fireEvent.click(screen.getByRole("tab", { name: "Codex" })),
    { harness: "codex", model: "", effort: "" },
  ],
  ["a model", () => fireEvent.click(radio(/Sonnet/)), { model: "sonnet" }],
  [
    "an effort step",
    () => fireEvent.click(screen.getByRole("button", { name: "Lower effort" })),
    { effort: "low" },
  ],
])("%s saves once with the revision and only those fields", async (_name, act1, body) => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mountOpen(fake)
  await act(async () => void act1())
  await wait(800)
  expect(fake.save).toHaveBeenCalledTimes(1)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    ...body,
  })
})

test("renaming the title saves once with only the name", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mount(fake)
  fireEvent.change(control("Title"), { target: { value: "renamed" } })
  await wait(800)
  expect(fake.save).toHaveBeenCalledTimes(1)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    name: "renamed",
  })
})

test("a model pick closes the picker and an effort step keeps it open", async () => {
  const fake = fakeDrafts()
  await mountOpen(fake)
  await step("Lower effort")
  expect(screen.getByRole("dialog", { name: "Choose model" })).toBeTruthy()
  expect(stepperText()).toBe("Low")
  await act(async () => void fireEvent.click(radio(/Sonnet/)))
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull())
  expect(modelButton().textContent).toMatch(/Sonnet/)
  expect(screen.getByRole("button", { name: /^Open model picker: .*Sonnet/ })).toBe(modelButton())
})

test("a model change inside one harness keeps the effort", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mountOpen(fake)
  await act(async () => void fireEvent.click(radio(/Sonnet/)))
  await wait(800)
  expect(fake.save).toHaveBeenCalledWith(expect.not.objectContaining({ effort: expect.anything() }))
  expect(fake.stored.effort).toBe("high")
})

test.each([
  ["Project", "other", { project: "other" }],
  ["Folder", "Trunk checkout", { folder: "trunk" }],
  ["Folder", "Source folder", { folder: "source" }],
])("picking %s %s from its combobox saves only that field", async (label, option, body) => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mount(fake)
  pick(label, option)
  await wait(800)
  expect(fake.save).toHaveBeenCalledTimes(1)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    ...body,
  })
})

test("typing in Folder filters the list and offers a new worktree", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts({ folder: "source" })
  await mount(fake)
  fireEvent.focus(control("Folder"))
  fireEvent.change(control("Folder"), { target: { value: "trunk" } })
  expect(screen.queryByRole("option", { name: /Source folder/ })).toBeNull()
  expect(screen.getByRole("option", { name: /Trunk checkout/ })).toBeTruthy()
  fireEvent.change(control("Folder"), { target: { value: "fresh" } })
  fireEvent.click(screen.getByRole("option", { name: /Create worktree/ }))
  await wait(800)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    folder: "worktree",
    worktree: "fresh",
  })
})

test("Folder lists the project's existing worktrees and picking one saves its path", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts({ folder: "source" })
  await mount(fake)
  fireEvent.focus(control("Folder"))
  // The trunk worktree is the Trunk checkout row, not a second row.
  expect(screen.queryByRole("option", { name: /^main/ })).toBeNull()
  fireEvent.change(control("Folder"), { target: { value: "feat" } })
  fireEvent.click(screen.getByRole("option", { name: /feature-x/ }))
  await wait(800)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    folder: "dir",
    dir: "/r/gx-wt/feature-x",
  })
})

test("the title is the name: editing it saves the name", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts({ name: "" })
  await mount(fake)
  expect((control("Title") as HTMLInputElement).placeholder).toBe("Untitled chat")
  fireEvent.change(control("Title"), { target: { value: "auth" } })
  await wait(800)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    name: "auth",
  })
})

test("an unset model and effort show what the chat will launch with, never Default", async () => {
  await mountOpen(fakeDrafts({ model: "", effort: "" }), false, {
    model: "claude-opus-4-5",
    effort: "high",
  })
  expect(modelButton().textContent).toMatch(/Opus/)
  expect(stepperText()).toBe("High")
  expect(checkedRows()).toEqual([expect.stringMatching(/^Default/)])
})

test("an unresolved default shows Model and Agent default alone, and no Auto", async () => {
  tierModels.claude = {}
  try {
    await mountOpen(fakeDrafts({ model: "", effort: "" }))
    expect(modelButton().textContent).toBe("Model")
    expect(stepperText()).toBe("Agent default")
    expect(screen.queryByRole("button", { name: "Higher effort" })).toBeNull()
    expect(document.body.textContent).not.toMatch(/Auto/)
  } finally {
    tierModels.claude = { worker: "opus" }
  }
})

test("an unset model shows the worker tier's model, not the probe's default", async () => {
  await mountOpen(fakeDrafts({ model: "", effort: "" }), false, {
    model: "claude-haiku-4-5",
    effort: "",
  })
  expect(modelButton().textContent).toMatch(/Opus/)
})

test("a Codex draft shows the worker effort once and starts with the project defaults", async () => {
  const fake = fakeDrafts({ harness: "codex", model: "", effort: "" })
  const model = "gpt-5.5-codex"
  await mountOpen(fake, false, { model, effort: "low" }, false, {
    fetchTrees: async () => [
      {
        project: "gx",
        root: "/r/gx",
        worktrees: [],
        tiers: {},
        tier_models: { codex: { worker: model } },
        tier_efforts: { codex: { worker: "medium" } },
      },
    ],
  })

  expect(stepperText()).toBe("Medium")
  expect(screen.getByRole("tab", { name: "Codex" }).getAttribute("aria-selected")).toBe("true")
  await clickStart()
  expect(fake.start).toHaveBeenCalledWith("c1", undefined)
})

test("a step on the Default row saves the tier's model with the effort", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts({ model: "", effort: "" })
  await mountOpen(fake, false, { model: "claude-opus-4-5", effort: "" })
  await step("Higher effort")
  await wait(800)
  expect(fake.save).toHaveBeenCalledWith({
    id: "c1",
    brief: "Split the auth work out.",
    revision: 3,
    effort: "low",
    model: "opus",
  })
})

test("two effort steps on the Default row of an alias tier keep the stepper and one row", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts({ model: "", effort: "" })
  await mountOpen(fake, false, { model: "", effort: "" }, true, {
    fetchModels: async () => ({
      models: [
        {
          id: "claude-opus-5-5",
          family: "opus",
          version: { major: 5, minor: 5 },
          efforts: ["low", "medium", "high"],
        },
      ],
      aliases: [],
      refreshing: false,
      default_model: "",
      default_effort: "",
    }),
  })
  await step("Higher effort")
  await step("Higher effort")
  expect(screen.getByTestId("effort-stepper")).toBeTruthy()
  expect(screen.queryByRole("radio", { name: /^Opus$/ })).toBeNull()
  expect(checkedRows()).toHaveLength(1)
  expect(checkedRows()[0]).toContain("Opus 5.5")
  expect(modelButton().textContent).toBe("Opus 5.5")
})

test("an open picker asks again while the server still reads the list, and shows the rows", async () => {
  vi.useFakeTimers()
  const rows = {
    models: [
      {
        id: "claude-opus-5-5",
        family: "opus",
        version: { major: 5, minor: 5 },
        efforts: ["low", "medium", "high"],
      },
    ],
    aliases: [],
    default_model: "",
    default_effort: "",
  }
  // The page reads once on mount and again on open; only the poll gets the rows.
  const pending = { ...rows, models: [], refreshing: true }
  const fetchModels = vi
    .fn()
    .mockResolvedValueOnce(pending)
    .mockResolvedValueOnce(pending)
    .mockResolvedValue({ ...rows, refreshing: false })
  await mountOpen(fakeDrafts({ model: "", effort: "" }), false, undefined, true, { fetchModels })
  expect(screen.queryByRole("radio", { name: /Opus 5.5/ })).toBeNull()
  await wait(1500)
  expect(fetchModels).toHaveBeenCalledTimes(3)
  expect(screen.getAllByRole("radio", { name: /Opus 5.5/ }).length).toBeGreaterThan(0)
})

const png = (name = "a.png") =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], name, {
    type: "image/png",
  })

test("Add file opens the file picker, and a chosen file uploads to the draft", async () => {
  const upload = vi.spyOn(chatDraftImages, "upload").mockResolvedValue({ id: "img1" })
  await mount(fakeDrafts())
  const click = vi.spyOn(screen.getByTestId("image-input"), "click")
  fireEvent.click(screen.getByRole("button", { name: "Add file" }))
  expect(click).toHaveBeenCalled()
  await act(async () =>
    fireEvent.change(screen.getByTestId("image-input"), { target: { files: [png()] } }),
  )
  await screen.findByRole("button", { name: /^1 image\b.*Review images/ })
  expect(upload).toHaveBeenCalledWith("c1", expect.any(File))
  upload.mockRestore()
})

test("a pasted image uploads, and Start waits for an upload in flight", async () => {
  let finish: (saved: { id: string }) => void = () => {}
  const upload = vi
    .spyOn(chatDraftImages, "upload")
    .mockImplementation(() => new Promise((resolve) => (finish = resolve)))
  await mount(fakeDrafts())
  await act(async () =>
    fireEvent.paste(brief(), { clipboardData: { files: [png()], types: ["Files"] } }),
  )
  await waitFor(() => expect(upload).toHaveBeenCalledWith("c1", expect.any(File)))
  expect(startBlocked()).toBe(true)
  expect(startReason()).toBe("Uploading images...")
  await act(async () => finish({ id: "img1" }))
  expect(startBlocked()).toBe(false)
  upload.mockRestore()
})

test("a stale revision on a settings change shows the banner", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.save.mockResolvedValueOnce({ kind: "conflict" })
  await mountOpen(fake)
  await step("Lower effort")
  await wait(800)
  expect(screen.getByText("This draft changed on another device.")).toBeTruthy()
})

test("an empty draft opens with the placeholder, a disabled Start and its blocker", async () => {
  await mountOpen(
    fakeDrafts({ brief: "", name: "", model: "", effort: "", label: "Untitled chat" }),
  )
  expect(brief().value).toBe("")
  expect(brief().placeholder).toBe("What should the new chat start from?")
  expect(startBlocked()).toBe(true)
  expect(startReason()).toBeNull()
  expect(checkedRows()).toEqual([expect.stringMatching(/^Default/)])
  // The draft has no brief and no images, so Remove asks nothing.
  await removeDraft()
  expect(screen.queryByRole("alertdialog")).toBeNull()
  await waitFor(() => expect(where()).toBe("/epics This draft was removed."))
})

test("typing saves after 800 ms with the draft's revision", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mount(fake)
  typeBrief("A new brief")
  await wait(799)
  expect(fake.save).not.toHaveBeenCalled()
  await wait(1)
  expect(fake.save).toHaveBeenCalledWith({ id: "c1", brief: "A new brief", revision: 3 })
  typeBrief("A newer brief")
  await wait(800)
  expect(fake.save).toHaveBeenLastCalledWith({ id: "c1", brief: "A newer brief", revision: 4 })
})

const savedFile = (id: string, name: string) => ({
  images: [id],
  files: [{ id, name, size: 2048 }],
})

test("a loaded draft with only a file shows its chip, asks before Remove and cannot start", async () => {
  await mount(fakeDrafts({ brief: "", ...savedFile("f1", "notes.txt") }))
  expect(screen.getByTitle("notes.txt").textContent).toBe("notes.txt2 KB✕")
  expect(startBlocked()).toBe(true)
  await removeDraft()
  expect(await screen.findByRole("alertdialog")).toBeTruthy()
})

test("Load theirs replaces the file chips with the server's", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts(savedFile("f1", "mine.txt"))
  fake.save.mockResolvedValueOnce({ kind: "conflict" })
  await mount(fake)
  typeBrief("Mine")
  await wait(800)
  Object.assign(fake.stored, savedFile("f2", "theirs.txt"), { revision: 9 })
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Load theirs" })))
  expect(screen.getByTitle("theirs.txt").textContent).toBe("theirs.txt2 KB✕")
  expect(screen.queryByTitle("mine.txt")).toBeNull()
})

test("a stale revision shows the banner and Load theirs takes the server's copy", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.save.mockResolvedValueOnce({ kind: "conflict" })
  await mount(fake)
  fake.stored.brief = "Their brief"
  fake.stored.revision = 9
  typeBrief("Mine")
  await wait(800)
  expect(screen.getByText("This draft changed on another device.")).toBeTruthy()
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Load theirs" })))
  expect(brief().value).toBe("Their brief")
  expect(screen.queryByText("This draft changed on another device.")).toBeNull()
  typeBrief("Edited after")
  await wait(800)
  expect(fake.save).toHaveBeenLastCalledWith({ id: "c1", brief: "Edited after", revision: 9 })
})

test("Keep mine saves the brief on the server's revision", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.save.mockResolvedValueOnce({ kind: "conflict" })
  await mount(fake)
  fake.stored.revision = 9
  typeBrief("Mine")
  await wait(800)
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Keep mine" })))
  expect(fake.save).toHaveBeenLastCalledWith({ id: "c1", brief: "Mine", revision: 9 })
})

test("a failed save shows Not saved and retries", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.save.mockRejectedValueOnce(new Error("offline"))
  await mount(fake)
  typeBrief("Mine")
  await wait(800)
  expect(screen.getByText("Not saved, retrying")).toBeTruthy()
  await wait(5000)
  expect(fake.save).toHaveBeenCalledTimes(2)
  expect(screen.queryByText("Not saved, retrying")).toBeNull()
  expect(fake.stored.brief).toBe("Mine")
})

async function composerCancel() {
  await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Composer menu" })))
  await act(
    async () => void fireEvent.click(await screen.findByRole("menuitem", { name: "Cancel" })),
  )
}

test("the card's Composer menu Cancel on a draft with a brief asks before it deletes", async () => {
  const fake = fakeDrafts()
  await mount(fake)
  await composerCancel()
  const popover = await screen.findByRole("alertdialog")
  expect(fake.remove).not.toHaveBeenCalled()
  fireEvent.click(within(popover).getByRole("button", { name: /^Cancel/ }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(fake.remove).not.toHaveBeenCalled()
  await composerCancel()
  const again = await screen.findByRole("alertdialog")
  await act(async () => fireEvent.click(within(again).getByRole("button", { name: /^Remove/ })))
  await waitFor(() => expect(fake.remove).toHaveBeenCalledWith("c1"))
  expect(where()).toBe("/epics This draft was removed.")
})

test("the card's Composer menu Cancel on an empty draft deletes at once", async () => {
  const fake = fakeDrafts({ brief: "", images: [] })
  await mount(fake)
  await composerCancel()
  expect(screen.queryByRole("alertdialog")).toBeNull()
  await waitFor(() => expect(fake.remove).toHaveBeenCalledWith("c1"))
  await waitFor(() => expect(where()).toBe("/epics This draft was removed."))
})

test("Remove asks, then deletes the draft and goes to the Epics page with the note", async () => {
  const fake = fakeDrafts()
  await mount(fake)
  await removeDraft()
  const popover = await screen.findByRole("alertdialog")
  expect(fake.remove).not.toHaveBeenCalled()
  fireEvent.click(within(popover).getByRole("button", { name: /^Cancel/ }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(fake.remove).not.toHaveBeenCalled()
  await removeDraft()
  const again = await screen.findByRole("alertdialog")
  await act(async () => fireEvent.click(within(again).getByRole("button", { name: /^Remove/ })))
  await waitFor(() => expect(fake.remove).toHaveBeenCalledWith("c1"))
  expect(where()).toBe("/epics This draft was removed.")
})

test("an empty chat draft removes with no confirm", async () => {
  const fake = fakeDrafts({ brief: "", images: [] })
  await mount(fake)
  await removeDraft()
  expect(screen.queryByRole("alertdialog")).toBeNull()
  await waitFor(() => expect(fake.remove).toHaveBeenCalledWith("c1"))
})

test("with workspaces the ⋯ lists Rename, Move to workspace, Remove, and Remove is red", async () => {
  await mount(fakeDrafts(), false, { model: "", effort: "" }, true, {}, [
    { name: "Default", order: 0 },
    { name: "Work", order: 1 },
  ])
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  const items = await screen.findAllByRole("menuitem")
  expect(items.map((i) => i.textContent)).toEqual([
    "Rename",
    "Move to workspace›",
    "Star",
    "Remove",
  ])
  expect(getComputedStyle(items[3]!).color).not.toBe(getComputedStyle(items[0]!).color)
})

test("a chat draft with an image and no brief asks before Remove", async () => {
  const fake = fakeDrafts({ brief: "", images: ["img1"] })
  await mount(fake)
  await removeDraft()
  expect(await screen.findByRole("alertdialog")).toBeTruthy()
  expect(fake.remove).not.toHaveBeenCalled()
})

test("Rename from the ⋯ focuses the Title field", async () => {
  await mount(fakeDrafts())
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Rename" }))
  await waitFor(() => expect(document.activeElement).toBe(screen.getByLabelText("Title")))
})

test("a draft that is gone goes to the Epics page with the note", async () => {
  const fake = fakeDrafts()
  fake.read.mockResolvedValueOnce({ kind: "gone" })
  await mount(fake)
  expect(where()).toBe("/epics This draft was removed.")
})

test("a draft that was started goes to its session", async () => {
  const fake = fakeDrafts()
  fake.read.mockResolvedValueOnce({ kind: "gone", started: "sess-1" })
  await mount(fake)
  expect(where()).toBe("/agents/sess-1 creating")
})

test("a chat-drafts-changed event that reads gone does not leave the page while Start runs", async () => {
  const fake = fakeDrafts()
  let finish!: (r: ChatStartOutcome) => void
  fake.start.mockImplementationOnce(() => new Promise((r) => (finish = r)))
  const { emit } = await mount(fake)
  await clickStart()
  fake.read.mockResolvedValueOnce({ kind: "gone" })
  await emit(EventChatDraftsChanged)
  expect(screen.queryByTestId("where")).toBeNull()
  await act(async () => finish({ kind: "gone", started: "sess-4" }))
  expect(where()).toBe("/agents/sess-4 creating")
})

test("a late save answer after Start changes nothing, and no save goes out while Start runs", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  let answer!: (r: ChatDraftOutcome) => void
  fake.save.mockImplementationOnce(() => new Promise((r) => (answer = r)))
  let finish!: (r: ChatStartOutcome) => void
  fake.start.mockImplementationOnce(() => new Promise((r) => (finish = r)))
  await mount(fake)
  typeBrief("first")
  await wait(800)
  expect(fake.save).toHaveBeenCalledTimes(1)
  typeBrief("second")
  await clickStart()
  expect(fake.start).toHaveBeenCalledWith("c1", { brief: "second" })
  await act(async () => answer({ kind: "gone", started: "sess-7" }))
  expect(screen.queryByTestId("where")).toBeNull()
  await wait(5000)
  await act(async () => void window.dispatchEvent(new Event("pagehide")))
  expect(fake.save).toHaveBeenCalledTimes(1)
  await act(async () => finish({ kind: "started", session: "sess-9" }))
  expect(where()).toBe("/agents/sess-9 creating")
})

test("a late conflict from a save sent before Start raises no banner", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  let answer!: (r: ChatDraftOutcome) => void
  fake.save.mockImplementationOnce(() => new Promise((r) => (answer = r)))
  fake.start.mockImplementationOnce(() => new Promise(() => {}))
  await mount(fake)
  typeBrief("first")
  await wait(800)
  await clickStart()
  await act(async () => answer({ kind: "conflict" }))
  expect(screen.queryByText("This draft changed on another device.")).toBeNull()
})

test("Start does not start while the conflict banner shows", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.save.mockResolvedValueOnce({ kind: "conflict" })
  await mount(fake)
  typeBrief("Mine")
  await wait(800)
  expect(screen.getByText("This draft changed on another device.")).toBeTruthy()
  await clickStart()
  await act(async () => fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
  expect(fake.start).not.toHaveBeenCalled()
})

test("a refused edit keeps the typed text, and the next autosave uses the re-read revision", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  fake.start.mockImplementationOnce(async () => {
    fake.stored.revision = 8
    return { kind: "failed", message: "no such model" }
  })
  await mount(fake)
  typeBrief("typed")
  await clickStart()
  expect(screen.getByRole("alert").textContent).toContain("no such model")
  expect(brief().value).toBe("typed")
  // The refused edit left the draft as it was, so the text is still unsaved and goes out now.
  expect(fake.save).toHaveBeenCalledTimes(1)
  expect(fake.save).toHaveBeenLastCalledWith({ id: "c1", brief: "typed", revision: 8 })
  await clickStart()
  expect(fake.start).toHaveBeenCalledTimes(2)
  expect(where()).toBe("/agents/sess-9 creating")
})

test("changed settings go in Start's edit and unchanged ones stay out", async () => {
  vi.useFakeTimers()
  const fake = fakeDrafts()
  await mountOpen(fake)
  await step("Lower effort")
  await clickStart()
  expect(fake.save).not.toHaveBeenCalled()
  expect(fake.start).toHaveBeenCalledWith("c1", {
    brief: "Split the auth work out.",
    effort: "low",
  })
})

test("a chat-drafts-changed event that finds the draft gone leaves the page", async () => {
  const fake = fakeDrafts()
  const { emit } = await mount(fake)
  fake.read.mockResolvedValueOnce({ kind: "gone" })
  await emit(EventChatDraftsChanged)
  expect(where()).toBe("/epics This draft was removed.")
})

test("on a wide screen the model button sits in the card, and the paperclip is in the footer", async () => {
  await mount(fakeDrafts())
  expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull()
  await openPicker()
  expect(screen.getByRole("tablist", { name: "Harness" })).toBeTruthy()
  expect(screen.queryByRole("combobox", { name: "Effort" })).toBeNull()
  const attach = screen.getByRole("button", { name: "Add file" })
  // The settings button, the text, attach and Start all sit in one card; the title does not.
  const card = screen.getByRole("group", { name: "Composer" })
  expect(card.contains(attach)).toBe(true)
  expect(card.contains(screen.getByRole("button", { name: "Start chat" }))).toBe(true)
  expect(card.contains(modelButton())).toBe(true)
  expect(card.contains(control("Title"))).toBe(false)
})

test("on a phone the model button shows the name, and its popover steps the effort and closes on Escape", async () => {
  await mount(
    fakeDrafts({ model: "", effort: "" }),
    false,
    {
      model: "claude-opus-4-5",
      effort: "high",
    },
    false,
  )
  expect(modelButton().textContent).toMatch(/Opus/)
  await openPicker()
  // A popover, not a bottom sheet.
  expect(screen.queryByTestId("grab-handle")).toBeNull()
  expect(screen.getByRole("dialog", { name: "Choose model" })).toBeTruthy()
  await step("Lower effort")
  expect(stepperText()).toBe("Low")
  // A loaded run can drop the first Escape before the popover is ready for it; Escape on an open
  // popover is idempotent, so poll the whole action.
  await waitFor(() => {
    const dialog = screen.queryByRole("dialog", { name: "Choose model" })
    if (dialog) fireEvent.keyDown(dialog, { key: "Escape" })
    expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull()
  })
})

describe("History", () => {
  const entry: DraftHistoryEntry = {
    id: "e1",
    savedAt: new Date().toISOString(),
    text: "Restored brief",
    imageCount: 1,
    hasFile: false,
    imagesDropped: false,
    project: "other",
    slug: "",
    name: "restored-name",
    harness: "codex",
    model: "gpt",
    effort: "low",
    folder: "source",
    composer: "",
  }
  const listHistory = vi.fn<ListHistory>(async () => ({
    list: "chat-drafts",
    max: 50,
    entries: [entry],
  }))
  // The server keeps the page's settings, so the entry's other values must not show.
  const pickResult = (): ChatDraftPickResult => ({
    notices: ["1 image missing"],
    draft: {
      ...fakeDrafts().stored,
      name: "restored-name",
      brief: "Restored brief",
      revision: 10,
      images: ["img1"],
      label: "restored-name",
    },
  })
  const history = () => screen.getByRole("button", { name: "History" })
  const restore = () => screen.getByRole("button", { name: "Restore" }) as HTMLButtonElement
  // The phone popup picks in two steps: tap a row, then Restore.
  const openPopup = async () => {
    await act(async () => void fireEvent.click(history()))
    await act(async () => void fireEvent.click(screen.getByText("Restored brief")))
  }
  const mountPhone = (fake: ReturnType<typeof fakeDrafts>, pickHistory?: PickChatHistory) =>
    mount(fake, false, undefined, false, { listHistory, pickHistory })

  test("a wide page shows the History text and a phone shows the icon only", async () => {
    await mount(fakeDrafts())
    expect(history().textContent).toBe("History")
    cleanup()
    await mountPhone(fakeDrafts())
    expect(history().textContent).toBe("")
    expect(history().getAttribute("aria-label")).toBe("History")
  })

  test("the button opens the Chat drafts list only", async () => {
    vi.useFakeTimers()
    await mount(fakeDrafts(), false, undefined, true, { listHistory })
    await act(async () => void fireEvent.click(history()))
    expect(listHistory).toHaveBeenCalledWith({ list: "chat-drafts" })
    expect(screen.getByText("Chat drafts")).toBeTruthy()
    expect(screen.getByText("Restored brief")).toBeTruthy()
  })

  test("a pick sends the revision, adopts brief, images and name, and leaves the page saved", async () => {
    vi.useFakeTimers()
    const fake = fakeDrafts()
    const pickHistory = vi.fn<PickChatHistory>(async () => pickResult())
    await mountPhone(fake, pickHistory)
    await openPopup()
    await act(async () => void fireEvent.click(restore()))
    expect(pickHistory).toHaveBeenCalledWith({ entry_id: "e1", draft_id: "c1", revision: 3 })
    expect(brief().value).toBe("Restored brief")
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe(
      "restored-name",
    )
    expect(screen.getAllByRole("button", { name: /Review images/ })).toHaveLength(1)
    expect(screen.getByText("1 image missing")).toBeTruthy()
    expect(screen.queryByRole("button", { name: "Restore" })).toBeNull()
    expect(document.activeElement).toBe(brief())
    expect(screen.getByRole("status").textContent).toBe("")
    await wait(800)
    expect(fake.save).not.toHaveBeenCalled()
    typeBrief("more")
    await wait(800)
    expect(fake.save).toHaveBeenCalledWith({ id: "c1", brief: "more", revision: 10 })
  })

  test("a pick replaces the file chips with the picked entry's", async () => {
    const picked = pickResult()
    Object.assign(picked.draft!, savedFile("f2", "picked.txt"))
    await mountPhone(fakeDrafts(savedFile("f1", "old.txt")), async () => picked)
    await openPopup()
    await act(async () => void fireEvent.click(restore()))
    expect(screen.getByTitle("picked.txt").textContent).toBe("picked.txt2 KB✕")
    expect(screen.queryByTitle("old.txt")).toBeNull()
  })

  test("Restore stays enabled while the person types", async () => {
    vi.useFakeTimers()
    const pickHistory = vi.fn<PickChatHistory>(async () => pickResult())
    await mountPhone(fakeDrafts(), pickHistory)
    typeBrief("typing")
    await openPopup()
    expect(restore().disabled).toBe(false)
    expect(screen.queryByText("Saving…")).toBeNull()
  })

  test("a revision conflict closes the popup and raises the banner, brief unchanged", async () => {
    vi.useFakeTimers()
    const pickHistory = vi.fn<PickChatHistory>(async () => ({
      refused: true,
      reason: "revision-conflict",
      notices: [],
    }))
    await mountPhone(fakeDrafts(), pickHistory)
    await openPopup()
    await act(async () => void fireEvent.click(restore()))
    expect(screen.queryByRole("button", { name: "Restore" })).toBeNull()
    expect(screen.getByText("This draft changed on another device.")).toBeTruthy()
    for (const name of ["Load theirs", "Keep mine"])
      expect(screen.getByRole("button", { name })).toBeTruthy()
    expect(brief().value).toBe("Split the auth work out.")
  })
})

describe("Claude cannot start", () => {
  const wide = (login: "logged-out" | "keychain-locked" | "logged-in" | "unclear", over = {}) => {
    const fake = fakeDrafts({ images: ["img1"], ...over })
    return mount(fake, false, undefined, true, { login }).then(() => fake)
  }

  test.each([
    ["logged-out", "Claude is logged out", "Log in to Claude", {}],
    ["keychain-locked", "The keychain on the gx Mac is locked", "Check again", {}],
    ["logged-out", "Claude is logged out", "Log in to Claude", { source_dir: "/r/gx" }],
  ] as const)(
    "a %s login blocks Start chat and the key send %#",
    async (login, title, fix, over) => {
      const fake = await wide(login, over)
      expect(startBlocked()).toBe(true)
      expect(screen.getByText(title)).toBeTruthy()
      expect(screen.getByRole("button", { name: fix })).toBeTruthy()
      await clickStart()
      await act(async () => fireEvent.keyDown(brief(), { key: "Enter", metaKey: true }))
      expect(fake.start).not.toHaveBeenCalled()
      expect(fake.remove).not.toHaveBeenCalled()
      expect(brief().value).toBe("Split the auth work out.")
      expect(screen.getByRole("button", { name: /^1 image\b.*Review images/ })).toBeTruthy()
    },
  )

  test.each([
    ["logged-out", { harness: "codex" }],
    ["keychain-locked", { harness: "codex" }],
    ["logged-in", {}],
    ["unclear", {}],
  ] as const)("a %s login leaves Start chat enabled %#", async (login, over) => {
    await wide(login, over)
    expect(startBlocked()).toBe(false)
    expect(screen.queryByRole("button", { name: /Log in to Claude|Check again/ })).toBeNull()
  })
})

test.each([
  [["a.txt"], "files"],
  [["a.txt", "b.txt"], "files"],
])("Start's reasons for %s say %s", async (names, noun) => {
  const fails: (() => void)[] = []
  const upload = vi
    .spyOn(chatDraftImages, "upload")
    .mockImplementation(
      () => new Promise((_, reject) => void fails.push(() => reject(new Error("boom")))),
    )
  await mount(fakeDrafts())
  const files = names.map((n) => new File(["hello"], n))
  await act(async () => fireEvent.paste(brief(), { clipboardData: { files, types: ["Files"] } }))
  await waitFor(() => expect(startReason()).toBe(`Uploading ${noun}...`))
  await waitFor(() => expect(fails).toHaveLength(names.length))
  await act(async () => {
    for (const fail of fails) fail()
  })
  expect(startReason()).toBe(`Remove or retry the failed ${noun}.`)
  upload.mockRestore()
})
