import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, describe, expect, test, vi } from "vitest"
import { closeConfirm, openConfirm } from "../actions/confirmRequest"
import { closeClaudeSignIn } from "../claude/signInOpen"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { PageHeader } from "../page/PageHeader"
import { PAGE_HEADER_BOTTOM_VAR } from "../page/usePublishHeaderBottom"
import { resetBuildBaseline } from "../restart/NewVersionStrip"
import { setScratchpadOpen } from "../scratchpad/openStore"
import { fakeScratchpad } from "../scratchpad/Scratchpad.testutil"
import { renderThemed } from "../ui/render"
import { DeviceContext, type Device } from "../useWide"
import { AppShell } from "./AppShell"
import { installFakeNavigation } from "./fakeNavigation.testutil"
import { closeNewItem, openNewAgent } from "./newItemOpen"
import { EDGE_PX, NO_SIDEBAR_SWIPE_ATTR } from "./useSidebarSwipe"

afterEach(() => {
  closeNewItem()
  closeConfirm()
  act(() => setScratchpadOpen(false))
  cleanup()
})

test("the shared confirm host is mounted: a request renders one modal", () => {
  setup("desktop")
  act(() =>
    openConfirm({
      actionId: "remove",
      entityName: "gx bugs",
      group: "danger",
      confirmLabel: "Remove",
      dismissLabel: "Cancel",
      title: "Remove gx bugs",
      body: { lines: ["Gone."] },
      surface: { mode: "modal" },
      onConfirm: () => {},
    }),
  )
  expect(screen.getAllByRole("dialog", { name: "Remove gx bugs" })).toHaveLength(1)
})

let setState: (patch: Partial<ConnectionState>) => void

function setup(device: Device, needsYou = 0, override: Partial<ConnectionState> = {}) {
  let state = {
    snapshot: { needs_you_total: needsYou, build: "v1.2.3" },
    connected: true,
    loadedOnce: true,
    tick: 0,
    ...override,
  } as unknown as ConnectionState
  const listeners = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  setState = (patch) => {
    state = { ...state, ...patch }
    listeners.forEach((fn) => {
      fn()
    })
  }
  const router = createMemoryRouter(
    [
      {
        element: <AppShell scratchpad={fakeScratchpad()} />,
        children: [
          {
            path: "/",
            element: (
              <>
                <PageHeader title="Page" />
                <a href="#/x">item</a>
              </>
            ),
          },
          { path: "/other", element: <p>other page</p> },
        ],
      },
    ],
    { initialEntries: ["/"] },
  )
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>
        <RouterProvider router={router} />
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  return router
}

describe("page header bottom", () => {
  const original = globalThis.ResizeObserver
  afterEach(() => {
    globalThis.ResizeObserver = original
    vi.restoreAllMocks()
  })

  test("a size change of the strips box alone republishes it, until the header unmounts", async () => {
    const observed: { el: Element; resized: () => void }[] = []
    globalThis.ResizeObserver = class {
      constructor(private cb: ResizeObserverCallback) {}
      observe(el: Element) {
        observed.push({ el, resized: () => this.cb([], this) })
      }
      unobserve() {}
      disconnect() {}
    }
    let bottom = 80
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
      () => ({ bottom }) as DOMRect,
    )
    const published = () => document.documentElement.style.getPropertyValue(PAGE_HEADER_BOTTOM_VAR)
    // Offline, so the strips box is the observed element that holds this text.
    const router = setup("desktop", 0, { connected: false })
    const strips = observed.find((o) => o.el.textContent === "Offline, reconnecting…")!
    expect(published()).toBe("80px")

    bottom = 120
    act(() => strips.resized())
    expect(published()).toBe("120px")

    await act(() => router.navigate("/other"))
    act(() => strips.resized())
    expect(published()).toBe("")
  })
})

// A hidden aside has no accessible name in the testing library, so find it by its label.
const sidebar = () => document.querySelector<HTMLElement>('aside[aria-label="Sidebar"]')!
const isOpen = () => sidebar().getAttribute("data-open") === "true"
const mascot = () => screen.queryByRole("button", { name: "Show sidebar" })

