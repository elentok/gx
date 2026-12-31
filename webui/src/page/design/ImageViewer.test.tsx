import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { useState } from "react"
import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../../ui/render"
import { ImageViewer } from "./ImageViewer"
import { sessionImageUrl } from "../../design/sessionImages"

afterEach(cleanup)

const ids = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `img-${i}` }))

const session = (img: { id?: string; placeholder?: boolean }) =>
  sessionImageUrl("s-a", img.id ?? "")

function open(n: number, start = 0, onClose = () => {}) {
  renderThemed(
    <ImageViewer
      images={ids(n)}
      source={session}
      start={start}
      onClose={onClose}
      mode="readOnly"
    />,
  )
}

test("shows the URL its source returns for the current image and still steps", () => {
  renderThemed(
    <ImageViewer
      images={ids(2)}
      source={(img) => `/draft/${img.id}`}
      start={0}
      onClose={() => {}}
      mode="readOnly"
    />,
  )
  expect(shown()).toBe("/draft/img-0")
  fireEvent.click(screen.getByRole("button", { name: "Next image" }))
  expect(shown()).toBe("/draft/img-1")
})

const shown = () => screen.getByRole("img").getAttribute("src")

test.each([
  ["white", "white"],
  [undefined, ""],
])("backing %s is the background of the picture and each thumbnail", (backing, background) => {
  renderThemed(
    <ImageViewer
      images={ids(2)}
      source={session}
      start={0}
      onClose={() => {}}
      mode="readOnly"
      backing={backing}
    />,
  )
  const thumbs = screen.getAllByTestId("viewer-thumb").map((t) => t.querySelector("img"))
  const pictures = [screen.getByRole("img", { name: "Image 1 of 2" }), ...thumbs]
  expect(pictures.map((img) => img?.style.background)).toEqual(Array(3).fill(background))
})

test("opens at the tapped image with its count", () => {
  open(3, 1)
  expect(screen.getByText("Image 2 of 3")).toBeTruthy()
  expect(shown()).toBe("/v1/sessions/images?session=s-a&id=img-1")
})

test("Next reaches the tenth of ten and then stops", () => {
  open(10)
  for (let i = 0; i < 9; i++) fireEvent.click(screen.getByRole("button", { name: "Next image" }))
  expect(screen.getByText("Image 10 of 10")).toBeTruthy()
  expect(shown()).toBe("/v1/sessions/images?session=s-a&id=img-9")
  expect(screen.queryByRole("button", { name: "Next image" })).toBeNull()
})

test("Prev steps back and stops at the first", () => {
  open(3, 1)
  fireEvent.click(screen.getByRole("button", { name: "Previous image" }))
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Previous image" })).toBeNull()
})

test("every viewer button is type=button so it never submits a surrounding form", () => {
  open(2, 0)
  const buttons = screen.getAllByRole("button")
  expect(buttons.length).toBeGreaterThanOrEqual(3)
  for (const b of buttons) expect(b.getAttribute("type")).toBe("button")
})

test("Close and Escape both close", () => {
  const onClose = vi.fn()
  open(2, 0, onClose)
  fireEvent.click(screen.getByRole("button", { name: "Close viewer" }))
  fireEvent.keyDown(window, { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(2)
})

// jsdom has no layout: the stage is 400x800 CSS px and every image is 1000x1000 natural px, at dpr 2.
function zoomable() {
  stubLayout()
  open(3)
  fireEvent.load(screen.getByRole("img"))
  return screen.getByTestId("viewer-stage")
}

test("fits a picture with no size of its own to the screen", () => {
  stubLayout()
  vi.spyOn(HTMLImageElement.prototype, "naturalWidth", "get").mockReturnValue(0)
  vi.spyOn(HTMLImageElement.prototype, "naturalHeight", "get").mockReturnValue(0)
  open(1)
  const img = screen.getByRole("img")
  fireEvent.load(img)
  expect([img.style.width, img.style.height]).toEqual(["400px", "800px"])
})

function stubLayout() {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
    width: 400,
    height: 800,
    left: 0,
    top: 0,
    right: 400,
    bottom: 800,
    x: 0,
    y: 0,
    toJSON: () => ({}),
  })
  vi.spyOn(HTMLImageElement.prototype, "naturalWidth", "get").mockReturnValue(1000)
  vi.spyOn(HTMLImageElement.prototype, "naturalHeight", "get").mockReturnValue(1000)
  vi.stubGlobal("devicePixelRatio", 2)
  // jsdom has no PointerEvent, so the coordinates and pointerId of a fired pointer event would be lost.
  vi.stubGlobal(
    "PointerEvent",
    class extends MouseEvent {
      pointerId: number
      pointerType: string
      constructor(type: string, init: PointerEventInit = {}) {
        super(type, init)
        this.pointerId = init.pointerId ?? 0
        this.pointerType = init.pointerType ?? "mouse"
      }
    },
  )
}

