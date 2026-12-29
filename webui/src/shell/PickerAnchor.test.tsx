import { cleanup, fireEvent, screen } from "@testing-library/react"
import { useState } from "react"
import { afterEach, expect, test, vi } from "vitest"
import { useIsTopLayer } from "../ui/modal/layers"
import { renderThemed } from "../ui/render"
import { PickerAnchor } from "./PickerAnchor"

afterEach(cleanup)

function Above() {
  useIsTopLayer()
  return <div>above</div>
}

function Host({ onClose }: { onClose: () => void }) {
  const [above, setAbove] = useState(false)
  return (
    <>
      <button type="button" onClick={() => setAbove(true)}>
        raise
      </button>
      <PickerAnchor onClose={onClose}>
        <input aria-label="inside" />
      </PickerAnchor>
      {above && <Above />}
    </>
  )
}

function show() {
  const onClose = vi.fn()
  renderThemed(<Host onClose={onClose} />)
  return onClose
}

test("closes on Escape, but not while another layer is on top", () => {
  const onClose = show()
  fireEvent.keyDown(screen.getByLabelText("inside"), { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(1)
  fireEvent.click(screen.getByText("raise"))
  fireEvent.keyDown(document.body, { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(1)
})

test("closes on a mousedown outside, not on one inside or a focus move", () => {
  const onClose = show()
  fireEvent.mouseDown(screen.getByLabelText("inside"))
  screen.getByText("raise").focus()
  expect(onClose).not.toHaveBeenCalled()
  fireEvent.mouseDown(document.body)
  expect(onClose).toHaveBeenCalledTimes(1)
})
