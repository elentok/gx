import { screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { CommentBox } from "./CommentBox"

afterEach(() => vi.unstubAllGlobals())

test("the box takes focus again when it comes back into view after leaving it", () => {
  let notify: (entries: { isIntersecting: boolean }[]) => void = () => {}
  Element.prototype.scrollIntoView = () => {}
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(cb: typeof notify) {
        notify = cb
      }
      observe() {}
      disconnect() {}
    },
  )
  renderThemed(
    <CommentBox
      heading="Comment"
      text="draft"
      focusTick={0}
      onChange={() => {}}
      onSave={() => {}}
      onCancel={() => {}}
    />,
  )
  const field = screen.getByRole("textbox")
  field.blur()

  notify([{ isIntersecting: true }])
  expect(document.activeElement).not.toBe(field)

  notify([{ isIntersecting: false }])
  notify([{ isIntersecting: true }])
  expect(document.activeElement).toBe(field)
})
