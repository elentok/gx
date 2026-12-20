import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { NextOpCancel, NextOpEdit, NextOpSendNow } from "../generated/ops"
import type { NextPrompt } from "../generated/server"
import { renderThemed } from "../ui/render"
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

test("shows the label and the full text once", () => {
  render({ text: "line one\nline two" })
  expect(screen.getByText("NEXT PROMPT")).toBeTruthy()
  expect(screen.getAllByText(/line one/)).toHaveLength(1)
})

test("shows one thumbnail with the image count as its badge", () => {
  render({ images: ["a", "b"] })
  const thumb = screen.getByRole("img", { name: "Images" })
  expect(thumb.textContent).toBe("2")
})

test("offers Send now only for a held prompt on a promptable session", () => {
  render({ held: true }, true)
  expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy()
  cleanup()
  render({ held: true }, false)
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
  cleanup()
  render({ held: false }, true)
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
})

test("Edit, Cancel and Send now call back with their op", () => {
  const onOp = render({ held: true })
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
  fireEvent.click(screen.getByRole("button", { name: "Send now" }))
  expect(onOp.mock.calls.map((c) => c[0])).toEqual([NextOpEdit, NextOpCancel, NextOpSendNow])
})