const width = () => parseFloat(screen.getByRole("img").style.width)
const offset = () => screen.getByRole("img").style.transform

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

test("opens at Fit and a double-click toggles Fit and 100%", () => {
  const stage = zoomable()
  expect(width()).toBe(400)
  fireEvent.doubleClick(stage, { clientX: 200, clientY: 400 })
  expect(width()).toBe(1000 / 2)
  fireEvent.doubleClick(stage)
  expect(width()).toBe(400)
})

test("Ctrl+wheel zooms between Fit and 400%", () => {
  const stage = zoomable()
  fireEvent.wheel(stage, { ctrlKey: true, deltaY: -100 })
  const zoomedIn = width()
  expect(zoomedIn).toBeGreaterThan(400)
  fireEvent.wheel(stage, { ctrlKey: true, deltaY: -100000 })
  expect(width()).toBe(2000)
  fireEvent.wheel(stage, { ctrlKey: true, deltaY: 100000 })
  expect(width()).toBe(400)
})

test("a plain wheel pans only when zoomed", () => {
  const stage = zoomable()
  const fit = offset()
  // false means the viewer prevented the wheel, so the page behind it never scrolls.
  expect(fireEvent.wheel(stage, { deltaY: 50 })).toBe(false)
  expect(offset()).toBe(fit)
  fireEvent.doubleClick(stage, { clientX: 200, clientY: 400 })
  const before = offset()
  // At 100% the image is 500 wide in a 400 stage and shorter than it, so only x can move.
  fireEvent.wheel(stage, { deltaX: 50 })
  expect(offset()).not.toBe(before)
})

test("a drag pans at a zoomed level", () => {
  const stage = zoomable()
  fireEvent.doubleClick(stage, { clientX: 200, clientY: 400 })
  const before = offset()
  fireEvent.pointerDown(stage, { pointerId: 1, clientX: 100, clientY: 100 })
  fireEvent.pointerMove(stage, { pointerId: 1, clientX: 90, clientY: 100 })
  fireEvent.pointerUp(stage, { pointerId: 1 })
  expect(offset()).not.toBe(before)
})

test("stepping Next returns to Fit", () => {
  const stage = zoomable()
  fireEvent.doubleClick(stage, { clientX: 200, clientY: 400 })
  expect(width()).toBe(500)
  fireEvent.click(screen.getByRole("button", { name: "Next image" }))
  fireEvent.load(screen.getByRole("img"))
  expect(width()).toBe(400)
})

const fitButton = () => screen.getByRole("button", { name: /^(Fit|100%)$/ })

function drag(stage: HTMLElement, dx: number) {
  fireEvent.pointerDown(stage, { pointerId: 1, clientX: 200, clientY: 400 })
  fireEvent.pointerMove(stage, { pointerId: 1, clientX: 200 + dx, clientY: 400 })
  fireEvent.pointerUp(stage, { pointerId: 1, clientX: 200 + dx, clientY: 400 })
}

test("the top bar has Close, the position and a Fit/100% button that flips", () => {
  const stage = zoomable()
  expect(screen.getByRole("button", { name: "Close viewer" })).toBeTruthy()
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
  expect(fitButton().textContent).toBe("Fit")
  fireEvent.click(fitButton())
  expect(fitButton().textContent).toBe("100%")
  fireEvent.click(fitButton())
  expect(fitButton().textContent).toBe("Fit")
  fireEvent.doubleClick(stage)
  expect(fitButton().textContent).toBe("100%")
})

