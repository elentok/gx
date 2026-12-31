import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, render } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { chatOf, msg } from "../design/chatMsgs.testutil"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { FileResolver } from "../files/resolve"
import { HostedFound, HostedKindImage, HostedMissing, type HostedResolved } from "../generated/ops"
import { ChatMessages } from "../page/design/ChatCore"
import { system } from "../ui/theme"

const resolver: FileResolver = {
  async resolve(candidates) {
    return new Map<string, HostedResolved>(
      candidates.map((c) => [
        c,
        c.includes("gone")
          ? { candidate: c, verdict: HostedMissing }
          : { candidate: c, verdict: HostedFound, path: `/abs/${c}`, kind: HostedKindImage },
      ]),
    )
  },
}

let requested: FakeImage[] = []
class FakeImage {
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  naturalWidth = 800
  naturalHeight = 600
  source = ""
  set src(src: string) {
    this.source = src
    requested.push(this)
  }
}

let observers: FakeObserver[] = []
class FakeObserver {
  target: Element | undefined
  constructor(
    private callback: (entries: { isIntersecting: boolean }[]) => void,
    readonly options: IntersectionObserverInit,
  ) {
    observers.push(this)
  }
  observe(target: Element) {
    this.target = target
  }
  disconnect() {
    this.target = undefined
  }
  report(isIntersecting: boolean) {
    this.callback([{ isIntersecting }])
  }
}

beforeEach(() => {
  requested = []
  observers = []
  vi.stubGlobal("Image", FakeImage)
  vi.stubGlobal("IntersectionObserver", FakeObserver)
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const chat = (text: string) => (
  <FileLinkProvider resolver={resolver}>
    <ChatMessages chat={chatOf([msg("m1", { text })])} sessionId="s1" showTools />
  </FileLinkProvider>
)

// A wrapper, so that a rerender keeps the tree above the chat.
const Themed = ({ children }: { children: ReactNode }) => (
  <ChakraProvider value={system}>{children}</ChakraProvider>
)

async function draw(text: string) {
  const view = render(chat(text), { wrapper: Themed })
  await act(async () => {})
  return view
}

const boxes = (container: HTMLElement) => [
  ...container.querySelectorAll<HTMLElement>('[data-mock-part^="picture-"]'),
]
const sizeOf = (el: Element) => {
  const { width, height } = getComputedStyle(el)
  return { width, height }
}
const reportAll = (isIntersecting: boolean) =>
  act(async () => {
    for (const o of observers) if (o.target) o.report(isIntersecting)
  })
const load = () =>
  act(async () => {
    for (const r of requested) r.onload?.()
  })

describe("picture loading", () => {
  it("shows the loading box and requests nothing while the picture is far away", async () => {
    const { container } = await draw("Saved shots/a.png")
    await reportAll(false)

    const [box] = boxes(container)
    expect(box?.querySelector('[role="status"]')?.getAttribute("aria-label")).toBe(
      "Loading picture",
    )
    expect(sizeOf(box)).toEqual({ width: "320px", height: "200px" })
    expect(requested).toEqual([])
    expect(container.querySelector("img")).toBeNull()

    const [observer] = observers
    expect(observer.target).toBe(box)
    expect(observer.options.rootMargin).toBe("100% 0px")
    expect(getComputedStyle(observer.options.root as Element).overflowY).toBe("auto")
  })

  it("loads off the page once near, and only then gives the img a source", async () => {
    const { container } = await draw("Saved shots/a.png")
    expect(requested).toEqual([])
    await reportAll(true)

    expect(requested.map((r) => r.source)).toEqual(["/v1/files/abs/shots/a.png"])
    expect(container.querySelector("img")).toBeNull()
    expect(container.querySelector('[aria-label="Loading picture"]')).not.toBeNull()

    await load()
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/v1/files/abs/shots/a.png")
    expect(container.querySelector('[aria-label="Loading picture"]')).toBeNull()
  })

  it("gives each of several pictures a box 160px wide, as high as the row", async () => {
    const { container } = await draw("Saved shots/a.png and shots/b.png")

    expect(boxes(container).map(sizeOf)).toEqual([
      { width: "160px", height: "104px" },
      { width: "160px", height: "104px" },
    ])
  })

  it("gives a gone file no box", async () => {
    const { container } = await draw("Saved shots/a.png and shots/gone.png")

    expect(boxes(container).map((b) => b.dataset.mockPart)).toEqual(["picture-a-png"])
  })

  it("keeps a shown picture's img, with no second load, when the text grows", async () => {
    const { container, rerender } = await draw("Saved shots/a.png")
    await reportAll(true)
    await load()
    const img = container.querySelector("img")

    rerender(chat("Saved shots/a.png\n\nAnd more."))
    await act(async () => {})
    expect(container.textContent).toContain("And more.")
    expect(img).not.toBeNull()
    expect(container.querySelector("img")).toBe(img)
    expect(requested).toHaveLength(1)
  })

  async function fail(status: number) {
    const fetched = vi.fn(async () => new Response(null, { status }))
    vi.stubGlobal("fetch", fetched)
    const view = await draw("Saved shots/a.png")
    await reportAll(true)
    await act(async () => {
      for (const r of requested) r.onerror?.()
    })
    expect(fetched).toHaveBeenCalledWith("/v1/files/abs/shots/a.png")
    return view
  }

  it("shows a 44px box in place of a picture that fails, and keeps it", async () => {
    const { container, rerender } = await fail(500)
    rerender(chat("Saved shots/a.png\n\nAnd more."))
    await act(async () => {})

    const [box] = boxes(container)
    expect(box?.textContent).toBe("No preview of a.png")
    expect(getComputedStyle(box).height).toBe("44px")
    expect(box.closest("button")).toBeNull()
    expect(box.querySelector("button, a")).toBeNull()
    expect(container.querySelector('[aria-label="Loading picture"]')).toBeNull()
    expect(requested).toHaveLength(1)
  })

  it.each([
    [404, true],
    [500, false],
  ])("on a %i, dims the file link: %s", async (status, dimmed) => {
    const { container } = await fail(status)

    const link = container.querySelector("a[data-file-link]")
    expect(link?.hasAttribute("data-missing")).toBe(dimmed)
    expect(boxes(container)[0]?.textContent).toBe("No preview of a.png")
  })
})