test("the new-version strip compares only live builds, and stays when the stream drops", () => {
  resetBuildBaseline()
  const snap = (build: string) => ({ needs_you_total: 0, build }) as ConnectionState["snapshot"]
  const strip = () => screen.queryByText("New version, reload")
  // The first state after a reload is the cached copy, from before the upgrade.
  setup("desktop", 0, { snapshot: snap("old"), liveSnapshot: false })
  act(() => setState({ snapshot: snap("new"), liveSnapshot: true }))
  expect(strip()).toBeNull()
  act(() => setState({ snapshot: snap("newer") }))
  expect(strip()).toBeTruthy()
  act(() => setState({ liveSnapshot: false }))
  expect(strip()).toBeTruthy()
  resetBuildBaseline()
})

test("the locked keychain row sits after Offline and before Migrating tickets", () => {
  setup("desktop", 0, {
    connected: false,
    snapshot: {
      needs_you_total: 0,
      build: "v1.2.3",
      migrating: true,
      claude_login: { state: "keychain-locked" },
    } as ConnectionState["snapshot"],
  })
  const rows = [
    "Offline, reconnecting…",
    "The keychain on the gx Mac is locked",
    "Migrating tickets",
  ]
  const shown = screen
    .getAllByRole("status")
    .map((row) => rows.find((title) => row.textContent?.includes(title)))
    .filter(Boolean)
  expect(shown).toEqual(rows)
})

test("the login warning row sits after Offline and before Migrating tickets", () => {
  setup("desktop", 0, {
    connected: false,
    snapshot: {
      needs_you_total: 0,
      build: "v1.2.3",
      migrating: true,
      claude_login: {
        state: "logged-in",
        expires_at: "2026-12-29T09:00:00Z",
        warning: { phase: "today", days_left: 0, shown_date: "2026-12-26" },
      },
    } as ConnectionState["snapshot"],
  })
  const rows = ["Offline, reconnecting…", "Claude login may end today", "Migrating tickets"]
  const shown = screen
    .getAllByRole("status")
    .map((row) => rows.find((title) => row.textContent?.includes(title)))
    .filter(Boolean)
  expect(shown).toEqual(rows)
})

test("the logged-out row sits after Offline and before Migrating tickets, and opens the dialog", async () => {
  vi.spyOn(globalThis, "fetch").mockImplementation(() => Promise.resolve(Response.json({})))
  setup("desktop", 0, {
    connected: false,
    snapshot: {
      needs_you_total: 0,
      build: "v1.2.3",
      migrating: true,
      claude_login: { state: "logged-out" },
    } as ConnectionState["snapshot"],
  })
  const rows = ["Offline, reconnecting…", "Claude is logged out", "Migrating tickets"]
  const shown = screen
    .getAllByRole("status")
    .map((row) => rows.find((title) => row.textContent?.includes(title)))
    .filter(Boolean)
  expect(shown).toEqual(rows)
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Log in to Claude" }))
  })
  expect(screen.getByRole("dialog", { name: "Log in to Claude" })).toBeTruthy()
  act(() => closeClaudeSignIn())
  vi.restoreAllMocks()
})

describe("offline empty state", () => {
  const EMPTY = "Can't reach gx. Retrying…"

  test("shows in place of the page with no snapshot and no connection, and goes when a snapshot arrives", () => {
    setup("desktop", 0, { snapshot: null, connected: false, loadedOnce: false })
    expect(screen.getByText(EMPTY)).toBeTruthy()
    expect(screen.queryByText("item")).toBeNull()
    act(() =>
      setState({
        snapshot: { needs_you_total: 0, build: "v1.2.3" } as ConnectionState["snapshot"],
        connected: true,
        loadedOnce: true,
        liveSnapshot: true,
      }),
    )
    expect(screen.queryByText(EMPTY)).toBeNull()
    expect(screen.getByText("item")).toBeTruthy()
  })

  test("a snapshot while disconnected keeps the page", () => {
    setup("desktop", 0, { connected: false })
    expect(screen.queryByText(EMPTY)).toBeNull()
    expect(screen.getByText("item")).toBeTruthy()
  })
})

