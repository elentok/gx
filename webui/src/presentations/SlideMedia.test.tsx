import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest"
import * as mermaid from "../files/renderMermaid"
import type { PresentationPart } from "../generated/presentationlist"
import { system } from "../ui/theme"
import * as fonts from "./fonts"
import { Slide } from "./Slide"

const svg = `<svg width="100" height="50" viewBox="0 0 100 50" style="--pele-bg: red"></svg>`

let renderMermaid: MockInstance<typeof mermaid.renderMermaid>
let loadSlideFonts: MockInstance<typeof fonts.loadSlideFonts>

beforeEach(() => {
  renderMermaid = vi.spyOn(mermaid, "renderMermaid").mockResolvedValue(svg)
  loadSlideFonts = vi.spyOn(fonts, "loadSlideFonts").mockResolvedValue()
})

afterEach(() => {
  vi.restoreAllMocks()
})

function draw(...columns: PresentationPart[][]) {
  return render(
    <ChakraProvider value={system}>
      <Slide
        slide={{ id: "s1", layout: "content", title: "Questions", columns }}
        presentationTitle="How gx builds"
        number={2}
        total={11}
        imageUrl={(src) => `/images/${src}`}
      />
    </ChakraProvider>,
  )
}

const diagram: PresentationPart = { id: "d1", type: "diagram", source: "flowchart TD\n A --> B" }
const image: PresentationPart = {
  id: "i1",
  type: "image",
  src: "a.png",
  alt: "The board",
  caption: "Today's board",
}
const text: PresentationPart = { id: "t1", type: "text", text: "Body" }

describe("Slide diagrams", () => {
  it("draws in Saira after the font has loaded", async () => {
    let loadFont = () => {}
    loadSlideFonts.mockReturnValue(
      new Promise<void>((resolve) => {
        loadFont = resolve
      }),
    )

    draw([diagram])

    expect(loadSlideFonts).toHaveBeenCalled()
    expect(renderMermaid).not.toHaveBeenCalled()
    loadFont()
    await waitFor(() => expect(renderMermaid).toHaveBeenCalledWith(diagram.source, "Saira"))
  })

  it("keeps the SVG's own style and limits it to twice its natural size", async () => {
    draw([diagram])

    const drawn = await waitFor(() => {
      const found = document.querySelector("svg")
      expect(found).not.toBeNull()
      return found as SVGSVGElement
    })
    expect(drawn.style.getPropertyValue("--pele-bg")).toBe("red")
    expect([drawn.style.width, drawn.style.height]).toEqual(["100%", "100%"])
    expect([drawn.style.maxWidth, drawn.style.maxHeight]).toEqual(["200px", "100px"])
    expect(drawn.hasAttribute("width")).toBe(false)
    expect(drawn.hasAttribute("height")).toBe(false)
  })

  it("says so when a diagram cannot be drawn", async () => {
    renderMermaid.mockRejectedValue(new Error("parse error"))

    draw([diagram, text])

    expect(await screen.findByText("This diagram cannot be drawn")).toBeTruthy()
    expect(screen.queryByText("parse error")).toBeNull()
    expect(screen.getByText("Body")).toBeTruthy()
  })

  it.each([
    [
      "fills the column's height at its own width beside another",
      [[text], [diagram]],
      "flex-start",
    ],
    ["stretches across a single column", [[diagram]], ""],
  ])("the note %s", async (_name, columns, justifyContent) => {
    renderMermaid.mockRejectedValue(new Error("parse error"))

    draw(...columns)

    const words = await screen.findByText("This diagram cannot be drawn")
    const room = getComputedStyle(words.parentElement as HTMLElement)
    // No smallest height of its own, so it is never smaller than the box inside it.
    expect([room.flex, room.display, room.justifyContent, room.minHeight]).toEqual([
      "1 1 0%",
      "grid",
      justifyContent,
      "",
    ])
    const note = getComputedStyle(words)
    expect([note.minHeight, note.textAlign, note.fontSize]).toEqual([
      "min(240px, calc(240px * var(--k, 1)))",
      "center",
      "30px",
    ])
  })
})

describe("Slide images", () => {
  it("draws the image at the caller's address with its alt and caption", () => {
    draw([image])

    const img = screen.getByRole("img", { name: "The board" })
    expect(img.getAttribute("src")).toBe("/images/a.png")
    expect(screen.getByText("Today's board")).toBeTruthy()
  })

  it("says that an image that fails to load is missing", () => {
    draw([image, text])

    fireEvent.error(screen.getByRole("img", { name: "The board" }))

    expect(screen.getByText("This image is missing")).toBeTruthy()
    expect(screen.queryByRole("img")).toBeNull()
    expect(screen.getByText("Body")).toBeTruthy()
    expect(document.querySelector('[data-mock-part="missing-image"]')?.textContent).toBe(
      "This image is missing",
    )
  })

  it("says that an image the server found missing is missing", () => {
    draw([{ ...image, problem: "missing image" }])

    expect(screen.getByText("This image is missing")).toBeTruthy()
    expect(screen.queryByRole("img")).toBeNull()
  })
})

describe("Slide parts that cannot be shown", () => {
  it.each<[string, unknown]>([
    ["a part the server could not read", { id: "x", problem: "unknown part" }],
    ["an unknown type", { id: "x", type: "video" }],
    ["a part that is not an object", null],
    ["text without a string", { id: "x", type: "text", text: 3 }],
    ["text with a lead of the wrong type", { id: "x", type: "text", text: "a", lead: {} }],
    ["a list without items", { id: "x", type: "list", items: "one" }],
    ["a list item that is not a string", { id: "x", type: "list", items: [{}] }],
    ["cards without an array", { id: "x", type: "cards", cards: {} }],
    ["a card that is not an object", { id: "x", type: "cards", cards: [null] }],
    ["a table without head", { id: "x", type: "table", rows: [] }],
    ["a table without rows", { id: "x", type: "table", head: ["a"] }],
    ["an image without src", { id: "x", type: "image", alt: "a" }],
    ["an image without alt", { id: "x", type: "image", src: "a.png" }],
    ["a diagram without source", { id: "x", type: "diagram" }],
  ])("says so for %s and draws the rest", (_, broken) => {
    // The unknown field on the good part is ignored.
    draw([broken as PresentationPart, { ...text, color: "red" } as PresentationPart])

    expect(screen.getByText("gx cannot show this part")).toBeTruthy()
    expect(document.querySelector('[data-mock-part="unknown-part"]')?.textContent).toBe(
      "gx cannot show this part",
    )
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Questions")
    expect(screen.getByText("Body")).toBeTruthy()
  })
})

describe("Slide column widths", () => {
  it("gives the wider column to a picture only when one column has one", () => {
    const widths = (left: PresentationPart, right: PresentationPart) => {
      const { unmount } = draw([left], [right])
      const grid = screen.getAllByTestId("slide-column")[0].parentElement as HTMLElement
      const columns = getComputedStyle(grid).gridTemplateColumns
      unmount()
      return columns
    }
    const equal = "repeat(2, minmax(0, 1fr))"

    expect(widths(image, text)).toBe("minmax(0, 6fr) minmax(0, 5fr)")
    expect(widths(text, diagram)).toBe("minmax(0, 5fr) minmax(0, 6fr)")
    expect(widths(text, { id: "x", type: "unknown" } as unknown as PresentationPart)).toBe(
      "minmax(0, 5fr) minmax(0, 6fr)",
    )
    expect(widths(image, diagram)).toBe(equal)
    expect(widths(text, { ...text, id: "t2" })).toBe(equal)
  })
})