test("the file name shows above the position when the caller gives one", () => {
  renderThemed(
    <ImageViewer
      images={ids(2)}
      source={session}
      start={0}
      onClose={() => {}}
      mode="readOnly"
      fileName={(img) => `${img.id}.png`}
    />,
  )
  expect(screen.getByText("img-0.png")).toBeTruthy()
})

test("a swipe over 60px at Fit steps, a shorter one does not, rightward goes back", () => {
  const stage = zoomable()
  drag(stage, -59)
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
  drag(stage, -61)
  expect(screen.getByText("Image 2 of 3")).toBeTruthy()
  fireEvent.load(screen.getByRole("img"))
  drag(stage, 61)
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
})

test("the same drag at 100% pans instead of switching", () => {
  const stage = zoomable()
  fireEvent.doubleClick(stage, { clientX: 200, clientY: 400 })
  drag(stage, -61)
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
})

test("arrow keys step and stop at the ends", () => {
  open(2)
  fireEvent.keyDown(window, { key: "ArrowLeft" })
  expect(screen.getByText("Image 1 of 2")).toBeTruthy()
  fireEvent.keyDown(window, { key: "ArrowRight" })
  fireEvent.keyDown(window, { key: "ArrowRight" })
  expect(screen.getByText("Image 2 of 2")).toBeTruthy()
  fireEvent.keyDown(window, { key: "ArrowLeft" })
  expect(screen.getByText("Image 1 of 2")).toBeTruthy()
})

test("+, -, 0 and 1 zoom and the Fit/100% button follows", () => {
  zoomable()
  fireEvent.keyDown(window, { key: "+" })
  expect(width()).toBeGreaterThan(400)
  fireEvent.keyDown(window, { key: "-" })
  expect(width()).toBe(400)
  fireEvent.keyDown(window, { key: "1" })
  expect(width()).toBe(500)
  expect(fitButton().textContent).toBe("100%")
  fireEvent.keyDown(window, { key: "0" })
  expect(width()).toBe(400)
  expect(fitButton().textContent).toBe("Fit")
})

test("Delete calls the remove handler of the current image and does nothing without one", () => {
  const onRemove = vi.fn()
  renderThemed(
    <ImageViewer
      images={ids(2)}
      source={session}
      start={1}
      onClose={() => {}}
      mode="edit"
      edit={{ onRemove }}
    />,
  )
  fireEvent.keyDown(window, { key: "Delete" })
  expect(onRemove).toHaveBeenCalledWith({ id: "img-1" })
  cleanup()
  open(2)
  fireEvent.keyDown(window, { key: "Delete" })
  expect(screen.getByText("Image 1 of 2")).toBeTruthy()
})

test("Tab from the last control lands on the first", () => {
  open(2)
  const buttons = screen.getAllByRole("button")
  const last = buttons[buttons.length - 1]
  last.focus()
  fireEvent.keyDown(last, { key: "Tab" })
  expect(document.activeElement).toBe(buttons[0])
})

test("closing returns focus to the element that opened the viewer", () => {
  const opener = document.createElement("button")
  document.body.append(opener)
  opener.focus()
  open(2)
  expect(document.activeElement).not.toBe(opener)
  cleanup()
  expect(document.activeElement).toBe(opener)
  opener.remove()
})

test("a placeholder image draws a plain box, not an img", () => {
  renderThemed(
    <ImageViewer
      images={[{ placeholder: true }]}
      source={session}
      start={0}
      onClose={() => {}}
      mode="readOnly"
    />,
  )
  expect(screen.queryByRole("img")).toBeNull()
  expect(screen.getByText("Image 1 of 1")).toBeTruthy()
})

// The caller owns the list: Remove takes the image out and Restore puts it back at its place.
function Editable({
  n,
  onClose = () => {},
  onFocusAttach = () => {},
  onAdd = () => {},
}: {
  n: number
  onClose?: () => void
  onFocusAttach?: () => void
  onAdd?: () => void
}) {
  const [list, setList] = useState(ids(n))
  return (
    <ImageViewer
      images={list}
      source={session}
      start={0}
      onClose={onClose}
      mode="edit"
      edit={{
        onAdd,
        onFocusAttach,
        onRemove: (img) => setList((cur) => cur.filter((x) => x.id !== img.id)),
        onRestore: (img, at) =>
          setList((cur) => [...cur.slice(0, at), img as { id: string }, ...cur.slice(at)]),
      }}
    />
  )
}