test("desktop docks the sidebar at 280px, with the brand, no version and a hide button", () => {
  setup("desktop")
  expect(isOpen()).toBe(true)
  expect(getComputedStyle(sidebar()).width).toBe("280px")
  expect(sidebar().querySelector("img")?.getAttribute("src")).toBe("/gx-logo-wide.png")
  expect(sidebar().textContent).not.toContain("v1.2.3")
  expect(mascot()).toBeNull()
})

test("desktop: hiding the sidebar shows the mascot, which brings it back", () => {
  setup("desktop")
  fireEvent.click(screen.getByRole("button", { name: "Hide sidebar" }))
  expect(isOpen()).toBe(false)
  fireEvent.click(mascot()!)
  expect(isOpen()).toBe(true)
  expect(mascot()).toBeNull()
})

describe("header buttons", () => {
  afterEach(() => vi.unstubAllGlobals())

  const button = (name: string) => screen.getByRole("button", { name })
  const headerButtons = () => [...button("Search").parentElement!.querySelectorAll("button")]
  const headerNames = () => headerButtons().map((b) => b.getAttribute("aria-label"))

  function openSidebar(device: Device) {
    if (device !== "desktop") fireEvent.click(mascot()!)
  }

  test.each(["desktop", "tablet", "phone"] as const)(
    "%s: the header buttons in order, 2px apart, none of which shrinks",
    (device) => {
      installFakeNavigation()
      setup(device)
      openSidebar(device)
      expect(headerNames()).toEqual(["Scratchpad", "Search", "Hide sidebar", "Back", "Forward"])
      expect(getComputedStyle(button("Search").parentElement!).gap).toBe("2px")
      for (const b of headerButtons()) {
        const style = getComputedStyle(b)
        expect([style.width, style.height, style.flex]).toEqual(["34px", "34px", "0 0 auto"])
      }
    },
  )

  test("an enabled button has the muted hover tint, a greyed Back or Forward none", () => {
    installFakeNavigation({ canGoBack: true })
    setup("desktop")
    const css = [...document.querySelectorAll("style")].map((s) => s.textContent).join("")
    const hoverBackgrounds = (el: Element) =>
      [...el.classList].flatMap((c) =>
        [...css.matchAll(new RegExp(`\\.${c}:[^{}]*hover[^{}]*\\{([^}]*)\\}`, "g"))].map(
          (m) => m[1],
        ),
      )
    for (const name of ["Search", "Hide sidebar", "Back"]) {
      expect(hoverBackgrounds(button(name)).join()).toContain("tone-muted-bg")
    }
    expect(hoverBackgrounds(button("Forward"))).toEqual([])
  })

  test("a browser without window.navigation gets no Back or Forward", () => {
    setup("desktop")
    expect(headerNames()).toEqual(["Scratchpad", "Search", "Hide sidebar"])
  })

  test.each(["desktop", "tablet"] as const)(
    "%s: the Scratchpad button toggles the window, shows it pressed and closes a sliding sidebar",
    (device) => {
      setup(device)
      const slides = device === "tablet"
      for (const opening of [true, false]) {
        openSidebar(device)
        fireEvent.click(button("Scratchpad"))
        expect(isOpen()).toBe(!slides)
        expect(screen.queryByRole("region", { name: "Scratchpad" }) !== null).toBe(opening)
        // A hidden sidebar has no accessible names, so read the button by its mock part.
        const toggle = document.querySelector<HTMLElement>('[data-mock-part="scratch-button"]')!
        expect(toggle.getAttribute("aria-pressed")).toBe(String(opening))
        expect(getComputedStyle(toggle).background.includes("tone-muted-bg")).toBe(opening)
      }
    },
  )

  test.each(["desktop", "tablet", "phone"] as const)(
    "%s: Back and Forward move one page and leave the sidebar open",
    async (device) => {
      installFakeNavigation({ canGoBack: true, canGoForward: true })
      const router = setup(device)
      await act(() => router.navigate("/other"))
      openSidebar(device)
      fireEvent.click(button("Back"))
      expect(await screen.findByText("item")).toBeTruthy()
      expect(isOpen()).toBe(true)
      fireEvent.click(button("Forward"))
      expect(await screen.findByText("other page")).toBeTruthy()
      expect(isOpen()).toBe(true)
    },
  )

  test("with no entry in a direction the button is greyed out and ignores clicks", async () => {
    const history = installFakeNavigation()
    const router = setup("desktop")
    await act(() => router.navigate("/other"))
    await act(() => router.navigate("/"))
    await act(() => router.navigate(-1))
    const navigate = vi.spyOn(router, "navigate")
    for (const name of ["Back", "Forward"]) {
      expect(button(name).getAttribute("aria-disabled")).toBe("true")
      expect(button(name).hasAttribute("disabled")).toBe(false)
      fireEvent.click(button(name))
    }
    expect(navigate).not.toHaveBeenCalled()

    act(() => history.set({ canGoBack: true }))
    expect(button("Back").hasAttribute("aria-disabled")).toBe(false)
    expect(button("Forward").getAttribute("aria-disabled")).toBe("true")

    act(() => history.set({ canGoBack: false, canGoForward: true }))
    expect(button("Back").getAttribute("aria-disabled")).toBe("true")
    expect(button("Forward").hasAttribute("aria-disabled")).toBe(false)
  })
})

