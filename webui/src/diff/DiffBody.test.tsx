import { render } from "@testing-library/react"
import { createElement, type MutableRefObject } from "react"
import { expect, test, vi } from "vitest"
import { type CursorProps, DiffBody, UNSAFE_CSS } from "./DiffBody"
import { buildModel } from "./rowModel"

const props = vi.hoisted(() => ({ last: undefined as Record<string, unknown> | undefined }))
// Registration runs at import time, so only a module mock can see the call.
const scrollIntoView = vi.hoisted(() => vi.fn())
HTMLElement.prototype.scrollIntoView = scrollIntoView
const registerTheme = vi.hoisted(() => vi.fn())
vi.mock("@pierre/diffs", () => ({ registerCustomCSSVariableTheme: registerTheme }))
const virtualizer = vi.hoisted(() => ({
  on: false,
  scrollTo: vi.fn(),
  getOffsetInScrollContainer: vi.fn(() => 100),
}))
// Cells the fake library has drawn, by selector parts; the real one draws them into the shadow root.
const drawn = vi.hoisted(() => ({ html: '<div data-additions><span data-line="4"></span></div>' }))
vi.mock("@pierre/diffs/react", () => ({
  useVirtualizer: () => (virtualizer.on ? virtualizer : undefined),
  PatchDiff: (p: Record<string, unknown>) => {
    props.last = p
    // The real library draws inside a shadow root; the expand buttons live there.
    return createElement("diffs-container", {
      "data-testid": "pierre",
      ref: (el: HTMLElement | null) => {
        if (!el || el.shadowRoot) return
        const root = el.attachShadow({ mode: "open" })
        root.innerHTML = `<div data-separator data-expand-index="0"><div role="button" data-expand-button></div></div><div data-separator data-expand-index="1"><div role="button" data-expand-button></div></div>${drawn.html}`
      },
    })
  },
  Virtualizer: ({ children }: { children: unknown }) => <>{children}</>,
}))

const PATCH = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -3,3 +3,3 @@
 keep
-old
+new
 keep