test("the filmstrip marks the current image, jumps on a click and ends with Add", () => {
  const onAdd = vi.fn()
  renderThemed(<Editable n={3} onAdd={onAdd} />)
  const thumbs = screen.getAllByTestId("viewer-thumb")
  expect(thumbs).toHaveLength(3)
  expect(thumbs[0].getAttribute("aria-current")).toBe("true")
  fireEvent.click(thumbs[2])
  expect(screen.getByText("Image 3 of 3")).toBeTruthy()
  expect(screen.getAllByTestId("viewer-thumb")[2].getAttribute("aria-current")).toBe("true")
  fireEvent.click(screen.getByRole("button", { name: "Add image" }))
  expect(onAdd).toHaveBeenCalledTimes(1)
})

test("Add is disabled at ten images and a viewer without editing has thumbnails but no Add tile", () => {
  const { unmount } = renderThemed(<Editable n={10} />)
  expect(screen.getByRole("button", { name: "Add image" }).hasAttribute("disabled")).toBe(true)
  unmount()
  open(3)
  expect(screen.getAllByTestId("viewer-thumb")).toHaveLength(3)
  expect(screen.queryByRole("button", { name: "Add image" })).toBeNull()
})

test("Remove and Delete drop the current image with no confirm, and the toast goes after 5 seconds", () => {
  vi.useFakeTimers()
  try {
    renderThemed(<Editable n={3} />)
    fireEvent.click(screen.getByRole("button", { name: "Remove image" }))
    expect(screen.getByText("Image 1 of 2")).toBeTruthy()
    expect(screen.getByText("Image removed")).toBeTruthy()
    expect(screen.queryByRole("alertdialog")).toBeNull()
    act(() => void vi.advanceTimersByTime(4900))
    expect(screen.getByText("Image removed")).toBeTruthy()
    act(() => void vi.advanceTimersByTime(200))
    expect(screen.queryByText("Image removed")).toBeNull()
    fireEvent.keyDown(window, { key: "Delete" })
    expect(screen.getByText("Image 1 of 1")).toBeTruthy()
  } finally {
    vi.useRealTimers()
  }
})