test.each(["tablet", "phone"] as const)(
  "%s: closed by default, the mascot opens it with a scrim, picking a link closes it",
  (device) => {
    setup(device)
    expect(isOpen()).toBe(false)
    expect(screen.queryByTestId("scrim")).toBeNull()
    fireEvent.click(mascot()!)
    expect(isOpen()).toBe(true)
    expect(sidebar().getAttribute("data-device")).toBe(device)
    expect(screen.getByTestId("scrim")).toBeTruthy()
    fireEvent.click(screen.getByTestId("scrim"))
    expect(isOpen()).toBe(false)
    fireEvent.click(mascot()!)
    const link = document.createElement("a")
    sidebar().appendChild(link)
    fireEvent.click(link)
    expect(isOpen()).toBe(false)
  },
)

test.each([
  ["tablet", false],
  ["phone", false],
  ["desktop", true],
] as const)(
  "%s: More settings in the gear menu closes a sliding sidebar only (stays open: %s)",
  async (device, staysOpen) => {
    setup(device)
    if (device !== "desktop") fireEvent.click(mascot()!)
    fireEvent.click(screen.getByRole("button", { name: "Menu" }))
    fireEvent.click(await screen.findByRole("menuitem", { name: "More settings..." }))
    expect(isOpen()).toBe(staysOpen)
  },
)

describe("closing the sidebar closes its menus", () => {
  const closers: [string, () => void][] = [
    ["the toggle", () => fireEvent.click(screen.getByRole("button", { name: "Hide sidebar" }))],
    ["the scrim", () => fireEvent.click(screen.getByTestId("scrim"))],
    ["Ctrl+B", () => fireEvent.keyDown(window, { key: "b", ctrlKey: true })],
    ["a swipe", () => swipe(sidebar(), [200, 300], [100, 300])],
    [
      "a tap through the menu's dim on the toggle",
      () => {
        const toggle = screen.getByRole("button", { name: "Hide sidebar" })
        toggle.getBoundingClientRect = () =>
          ({ left: 300, right: 334, top: 10, bottom: 44 }) as DOMRect
        fireEvent.click(screen.getByTestId("menu-dim"), { clientX: 310, clientY: 20 })
      },
    ],
    [
      "a swipe starting on the menu's dim",
      () => swipe(screen.getByTestId("menu-dim"), [300, 300], [200, 300]),
    ],
    [
      "Ctrl+B with the menu focused",
      () => fireEvent.keyDown(screen.getByRole("menu"), { key: "b", ctrlKey: true }),
    ],
  ]
  test.each(closers)("%s closes an open gear menu", async (_, close) => {
    setup("phone")
    fireEvent.click(mascot()!)
    fireEvent.click(screen.getByRole("button", { name: "Menu" }))
    await screen.findByRole("menuitem", { name: "More settings..." })
    close()
    expect(isOpen()).toBe(false)
    await waitFor(() =>
      expect(screen.queryByRole("menuitem", { name: "More settings..." })).toBeNull(),
    )
  })

  test("a dialog from a menu item stays open and blocks Cmd+B and a swipe", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async (url: string) =>
          new Response(
            JSON.stringify(
              String(url).includes("worktrees") ? [] : { epics: [], follow_ups: [], projects: [] },
            ),
            { status: 200 },
          ),
      ),
    )
    setup("phone")
    fireEvent.click(mascot()!)
    fireEvent.click(screen.getByRole("button", { name: "+ New" }))
    fireEvent.click(await screen.findByRole("menuitem", { name: "New chat" }))
    await screen.findByRole("dialog")
    fireEvent.keyDown(window, { key: "b", ctrlKey: true })
    swipe(sidebar(), [200, 300], [100, 300])
    expect(isOpen()).toBe(true)
    expect(screen.getByRole("dialog")).toBeTruthy()
    vi.unstubAllGlobals()
  })

  test("the shared opener opens the chat form over the page, and closing leaves the page", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async (url: string) =>
          new Response(
            JSON.stringify(
              String(url).includes("worktrees") ? [] : { epics: [], follow_ups: [], projects: [] },
            ),
            { status: 200 },
          ),
      ),
    )
    setup("desktop")
    act(openNewAgent)
    await screen.findByRole("dialog")
    expect(screen.getByText("item")).toBeTruthy()
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(screen.getByText("item")).toBeTruthy()
    vi.unstubAllGlobals()
  })
})

