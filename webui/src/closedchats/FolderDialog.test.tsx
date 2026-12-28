// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { createRef } from "react"
import { afterEach, expect, test, vi } from "vitest"
import type { FetchWorktrees } from "../agents/newSession"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { SessionResult } from "../generated/server"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"
import { FolderDialog, type FolderDialogProps } from "./FolderDialog"

const trees =
  (...worktrees: string[]): FetchWorktrees =>
  async () => [{ project: "gx", root: "/src/gx", worktrees, tiers: {} }]

const ok = { refused: false, session: { id: "s-9" } } as SessionResult

afterEach(cleanup)

async function mount(props: Partial<FolderDialogProps> = {}, home?: string) {
  const opener = createRef<HTMLButtonElement>()
  const spies = {
    restore: vi.fn<FolderDialogProps["restore"]>(async () => ok),
    onRestored: vi.fn(),
    onClose: vi.fn(),
  }
  const state = { snapshot: { home } } as unknown as ConnectionState
  const conn = { getState: () => state, subscribe: () => () => {} } as unknown as Connection
  await act(async () => {
    renderThemed(
      <ConnectionContext.Provider value={conn}>
        <button type="button" ref={opener}>
          opener
        </button>
        <FolderDialog
          title="Fix the login"
          dir="/src/gone"
          project="gx"
          opener={opener}
          fetchTrees={trees("/src/wt/feature", "/src/wt/main")}
          {...spies}
          {...props}
        />
      </ConnectionContext.Provider>,
    )
  })
  return { opener, ...spies }
}

const picker = () => screen.getByRole<HTMLInputElement>("combobox", { name: "Worktree" })
const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name })
const click = (name: string) => act(async () => void fireEvent.click(button(name)))
const pressEscape = (el: Element) => act(async () => void fireEvent.keyDown(el, { key: "Escape" }))

async function pick(text: string, option: RegExp) {
  await act(async () => picker().focus())
  fireEvent.change(picker(), { target: { value: text } })
  fireEvent.click(screen.getByRole("option", { name: option }))
}

test("the dialog names the chat and its old folder", async () => {
  await mount()

  expect(screen.getByRole("dialog", { name: "Restore Fix the login" })).toBeTruthy()
  expect(screen.getByText("Restore Fix the login")).toBeTruthy()
  expect(
    screen.getByText("Its folder /src/gone is gone. Pick where the chat continues."),
  ).toBeTruthy()
})

test("the old folder shows the home folder as ~", async () => {
  await mount({ dir: "/home/me/dev/gone" }, "/home/me")

  expect(
    screen.getByText("Its folder ~/dev/gone is gone. Pick where the chat continues."),
  ).toBeTruthy()
})

test.each([
  { worktrees: ["/src/wt/feature", "/src/wt/main"], label: "main", dir: "/src/wt/main" },
  { worktrees: ["/src/wt/master"], label: "master", dir: "/src/wt/master" },
  { worktrees: ["/src/wt/feature"], label: "Project root", dir: "/src/gx" },
])("$label is preselected and sent", async ({ worktrees, label, dir }) => {
  const { restore, onRestored } = await mount({ fetchTrees: trees(...worktrees) })

  expect(picker().value).toBe(label)
  await click("Restore")

  expect(restore).toHaveBeenCalledWith({ dir })
  expect(onRestored).toHaveBeenCalledWith(ok)
})

test.each([
  { text: "feat", option: /^feature/, choice: { dir: "/src/wt/feature" } },
  { text: "fresh", option: /Create worktree/, choice: { worktree: "fresh" } },
])("picking $option sends its own choice", async ({ text, option, choice }) => {
  const { restore } = await mount()

  await pick(text, option)
  await click("Restore")

  expect(restore).toHaveBeenCalledWith(choice)
})

test("Restore is disabled while the folders load", async () => {
  await mount({ fetchTrees: () => new Promise(() => {}) })

  expect(button("Restore").disabled).toBe(true)
})

test("folders that cannot be loaded show New chat's error", async () => {
  await mount({
    fetchTrees: async () => {
      throw new Error("boom")
    },
  })

  expect(screen.getByRole("alert").textContent).toBe("Could not load the projects.")
  expect(button("Restore").disabled).toBe(true)
})

test("Restore is disabled and shows progress while the request runs", async () => {
  let answer: (res: SessionResult) => void = () => {}
  const restore = vi.fn(() => new Promise<SessionResult>((resolve) => (answer = resolve)))
  await mount({ restore })

  await click("Restore")
  const running = screen.getByRole<HTMLButtonElement>("button", { name: /Restore$/ })
  expect(running.disabled).toBe(true)
  expect(running.querySelector(".chakra-spinner")).toBeTruthy()
  await act(async () => void fireEvent.click(running))
  expect(restore).toHaveBeenCalledTimes(1)

  await act(async () => answer(ok))
})

test("a refusal and a failed launch stay in the dialog until a later try works", async () => {
  const restore = vi
    .fn<FolderDialogProps["restore"]>()
    .mockResolvedValueOnce({ refused: true, message: "name taken" } as SessionResult)
    .mockRejectedValueOnce(new WriteError("claude did not start"))
    .mockResolvedValueOnce(ok)
  const { onRestored } = await mount({ restore })

  await click("Restore")
  expect(screen.getByRole("alert").textContent).toBe("name taken")
  await click("Restore")
  expect(screen.getByRole("alert").textContent).toBe("claude did not start")
  expect(onRestored).not.toHaveBeenCalled()
  await click("Restore")

  expect(screen.queryByRole("alert")).toBeNull()
  expect(onRestored).toHaveBeenCalledWith(ok)
})

test("the dialog cannot be closed while its Restore runs, and can after a refusal", async () => {
  let answer: (res: SessionResult) => void = () => {}
  const restore = vi.fn(() => new Promise<SessionResult>((resolve) => (answer = resolve)))
  const { onClose } = await mount({ restore })
  await click("Restore")
  const dialog = screen.getByRole("dialog")

  expect(button("Cancel").disabled).toBe(true)
  await pressEscape(dialog)
  fireEvent.mouseDown(dialog.parentElement!)
  fireEvent.click(dialog.parentElement!)
  expect(onClose).not.toHaveBeenCalled()

  await act(async () => answer({ refused: true, message: "name taken" } as SessionResult))
  await click("Cancel")
  expect(onClose).toHaveBeenCalledTimes(1)
})

test("Cancel sends nothing and returns focus to the opener", async () => {
  const { restore, onClose, opener } = await mount()

  await click("Cancel")

  expect(onClose).toHaveBeenCalledTimes(1)
  expect(restore).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(opener.current)
})

test("Escape closes the picker's list first, then the dialog", async () => {
  const { onClose, opener } = await mount()
  await act(async () => picker().focus())
  expect(screen.getByRole("listbox")).toBeTruthy()

  await pressEscape(picker())
  expect(screen.queryByRole("listbox")).toBeNull()
  expect(onClose).not.toHaveBeenCalled()

  await pressEscape(picker())
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(document.activeElement).toBe(opener.current)
})
