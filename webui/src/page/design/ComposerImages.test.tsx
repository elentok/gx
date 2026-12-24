import {
  act,
  cleanup,
  fireEvent,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { renderThemed } from "../../ui/render"
import { DeviceContext } from "../../useWide"
import { ComposerImages } from "./ComposerImages"
import { MSG_TOO_LARGE } from "../../design/imageLimits"
import { deleteSessionImage, uploadSessionImage } from "../../design/sessionImages"
import {
  useComposerImages,
  type ComposerImage,
  type ComposerImages as State,
} from "../../design/useComposerImages"

vi.mock("../../design/sessionImages", () => ({
  uploadSessionImage: vi.fn(),
  deleteSessionImage: vi.fn(async () => ({})),
  sessionImageUrl: (s: string, id: string) => `/u/${s}/${id}`,
}))

// jsdom has no object URLs; each file gets its own blob URL.
let blobs = 0
const createObjectURL = vi.fn(() => `blob:local-${++blobs}`)
const revokeObjectURL = vi.fn()
beforeEach(() => {
  blobs = 0
  createObjectURL.mockClear()
  revokeObjectURL.mockClear()
  URL.createObjectURL = createObjectURL
  URL.revokeObjectURL = revokeObjectURL
})

afterEach(cleanup)

function state(images: ComposerImage[], over: Partial<State> = {}): State {
  return {
    images,
    readyIds: [],
    uploading: images.filter((i) => i.state === "uploading").length,
    failed: images.filter((i) => i.state === "failed").length,
    blocking: false,
    hasContent: () => false,
    canSend: () => false,
    payload: {},
    error: "",
    addFiles: vi.fn(async () => undefined),
    retry: vi.fn(),
    remove: vi.fn(),
    hide: vi.fn(),
    unhide: vi.fn(),
    clear: vi.fn(),
    replace: vi.fn(),
    append: vi.fn(),
    ...over,
  }
}

const ready = (key: string): ComposerImage => ({
  key,
  state: "ready",
  url: `/u/${key}`,
  canRetry: false,
})

function render(s: State) {
  return renderThemed(
    <ComposerImages state={s} send={<button type="button">Send</button>}>
      <textarea aria-label="Message" />
    </ComposerImages>,
  )
}

const png = () =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], "a.png", { type: "image/png" })

test("paste with image files adds them and skips plain text pastes", () => {
  const s = state([])
  render(s)
  const file = png()
  fireEvent.paste(screen.getByLabelText("Message"), { clipboardData: { files: [file] } })
  expect(s.addFiles).toHaveBeenCalledWith([file])
  fireEvent.paste(screen.getByLabelText("Message"), { clipboardData: { files: [] } })
  expect(s.addFiles).toHaveBeenCalledTimes(1)
})

test("drop adds the dropped files", () => {
  const s = state([])
  render(s)
  const file = png()
  fireEvent.drop(screen.getByLabelText("Message"), {
    dataTransfer: { files: [file], types: ["Files"] },
  })
  expect(s.addFiles).toHaveBeenCalledWith([file])
})

test("the hidden input feeds the same attach function and has no capture", () => {
  const s = state([])
  render(s)
  const add = screen.getByRole("button", { name: "Add image" })
  expect(add.textContent).not.toContain("Add")
  expect(add.textContent).not.toContain("📎")
  expect(add.querySelector("svg")).not.toBeNull()
  const input = screen.getByTestId("image-input") as HTMLInputElement
  expect(input.accept).toBe("image/*")
  expect(input.multiple).toBe(true)
  expect(input.hasAttribute("capture")).toBe(false)
  const file = png()
  fireEvent.change(input, { target: { files: [file] } })
  expect(s.addFiles).toHaveBeenCalledWith([file])
})

test("inset image actions retain status, file input, paste and drop", () => {
  const s = state([ready("a")])
  renderThemed(
    <ComposerImages state={s} send={<button type="button">Send</button>}>
      {(actions) => (
        <fieldset>
          <legend>Prompt</legend>
          <textarea aria-label="Message" />
          {actions}
        </fieldset>
      )}
    </ComposerImages>,
  )
  const prompt = within(screen.getByRole("group", { name: "Prompt" }))
  expect(prompt.getByRole("button", { name: "1 image. Review images" })).toBeTruthy()
  // The thumbnail takes the paperclip's place; Add image lives in the viewer then.
  expect(prompt.queryByRole("button", { name: "Add image" })).toBeNull()
  const input = prompt.getByTestId("image-input")
  const file = png()
  fireEvent.change(input, { target: { files: [file] } })
  const textarea = prompt.getByRole("textbox", { name: "Message" })
  fireEvent.paste(textarea, { clipboardData: { files: [file] } })
  fireEvent.drop(textarea, { dataTransfer: { files: [file], types: ["Files"] } })
  expect(s.addFiles).toHaveBeenCalledTimes(3)
  expect(s.addFiles).toHaveBeenLastCalledWith([file])
})

