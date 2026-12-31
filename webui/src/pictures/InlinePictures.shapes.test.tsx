import { act, cleanup } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { chatOf, msg } from "../design/chatMsgs.testutil"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { FileResolver } from "../files/resolve"
import { HostedFound, HostedKindImage, type HostedResolved } from "../generated/ops"
import { ChatMessages } from "../page/design/ChatCore"
import { renderThemed } from "../ui/render"

const resolver: FileResolver = {
  async resolve(candidates) {
    return new Map<string, HostedResolved>(
      candidates.map((c) => [
        c,
        { candidate: c, verdict: HostedFound, path: `/abs/${c}`, kind: HostedKindImage },
      ]),
    )
  },
}

// jsdom loads no pictures, so the test states the natural size.
let natural = { width: 0, height: 0 }
class FakeImage {
  onload: (() => void) | null = null
  naturalWidth = natural.width
  naturalHeight = natural.height
  set src(_: string) {
    queueMicrotask(() => this.onload?.())
  }
}

beforeEach(() => {
  vi.stubGlobal("Image", FakeImage)
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

/** The drawn picture of one size, and the box around it. */
async function draw(width: number, height: number) {
  natural = { width, height }
  const { container } = renderThemed(
    <FileLinkProvider resolver={resolver}>
      <ChatMessages
        chat={chatOf([msg("m1", { text: "Saved shots/a.png" })])}
        sessionId="s1"
        showTools
      />
    </FileLinkProvider>,
  )
  await act(async () => {})
  const img = container.querySelector("img")!
  return { img, box: img.parentElement! }
}

/** The computed values of the styles `expected` names. */
function stylesOf(el: Element, expected: Record<string, string>) {
  const style = getComputedStyle(el)
  return Object.fromEntries(
    Object.keys(expected).map((k) => [k, style[k as keyof CSSStyleDeclaration]]),
  )
}

const greyBox = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  minWidth: "44px",
  minHeight: "44px",
  overflow: "hidden",
}

// Its own size, never enlarged, scaled by the caps with its ratio kept, on white.
const ownSize = {
  width: "auto",
  height: "auto",
  maxWidth: "100%",
  background: "var(--chakra-colors-white)",
}

describe("pictures of unusual shapes", () => {
  it.each([
    ["a tiny picture", 24, 24],
    ["a very flat picture", 2400, 40],
    ["a picture larger than the chat", 4000, 3000],
  ])("draws %s at its own ratio, centred in a box of at least 44x44", async (_, w, h) => {
    const { img, box } = await draw(w, h)
    expect(stylesOf(box, greyBox)).toEqual(greyBox)
    expect(stylesOf(img, ownSize)).toEqual(ownSize)
  })

  it("draws a picture that states no size of its own at 44x44", async () => {
    const { img, box } = await draw(0, 0)
    const fixed = { width: "44px", height: "44px", objectFit: "contain" }
    expect(stylesOf(box, greyBox)).toEqual(greyBox)
    expect(stylesOf(img, fixed)).toEqual(fixed)
  })
})
