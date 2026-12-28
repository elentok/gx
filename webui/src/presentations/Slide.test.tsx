import { ChakraProvider } from "@chakra-ui/react"
import { render, screen, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import type { PresentationPart, PresentationSlide } from "../generated/presentationlist"
import { system } from "../ui/theme"
import { Slide } from "./Slide"

function draw(slide: PresentationSlide, props: { plainLinks?: boolean } = {}) {
  return render(
    <ChakraProvider value={system}>
      <Slide
        slide={slide}
        presentationTitle="How gx builds"
        number={2}
        total={11}
        imageUrl={(src) => src}
        {...props}
      />
    </ChakraProvider>,
  )
}

function content(...columns: PresentationPart[][]): PresentationSlide {
  return { id: "s1", layout: "content", title: "Questions", columns }
}

const textContents = (elements: HTMLElement[]) => elements.map((e) => e.textContent)

describe("Slide layouts", () => {
  it("draws the opening slide with title and subtitle and no footer", () => {
    draw({ id: "s0", layout: "opening", title: "Epics", subtitle: "From idea to code" })

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Epics")
    expect(screen.getByText("From idea to code")).toBeTruthy()
    expect(screen.queryByRole("contentinfo")).toBeNull()
    expect(screen.queryByText("2 / 11")).toBeNull()
  })

  it("draws a content slide with its title and footer", () => {
    draw(content([{ id: "p1", type: "text", text: "Body" }]))

    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Questions")
    const footer = within(screen.getByRole("contentinfo"))
    expect(footer.getByText("How gx builds")).toBeTruthy()
    expect(footer.getByText("2 / 11")).toBeTruthy()
  })

  it("draws the lead apart from the text", () => {
    draw(content([{ id: "p1", type: "text", lead: "First this", text: "Then that" }]))

    expect(screen.getByText("First this").tagName).toBe("P")
    expect(screen.getByText("Then that").tagName).toBe("P")
    expect(screen.getByText("First this")).not.toBe(screen.getByText("Then that"))
  })

  it("draws unordered and ordered lists", () => {
    draw(
      content([
        { id: "p1", type: "list", items: ["one", "two"] },
        { id: "p2", type: "list", ordered: true, items: ["first"] },
      ]),
    )

    const [unordered, ordered] = screen.getAllByRole("list")
    expect([unordered.tagName, ordered.tagName]).toEqual(["UL", "OL"])
    expect(textContents(within(unordered).getAllByRole("listitem"))).toEqual(["one", "two"])
    expect(textContents(within(ordered).getAllByRole("listitem"))).toEqual(["first"])
  })

  it("draws list items in the full text colour", () => {
    draw(content([{ id: "p1", type: "list", items: ["one"] }]))

    expect(getComputedStyle(screen.getByRole("list")).color).not.toContain("muted")
  })

  it("shrinks a card's smallest height with the content and never grows it", () => {
    draw(content([{ id: "p1", type: "cards", cards: [{ title: "A", text: "about A" }] }]))

    const card = screen.getByRole("heading", { level: 3 }).parentElement as HTMLElement
    expect(getComputedStyle(card).minHeight).toBe("min(300px, calc(300px * var(--k, 1)))")
  })

  it("draws every card, also over the limit", () => {
    const cards = ["A", "B", "C", "D"].map((t) => ({ title: t, text: `about ${t}` }))
    draw(content([{ id: "p1", type: "cards", cards }]))

    expect(textContents(screen.getAllByRole("heading", { level: 3 }))).toEqual(["A", "B", "C", "D"])
    expect(screen.getByText("about D")).toBeTruthy()
  })

  it("draws the table head and rows, also a row over the head's length", () => {
    draw(
      content([
        {
          id: "p1",
          type: "table",
          head: ["Step", "Who"],
          rows: [
            ["Plan", "Person"],
            ["Build", "Agent", "extra"],
          ],
        },
      ]),
    )

    expect(textContents(screen.getAllByRole("columnheader"))).toEqual(["Step", "Who"])
    expect(textContents(screen.getAllByRole("cell"))).toEqual([
      "Plan",
      "Person",
      "Build",
      "Agent",
      "extra",
    ])
  })

  it.each([1, 2])("draws %i column(s)", (count) => {
    const columns = Array.from({ length: count }, (_, i): PresentationPart[] => [
      { id: `p${i}`, type: "text", text: `column ${i}` },
    ])
    draw(content(...columns))

    expect(textContents(screen.getAllByTestId("slide-column"))).toEqual(
      columns.map((_, i) => `column ${i}`),
    )
  })
})

describe("Slide inline markers", () => {
  const text = (value: string): PresentationSlide =>
    content([{ id: "p1", type: "list", items: [value] }])
  const item = () => screen.getByRole("listitem")

  it("draws bold and code", () => {
    draw(text("a **bold** and `x **y**` end"))

    expect(item().querySelector("strong")?.textContent).toBe("bold")
    expect(item().querySelector("code")?.textContent).toBe("x **y**")
    expect(item().textContent).toBe("a bold and x **y** end")
  })

  it("draws an http link that opens in a new tab", () => {
    draw(text("see [the **docs**](https://example.com/a_(b)) now"))

    const link = screen.getByRole("link")
    expect(link.getAttribute("href")).toBe("https://example.com/a_(b)")
    expect(link.getAttribute("target")).toBe("_blank")
    expect(link.querySelector("strong")?.textContent).toBe("docs")
    expect(item().textContent).toBe("see the docs now")
  })

  it("draws a javascript link as plain text", () => {
    draw(text("[click](javascript:alert(1))"))

    expect(screen.queryByRole("link")).toBeNull()
    expect(item().textContent).toBe("click")
  })

  it("draws every link as plain text with the plain-links flag", () => {
    draw(text("[a](https://a.test) and [b](http://b.test)"), { plainLinks: true })

    expect(screen.queryByRole("link")).toBeNull()
    expect(item().textContent).toBe("a and b")
  })

  it("lets a backslash escape a marker", () => {
    draw(text("\\**not bold** \\`not code` \\[no](https://a.test) C:\\dir"))

    expect(item().textContent).toBe("**not bold** `not code` [no](https://a.test) C:\\dir")
    expect(item().querySelector("strong, code, a")).toBeNull()
  })

  it("keeps other Markdown and unclosed markers as written", () => {
    const written = "# no *emphasis* _here_ **open `tick [x] <b>"
    draw(text(written))

    expect(item().textContent).toBe(written)
    expect(item().querySelector("strong, code, a, em, b")).toBeNull()
  })

  it("works in lead, text, card text and table cells", () => {
    draw(
      content([
        { id: "p1", type: "text", lead: "**l**", text: "**t**" },
        { id: "p2", type: "cards", cards: [{ title: "**plain card**", text: "**c**" }] },
        { id: "p3", type: "table", head: ["**h**"], rows: [["**d**"]] },
      ]),
    )

    const bold = Array.from(document.querySelectorAll("strong"), (e) => e.textContent)
    expect(bold).toEqual(["l", "t", "c", "h", "d"])
    expect(screen.getByText("**plain card**")).toBeTruthy()
  })

  it("keeps markers in titles, the subtitle and the footer plain", () => {
    draw({ id: "s0", layout: "opening", title: "**T**", subtitle: "**S**" })
    draw({ ...content([]), title: "`C`" })

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("**T**")
    expect(screen.getByText("**S**")).toBeTruthy()
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("`C`")
    expect(document.querySelector("strong, code")).toBeNull()
  })
})
