import { act, cleanup, fireEvent, renderHook, screen, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { moveNextPromptBack } from "../../design/nextPromptEdit"
import { useComposerImages } from "../../design/useComposerImages"
import { NextOpCancel, NextOpEdit, NextOpSendNow } from "../../generated/ops"
import type { NextPrompt } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { NextPromptStrip } from "./NextPromptStrip"

afterEach(cleanup)

function render(next: Partial<NextPrompt> = {}, promptable = true, onOp = vi.fn()) {
  renderThemed(
    <NextPromptStrip
      sessionId="s1"
      next={{ text: "run the linter next", ...next } as NextPrompt}
      promptable={promptable}
      disabled={false}
      onOp={onOp}
    />,
  )
  return onOp
}

test("a plain queued strip has the Queued title, help text and Edit only", () => {
  render({ text: "line one\nline two" })
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(screen.getByText("Sent when the agent is free. Images open read-only.")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: /Cancel/ })).toBeNull()
  expect(screen.queryByText(/sends when the agent is idle/)).toBeNull()
})

test("shows no thumbnail without images, and one thumbnail with a count with them", () => {
  render()
  expect(screen.queryByRole("button", { name: /View queued image/ })).toBeNull()
  cleanup()
  render({ images: ["a", "b"] })
  const thumb = screen.getByRole("button", { name: "View queued image (read-only)" })
  expect(thumb.textContent).toBe("2")
})

test("the thumbnail opens the viewer with no remove or add control", () => {
  render({ images: ["a", "b"] })
  fireEvent.click(screen.getByRole("button", { name: "View queued image (read-only)" }))
  const viewer = screen.getByRole("dialog")
  expect(within(viewer).queryByRole("button", { name: /Remove/ })).toBeNull()
  expect(within(viewer).queryByRole("button", { name: /Add/ })).toBeNull()
})

const file = (id: string, name: string) => ({ id, name, size: 49152 })

test("a file button counts the files and the badge counts images only", () => {
  render()
  expect(screen.queryByRole("button", { name: /files?$/ })).toBeNull()
  cleanup()
  render({ images: ["f1"], files: [file("f1", "server.log")] })
  expect(screen.getByRole("button", { name: "1 file" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: /View queued image/ })).toBeNull()
  cleanup()
  render({
    images: ["a", "f1", "f2"],
    files: [file("f1", "server.log"), file("f2", "design.pdf")],
  })
  expect(screen.getByRole("button", { name: "2 files" })).toBeTruthy()
  expect(screen.getByRole("button", { name: /View queued image/ }).textContent).toBe("1")
})

test("the note says files open read-only when a file is held", () => {
  render({ images: ["f1"], files: [file("f1", "server.log")] })
  expect(screen.getByText("Sent when the agent is free. Files open read-only.")).toBeTruthy()
})

test("the file button opens the file page over the queued files", () => {
  render({
    images: ["f1", "f2"],
    files: [file("f1", "server.log"), file("f2", "design.pdf")],
  })
  fireEvent.click(screen.getByRole("button", { name: "2 files" }))
  const page = screen.getByRole("dialog", { name: "File" })
  expect(within(page).getByText("File 1 of 2 · read only")).toBeTruthy()
  fireEvent.click(within(page).getByRole("button", { name: "Close viewer" }))
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("Edit hands the files back to the box with their names and sizes", () => {
  const { result } = renderHook(() => useComposerImages("s-edit"))
  const next = {
    text: "read these",
    images: ["a", "f1"],
    files: [file("f1", "server.log")],
  } as NextPrompt
  act(() => moveNextPromptBack(next, "", () => {}, result.current))
  expect(result.current.readyIds).toEqual(["a", "f1"])
  expect(result.current.readyFiles).toEqual([file("f1", "server.log")])
})

test("offers Send now only for a held prompt on a promptable session", () => {
  render({ held: true }, true)
  expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy()
  cleanup()
  render({ held: true }, false)
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
  expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy()
  cleanup()
  render({ held: false }, true)
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
})

test("the Design note shows on the waiting and the held strip, and only when asked", () => {
  const props = { sessionId: "s1", promptable: true, disabled: false, onOp: vi.fn() }
  for (const held of [false, true]) {
    const next = { text: "x", held } as NextPrompt
    renderThemed(<NextPromptStrip {...props} next={next} autoAdvanceNote />)
    expect(screen.getByText(/Auto-advance may go first/)).toBeTruthy()
    cleanup()
    renderThemed(<NextPromptStrip {...props} next={next} />)
    expect(screen.queryByText(/Auto-advance may go first/)).toBeNull()
    cleanup()
  }
})

test("Edit calls back with its op on the plain strip", () => {
  const onOp = render()
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  expect(onOp.mock.calls.map((c) => c[0])).toEqual([NextOpEdit])
})

test("Edit, Cancel and Send now call back with their op on the held row", () => {
  const onOp = render({ held: true })
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
  fireEvent.click(screen.getByRole("button", { name: "Send now" }))
  expect(onOp.mock.calls.map((c) => c[0])).toEqual([NextOpEdit, NextOpCancel, NextOpSendNow])
})
