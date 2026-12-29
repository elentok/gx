import { screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { CommentBox } from "./CommentBox"

afterEach(() => vi.unstubAllGlobals())

/** Renders the box with a stubbed observer, its textarea blurred. */
function renderBlurred() {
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
  return { field, notify }
}

test("the box takes focus again when it comes back into view after leaving it", () => {
  const { field, notify } = renderBlurred()

  notify([{ isIntersecting: true }])
  expect(document.activeElement).not.toBe(field)

  notify([{ isIntersecting: false }])
  notify([{ isIntersecting: true }])
  expect(document.activeElement).toBe(field)
})

test("one batch is read entry by entry, so only a return after a leave takes focus", () => {
  const { field, notify } = renderBlurred()

  notify([{ isIntersecting: false }, { isIntersecting: true }])
  expect(document.activeElement).toBe(field)

  field.blur()
  notify([{ isIntersecting: true }, { isIntersecting: false }])
  expect(document.activeElement).not.toBe(field)
})