test("Undo puts the image back where it was", () => {
  renderThemed(<Editable n={3} />)
  fireEvent.click(screen.getAllByTestId("viewer-thumb")[1])
  fireEvent.click(screen.getByRole("button", { name: "Remove image" }))
  expect(screen.getByText("Image 2 of 2")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Undo" }))
  expect(screen.getByText("Image 2 of 3")).toBeTruthy()
  expect(shown()).toBe("/v1/sessions/images?session=s-a&id=img-1")
  expect(screen.queryByText("Image removed")).toBeNull()
})

test("removing the last image closes the viewer and focuses the attach icon", () => {
  const attach = document.createElement("button")
  document.body.append(attach)
  const onClose = vi.fn()
  const onFocusAttach = vi.fn(() => attach.focus())
  renderThemed(<Editable n={1} onClose={onClose} onFocusAttach={onFocusAttach} />)
  fireEvent.click(screen.getByRole("button", { name: "Remove image" }))
  expect(onClose).toHaveBeenCalledTimes(1)
  // The caller unmounts the viewer on close; focus moves in that cleanup only.
  cleanup()
  expect(onFocusAttach).toHaveBeenCalledTimes(1)
  expect(document.activeElement).toBe(attach)
  attach.remove()
})

const withStatus = (
  state: "ready" | "uploading" | "failed",
  extra: {
    mode?: "edit" | "readOnly" | "queued"
    edit?: React.ComponentProps<typeof ImageViewer>["edit"]
  } = {},
) =>
  renderThemed(
    <ImageViewer
      images={ids(1)}
      source={session}
      start={0}
      onClose={() => {}}
      mode="edit"
      status={() => state}
      {...extra}
    />,
  )

test("a failed image shows Retry and Remove that call their callbacks", () => {
  const onRetry = vi.fn()
  const onRemove = vi.fn()
  withStatus("failed", { edit: { onRetry, onRemove } })
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(onRetry).toHaveBeenCalledWith({ id: "img-0" })
  fireEvent.click(screen.getByRole("button", { name: "Remove" }))
  expect(onRemove).toHaveBeenCalledWith({ id: "img-0" })
})

test("an uploading image shows a progress bar and a ready one shows no banner", () => {
  withStatus("uploading")
  const bar = screen.getByRole("progressbar")
  // No aria-valuenow: the upload reports no progress, so the bar is indeterminate.
  expect(bar.hasAttribute("aria-valuenow")).toBe(false)
  cleanup()
  withStatus("ready", { edit: { onRemove: () => {} } })
  expect(screen.queryByRole("progressbar")).toBeNull()
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Remove" })).toBeNull()
})

test("editable shows trash and Add, read-only and queued hide them", () => {
  withStatus("ready", { edit: { onRemove: () => {}, onAdd: () => {} } })
  expect(screen.getByRole("button", { name: "Remove image" })).toBeTruthy()
  expect(screen.getByRole("button", { name: "Add image" })).toBeTruthy()
  expect(screen.queryByText(/read only/)).toBeNull()
  cleanup()
  withStatus("failed", {
    mode: "readOnly",
    edit: { onRemove: () => {}, onAdd: () => {}, onRetry: () => {} },
  })
  expect(screen.queryByRole("button", { name: "Remove image" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Add image" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Remove" })).toBeNull()
  expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy()
  expect(screen.getByText("Image 1 of 1").parentElement?.textContent).toBe(
    "Image 1 of 1 · read only",
  )
  cleanup()
  withStatus("ready", { mode: "queued" })
  expect(screen.getByText("Image 1 of 1").parentElement?.textContent).toBe(
    "Image 1 of 1 · read only",
  )
})

test("the top bar shows the file name above the position", () => {
  renderThemed(
    <ImageViewer
      images={ids(3)}
      source={session}
      start={1}
      onClose={() => {}}
      mode="readOnly"
      fileName={(img) => `${img.id}.png`}
    />,
  )
  expect(screen.getByText("img-1.png")).toBeTruthy()
  expect(screen.getByText("Image 2 of 3").parentElement?.textContent).toBe(
    "Image 2 of 3 · read only",
  )
})

test("the hint shows while editing a ready image, not read-only or failed", () => {
  const hint = "Drag to pan · pinch or double-tap to zoom · ← → switch"
  withStatus("ready", { edit: { onRemove: () => {} } })
  expect(screen.getByText(hint)).toBeTruthy()
  cleanup()
  withStatus("failed", { edit: { onRemove: () => {} } })
  expect(screen.queryByText(hint)).toBeNull()
  expect(screen.getByText("Upload failed. This image is not sent yet.")).toBeTruthy()
  cleanup()
  withStatus("ready", { mode: "readOnly" })
  expect(screen.queryByText(hint)).toBeNull()
})

test("the hint shows at Fit only and hides at 100%", () => {
  const hint = "Drag to pan · pinch or double-tap to zoom · ← → switch"
  stubLayout()
  withStatus("ready", { edit: { onRemove: () => {} } })
  fireEvent.load(screen.getByRole("img"))
  expect(screen.getByText(hint)).toBeTruthy()
  fireEvent.click(fitButton())
  expect(fitButton().textContent).toBe("100%")
  expect(screen.queryByText(hint)).toBeNull()
})

test("the trash and Add tile carry their mock part names", () => {
  withStatus("ready", { edit: { onRemove: () => {}, onAdd: () => {} } })
  expect(screen.getByRole("button", { name: "Remove image" }).dataset.mockPart).toBe("remove")
  expect(screen.getByRole("button", { name: "Add image" }).dataset.mockPart).toBe("add-image")
})

test("Delete removes nothing in read-only mode", () => {
  const onRemove = vi.fn()
  withStatus("ready", { mode: "readOnly", edit: { onRemove } })
  fireEvent.keyDown(window, { key: "Delete" })
  expect(onRemove).not.toHaveBeenCalled()
})