`

test("passes the patch and the view to Pierre", () => {
  const { rerender } = render(<DiffBody patch={PATCH} view="split" />)
  expect(props.last).toMatchObject({ patch: PATCH, options: { diffStyle: "split" } })
  rerender(<DiffBody patch={PATCH} view="unified" />)
  expect(props.last).toMatchObject({ options: { diffStyle: "unified" } })
})

test("maps the theme and accent tokens in one :host block at 12.5px and 19px", () => {
  render(<DiffBody patch={PATCH} view="split" wrap />)
  const options = props.last?.options as { unsafeCSS: string; theme: string }
  expect(options.unsafeCSS).toBe(UNSAFE_CSS)
  expect(options.theme).toBe("gx")
  expect(UNSAFE_CSS.match(/:host \{/g)).toHaveLength(1)
  const decl = (name: string) => new RegExp(`${name}: ([^;]+);`).exec(UNSAFE_CSS)?.[1]
  const c = (t: string) => `var(--chakra-colors-${t})`
  expect(decl("--diffs-font-family")).toBe("var(--chakra-fonts-mono)")
  expect(decl("--diffs-font-size")).toBe("12.5px")
  expect(decl("--diffs-line-height")).toBe("19px")
  expect(UNSAFE_CSS).toContain("pre, code { font-size: 12.5px; line-height: 19px; }")
  const want: Record<string, string> = {
    foreground: "text-muted",
    background: "surface",
    bg: "surface",
    "token-comment": "text-faint",
    "token-parameter": "text-muted",
    "token-punctuation": "text-dim",
    "token-keyword": "kind-design-fg",
    "token-string": "kind-implementation-fg",
    "token-string-expression": "kind-implementation-fg",
    "token-function": "tone-running-fg",
    "token-constant": "tone-waiting-fg",
    "bg-context-gutter-override": "surface",
    "addition-color-override": "tone-done-fg",
    "deletion-color-override": "tone-deadlocked-fg",
  }
  for (const [name, tok] of Object.entries(want)) expect(decl(`--diffs-${name}`)).toBe(c(tok))
  expect(decl("--diffs-bg-addition-emphasis-override")).toBe(
    "color-mix(in srgb, var(--chakra-colors-tone-done-fg) 30%, transparent)",
  )
  expect(decl("--diffs-bg-deletion-emphasis-override")).toBe(
    "color-mix(in srgb, var(--chakra-colors-tone-deadlocked-fg) 30%, transparent)",
  )
  expect(UNSAFE_CSS).not.toContain("!important")
  expect(UNSAFE_CSS).not.toContain("diffs-host")
})

test("registers the theme once with the token defaults", () => {
  expect(registerTheme).toHaveBeenCalledTimes(1)
  expect(registerTheme).toHaveBeenCalledWith(
    "gx",
    expect.objectContaining({
      foreground: "var(--chakra-colors-text-muted)",
      "token-keyword": "var(--chakra-colors-kind-design-fg)",
    }),
  )
})

test("draws annotation rows only for the line that holds one", () => {
  const { rerender } = render(<DiffBody patch={PATCH} view="split" />)
  expect(props.last?.lineAnnotations).toEqual([])
  rerender(
    <DiffBody
      patch={PATCH}
      view="split"
      annotations={[{ side: "deletions", line: 4, render: () => "box" }]}
    />,
  )
  expect(props.last?.lineAnnotations).toEqual([
    { side: "deletions", lineNumber: 4, metadata: null },
  ])
})

test("draws a saved card under its last line and a purple bar on every covered line of its side", () => {
  const card = <div data-testid="card">{"one\n<b>x</b>"}</div>
  render(
    <DiffBody
      patch={PATCH}
      view="split"
      annotations={[{ side: "additions", line: 5, from: 4, render: () => card }]}
    />,
  )
  expect(props.last?.lineAnnotations).toEqual([
    { side: "additions", lineNumber: 5, metadata: null },
  ])
  const css = optionsOf().unsafeCSS
  expect(css).toContain(
    '[data-additions] [data-line="4"] { box-shadow: inset 3px 0 0 var(--chakra-colors-kind-design-fg)',
  )
  expect(css).toContain('[data-additions] [data-line="5"]')
  expect(css).not.toContain("[data-deletions]")
  const renderAnnotation = props.last?.renderAnnotation as (a: unknown) => unknown[]
  expect(renderAnnotation({ side: "additions", lineNumber: 5 })).toHaveLength(1)
  expect(renderAnnotation({ side: "deletions", lineNumber: 5 })).toHaveLength(0)
})

// Pierre draws a unified context row once, from the new side: `data-line` is its new number and
// `data-alt-line` its old one.
const UNIFIED_ROWS = `<div data-unified>
  <i id="ctx" data-line="12" data-alt-line="10" data-line-type="context"></i>
  <i id="del" data-line="11" data-line-type="change-deletion"></i>
  <i id="add" data-line="11" data-line-type="change-addition"></i>
  <i id="gap" data-line="14" data-alt-line="12" data-line-type="context-expanded"></i>
