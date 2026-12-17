import { fireEvent, screen, waitFor } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import type { AddProjectRequest, AddProjectResult, FolderCompletion } from "../generated/ops"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"
import { AddProjectDialog } from "./AddProjectDialog"

const home: FolderCompletion = {
  home: "/home/me",
  entries: [{ name: "dev", path: "/home/me/dev" }],
}

function open(
  over: {
    folders?: (path: string) => Promise<FolderCompletion>
    add?: (body: AddProjectRequest) => Promise<AddProjectResult>
  } = {},
) {
  const folders = vi.fn(over.folders ?? (async () => home))
  const add = vi.fn(over.add ?? (async () => ({ name: "x" })))
  const onAdded = vi.fn()
  const onClose = vi.fn()
  renderThemed(
    <AddProjectDialog
      fetchFolders={folders}
      addProject={add}
      onAdded={onAdded}
      onClose={onClose}
    />,
  )
  return { folders, add, onAdded, onClose }
}

const folderField = () => screen.getByLabelText("Folder") as HTMLInputElement
const nameField = () => screen.getByLabelText("Label") as HTMLInputElement

test("the Folder field starts as the home path plus a slash", async () => {
  open()
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
})

test("typing asks for the typed text and a pick fills the full path with a slash", async () => {
  const { folders } = open({
    folders: async (p) =>
      p === "/home/me/d"
        ? { home: "/home/me", entries: [{ name: "dev", path: "/home/me/dev" }] }
        : { home: "/home/me", entries: [] },
  })
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
  fireEvent.change(folderField(), { target: { value: "/home/me/d" } })
  fireEvent.click(await screen.findByRole("button", { name: "dev" }))
  expect(folders).toHaveBeenCalledWith("/home/me/d")
  expect(folderField().value).toBe("/home/me/dev/")
})

test("a late answer for older text does not overwrite the newer list", async () => {
  const release: { fn: (v: FolderCompletion) => void } = { fn: () => {} }
  const { folders } = open({
    folders: (p) =>
      p === "/a"
        ? new Promise((r) => (release.fn = r))
        : Promise.resolve({
            home: "/h",
            entries: p === "/ab" ? [{ name: "ab1", path: "/ab1" }] : [],
          }),
  })
  fireEvent.change(folderField(), { target: { value: "/a" } })
  fireEvent.change(folderField(), { target: { value: "/ab" } })
  await screen.findByText("ab1")
  release.fn({ home: "/h", entries: [{ name: "stale", path: "/stale" }] })
  await waitFor(() => expect(folders).toHaveBeenCalledTimes(3))
  expect(screen.queryByText("stale")).toBeNull()
})

test("an empty list shows no list and no error", async () => {
  open({ folders: async () => ({ home: "/home/me", entries: [] }) })
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
  expect(screen.queryByRole("group", { name: "Folders" })).toBeNull()
  expect(screen.queryByRole("alert")).toBeNull()
})

test("Add posts the typed path and name with no vcs key", async () => {
  const { add, onAdded } = open()
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
  fireEvent.change(folderField(), { target: { value: "/work/repo" } })
  fireEvent.change(nameField(), { target: { value: "repo2" } })
  fireEvent.click(screen.getByRole("button", { name: "Add" }))
  await waitFor(() => expect(onAdded).toHaveBeenCalled())
  expect(add).toHaveBeenCalledWith({ path: "/work/repo", name: "repo2" })
  expect(Object.keys(add.mock.calls[0]?.[0] ?? {}).includes("vcs")).toBe(false)
})

test("a refusal shows inline and keeps the dialog and both values", async () => {
  const { onAdded, onClose } = open({
    add: async () => ({ refused: true, message: "not a git repo" }),
  })
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
  fireEvent.change(nameField(), { target: { value: "mine" } })
  fireEvent.click(screen.getByRole("button", { name: "Add" }))
  expect((await screen.findByRole("alert")).textContent).toBe("not a git repo")
  expect(folderField().value).toBe("/home/me/")
  expect(nameField().value).toBe("mine")
  expect(onAdded).not.toHaveBeenCalled()
  expect(onClose).not.toHaveBeenCalled()
})

test("a thrown write shows the WriteError text inline", async () => {
  open({
    add: async () => {
      throw new WriteError("server said no")
    },
  })
  await waitFor(() => expect(folderField().value).toBe("/home/me/"))
  fireEvent.click(screen.getByRole("button", { name: "Add" }))
  expect((await screen.findByRole("alert")).textContent).toBe("server said no")
  expect(screen.getByRole("dialog")).toBeTruthy()
})

test("the list wraps long names so a phone has no sideways scroll", async () => {
  open()
  const item = await screen.findByRole("button", { name: "dev" })
  expect(getComputedStyle(item).overflowWrap).toBe("anywhere")
  expect(getComputedStyle(item.parentElement!).minWidth).toBe("0")
})
