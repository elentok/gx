import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { renderThemed } from "../render"
import { system } from "../theme"
import { TONES } from "../tone"
import { CommandMenu, type CommandMenuRow } from "./CommandMenu"

const rows: CommandMenuRow[] = [
  {
    name: "/clear",
    description: "Start a new conversation",
    source: "built-in",
    segments: [
      { text: "/c", match: true },
      { text: "lear", match: false },
    ],
  },
  {
    name: "/compact",
    hint: "[instructions]",
    description: "Summarize the conversation",
    source: "built-in",
    segments: [
      { text: "/c", match: true },
      { text: "ompact", match: false },
    ],
  },
]

const base = { rows, selected: 0, status: "ready" as const, typed: "/c", onPick: () => {} }

describe("CommandMenu", () => {
  it("lists rows as options and marks the selected one", () => {
    const { getAllByRole, getByRole } = renderThemed(<CommandMenu {...base} selected={1} />)
    expect(getByRole("listbox")).toBeTruthy()
    const opts = getAllByRole("option")
    expect(opts.map((o) => o.getAttribute("aria-selected"))).toEqual(["false", "true"])
  })

  it("highlights the matched segment and shows the hint", () => {
    const { getAllByRole } = renderThemed(<CommandMenu {...base} />)
    const mark = getAllByRole("option")[0].querySelector("mark")
    expect(mark?.textContent).toBe("/c")
    expect(getAllByRole("option")[1].textContent).toContain("[instructions]")
  })

  it("shows name, hint, description and source on a row, and the full key footer", () => {
    const { getAllByRole, getByText } = renderThemed(<CommandMenu {...base} />)
    const row = getAllByRole("option")[1]
    for (const part of ["/compact", "[instructions]", "Summarize the conversation", "built-in"])
      expect(row.textContent).toContain(part)
    for (const part of ["↑↓ select", "Enter fills", "Cmd/Ctrl+Enter sends", "Esc closes"])
      expect(getByText(part)).toBeTruthy()
  })

  it("calls onPick with the clicked row", () => {
    const onPick = vi.fn()
    const { getAllByRole } = renderThemed(<CommandMenu {...base} onPick={onPick} />)
    fireEvent.click(getAllByRole("option")[1])
    expect(onPick).toHaveBeenCalledWith(1)
  })

  it("does not take focus on mousedown", () => {
    const { getAllByRole } = renderThemed(<CommandMenu {...base} />)
    expect(fireEvent.mouseDown(getAllByRole("option")[0])).toBe(false)
  })

  it("shows the key footer on desktop and hides it when compact", () => {
    const wide = renderThemed(<CommandMenu {...base} />)
    expect(wide.getByText("Enter fills")).toBeTruthy()
    expect(wide.getByText("Cmd/Ctrl+Enter sends")).toBeTruthy()
    wide.unmount()
    const phone = renderThemed(<CommandMenu {...base} compact />)
    expect(phone.queryByText("Enter fills")).toBeNull()
  })

  describe("on a phone with an on-screen keyboard", () => {
    const stub = (vv: object, fieldRect: object) => {
      vi.stubGlobal("visualViewport", {
        addEventListener() {},
        removeEventListener() {},
        offsetTop: 0,
        ...vv,
      })
      vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(fieldRect as DOMRect)
    }
    afterEach(() => {
      vi.unstubAllGlobals()
      vi.restoreAllMocks()
    })

    it("caps an above menu at the room between the viewport top and the field", () => {
      stub({ height: 400 }, { top: 200, bottom: 240 })
      const { container } = renderThemed(<CommandMenu {...base} compact />)
      const menu = container.querySelector<HTMLElement>("[data-placement]")!
      expect(getComputedStyle(menu).maxHeight).toBe("186px")
    })

    it("caps a below menu at the room between the field and the viewport bottom", () => {
      stub({ height: 400 }, { top: 100, bottom: 140 })
      const { container } = renderThemed(<CommandMenu {...base} compact placement="below" />)
      const menu = container.querySelector<HTMLElement>("[data-placement]")!
      expect(getComputedStyle(menu).maxHeight).toBe("246px")
    })

    it("scrolls its scrolling parent to fit a below menu, capped by the parent's bottom", () => {
      stub({ height: 844 }, {})
      let menuHeight = 30
      let scrollTop = 0
      vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
        this: HTMLElement,
      ) {
        if (this.dataset.testid === "scroller") return { top: 100, bottom: 500 } as DOMRect
        if (this.dataset.placement) return { height: menuHeight } as DOMRect
        return { top: 400 - scrollTop, bottom: 440 - scrollTop } as DOMRect
      })
      vi.spyOn(Element.prototype, "scrollTop", "get").mockImplementation(() => scrollTop)
      vi.spyOn(Element.prototype, "scrollTop", "set").mockImplementation((v) => {
        scrollTop = v
      })
      const inScroller = (status: "loading" | "ready") => (
        <ChakraProvider value={system}>
          <div data-testid="scroller" style={{ overflowY: "auto" }}>
            <div>
              <CommandMenu {...base} status={status} compact placement="below" />
            </div>
          </div>
        </ChakraProvider>
      )
      const { container, rerender } = render(inScroller("loading"))
      const menu = container.querySelector<HTMLElement>("[data-placement]")!
      expect(scrollTop).toBe(0)
      expect(getComputedStyle(menu).maxHeight).toBe("120px")

      // The rows arrive: scroll again.
      menuHeight = 200
      rerender(inScroller("ready"))
      expect(scrollTop).toBe(154)
      expect(getComputedStyle(menu).maxHeight).toBe("200px")

      // A menu taller than the box stops with the field at the box's top.
      menuHeight = 600
      rerender(inScroller("loading"))
      expect(scrollTop).toBe(300)
      expect(getComputedStyle(menu).maxHeight).toBe("346px")
    })

    it("keeps a line placement's own height", () => {
      stub({ height: 400 }, { top: 200, bottom: 240 })
      const { container } = renderThemed(
        <CommandMenu
          {...base}
          compact
          placement={{ side: "above", offset: 66, maxH: 40, listMaxH: 40 }}
        />,
      )
      expect(
        getComputedStyle(container.querySelector<HTMLElement>("[data-placement]")!).maxHeight,
      ).toBe("40px")
    })

    it("leaves the height alone when not compact", () => {
      stub({ height: 400 }, { top: 200, bottom: 240 })
      const { container } = renderThemed(<CommandMenu {...base} />)
      expect(
        getComputedStyle(container.querySelector<HTMLElement>("[data-placement]")!).maxHeight,
      ).toBe("")
    })
  })

  it("shows the no-match line with the typed token", () => {
    const { getByText, queryByRole } = renderThemed(
      <CommandMenu {...base} rows={[]} status="no-match" typed="/zz" />,
    )
    expect(
      getByText(
        (_, el) =>
          el?.tagName === "P" &&
          el.textContent === "No command matches /zz. Cmd/Ctrl+Enter sends it as typed.",
      ),
    ).toBeTruthy()
    expect(getByText("/zz").tagName).toBe("SPAN")
    expect(getByText("Esc closes")).toBeTruthy()
    expect(queryByRole("listbox")).toBeNull()
  })

  it("shortens the no-match line on a phone", () => {
    const { getByText } = renderThemed(
      <CommandMenu {...base} rows={[]} status="no-match" typed="/zz" compact />,
    )
    expect(
      getByText(
        (_, el) =>
          el?.tagName === "P" &&
          el.textContent === "No command matches /zz. Send sends it as typed.",
      ),
    ).toBeTruthy()
  })

  it("shows one loading line", () => {
    const { getByText, queryByRole } = renderThemed(
      <CommandMenu {...base} rows={[]} status="loading" />,
    )
    expect(getByText("Loading commands…")).toBeTruthy()
    expect(queryByRole("listbox")).toBeNull()
  })

  it("shows built-ins plus a warning when the list failed", () => {
    const { getByText, getAllByRole } = renderThemed(<CommandMenu {...base} status="failed" />)
    expect(getByText("⚠ Skills could not load. Built-ins only.")).toBeTruthy()
    expect(getAllByRole("option")).toHaveLength(2)
  })

  it("places the menu above or below the field", () => {
    const above = renderThemed(<CommandMenu {...base} />)
    expect(above.container.querySelector("[data-placement]")?.getAttribute("data-placement")).toBe(
      "above",
    )
    above.unmount()
    const below = renderThemed(<CommandMenu {...base} placement="below" />)
    expect(below.container.querySelector("[data-placement]")?.getAttribute("data-placement")).toBe(
      "below",
    )
  })

  it.each([
    ["above", "bottom", "top"],
    ["below", "top", "bottom"],
  ] as const)("draws the given side and heights %s a typed line", (side, edge, free) => {
    const { container, getByRole } = renderThemed(
      <CommandMenu {...base} placement={{ side, offset: 66, maxH: 190, listMaxH: 150 }} />,
    )
    const menu = container.querySelector<HTMLElement>("[data-placement]")!
    expect(menu.getAttribute("data-placement")).toBe(side)
    const style = getComputedStyle(menu)
    expect(style.maxHeight).toBe("190px")
    expect(style[edge]).toBe("66px")
    expect(style[free]).toBe("")
    expect(style.left).toBe("var(--chakra-spacing-2)")
    expect(style.right).toBe("var(--chakra-spacing-2)")
    expect(getComputedStyle(getByRole("listbox")).maxHeight).toBe("150px")
  })

  it.each([
    ["ready", rows],
    ["no-match", []],
  ] as const)("draws no footer on a compact line-placed menu, %s", (status, shown) => {
    const { queryByText } = renderThemed(
      <CommandMenu
        {...base}
        rows={[...shown]}
        status={status}
        compact
        placement={{ side: "below", offset: 66, maxH: 190, listMaxH: 150 }}
      />,
    )
    expect(queryByText("Esc closes")).toBeNull()
  })

  it.each(TONES)("carries tone %s", (tone) => {
    const { container } = renderThemed(<CommandMenu {...base} tone={tone} />)
    expect(container.querySelector("[data-tone]")?.getAttribute("data-tone")).toBe(tone)
  })
})