</div>`

test.each([
  { side: "deletions", from: 10, line: 12, rows: [["ctx"], ["del"], ["gap"]] },
  { side: "additions", from: 10, line: 12, rows: [[], ["add"], ["ctx"]] },
] as const)(
  "a unified $side Comment marks the rows of its own numbering",
  ({ side, from, line, rows }) => {
    render(
      <DiffBody
        patch={PATCH}
        view="unified"
        annotations={[{ side, from, line, render: () => "card" }]}
      />,
    )
    const dom = document.createElement("div")
    dom.innerHTML = UNIFIED_ROWS
    const marked = barRules().map((rule) =>
      [...dom.querySelectorAll(rule.slice(0, rule.indexOf(" {")))].map((el) => el.id),
    )
    expect(marked).toEqual(rows)
  },
)

// Cursor drawing. Rows of PATCH, in cursor order: 0 ctx new 3, 1 deleted old 4, 2 added new 4, 3 ctx new 5.
const rows = buildModel([{ file: "a.go", part: 0, patch: PATCH }])
const optionsOf = () =>
  props.last?.options as {
    unsafeCSS: string
    onLineSelectionChange?: (r: unknown) => void
    onLineSelectionEnd?: (r: unknown) => void
  }
const cursorAt = (head: number, anchor: number | null = null, select = vi.fn()): CursorProps => ({
  rows,
  head,
  anchor,
  part: 0,
  select,
})
const BAR = "box-shadow: inset 3px 0 0"
const cssLines = () => optionsOf().unsafeCSS.split("\n")
const barRules = () => cssLines().filter((l) => l.includes(BAR))
const tintRules = () => cssLines().filter((l) => l.includes("background-color") && !l.includes(BAR))

test.each(["split", "unified"] as const)(
  "%s view passes no selectedLines, with or without a cursor",
  (view) => {
    const { rerender } = render(<DiffBody patch={PATCH} view={view} />)
    expect(props.last?.options).not.toHaveProperty("selectedLines")
    rerender(<DiffBody patch={PATCH} view={view} cursor={cursorAt(1)} />)
    expect(props.last?.options).not.toHaveProperty("selectedLines")
    expect(props.last?.options).toMatchObject({ enableLineSelection: true })
    rerender(<DiffBody patch={PATCH} view={view} cursor={cursorAt(3, 0)} />)
    expect(props.last?.options).not.toHaveProperty("selectedLines")
  },
)

test("no cursor means no selection handlers and no bar", () => {
  render(<DiffBody patch={PATCH} view="split" wrap />)
  expect(optionsOf().unsafeCSS).toBe(UNSAFE_CSS)
  expect(props.last?.options).not.toHaveProperty("enableLineSelection")
})

test("the bar is drawn on the cursor row in Unified and Split, and moves with the cursor", () => {
  const { rerender } = render(<DiffBody patch={PATCH} view="unified" cursor={cursorAt(1)} />)
  expect(barRules()).toHaveLength(1)
  expect(barRules()[0]).toContain(
    '[data-unified] [data-line="4"][data-line-type="change-deletion"]',
  )
  rerender(<DiffBody patch={PATCH} view="unified" cursor={cursorAt(2)} />)
  expect(barRules()[0]).toContain(
    '[data-unified] [data-line="4"][data-line-type="change-addition"]',
  )
  rerender(<DiffBody patch={PATCH} view="split" cursor={cursorAt(1)} />)
  expect(barRules()[0]).toContain('[data-deletions] [data-line="4"]')
  rerender(<DiffBody patch={PATCH} view="split" cursor={cursorAt(2)} />)
  expect(barRules()[0]).toContain('[data-additions] [data-line="4"]')
})

test("a range on the new side tints only new-side cells in Split view", () => {
  render(<DiffBody patch={PATCH} view="split" cursor={cursorAt(3, 2)} />)
  const tint = tintRules().join("\n")
  expect(tint).toContain('[data-additions] [data-line="4"]')
  expect(tint).toContain('[data-additions] [data-line="5"]')
  expect(tint).not.toContain("[data-deletions]")
})

test("a range on the old side tints only old-side cells in Split view", () => {
  const patch = "@@ -3,2 +3,2 @@\n-old3\n-old4\n+new3\n+new4\n"
  const two = buildModel([{ file: "a.go", part: 0, patch }])
  render(
    <DiffBody
      patch={patch}
      view="split"
      cursor={{ rows: two, head: 1, anchor: 0, part: 0, select: vi.fn() }}
    />,
  )
  const tint = tintRules().join("\n")
  expect(tint).toContain('[data-deletions] [data-line="3"]')
  expect(tint).toContain('[data-deletions] [data-line="4"]')
  expect(tint).not.toContain("[data-additions]")
})

test("every move of a mouse drag updates the cursor, and the tint follows", () => {
  const select = vi.fn()
  const { rerender } = render(
    <DiffBody patch={PATCH} view="split" cursor={cursorAt(0, null, select)} />,
  )
  const drag = (end: number) =>
    optionsOf().onLineSelectionChange?.({ start: 3, end, side: "additions", endSide: "additions" })
  drag(4)
  drag(5)
  expect(select).toHaveBeenNthCalledWith(1, 0, 2)
  expect(select).toHaveBeenNthCalledWith(2, 0, 3)
  rerender(<DiffBody patch={PATCH} view="split" cursor={cursorAt(3, 0, select)} />)
  expect(tintRules().join("\n")).toContain('[data-additions] [data-line="5"]')
  optionsOf().onLineSelectionEnd?.(null)
  expect(select).toHaveBeenCalledTimes(2)
})

const expandWith = (over: Partial<Parameters<typeof DiffBody>[0]>) => {
  const expandRef: MutableRefObject<(() => void) | null> = { current: null }
  const view = render(
    <DiffBody
      patch={PATCH}
      view="split"
      cursor={cursorAt(2)}
      expandRef={expandRef}
      loadBlobs={async () => {
        throw new Error("the body must not load blobs itself")
      }}
      {...over}
    />,
  )
  const clicked: string[] = []
  const root = view.container.querySelector("diffs-container")?.shadowRoot
  for (const b of root?.querySelectorAll("[data-expand-button]") ?? []) {
    b.addEventListener("click", () => {
      clicked.push(b.parentElement?.getAttribute("data-expand-index") ?? "")
    })
  }
  return { expandRef, clicked }
}

test("o clicks the library's own expand button next to the cursor, and loads no blobs itself", () => {
  const { expandRef, clicked } = expandWith({ cursor: cursorAt(0) })
  expandRef.current?.()
  expect(clicked).toEqual(["0"])
})

test("o at the end of a hunk clicks the control below it", () => {
  const { expandRef, clicked } = expandWith({ cursor: cursorAt(3) })
  expandRef.current?.()
  expect(clicked).toEqual(["1"])
})

test("a narrowed view draws a cursor and no expand rows, and o does nothing", () => {
  const { expandRef, clicked } = expandWith({ narrowed: true, loadBlobs: undefined })
  expect(barRules()).toHaveLength(1)
  expect(optionsOf()).not.toHaveProperty("loadDiffFiles")
  expandRef.current?.()
  expect(clicked).toEqual([])
})

// Scroll into view. jsdom has no layout, so the tests count the calls.
const scrollTest = (name: string, body: () => void | Promise<void>) =>
  test(name, async () => {
    scrollIntoView.mockClear()
    virtualizer.scrollTo.mockClear()
    virtualizer.on = true
    drawn.html = '<div data-additions><span data-line="4"></span></div>'
    try {
      await body()
    } finally {
      virtualizer.on = false
    }
  })

scrollTest("a drawn row is scrolled with block nearest, and the virtualizer is left alone", () => {
  render(<DiffBody patch={PATCH} view="split" large cursor={cursorAt(2)} />)
  expect(scrollIntoView).toHaveBeenCalledWith({ block: "nearest" })
  expect(virtualizer.scrollTo).not.toHaveBeenCalled()
})

scrollTest("step 2 runs after every move, also when the row is drawn already", () => {
  const { rerender } = render(<DiffBody patch={PATCH} view="split" large cursor={cursorAt(2)} />)
  expect(scrollIntoView).toHaveBeenCalledTimes(1)
  const root = document.querySelector("diffs-container")?.shadowRoot
  if (root) root.innerHTML += '<div data-additions><span data-line="5"></span></div>'
  rerender(<DiffBody patch={PATCH} view="split" large cursor={cursorAt(3)} />)
  expect(scrollIntoView).toHaveBeenCalledTimes(2)
})

scrollTest("a row that is not drawn gets step 1 first, then step 2 once it exists", async () => {
  drawn.html = ""
  const view = render(<DiffBody patch={PATCH} view="split" large cursor={cursorAt(3)} />)
  // In Split, the deleted and added line share a screen row, so row 3 is on screen row 2.
  expect(virtualizer.scrollTo).toHaveBeenCalledWith({ top: 100 + 2 * 19 })
  expect(scrollIntoView).not.toHaveBeenCalled()
  const root = view.container.querySelector("diffs-container")?.shadowRoot
  if (root) root.innerHTML += '<div data-additions><span data-line="5"></span></div>'
  await vi.waitFor(() => expect(scrollIntoView).toHaveBeenCalledWith({ block: "nearest" }))
})

scrollTest("no cursor means no scroll", () => {
  render(<DiffBody patch={PATCH} view="split" large />)
  expect(scrollIntoView).not.toHaveBeenCalled()
  expect(virtualizer.scrollTo).not.toHaveBeenCalled()
})

test("Wrap off pads the sideways scroll by the gutter width, and Wrap on does not", () => {
  const { rerender } = render(<DiffBody patch={PATCH} view="split" />)
  expect(optionsOf().unsafeCSS).toContain(
    "scroll-padding-left: var(--diffs-column-number-width, 0px)",
  )
  rerender(<DiffBody patch={PATCH} view="split" wrap />)
  expect(optionsOf().unsafeCSS).not.toContain("scroll-padding-left")
})
