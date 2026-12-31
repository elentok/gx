import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, fireEvent, render } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { chatOf, msg } from "../design/chatMsgs.testutil"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { FileResolver } from "../files/resolve"
import { HostedFound, HostedKindImage, type HostedResolved } from "../generated/ops"
import { ChatMessages } from "../page/design/ChatCore"
import { system } from "../ui/theme"

let requested: FakeImage[]
class FakeImage {
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  naturalWidth = 800
  naturalHeight = 600
  set src(_src: string) {
    requested.push(this)
  }
}

let near: () => void
class FakeObserver {
  constructor(callback: (entries: { isIntersecting: boolean }[]) => void) {
    near = () => callback([{ isIntersecting: true }])
  }
  observe() {}
  disconnect() {}
}

let top: number

// The picture sits above the reader, and all that follows it moves by the height of its box.
function place(el: HTMLElement) {
  const group = document.querySelector("[data-picture-group]")
  const height = !group
    ? 0
    : group.querySelector("img")
      ? 320
      : group.querySelector('[role="status"]')
        ? 200
        : 44
  const marker = document.querySelector("[data-picture-place]")
  if (el.getAttribute("tabindex") === "-1") return new DOMRect(0, 0, 100, 200)
  if (!marker || el.contains(marker)) return new DOMRect(0, -top, 100, 2000)
  if (marker.contains(el)) return new DOMRect(0, 100 - top, 100, height)
  const after = marker.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING
  return new DOMRect(0, (after ? 600 + height : 50) - top, 100, 20)
}

beforeEach(() => {
  requested = []
  top = 0
  vi.stubGlobal("Image", FakeImage)
  vi.stubGlobal("IntersectionObserver", FakeObserver)
  vi.stubGlobal("fetch", async () => new Response(null, { status: 500 }))
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(200)
  vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockReturnValue(2000)
  vi.spyOn(HTMLElement.prototype, "scrollTop", "get").mockImplementation(() => top)
  vi.spyOn(HTMLElement.prototype, "scrollTop", "set").mockImplementation((v: number) => {
    top = v
  })
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
    this: HTMLElement,
  ) {
    return place(this)
  })
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

test.each<[string, (img: FakeImage) => void, number]>([
  ["loads", (img) => img.onload?.(), 320],
  ["fails", (img) => img.onerror?.(), 44],
])("a scrolled-up reader keeps their line as a picture above %s", async (_name, end, height) => {
  let answer = () => {}
  const answered = new Promise<void>((done) => {
    answer = done
  })
  const resolver: FileResolver = {
    async resolve(candidates) {
      await answered
      return new Map<string, HostedResolved>(
        candidates.map((c) => [
          c,
          { candidate: c, verdict: HostedFound, path: `/abs/${c}`, kind: HostedKindImage },
        ]),
      )
    },
  }
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
  const messages = [msg("m1", { text: "Saved shots/a.png" }), msg("m2", { text: "Read this." })]
  const { container } = render(
    <ChakraProvider value={system}>
      <FileLinkProvider resolver={resolver}>
        <ChatMessages chat={chatOf(messages)} sessionId="s1" showTools />
      </FileLinkProvider>
    </ChakraProvider>,
  )
  const box = container.querySelector('[tabindex="-1"]') as HTMLElement
  fireEvent.wheel(box, { deltaY: -100 })
  top = 500
  fireEvent.scroll(box)
  await act(() => vi.advanceTimersByTimeAsync(200))

  await act(async () => answer())
  await act(() => vi.advanceTimersByTimeAsync(200))
  expect(container.querySelector('[aria-label="Loading picture"]')).not.toBeNull()
  expect(top).toBe(700)

  await act(async () => near())
  await act(async () => {
    for (const img of requested) end(img)
  })
  expect(container.querySelector('[aria-label="Loading picture"]')).toBeNull()
  expect(top).toBe(500 + height)
})