test("the amber dot shows only while the sidebar is closed and something needs me", () => {
  setup("tablet", 2)
  expect(screen.getByTestId("mascot-dot")).toBeTruthy()
  fireEvent.click(mascot()!)
  expect(screen.queryByTestId("mascot-dot")).toBeNull()
})

test("no dot when nothing needs me", () => {
  setup("tablet", 0)
  expect(screen.queryByTestId("mascot-dot")).toBeNull()
})

test.each(["desktop", "tablet", "phone"] as const)(
  "%s: the header search button opens the jump menu",
  async (device) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () => new Response(JSON.stringify({ epics: [], follow_ups: [] }), { status: 200 }),
      ),
    )
    setup(device)
    if (device !== "desktop") fireEvent.click(mascot()!)
    fireEvent.click(screen.getByRole("button", { name: "Search" }))
    expect(await screen.findByRole("dialog", { name: "Jump to" })).toBeTruthy()
    fireEvent.keyDown(window, { key: "Escape" })
    expect(screen.queryByRole("dialog")).toBeNull()
  },
)

function swipe(target: Element, from: [number, number], to: [number, number]) {
  fireEvent.touchStart(target, { touches: [{ clientX: from[0], clientY: from[1] }] })
  fireEvent.touchEnd(target, { changedTouches: [{ clientX: to[0], clientY: to[1] }] })
}

