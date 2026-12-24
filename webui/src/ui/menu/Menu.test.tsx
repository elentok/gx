import { fireEvent, waitFor, within } from "@testing-library/react"
import { useState } from "react"
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest"
import { WideContext } from "../../useWide"
import { Modal } from "../modal/Modal"
import { renderThemed } from "../render"
import { GxMenu, menuGroups, type MenuEntry } from "./Menu"

const trigger = (
  <button type="button" aria-label="Menu">
    open
  </button>
)

const open = async (r: ReturnType<typeof renderThemed>) => {
  fireEvent.click(r.getByRole("button", { name: "Menu" }))
  return r.findByRole("menu", { name: "Menu" })
}

describe("GxMenu on the phone", () => {
  const PANEL_HEIGHT = 300
  const rect = (r: Partial<DOMRect>) =>
    ({ x: 0, y: 0, width: 0, height: 0, top: 0, left: 0, right: 0, bottom: 0, ...r }) as DOMRect

  // jsdom has no layout: the trigger sits where the test says, the panel is PANEL_HEIGHT tall.
  const layout = (button: Partial<DOMRect>) =>
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
      this: HTMLElement,
    ) {
      return this.getAttribute("role") === "menu"
        ? rect({ height: PANEL_HEIGHT, width: 280 })
        : rect(button)
    })
  const phone = (items: MenuEntry[], onClosed?: () => void) =>
    renderThemed(
      <WideContext.Provider value={false}>
        <GxMenu trigger={trigger} items={items} onClosed={onClosed} />
      </WideContext.Provider>,
    )
  const sub: MenuEntry[] = [
    { value: "a", label: "A", onSelect: vi.fn() },
    {
      kind: "submenu",
      value: "s",
      label: "Sub",
      items: [{ value: "inner", label: "Inner", onSelect: vi.fn() }],
    },
  ]

  afterEach(() => vi.restoreAllMocks())

  it("opens below the button with its right edge on the button's, 280px wide with 48px rows", async () => {
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
    Object.defineProperty(window, "innerWidth", { value: 390, configurable: true })
    layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const menu = await open(phone(sub))
    await waitFor(() => expect(menu.style.visibility === "hidden").toBe(false))
    expect(menu.style.left).toBe("56px")
    expect(menu.style.top).toBe("140px")
    expect(getComputedStyle(menu).width).toBe("280px")
    expect(getComputedStyle(within(menu).getByRole("menuitem", { name: "A" })).minHeight).toBe(
      "48px",
    )
  })

  it("follows the button when its row moves while open", async () => {
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
    Object.defineProperty(window, "innerWidth", { value: 390, configurable: true })
    const spy = layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const menu = await open(phone(sub))
    await waitFor(() => expect(menu.style.top).toBe("140px"))
    spy.mockRestore()
    layout({ top: 200, bottom: 236, left: 300, right: 336 })
    await waitFor(() => expect(menu.style.top).toBe("240px"))
  })

  it("flips above when there is no room below", async () => {
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
    layout({ top: 700, bottom: 736, left: 300, right: 336 })
    const menu = await open(phone(sub))
    await waitFor(() => expect(menu.style.bottom).toBe("104px"))
    expect(menu.style.top).toBe("")
  })

  it("keeps 8px inside the screen", async () => {
    Object.defineProperty(window, "innerWidth", { value: 390, configurable: true })
    layout({ top: 100, bottom: 136, left: 0, right: 36 })
    const menu = await open(phone(sub))
    await waitFor(() => expect(menu.style.left).toBe("8px"))
  })

  it("dims behind the menu and closes on a tap outside", async () => {
    layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const onClosed = vi.fn()
    const r = phone(sub, onClosed)
    const menu = await open(r)
    fireEvent.click(menu)
    expect(r.queryByRole("menu")).toBeTruthy()
    fireEvent.click(r.getByTestId("menu-dim"))
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
    expect(onClosed).toHaveBeenCalledTimes(1)
  })

  it("swaps a submenu into the same panel with a Back row and divider, and Back returns", async () => {
    layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const r = phone(sub)
    const menu = await open(r)
    await waitFor(() => expect(menu.style.top).toBe("140px"))
    expect(menu.getAttribute("data-mock-part")).toBe("menu")
    fireEvent.click(r.getByRole("menuitem", { name: /Sub/ }))
    expect(menu.getAttribute("data-mock-part")).toBe("submenu")
    expect(document.querySelector('[data-mock-part="menu"]')).toBeNull()
    expect(r.getAllByRole("menu").length).toBe(1)
    expect(r.queryByRole("menuitem", { name: "A" })).toBeNull()
    const rows = r.getAllByRole("menuitem").map((e) => e.textContent)
    expect(rows).toEqual(["‹ Back", "Inner"])
    expect(r.getByRole("separator")).toBeTruthy()
    expect(menu.style.top).toBe("140px")
    fireEvent.click(r.getByRole("menuitem", { name: /Back/ }))
    expect(r.getByRole("menuitem", { name: "A" })).toBeTruthy()
    expect(menu.getAttribute("data-mock-part")).toBe("menu")
  })

  it("closes after choosing a submenu option", async () => {
    layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const pick = vi.fn()
    const r = phone([
      {
        kind: "submenu",
        value: "s",
        label: "Sub",
        items: [{ value: "i", label: "Inner", onSelect: pick }],
      },
    ])
    await open(r)
    fireEvent.click(r.getByRole("menuitem", { name: /Sub/ }))
    fireEvent.click(r.getByRole("menuitem", { name: "Inner" }))
    expect(pick).toHaveBeenCalled()
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
  })

  it("works from the keyboard: arrows, Enter, Left for Back, Escape", async () => {
    layout({ top: 100, bottom: 136, left: 300, right: 336 })
    const r = phone(sub)
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    const highlighted = () =>
      r.getAllByRole("menuitem").find((e) => e.hasAttribute("data-highlighted"))?.textContent
    fireEvent.keyDown(menu, { key: "ArrowDown" })
    expect(highlighted()).toBe("A")
    fireEvent.keyDown(menu, { key: "End" })
    expect(highlighted()).toBe("Sub›")
    fireEvent.keyDown(menu, { key: "Enter" })
    expect(r.getByRole("menuitem", { name: "Inner" })).toBeTruthy()
    fireEvent.keyDown(menu, { key: "ArrowLeft" })
    expect(r.getByRole("menuitem", { name: "A" })).toBeTruthy()
    fireEvent.keyDown(menu, { key: "Escape" })
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
    expect(document.activeElement).toBe(r.getByRole("button", { name: "Menu" }))
  })
})