test.each([
  ["phone", false],
  ["tablet", false],
  ["desktop", false],
] as const)("Add is %s: labelled is %s", (device, labelled) => {
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ComposerImages state={state([])} send={<button type="button">Send</button>}>
        <textarea aria-label="Message" />
      </ComposerImages>
    </DeviceContext.Provider>,
  )
  const add = screen.getByRole("button", { name: "Add image" })
  expect(add.textContent?.includes("Add")).toBe(labelled)
  expect(add.getAttribute("title")).toBe(labelled ? null : "Add image")
})

test("no images shows only the attach icon", () => {
  render(state([]))
  expect(screen.queryByRole("button", { name: /Review images/ })).toBeNull()
  expect(screen.getByRole("button", { name: "Add image" })).toBeTruthy()
})

test("ready images show one 44px thumbnail with the count; the badge opens the viewer and Close returns focus", () => {
  render(state([ready("a"), ready("b"), ready("c")]))
  expect(screen.queryByText(/of 10 images/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Open image" })).toBeNull()
  const badge = screen.getByRole("button", { name: "3 images. Review images" })
  expect(badge.textContent).toBe("3")
  expect(getComputedStyle(badge).width).toBe("44px")
  badge.focus()
  fireEvent.click(badge)
  expect(screen.getByText("Image 1 of 3")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Close viewer" }))
  expect(screen.queryByText("Image 1 of 3")).toBeNull()
  expect(document.activeElement).toBe(badge)
})

test("the viewer shows the name of the current image when the state knows it", () => {
  render(state([{ ...ready("a"), name: "Settings screenshot.png" }, ready("b")]))
  fireEvent.click(screen.getByRole("button", { name: "2 images. Review images" }))
  expect(screen.getByText("Settings screenshot.png")).toBeTruthy()
})

test("an uploading image shows a spinner on the thumbnail", () => {
  render(state([ready("a"), { key: "b", state: "uploading", canRetry: false }]))
  expect(screen.getByLabelText("Uploading")).toBeTruthy()
  expect(screen.getByText("1 uploading")).toBeTruthy()
})

test("a failed image turns the badge into a red ! and the line names what blocks sending", () => {
  render(
    state([ready("a"), { key: "c", state: "failed", message: "Upload failed", canRetry: true }]),
  )
  const badge = screen.getByRole("button", { name: "2 images, one failed. Review images" })
  expect(badge.textContent).toBe("!")
  const line = screen.getByText("1 image failed to upload. Retry or remove it to send.")
  expect(getComputedStyle(line).color).not.toBe(getComputedStyle(document.body).color)
})

test("Retry in the viewer reaches the state", () => {
  const s = state([
    { key: "c", state: "failed", message: "Upload failed", canRetry: true },
    ready("a"),
  ])
  render(s)
  fireEvent.click(screen.getByRole("button", { name: /Review images/ }))
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(s.retry).toHaveBeenCalledWith("c")
})

test("the line shows the max message", () => {
  render(state([ready("a")], { error: "Max 10 images" }))
  expect(screen.getByText("Max 10 images")).toBeTruthy()
})

test("a refused tile counts as failed in the line and turns it red", () => {
  const refused: ComposerImage = {
    key: "r",
    state: "failed",
    message: "Too large",
    canRetry: false,
  }
  render(
    state([ready("a"), { key: "b", state: "uploading", canRetry: false }, refused], { failed: 0 }),
  )
  const line = screen.getByText("1 image failed to upload. Retry or remove it to send.")
  expect(getComputedStyle(line).color).not.toBe(getComputedStyle(document.body).color)
})

const realPng = () =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], "a.png", {
    type: "image/png",
  })

test("removing an image while it uploads deletes the saved file once the upload completes", async () => {
  localStorage.clear()
  let finish: (id: string) => void = () => undefined
  vi.mocked(uploadSessionImage).mockReturnValue(new Promise((r) => (finish = r)))
  const { result } = renderHook(() => useComposerImages("s1"))
  await act(() => result.current.addFiles([realPng()]))
  expect(result.current.uploading).toBe(1)
  act(() => result.current.remove(result.current.images[0].key))
  expect(deleteSessionImage).not.toHaveBeenCalled()
  await act(async () => finish("img-1"))
  await waitFor(() => expect(deleteSessionImage).toHaveBeenCalledExactlyOnceWith("s1", "img-1"))
  expect(result.current.images).toHaveLength(0)
})

test("each refused file keeps its own reason on its thumbnail while another image uploads", async () => {
  localStorage.clear()
  vi.mocked(uploadSessionImage).mockReturnValue(new Promise(() => undefined))
  const { result } = renderHook(() => useComposerImages("s2"))
  const big = new File(
    [new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])],
    "big.png",
    { type: "image/png" },
  )
  Object.defineProperty(big, "size", { value: 21 * 1024 * 1024 })
  const text = new File(["just text"], "n.png", { type: "image/png" })
  await act(() => result.current.addFiles([realPng(), big, text]))
  expect(result.current.images.map((i) => i.message).filter(Boolean)).toEqual([
    MSG_TOO_LARGE,
    "Not a supported image type",
  ])
  expect(result.current.uploading).toBe(1)
  expect(result.current.failed).toBe(0)
})

