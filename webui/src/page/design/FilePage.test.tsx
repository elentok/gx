import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { renderThemed } from "../../ui/render"
import { FilePage } from "./FilePage"

afterEach(cleanup)

const files = [
  { id: "f1", name: "server.log", size: 49152 },
  { id: "f2", name: "design.pdf", size: 1258291 },
  { id: "f3", name: "notes" },
]

const open = (start = 0) =>
  renderThemed(<FilePage files={files} start={start} onClose={() => {}} />)

const shows = (...texts: string[]) => {
  const page = screen.getByRole("dialog").textContent
  for (const text of texts) expect(page).toContain(text)
}
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }))
const button = (name: string) => screen.queryByRole("button", { name })
const key = (k: string) => fireEvent.keyDown(window, { key: k })

test("shows the name, type, size and position of the current file", () => {
  open()
  shows("server.log", "LOG · 48 KB", "No preview for this file", "File 1 of 3 · read only")
  press("Next file")
  shows("design.pdf", "PDF · 1.2 MB", "File 2 of 3 · read only")
})

test("shows no size for a missing file", () => {
  open(2)
  shows("notes", "File 3 of 3")
  expect(screen.getByRole("dialog").textContent).not.toMatch(/ [KMG]?B|·.*·/)
})

test("arrow keys stop at the first and last file", () => {
  open()
  key("ArrowLeft")
  shows("File 1 of 3")
  key("ArrowRight")
  key("ArrowRight")
  key("ArrowRight")
  shows("File 3 of 3")
  key("ArrowLeft")
  shows("File 2 of 3")
})

test("renders a step button only when there is somewhere to go, and none disabled", () => {
  open()
  expect(button("Previous file")).toBeNull()
  press("Next file")
  press("Next file")
  expect(button("Next file")).toBeNull()
  press("Previous file")
  shows("File 2 of 3")
  for (const b of screen.getAllByRole("button")) expect(b.hasAttribute("disabled")).toBe(false)
})

test("a tile press shows its file and marks it current", () => {
  open()
  press("Show notes")
  shows("File 3 of 3")
  expect(button("Show notes")?.getAttribute("aria-current")).toBe("true")
  expect(button("Show server.log")?.getAttribute("aria-current")).toBeNull()
})
