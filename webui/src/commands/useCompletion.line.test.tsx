import { act, fireEvent, waitFor } from "@testing-library/react"
import { useState } from "react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { clearCommandListCache, type FetchCommands } from "./useCommandList"
import { useCompletion } from "./useCompletion"

const fetcher: FetchCommands = async () => ({
  degraded: false,
  entries: ["clear", "compact"].map((name) => ({
    name,
    description: `Run ${name}`,
    source: "built-in",
    arg_hint: "",
    aliases: [],
  })),
})

// jsdom has no layout. In viewport px: the card's padding box starts at 101 and is 600 high.
const CARD = { top: 100, border: 1, height: 600 }
let lineTop: number
let resize: () => void

beforeEach(() => {
  lineTop = 121
  resize = () => {}
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: () => void) {
        resize = callback
      }
      observe() {}
      disconnect() {}
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
  clearCommandListCache()
})

const stubCard = (el: HTMLElement | null) => {
  if (!el) return
  el.getBoundingClientRect = () => ({ top: CARD.top }) as DOMRect
  Object.defineProperties(el, {
    clientTop: { configurable: true, get: () => CARD.border },
    clientHeight: { configurable: true, get: () => CARD.height },
  })
}

function Probe({ onKey }: { onKey: (key: string, taken: boolean) => void }) {
  const [card, setCard] = useState<HTMLDivElement | null>(null)
  const [value, setValue] = useState("")
  const c = useCompletion(
    {
      target: { project: "demo", dir: "/demo", harness: "claude" },
      fetcher,
      placement: "above",
      listMaxH: "99px",
      line: {
        card,
        read: () => ({
          line: { top: lineTop, bottom: lineTop + 20 },
          area: { top: 111, bottom: 691 },
        }),
      },
    },
    value,
    false,
    setValue,
  )
  return (
    <div
      ref={(el) => {
        stubCard(el)
        setCard(el)
      }}
    >
      <textarea
        value={value}
        onChange={(e) => {
          setValue(e.target.value)
          c.bind(e.target)
        }}
        onKeyDown={(e) => onKey(e.key, c.onKeyDown(e))}
        onScroll={c.onScroll}
      />
      {c.menu}
    </div>
  )
}

async function open() {
  const onKey = vi.fn()
  const view = renderThemed(<Probe onKey={onKey} />)
  const field = view.container.querySelector("textarea")!
  fireEvent.change(field, { target: { value: "/c", selectionStart: 2 } })
  await waitFor(() => expect(view.queryAllByRole("option")).toHaveLength(2))
  const menu = () => view.container.querySelector<HTMLElement>("[data-placement]")
  const scrollTo = (top: number) => {
    lineTop = top
    fireEvent.scroll(field)
  }
  const press = (key: string) => {
    fireEvent.keyDown(field, { key })
    return onKey.mock.lastCall?.[1] as boolean
  }
  return { ...view, field, menu, scrollTo, press }
}

const place = (menu: HTMLElement) => {
  const style = getComputedStyle(menu)
  return {
    side: menu.getAttribute("data-placement"),
    top: style.top,
    bottom: style.bottom,
    maxH: style.maxHeight,
  }
}

describe("useCompletion at a typed line", () => {
  it("places the menu from the card's padding box, not from the field config", async () => {
    const { menu, getByRole } = await open()
    expect(place(menu()!)).toEqual({ side: "below", top: "46px", bottom: "", maxH: "554px" })
    expect(getComputedStyle(getByRole("listbox")).maxHeight).toBe("280px")
  })

  it("moves the menu on a reported scroll", async () => {
    const { menu, scrollTo } = await open()
    scrollTo(601)
    expect(place(menu()!)).toEqual({ side: "above", top: "", bottom: "106px", maxH: "494px" })
  })

  it("moves the menu when the card changes size", async () => {
    const { menu } = await open()
    lineTop = 141
    act(() => resize())
    expect(place(menu()!).top).toBe("66px")
  })

  it("moves the menu when the text changes", async () => {
    const { menu, field } = await open()
    lineTop = 141
    fireEvent.change(field, { target: { value: "/cl", selectionStart: 3 } })
    expect(place(menu()!).top).toBe("66px")
  })

  it("draws nothing and takes no keys while the line is out of view, then returns", async () => {
    const { menu, scrollTo, press } = await open()
    scrollTo(40)
    expect(menu()).toBeNull()
    for (const key of ["Escape", "Enter", "Tab", "ArrowDown", "ArrowUp"])
      expect([key, press(key)]).toEqual([key, false])
    scrollTo(121)
    expect(menu()).not.toBeNull()
    expect(press("ArrowDown")).toBe(true)
  })

  it("dismisses a visible menu with Escape for good", async () => {
    const { menu, scrollTo, press } = await open()
    expect(press("Escape")).toBe(true)
    scrollTo(141)
    expect(menu()).toBeNull()
  })
})