test("removing a ready image deletes the saved file", async () => {
  localStorage.clear()
  vi.mocked(deleteSessionImage).mockClear()
  vi.mocked(uploadSessionImage).mockResolvedValue("img-r")
  const { result } = renderHook(() => useComposerImages("s3"))
  await act(() => result.current.addFiles([realPng()]))
  await waitFor(() => expect(result.current.images[0].state).toBe("ready"))
  act(() => result.current.remove(result.current.images[0].key))
  await waitFor(() => expect(deleteSessionImage).toHaveBeenCalledExactlyOnceWith("s3", "img-r"))
  expect(result.current.images).toHaveLength(0)
})

test("eleven files added to a draft with one keep ten and refuse two", async () => {
  localStorage.clear()
  let n = 0
  vi.mocked(uploadSessionImage).mockImplementation(async () => `img-${n++}`)
  const { result } = renderHook(() => useComposerImages("s4"))
  await act(() => result.current.addFiles([realPng()]))
  await act(() => result.current.addFiles(Array.from({ length: 11 }, realPng)))
  await waitFor(() =>
    expect(result.current.images.filter((i) => i.state === "ready")).toHaveLength(10),
  )
  expect(result.current.images.filter((i) => i.state === "failed")).toHaveLength(2)
  expect(result.current.error).toBe("Max 10 images")
})

function Harness({ id }: { id: string }) {
  const s = useComposerImages(id)
  return (
    <ComposerImages state={s} send={<button type="button">Send</button>}>
      <output aria-label="payload">{JSON.stringify(s.payload)}</output>
    </ComposerImages>
  )
}

async function removeInViewer(id: string) {
  localStorage.clear()
  vi.mocked(deleteSessionImage).mockClear()
  vi.mocked(uploadSessionImage).mockResolvedValue("img-v")
  const view = renderThemed(<Harness id={id} />)
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [realPng(), realPng()] } })
  await waitFor(() => expect(screen.getByLabelText("payload").textContent).toContain("img-v"))
  fireEvent.click(screen.getByRole("button", { name: /Review images/ }))
  fireEvent.click(await screen.findByRole("button", { name: "Remove image" }))
  return view
}

test("an image removed in the viewer is out of the send payload while Undo is open", async () => {
  await removeInViewer("v1")
  expect(screen.getByTestId("viewer-toast")).toBeTruthy()
  expect(JSON.parse(screen.getByLabelText("payload").textContent ?? "").images).toHaveLength(1)
  expect(deleteSessionImage).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole("button", { name: "Undo" }))
  expect(JSON.parse(screen.getByLabelText("payload").textContent ?? "").images).toHaveLength(2)
})

async function removeLastInViewer(id: string) {
  localStorage.clear()
  vi.mocked(deleteSessionImage).mockClear()
  vi.mocked(uploadSessionImage).mockResolvedValue("img-v")
  const view = renderThemed(<Harness id={id} />)
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [realPng()] } })
  await waitFor(() => expect(screen.getByLabelText("payload").textContent).toContain("img-v"))
  fireEvent.click(screen.getByRole("button", { name: /Review images/ }))
  fireEvent.click(await screen.findByRole("button", { name: "Remove image" }))
  return view
}

test("removing the last image shows the Undo toast after the viewer closes, and Undo brings the badge back", async () => {
  await removeLastInViewer("v3")
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(screen.getByText("Image removed")).toBeTruthy()
  expect(screen.queryByRole("button", { name: /Review images/ })).toBeNull()
  expect(deleteSessionImage).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole("button", { name: "Undo" }))
  expect(screen.getByRole("button", { name: /Review images/ })).toBeTruthy()
  expect(screen.queryByText("Image removed")).toBeNull()
})