function SignalHost() {
  const [n, setN] = useState(0)
  return (
    <>
      <button type="button" onClick={() => setN(n + 1)}>
        signal
      </button>
      <GxMenu
        trigger={trigger}
        items={[{ value: "a", label: "A", onSelect: vi.fn() }]}
        closeSignal={n}
      />
    </>
  )
}

describe("GxMenu", () => {
  it("renders every item kind", async () => {
    const items: MenuEntry[] = [
      { value: "a", label: "Action", hint: "h", onSelect: vi.fn() },
      { kind: "separator" },
      { kind: "checkbox", value: "c", label: "Check", checked: true, onCheckedChange: vi.fn() },
      {
        kind: "radio-group",
        value: "r",
        current: "x",
        onValueChange: vi.fn(),
        options: [
          { value: "x", label: "X" },
          { value: "y", label: "Y" },
        ],
      },
      { kind: "submenu", value: "s", label: "Sub", items: [] },
      { kind: "content", value: "ct", content: <p>custom</p> },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    expect(r.getByRole("menuitem", { name: /Action/ })).toBeTruthy()
    expect(r.getByRole("separator")).toBeTruthy()
    expect(r.getByRole("menuitemcheckbox", { name: /Check/ }).getAttribute("aria-checked")).toBe(
      "true",
    )
    expect(r.getAllByRole("menuitemradio").map((e) => e.getAttribute("aria-checked"))).toEqual([
      "true",
      "false",
    ])
    expect(r.getByRole("menuitem", { name: /Sub/ })).toBeTruthy()
    expect(r.getByText("custom")).toBeTruthy()
  })

  it("puts a rule between non-empty groups, and an inline hint on the label's row", async () => {
    const items = menuGroups([
      [
        { value: "a", label: "Inline", hint: "h", inlineHint: true, onSelect: vi.fn() },
        { value: "b", label: "Below", hint: "h", onSelect: vi.fn() },
      ],
      [],
      [{ value: "c", label: "Last", onSelect: vi.fn() }],
    ])
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    expect(r.getAllByRole("separator")).toHaveLength(1)
    expect(r.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "Inlineh",
      "Belowh",
      "Last",
    ])
    expect(getComputedStyle(r.getByRole("menuitem", { name: /Inline/ })).flexDirection).toBe("row")
    expect(getComputedStyle(r.getByRole("menuitem", { name: /Below/ })).flexDirection).toBe(
      "column",
    )
  })

  it("opens a submenu beside its item and runs its action", async () => {
    const pick = vi.fn()
    const items: MenuEntry[] = [
      {
        kind: "submenu",
        value: "s",
        label: "Sub",
        items: [{ value: "inner", label: "Inner", onSelect: pick }],
      },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    fireEvent.click(r.getByRole("menuitem", { name: /Sub/ }))
    const inner = await r.findByRole("menuitem", { name: "Inner" })
    expect(r.getAllByRole("menu").length).toBe(2)
    expect(document.querySelectorAll('[data-mock-part="menu"]')).toHaveLength(1)
    expect(document.querySelectorAll('[data-mock-part="submenu"]')).toHaveLength(1)
    fireEvent.click(inner)
    await waitFor(() => expect(pick).toHaveBeenCalled())
  })

  it("shows a disabled reason and does not run the item", async () => {
    const pick = vi.fn()
    const items: MenuEntry[] = [
      { value: "a", label: "Go", disabled: true, disabledReason: "Nothing to do", onSelect: pick },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    const item = r.getByRole("menuitem", { name: /Go/ })
    expect(item.textContent).toContain("Nothing to do")
    expect(item.hasAttribute("data-disabled")).toBe(true)
    fireEvent.click(item)
    await new Promise((res) => setTimeout(res, 20))
    expect(pick).not.toHaveBeenCalled()
  })

  it("closes on pick unless closeOnSelect is false", async () => {
    const items: MenuEntry[] = [
      { value: "stay", label: "Stay", closeOnSelect: false, onSelect: vi.fn() },
      { value: "go", label: "Go", onSelect: vi.fn() },
    ]
    const onClosed = vi.fn()
    const r = renderThemed(<GxMenu trigger={trigger} items={items} onClosed={onClosed} />)
    await open(r)
    fireEvent.click(r.getByRole("menuitem", { name: "Stay" }))
    await new Promise((res) => setTimeout(res, 20))
    expect(r.queryByRole("menu")).toBeTruthy()
    expect(onClosed).not.toHaveBeenCalled()
    fireEvent.click(r.getByRole("menuitem", { name: "Go" }))
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
    expect(onClosed).toHaveBeenCalledTimes(1)
  })

  it("runs a checkbox and a radio change", async () => {
    const check = vi.fn()
    const radio = vi.fn()
    const items: MenuEntry[] = [
      {
        kind: "checkbox",
        value: "c",
        label: "Check",
        checked: false,
        onCheckedChange: check,
        closeOnSelect: false,
      },
      {
        kind: "radio-group",
        value: "r",
        current: "x",
        onValueChange: radio,
        options: [
          { value: "x", label: "X" },
          { value: "y", label: "Y" },
        ],
      },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    fireEvent.click(r.getByRole("menuitemcheckbox"))
    await waitFor(() => expect(check).toHaveBeenCalledWith(true))
    fireEvent.click(r.getByRole("menuitemradio", { name: "Y" }))
    await waitFor(() => expect(radio).toHaveBeenCalledWith("y"))
  })

  it("draws a switch indicator with the hint under the label, and the item carries the state", async () => {
    const change = vi.fn()
    const items: MenuEntry[] = [
      {
        kind: "checkbox",
        value: "s",
        label: "Auto-advance",
        hint: "Moves on by itself",
        indicator: "switch",
        checked: true,
        onCheckedChange: change,
        closeOnSelect: false,
      },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    await open(r)
    const item = r.getByRole("menuitemcheckbox", { name: /Auto-advance/ })
    expect(item.getAttribute("aria-checked")).toBe("true")
    expect(item.textContent).toContain("Moves on by itself")
    const sw = item.querySelector("[data-part=menu-switch]")
    expect(sw?.getAttribute("aria-hidden")).toBe("true")
    expect(item.lastElementChild).toBe(sw)
    fireEvent.click(item)
    await waitFor(() => expect(change).toHaveBeenCalledWith(false))
    expect(r.queryByRole("menu")).toBeTruthy()
  })

  it("closes when the external signal changes", async () => {
    const r = renderThemed(<SignalHost />)
    await open(r)
    fireEvent.click(r.getByRole("button", { name: "signal" }))
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
  })

  it("moves with arrow keys, Home and End, and marks the active item", async () => {
    const items: MenuEntry[] = [
      { value: "a", label: "A", onSelect: vi.fn() },
      { value: "b", label: "B", onSelect: vi.fn() },
      { value: "c", label: "C", onSelect: vi.fn() },
    ]
    const r = renderThemed(<GxMenu trigger={trigger} items={items} />)
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    const highlighted = () =>
      r.getAllByRole("menuitem").find((e) => e.hasAttribute("data-highlighted"))?.textContent
    fireEvent.keyDown(menu, { key: "ArrowDown" })
    await waitFor(() => expect(highlighted()).toBe("A"))
    fireEvent.keyDown(menu, { key: "ArrowDown" })
    await waitFor(() => expect(highlighted()).toBe("B"))
    fireEvent.keyDown(menu, { key: "End" })
    await waitFor(() => expect(highlighted()).toBe("C"))
    fireEvent.keyDown(menu, { key: "Home" })
    await waitFor(() => expect(highlighted()).toBe("A"))
    fireEvent.keyDown(menu, { key: "ArrowUp" })
    await waitFor(() => expect(highlighted()).toBe("C"))
  })

  it("selects with Enter", async () => {
    const pick = vi.fn()
    const r = renderThemed(
      <GxMenu trigger={trigger} items={[{ value: "a", label: "A", onSelect: pick }]} />,
    )
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    fireEvent.keyDown(menu, { key: "ArrowDown" })
    await waitFor(() => expect(r.getByRole("menuitem").hasAttribute("data-highlighted")).toBe(true))
    fireEvent.keyDown(menu, { key: "Enter" })
    await waitFor(() => expect(pick).toHaveBeenCalled())
  })

  it("closes on Escape and returns focus to the trigger", async () => {
    const onClosed = vi.fn()
    const r = renderThemed(
      <GxMenu
        trigger={trigger}
        items={[{ value: "a", label: "A", onSelect: vi.fn() }]}
        onClosed={onClosed}
      />,
    )
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    fireEvent.keyDown(menu, { key: "Escape" })
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
    await waitFor(() =>
      expect(document.activeElement).toBe(r.getByRole("button", { name: "Menu" })),
    )
    expect(onClosed).toHaveBeenCalledTimes(1)
  })
})

function FocusHost({ opens }: { opens: boolean }) {
  const [dialog, setDialog] = useState(false)
  return (
    <>
      <GxMenu
        trigger={trigger}
        items={[{ value: "a", label: "A", onSelect: () => opens && setDialog(true) }]}
      />
      {dialog && (
        <Modal label="Dialog" onClose={() => setDialog(false)}>
          <input aria-label="Name" />
        </Modal>
      )}
    </>
  )
}

describe("GxMenu focus after an item", () => {
  const render = (wide: boolean, opens: boolean) =>
    renderThemed(
      <WideContext.Provider value={wide}>
        <FocusHost opens={opens} />
      </WideContext.Provider>,
    )

  for (const [name, wide] of [
    ["wide", true],
    ["phone", false],
  ] as const) {
    it(`leaves focus in the dialog an item opened on the ${name} menu`, async () => {
      const r = render(wide, true)
      const menu = await open(r)
      await waitFor(() => expect(document.activeElement).toBe(menu))
      fireEvent.click(r.getByRole("menuitem", { name: "A" }))
      const dialog = await r.findByRole("dialog", { name: "Dialog" })
      await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
      await new Promise((res) => setTimeout(res, 50))
      expect(dialog.contains(document.activeElement)).toBe(true)
    })

    // The phone menu has no focus window: it passed only on a listener an earlier wide test leaked.
    it.runIf(wide)(`takes back a focus return that lands late on the ${name} menu`, async () => {
      const r = render(wide, true)
      const menu = await open(r)
      await waitFor(() => expect(document.activeElement).toBe(menu))
      fireEvent.click(r.getByRole("menuitem", { name: "A" }))
      const dialog = await r.findByRole("dialog", { name: "Dialog" })
      await new Promise((res) => setTimeout(res, 300))
      r.getByRole("button", { name: "Menu" }).focus()
      expect(dialog.contains(document.activeElement)).toBe(true)
    })

    it(`leaves a person who pressed in the dialog alone on the ${name} menu`, async () => {
      const r = render(wide, true)
      const menu = await open(r)
      await waitFor(() => expect(document.activeElement).toBe(menu))
      fireEvent.click(r.getByRole("menuitem", { name: "A" }))
      const dialog = await r.findByRole("dialog", { name: "Dialog" })
      fireEvent.pointerDown(r.getByLabelText("Name"))
      const trigger = r.getByRole("button", { name: "Menu" })
      trigger.focus()
      expect(document.activeElement).toBe(trigger)
      expect(dialog).toBeTruthy()
    })

    it(`still returns focus to the trigger when the item opens nothing on the ${name} menu`, async () => {
      const r = render(wide, false)
      const menu = await open(r)
      await waitFor(() => expect(document.activeElement).toBe(menu))
      fireEvent.click(r.getByRole("menuitem", { name: "A" }))
      await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
      await waitFor(() =>
        expect(document.activeElement).toBe(r.getByRole("button", { name: "Menu" })),
      )
    })
  }

  // Holds the frame that unmounts the closed menu, so it stays connected and can take focus.
  const pickAndKeepMounted = async (r: ReturnType<typeof render>, menu: HTMLElement) => {
    const raf = vi.spyOn(window, "requestAnimationFrame").mockReturnValue(0)
    onTestFinished(() => raf.mockRestore())
    fireEvent.click(r.getByRole("menuitem", { name: "A" }))
    await waitFor(() => expect(menu.dataset.state).toBe("closed"))
  }

  it("hands focus back to a field when a closing wide menu is focused late", async () => {
    const r = render(true, false)
    const field = document.body.appendChild(document.createElement("input"))
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    await pickAndKeepMounted(r, menu)
    field.focus()
    // A detached element cannot take focus, which would pass this test for nothing.
    expect(menu.isConnected).toBe(true)
    menu.focus()
    expect(document.activeElement).toBe(field)
    field.remove()
  })

  for (const [input, focusVisible] of [
    ["pointer", false],
    ["keyboard", true],
  ] as const) {
    it(`hands focus back to the trigger after a ${input} pick when a closing wide menu is focused late`, async () => {
      const r = render(true, false)
      const trigger = r.getByRole("button", { name: "Menu" })
      const menu = await open(r)
      await waitFor(() => expect(document.activeElement).toBe(menu))
      document.documentElement.setAttribute("data-input", input)
      onTestFinished(() => document.documentElement.removeAttribute("data-input"))
      await pickAndKeepMounted(r, menu)
      expect(menu.isConnected).toBe(true)
      trigger.focus()
      const focus = vi.spyOn(trigger, "focus")
      menu.focus()
      expect(document.activeElement).toBe(trigger)
      expect(focus).toHaveBeenCalledWith(
        expect.objectContaining(focusVisible ? { preventScroll: true } : { focusVisible: false }),
      )
      if (focusVisible) expect(focus.mock.calls[0]?.[0]).not.toHaveProperty("focusVisible", false)
    })
  }

  it("does not hand focus back to another menu's panel when a closing wide menu is focused late", async () => {
    const r = render(true, false)
    // Stands for a second closing panel: handing focus back to it loops until the stack overflows.
    const other = document.body.appendChild(document.createElement("div"))
    Object.assign(other.dataset, { scope: "menu", part: "content" })
    other.tabIndex = -1
    const menu = await open(r)
    await waitFor(() => expect(document.activeElement).toBe(menu))
    await pickAndKeepMounted(r, menu)
    other.focus()
    expect(menu.isConnected).toBe(true)
    menu.focus()
    expect(document.activeElement).toBe(menu)
    other.remove()
  })

  it("leaves no focus-settle timer pending once the wide menu unmounts", async () => {
    const SETTLE_MS = 2000
    const started: unknown[] = []
    const realSet = globalThis.setTimeout
    const realClear = globalThis.clearTimeout
    const cleared = new Set<unknown>()
    vi.spyOn(globalThis, "setTimeout").mockImplementation(((fn: () => void, ms?: number) => {
      const id = realSet(fn, ms)
      if (ms === SETTLE_MS) started.push(id)
      return id
    }) as typeof setTimeout)
    vi.spyOn(globalThis, "clearTimeout").mockImplementation(((id: never) => {
      cleared.add(id)
      realClear(id)
    }) as typeof clearTimeout)

    const r = render(true, true)
    await open(r)
    fireEvent.click(r.getByRole("menuitem", { name: "A" }))
    await r.findByRole("dialog", { name: "Dialog" })
    await waitFor(() => expect(r.queryByRole("menu")).toBeNull())
    expect(started.length).toBeGreaterThan(0)
    r.unmount()
    expect(started.filter((id) => !cleared.has(id))).toEqual([])
  })
})