describe("swipe", () => {
  afterEach(() => vi.unstubAllGlobals())
  const standalone = () =>
    vi.stubGlobal("matchMedia", (q: string) => ({
      matches: q === "(display-mode: standalone)",
      addEventListener: () => {},
      removeEventListener: () => {},
    }))

  test.each(["tablet", "phone"] as const)(
    "%s: swipe left on the sidebar or the scrim closes it",
    (device) => {
      setup(device)
      fireEvent.click(mascot()!)
      swipe(sidebar(), [200, 300], [100, 310])
      expect(isOpen()).toBe(false)
      fireEvent.click(mascot()!)
      swipe(screen.getByTestId("scrim"), [300, 300], [200, 300])
      expect(isOpen()).toBe(false)
    },
  )

  test.each([
    ["under 40px", [200, 300], [165, 300]],
    ["mostly vertical", [200, 300], [150, 500]],
    ["rightward", [200, 300], [300, 300]],
  ] as const)("a %s move does not close it", (_, from, to) => {
    setup("phone")
    fireEvent.click(mascot()!)
    swipe(sidebar(), [...from], [...to])
    expect(isOpen()).toBe(true)
  })

  test("a tap on a row still navigates and closes through the click", () => {
    setup("phone")
    fireEvent.click(mascot()!)
    const link = document.createElement("a")
    sidebar().appendChild(link)
    swipe(link, [100, 100], [102, 101])
    expect(isOpen()).toBe(true)
    fireEvent.click(link)
    expect(isOpen()).toBe(false)
  })

  test("a horizontal scroller that can still scroll that way swallows the gesture", () => {
    setup("phone")
    fireEvent.click(mascot()!)
    const strip = document.createElement("div")
    strip.style.overflowX = "auto"
    Object.defineProperties(strip, { scrollWidth: { value: 500 }, clientWidth: { value: 200 } })
    sidebar().appendChild(strip)
    swipe(strip, [200, 300], [100, 300])
    expect(isOpen()).toBe(true)
    // Scrolled to its end, the same swipe closes the sidebar.
    strip.scrollLeft = 300
    swipe(strip, [200, 300], [100, 300])
    expect(isOpen()).toBe(false)
  })

  test("nothing swipes while docked", () => {
    setup("desktop")
    swipe(sidebar(), [200, 300], [100, 300])
    expect(isOpen()).toBe(true)
  })

  describe("a rightward swipe opens the sidebar", () => {
    test.each([
      ["a tab", () => {}],
      ["the installed app", standalone],
    ])("on %s, from past the edge, on phone and tablet", (_, signal) => {
      signal()
      for (const device of ["phone", "tablet"] as const) {
        setup(device)
        swipe(document.body, [100, 300], [200, 300])
        expect(isOpen()).toBe(true)
        cleanup()
      }
    })

    test("a start within the edge band opens nothing", () => {
      setup("phone")
      swipe(document.body, [5, 300], [100, 300])
      expect(isOpen()).toBe(false)
      swipe(document.body, [EDGE_PX, 300], [200, 300])
      expect(isOpen()).toBe(false)
    })

    test.each([
      ["under 40px", [100, 300], [135, 300]],
      ["mostly vertical", [100, 300], [150, 500]],
      ["leftward", [200, 300], [100, 300]],
    ] as const)("a %s move opens nothing", (_, from, to) => {
      setup("phone")
      swipe(document.body, [...from], [...to])
      expect(isOpen()).toBe(false)
    })

    test("a second finger cancels it", () => {
      setup("phone")
      fireEvent.touchStart(document.body, {
        touches: [
          { clientX: 100, clientY: 300 },
          { clientX: 200, clientY: 300 },
        ],
      })
      fireEvent.touchEnd(document.body, { changedTouches: [{ clientX: 200, clientY: 300 }] })
      expect(isOpen()).toBe(false)
    })

    const addScroller = (overflowX: string, scrollWidth: number) => {
      const el = document.createElement("div")
      el.style.overflowX = overflowX
      Object.defineProperties(el, {
        scrollWidth: { value: scrollWidth },
        clientWidth: { value: 200 },
      })
      document.body.appendChild(el)
      return el
    }

    test("a start inside a horizontal scroller opens nothing, at its start or its end", () => {
      setup("phone")
      const strip = addScroller("auto", 500)
      swipe(strip, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
      strip.scrollLeft = 300
      swipe(strip, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
      const child = document.createElement("span")
      strip.appendChild(child)
      swipe(child, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
    })

    test.each([
      [
        "vertical-only scroll (overflow-x computes auto, nothing overflows)",
        () => addScroller("auto", 200),
      ],
      ["overflow hidden", () => addScroller("hidden", 500)],
    ])("%s does not block", (_, make) => {
      setup("phone")
      swipe(make(), [100, 300], [200, 300])
      expect(isOpen()).toBe(true)
    })

    test("a marked surface blocks", () => {
      setup("phone")
      const row = document.createElement("div")
      row.setAttribute(NO_SIDEBAR_SWIPE_ATTR, "")
      const card = document.createElement("div")
      row.appendChild(card)
      document.body.appendChild(row)
      swipe(card, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
    })

    test.each([
      ["text", "input"],
      ["textarea", "textarea"],
      ["range", "input"],
      ["select", "select"],
    ])("a start in a %s field blocks", (kind, tag) => {
      setup("phone")
      const el = document.createElement(tag)
      if (kind === "range") (el as HTMLInputElement).type = "range"
      document.body.appendChild(el)
      swipe(el, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
    })

    test("a checkbox does not block", () => {
      setup("phone")
      const el = document.createElement("input")
      el.type = "checkbox"
      document.body.appendChild(el)
      swipe(el, [100, 300], [200, 300])
      expect(isOpen()).toBe(true)
    })

    test("an open dialog blocks", async () => {
      vi.stubGlobal(
        "fetch",
        vi.fn(
          async (url: string) =>
            new Response(
              JSON.stringify(
                String(url).includes("worktrees")
                  ? []
                  : { epics: [], follow_ups: [], projects: [] },
              ),
              { status: 200 },
            ),
        ),
      )
      setup("phone")
      act(openNewAgent)
      await screen.findByRole("dialog")
      swipe(document.body, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
      expect(screen.getByRole("dialog")).toBeTruthy()
    })

    test("an open jump menu blocks", async () => {
      vi.stubGlobal(
        "fetch",
        vi.fn(
          async () => new Response(JSON.stringify({ epics: [], follow_ups: [] }), { status: 200 }),
        ),
      )
      setup("phone")
      fireEvent.keyDown(window, { key: "k", ctrlKey: true })
      await screen.findByRole("dialog", { name: "Jump to" })
      expect(isOpen()).toBe(false)
      swipe(document.body, [100, 300], [200, 300])
      expect(isOpen()).toBe(false)
      expect(screen.getByRole("dialog", { name: "Jump to" })).toBeTruthy()
    })

    test("nothing opens while docked", () => {
      setup("desktop")
      swipe(document.body, [100, 300], [200, 300])
      expect(isOpen()).toBe(true)
    })
  })
})

describe("header tooltips", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const button = (name: string) => screen.getByRole("button", { name })
  const snapshotWith = (leader: string, leaderMac: string) => ({
    snapshot: {
      needs_you_total: 0,
      build: "v1.2.3",
      leader_key: leader,
      leader_key_mac: leaderMac,
    } as ConnectionState["snapshot"],
  })

  function hover(name: string) {
    fireEvent.pointerEnter(button(name))
    fireEvent.pointerMove(button(name))
  }

  async function expectTooltip(name: string, text: string) {
    hover(name)
    await waitFor(() => expect(screen.getByRole("tooltip").textContent).toBe(text))
    fireEvent.pointerLeave(button(name))
  }

  test.each([
    ["MacIntel", "⌘O", "Search (⌘K)", "Back (⌘E ,)", "Forward (⌘E .)"],
    ["Linux x86_64", "Ctrl+O", "Search (Ctrl+K)", "Back (Ctrl+G ,)", "Forward (Ctrl+G .)"],
  ])(
    "name the platform's keys, with no native title (%s)",
    async (platform, pad, search, back, fwd) => {
      vi.spyOn(navigator, "platform", "get").mockReturnValue(platform)
      installFakeNavigation({ canGoBack: true, canGoForward: true })
      setup("desktop", 0, snapshotWith("ctrl+g", "cmd+e"))
      await expectTooltip("Scratchpad", `Scratchpad (${pad})`)
      await expectTooltip("Search", search)
      await expectTooltip("Hide sidebar", "Hide sidebar")
      await expectTooltip("Back", back)
      await expectTooltip("Forward", fwd)
      for (const name of ["Search", "Hide sidebar", "Back", "Forward"]) {
        expect(button(name).hasAttribute("title"), name).toBe(false)
      }
    },
  )

  test.each(["", "nonsense"])(
    "Back and Forward name no chord for the Leader key %j, greyed out too",
    async (leader) => {
      installFakeNavigation()
      setup("desktop", 0, snapshotWith(leader, leader))
      expect(button("Back").getAttribute("aria-disabled")).toBe("true")
      await expectTooltip("Back", "Back")
      await expectTooltip("Forward", "Forward")
    },
  )

  test("closing the sidebar with the keyboard removes an open tooltip", async () => {
    setup("desktop")
    hover("Search")
    await screen.findByRole("tooltip")
    fireEvent.keyDown(window, { key: "b", ctrlKey: true })
    expect(isOpen()).toBe(false)
    await waitFor(() => expect(screen.queryByRole("tooltip")).toBeNull())
  })
})