test("the last removed image is deleted once after 5 s without Undo", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  try {
    await removeLastInViewer("v4")
    expect(deleteSessionImage).not.toHaveBeenCalled()
    await act(async () => {
      vi.advanceTimersByTime(5100)
    })
    expect(deleteSessionImage).toHaveBeenCalledExactlyOnceWith("v4", "img-v")
    expect(screen.queryByText("Image removed")).toBeNull()
  } finally {
    vi.useRealTimers()
  }
})

test("unmounting inside the Undo window still removes the image", async () => {
  const view = await removeInViewer("v2")
  view.unmount()
  await waitFor(() => expect(deleteSessionImage).toHaveBeenCalledExactlyOnceWith("v2", "img-v"))
})

test.each(["phone", "tablet", "desktop"] as const)(
  "on a %s a flexible spacer sits right before the send slot, so Send stays on the right",
  (device) => {
    renderThemed(
      <DeviceContext.Provider value={device}>
        <ComposerImages
          state={state([])}
          phone={device === "phone"}
          send={<button type="button">Send</button>}
        >
          <textarea aria-label="Message" />
        </ComposerImages>
      </DeviceContext.Provider>,
    )
    const spacer = screen.getByRole("button", { name: "Send" }).previousElementSibling
    expect(spacer).toBeTruthy()
    expect(getComputedStyle(spacer!).flexGrow).toBe("1")
  },
)

const badge = () => screen.getByRole("button", { name: /Review images/ })

const badgePicture = () => getComputedStyle(badge()).backgroundImage

async function addOne(id: string) {
  localStorage.clear()
  const view = renderThemed(<Harness id={id} />)
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [realPng()] } })
  await waitFor(() => expect(createObjectURL).toHaveBeenCalled())
  return view
}

test("an uploading image shows its local picture on the badge and the viewer stage", async () => {
  vi.mocked(uploadSessionImage)
    .mockReset()
    .mockReturnValue(new Promise(() => undefined))
  await addOne("p1")
  await waitFor(() => expect(badgePicture()).toContain("blob:local-1"))
  fireEvent.click(badge())
  const stage = await screen.findByTestId("viewer-stage")
  expect(within(stage).getByRole("img").getAttribute("src")).toBe("blob:local-1")
  expect(revokeObjectURL).not.toHaveBeenCalled()
})

test("a failed upload keeps its picture, a retry reuses one URL, and success swaps in the saved file", async () => {
  vi.mocked(uploadSessionImage)
    .mockReset()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValueOnce("img-p2")
  await addOne("p2")
  await waitFor(() => expect(badgePicture()).toContain("blob:local-1"))
  fireEvent.click(badge())
  const stage = await screen.findByTestId("viewer-stage")
  await waitFor(() =>
    expect(within(stage).getByRole("img").getAttribute("src")).toBe("blob:local-1"),
  )
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }))
  await waitFor(() => expect(screen.getByLabelText("payload").textContent).toContain("img-p2"))
  expect(createObjectURL).toHaveBeenCalledTimes(1)
  expect(revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:local-1")
  expect(within(stage).getByRole("img").getAttribute("src")).toBe("/u/p2/img-p2")
})

test("removing an uploading image, clearing, and unmounting revoke the local URLs", async () => {
  vi.mocked(uploadSessionImage)
    .mockReset()
    .mockReturnValue(new Promise(() => undefined))
  localStorage.clear()
  const { result, unmount } = renderHook(() => useComposerImages("p3"))
  await act(() => result.current.addFiles([realPng(), realPng(), realPng()]))
  expect(result.current.images.map((i) => i.url)).toEqual([
    "blob:local-1",
    "blob:local-2",
    "blob:local-3",
  ])
  act(() => result.current.remove(result.current.images[0].key))
  expect(revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:local-1")
  act(() => result.current.clear())
  expect(revokeObjectURL).toHaveBeenCalledTimes(3)
  await act(() => result.current.addFiles([realPng()]))
  unmount()
  expect(revokeObjectURL).toHaveBeenLastCalledWith("blob:local-4")
})

test("a cut-off failed image and a refused file have no picture", async () => {
  localStorage.clear()
  localStorage.setItem("gx.draft.images.p4", JSON.stringify([{ key: "k" }]))
  const text = new File(["just text"], "n.png", { type: "image/png" })
  const { result } = renderHook(() => useComposerImages("p4"))
  await act(() => result.current.addFiles([text]))
  expect(createObjectURL).not.toHaveBeenCalled()
  expect(result.current.images.map((i) => [i.message, i.url, i.canRetry])).toEqual([
    ["Upload cut off", undefined, false],
    ["Not a supported image type", undefined, false],
  ])
})
