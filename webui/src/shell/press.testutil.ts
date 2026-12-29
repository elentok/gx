import { act, fireEvent } from "@testing-library/react"

/** Lets a popover attach its outside listeners, or act on what it just heard. */
export const tick = () => act(() => new Promise<void>((done) => setTimeout(done)))

/** A whole mouse press: popovers listen at different steps of it. */
export async function press(el: Element) {
  await tick()
  fireEvent.pointerDown(el, { pointerType: "mouse", button: 0 })
  fireEvent.mouseDown(el)
  fireEvent.pointerUp(el, { pointerType: "mouse", button: 0 })
  fireEvent.mouseUp(el)
  fireEvent.click(el)
  await tick()
}
