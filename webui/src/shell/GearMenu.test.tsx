import { setViMode } from "../vimode"
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, onTestFinished, test, vi } from "vitest"
import { CertContext, type CertContextValue } from "../auth/cert"
import { TEST_CERT } from "../auth/testCert"
import type { CleanupList } from "../cleanup/cleanup"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { Workspace } from "../generated/server"
import { readPageCache } from "../pageCache"
import { renderThemed } from "../ui/render"
import { type Device, DeviceContext } from "../useWide"
import { WriteError } from "../useWrite"
import { GearMenu } from "./GearMenu"
import { ShellContext } from "./ShellContext"

const showToast = vi.hoisted(() => vi.fn())
vi.mock("../ui/toaster", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../ui/toaster")>()),
  showToast,
}))

const install = vi.hoisted(() => ({
  state: { mode: "none", desktopCaption: false } as { mode: string; desktopCaption: boolean },
  promptInstall: vi.fn(async () => {}),
}))
vi.mock("../pwa/install", () => ({
  useInstall: () => ({ ...install.state, promptInstall: install.promptInstall }),
}))

const forceRefresh = vi.hoisted(() => vi.fn(async () => {}))
vi.mock("../pwa/forceRefresh", () => ({ forceRefresh }))

const registration = vi.hoisted(() => ({
  state: { state: "idle" } as { state: string; error?: string },
}))
vi.mock("../pwa/registerWorker", () => ({ useWorkerRegistration: () => registration.state }))

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  registration.state = { state: "idle" }
  forceRefresh.mockClear()
  install.state = { mode: "none", desktopCaption: false }
  install.promptInstall.mockClear()
  cleanup()
  showToast.mockClear()
  window.location.hash = ""
})

const research = {
  name: "research",
  members: 0,
  view: { needs_you_on_top: false, starred_on_top: true, group: "project", sort: "activity" },
} as Workspace

function setup(
  snapshot: Record<string, unknown> = {},
  props: Parameters<typeof GearMenu>[0] = {},
  closeSliding = () => {},
  connected = true,
  certValue: CertContextValue = {},
  device: Device = "desktop",
) {
  mount(snapshot, props, closeSliding, connected, certValue, device)
  openMenu()
}

const openMenu = () => fireEvent.click(screen.getByRole("button", { name: "Menu" }))

function mount(
  snapshot: Record<string, unknown> = {},
  props: Parameters<typeof GearMenu>[0] = {},
  closeSliding = () => {},
  connected = true,
  certValue: CertContextValue = {},
  device: Device = "desktop",
  onEvent: Connection["onEvent"] = () => () => true,
) {
  const state = { snapshot, connected, loadedOnce: true, tick: 0 } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent,
  } as unknown as Connection
  const shell = {
    sidebarOpen: true,
    toggle: () => {},
    close: () => {},
    closeSliding,
    claimHeader: () => () => {},
  }
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>
        <ShellContext.Provider value={shell}>
          <CertContext.Provider value={certValue}>
            <GearMenu {...props} />
          </CertContext.Provider>
        </ShellContext.Provider>
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
}

const row = (id: string, ...ticked: boolean[]) =>
  ({
    id,
    project: "a",
    parts: ticked.map((on, i) => ({ name: `${id}-${i}`, ticked: on })),
  }) as unknown as CleanupList["rows"][number]

const cleanupList = (
  rows: CleanupList["rows"],
  ...states: CleanupList["projects"][number]["state"][]
): CleanupList => ({
  projects: states.map((state, i) => ({ project: `p${i}`, state })),
  rows,
})

test("the cleanup count is read when the menu opens, not before", async () => {
  const fetchCleanup = vi.fn(async () => cleanupList([], "done"))
  mount({}, { fetchCleanup })
  expect(fetchCleanup).not.toHaveBeenCalled()
  openMenu()
  await waitFor(() => expect(fetchCleanup).toHaveBeenCalledTimes(1))
})

test("the cleanup count measures no size and leaves the page's cached list alone", async () => {
  const urls: string[] = []
  vi.stubGlobal("fetch", async (url: string) => {
    urls.push(url)
    return new Response(JSON.stringify(cleanupList([row("one", true)], "done")))
  })
  setup()
  await screen.findByText("1 safe")
  expect(urls.filter((u) => u.startsWith("/v1/cleanup"))).toEqual(["/v1/cleanup"])
  expect(readPageCache("cleanup")).toBeNull()
})

test("a hidden tab does not ask for the cleanup count", async () => {
  const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden")
  onTestFinished(() => visibility.mockRestore())
  const fetchCleanup = vi.fn(async () => cleanupList([], "done"))
  setup({}, { fetchCleanup })
  await screen.findByRole("menuitem", { name: "Tips" })
  expect(fetchCleanup).not.toHaveBeenCalled()
  openMenu()
  await waitFor(() => expect(screen.queryByRole("menu")).toBeNull())
  visibility.mockReturnValue("visible")
  openMenu()
  await waitFor(() => expect(fetchCleanup).toHaveBeenCalledTimes(1))
})

test.each(["desktop", "phone"] as const)(
  "%s: the Cleanup item counts the rows that start ticked, with no badge on the button",
  async (device) => {
    const rows = [
      row("parts", true, true),
      row("one", true),
      row("yours", false),
      { ...row("live", true), untickable: true },
    ]
    const fetchCleanup = async () => cleanupList(rows, "done", "done")
    mount({}, { fetchCleanup }, () => {}, true, {}, device)
    const button = screen.getByRole("button", { name: "Menu" })
    const before = button.innerHTML
    openMenu()
    const item = await screen.findByRole("menuitem", { name: /^Cleanup/ })
    await waitFor(() => expect(item.textContent).toBe("Cleanup2 safe"))
    expect(button.innerHTML).toBe(before)
  },
)

test("a failed project adds nothing and does not hold the count back", async () => {
  setup({}, { fetchCleanup: async () => cleanupList([row("one", true)], "done", "failed") })
  expect(await screen.findByText("1 safe")).toBeTruthy()
})

test("the count shows only once the last project has finished scanning", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  const fetchCleanup = vi
    .fn(async () => cleanupList([row("one", true)], "done", "done"))
    .mockResolvedValueOnce(cleanupList([row("one", true)], "done", "scanning"))
  let emit = () => {}
  mount(
    {},
    { fetchCleanup },
    () => {},
    true,
    {},
    "desktop",
    (listener) => {
      emit = () => (listener as () => void)()
      return () => true
    },
  )
  openMenu()
  await waitFor(() => expect(fetchCleanup).toHaveBeenCalledTimes(1))
  await screen.findByRole("menuitem", { name: "Cleanup" })
  expect(screen.queryByText(/safe$/)).toBeNull()
  emit()
  await vi.advanceTimersByTimeAsync(1000)
  expect(await screen.findByText("1 safe")).toBeTruthy()
})

test("lists AFK, Vi mode, Bionic reading, Sort, Restart server and More settings in order, then the version, with no limits", async () => {
  setup({ build: "v1.2.3" }, { activeWorkspace: research })
  await screen.findByRole("menuitemcheckbox", { name: "AFK" })
  const items = [...screen.getByRole("menu").querySelectorAll('[role^="menuitem"]')].map((el) =>
    el.textContent?.replace(/\s+/g, " ").trim(),
  )
  expect(items).toEqual([
    "AFK",
    "Vi mode",
    "Bionic reading",
    "Sort & group · research›",
    "Restart server",
    "More settings...",
    "Cleanup",
    "Tips",
    "Force refresh",
    "gx v1.2.3",
  ])
  expect(screen.queryByText("Claude limits")).toBeNull()
})

test.each(["desktop", "phone"] as const)(
  "%s: the version is the last menu item, after a separator",
  async (device) => {
    setup({ build: "v1.2.3" }, {}, () => {}, true, {}, device)
    const item = await screen.findByRole("menuitem", { name: "gx v1.2.3" })
    const menu = screen.getByRole("menu")
    const entries = [...menu.querySelectorAll('[role^="menuitem"], [role="separator"]')]
    expect(entries.at(-1)).toBe(item)
    expect(entries.at(-2)?.getAttribute("role")).toBe("separator")
  },
)

test.each([
  { name: "copies", write: async () => {}, toast: { type: "info", title: "Version copied" } },
  {
    name: "reports a failed copy of",
    write: async () => {
      throw new Error("denied")
    },
    toast: { type: "error", title: "Could not copy" },
  },
])("a click on the version $name the build and closes the menu", async ({ write, toast }) => {
  const writeText = vi.fn(write)
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } })
  setup({ build: "v1.2.3" })
  fireEvent.click(await screen.findByRole("menuitem", { name: "gx v1.2.3" }))
  await waitFor(() => expect(showToast).toHaveBeenCalledWith(toast))
  expect(writeText).toHaveBeenCalledWith("v1.2.3")
  await waitFor(() => expect(screen.queryByRole("menu")).toBeNull())
})

test("with no build there is no version item", async () => {
  setup()
  await screen.findByRole("menuitem", { name: "Tips" })
  expect(screen.queryByTestId("server-build")).toBeNull()
  const entries = screen
    .getByRole("menu")
    .querySelectorAll('[role^="menuitem"], [role="separator"]')
  expect(entries[entries.length - 1].textContent).toBe("Force refresh")
})

test("one divider separates AFK, Vi mode and Sort from Restart server and More settings", async () => {
  setup({}, { activeWorkspace: research })
  await screen.findByRole("menuitemcheckbox", { name: "AFK" })
  const menu = screen.getByRole("menu")
  const separators = menu.querySelectorAll('[role="separator"]')
  expect(separators).toHaveLength(2)
  const sort = screen.getByRole("menuitem", { name: /Sort & group · research/ })
  const restart = screen.getByRole("menuitem", { name: "Restart server" })
  expect(
    sort.compareDocumentPosition(separators[0]) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
  expect(
    restart.compareDocumentPosition(separators[0]) & Node.DOCUMENT_POSITION_PRECEDING,
  ).toBeTruthy()
})

test("the AFK item posts the opposite of the snapshot", async () => {
  const postAfk = vi.fn(async () => new Response(null, { status: 200 }))
  vi.stubGlobal("fetch", postAfk)
  setup({ afk: true })
  const afk = await screen.findByRole("menuitemcheckbox", { name: "AFK" })
  expect(afk.getAttribute("aria-checked")).toBe("true")
  fireEvent.click(afk)
  await waitFor(() =>
    expect(postAfk).toHaveBeenCalledWith(
      "/v1/afk",
      expect.objectContaining({ body: '{"on":false}' }),
    ),
  )
})

test("the Vi mode item flips this browser's setting", async () => {
  setup({})
  const item = await screen.findByRole("menuitemcheckbox", { name: "Vi mode" })
  expect(item.getAttribute("aria-checked")).toBe("false")
  fireEvent.click(item)
  await waitFor(() => expect(item.getAttribute("aria-checked")).toBe("true"))
  expect(localStorage.getItem("gx.vi-mode")).toBe("on")
})

test("the Bionic reading item sits under Vi mode, flips this browser's setting and keeps the menu open", async () => {
  setup({})
  const item = await screen.findByRole("menuitemcheckbox", { name: "Bionic reading" })
  expect(menuItems()?.slice(0, 3)).toEqual(["AFK", "Vi mode", "Bionic reading"])
  expect(item.getAttribute("aria-checked")).toBe("false")
  fireEvent.click(item)
  await waitFor(() => expect(item.getAttribute("aria-checked")).toBe("true"))
  expect(localStorage.getItem("gx.bionic-reading")).toBe("on")
  expect(screen.getByRole("menu")).toBeTruthy()
})

const menuItems = () =>
  [...screen.getByRole("menu").querySelectorAll('[role^="menuitem"]')].map((el) =>
    el.textContent?.replace(/\s+/g, " ").trim(),
  )

test("with a Dev checkout the Dev mode row sits under Vi mode, follows the Dev state and posts the opposite", async () => {
  const postDevFrontend = vi.fn().mockResolvedValue(undefined)
  setup({ dev: { state: "running", has_checkout: true } }, { postDevFrontend })
  const row = await screen.findByRole("menuitemcheckbox", { name: "Dev mode" })
  expect(menuItems()?.slice(0, 4)).toEqual(["AFK", "Vi mode", "Bionic reading", "Dev mode"])
  expect(row.getAttribute("aria-checked")).toBe("true")
  fireEvent.click(row)
  await waitFor(() => expect(postDevFrontend).toHaveBeenCalledWith(false))
})

test("on a phone the Dev mode row keeps its place and the same drawn switch as Vi mode", async () => {
  setViMode(true)
  setup({ dev: { state: "running", has_checkout: true } }, {}, () => {}, true, {}, "phone")
  const row = await screen.findByRole("menuitemcheckbox", { name: "Dev mode" })
  expect(menuItems()?.slice(0, 4)).toEqual(["AFK", "Vi mode", "Bionic reading", "Dev mode"])
  const drawn = (el: Element) => [...el.querySelectorAll("[aria-hidden]")].map((n) => n.outerHTML)
  const vi = screen.getByRole("menuitemcheckbox", { name: "Vi mode" })
  expect(drawn(row).length).toBeGreaterThan(0)
  expect(drawn(row)).toEqual(drawn(vi))
})

test("an off Dev state shows the row unchecked and flipping it posts true", async () => {
  const postDevFrontend = vi.fn().mockResolvedValue(undefined)
  setup({ dev: { state: "off", has_checkout: true } }, { postDevFrontend })
  const row = await screen.findByRole("menuitemcheckbox", { name: "Dev mode" })
  expect(row.getAttribute("aria-checked")).toBe("false")
  fireEvent.click(row)
  await waitFor(() => expect(postDevFrontend).toHaveBeenCalledWith(true))
})

test("without a Dev checkout there is no Dev mode row", async () => {
  setup({ dev: { state: "off", has_checkout: false } })
  await screen.findByRole("menuitemcheckbox", { name: "AFK" })
  expect(screen.queryByRole("menuitemcheckbox", { name: "Dev mode" })).toBeNull()
})

test("Sort & group is disabled until the active workspace resolves", async () => {
  setup()
  const sort = await screen.findByRole("menuitem", { name: "Sort & group" })
  expect(sort.getAttribute("aria-disabled")).toBe("true")
})

test("the submenu has On top switches, Group by and Sort radios showing the stored view, and each pick posts the whole view", async () => {
  const postView = vi.fn(async () => {})
  setup({}, { activeWorkspace: research, postView })
  fireEvent.click(await screen.findByRole("menuitem", { name: /Sort & group · research/ }))
  for (const heading of ["On top", "Group by", "Sort"]) {
    expect((await screen.findAllByText(heading)).length).toBeGreaterThan(0)
  }
  expect(screen.queryByText(/Needs you first/)).toBeNull()
  const switches = await screen.findAllByRole("menuitemcheckbox")
  const onTop = switches.filter((r) => ["Needs you", "Starred"].includes(r.textContent ?? ""))
  expect(onTop.map((r) => [r.textContent, r.getAttribute("aria-checked")])).toEqual([
    ["Needs you", "false"],
    ["Starred", "true"],
  ])
  const radios = await screen.findAllByRole("menuitemradio")
  expect(radios.map((r) => [r.textContent, r.getAttribute("aria-checked")])).toEqual([
    ["Project", "true"],
    ["Status", "false"],
    ["No grouping", "false"],
    ["Name", "false"],
    ["Last activity", "true"],
  ])
  fireEvent.click(radios[3])
  await waitFor(() =>
    expect(postView).toHaveBeenLastCalledWith("research", {
      needs_you_on_top: false,
      starred_on_top: true,
      group: "project",
      sort: "name",
    }),
  )
})

test("flipping an On top switch posts the whole view and keeps the menu open", async () => {
  const postView = vi.fn(async () => {})
  setup({}, { activeWorkspace: research, postView })
  fireEvent.click(await screen.findByRole("menuitem", { name: /Sort & group · research/ }))
  fireEvent.click(await screen.findByRole("menuitemcheckbox", { name: "Needs you" }))
  await waitFor(() =>
    expect(postView).toHaveBeenLastCalledWith("research", {
      needs_you_on_top: true,
      starred_on_top: true,
      group: "project",
      sort: "activity",
    }),
  )
  expect(screen.queryAllByRole("menu").length).toBeGreaterThan(0)
})

test("a refused view write shows the toast and the radio stays on the stored value", async () => {
  const postView = vi.fn(async () => {
    throw new WriteError("no such workspace")
  })
  setup({}, { activeWorkspace: research, postView })
  fireEvent.click(await screen.findByRole("menuitem", { name: /Sort & group · research/ }))
  fireEvent.click((await screen.findAllByRole("menuitemradio"))[3])
  await waitFor(() =>
    expect(showToast).toHaveBeenCalledWith({ type: "error", title: "no such workspace" }),
  )
  await waitFor(() => expect(screen.queryByRole("menu")).toBeNull())
  fireEvent.click(screen.getByRole("button", { name: "Menu" }))
  fireEvent.click(await screen.findByRole("menuitem", { name: /Sort & group · research/ }))
  const checked = (await screen.findAllByRole("menuitemradio")).filter(
    (r) => r.getAttribute("aria-checked") === "true",
  )
  expect(checked.map((r) => r.textContent)).toEqual(["Project", "Last activity"])
})

test("More settings... opens Settings and closes a sliding sidebar", async () => {
  const closeSliding = vi.fn()
  setup({}, {}, closeSliding)
  fireEvent.click(await screen.findByRole("menuitem", { name: "More settings..." }))
  expect(window.location.hash).toBe("#/settings")
  expect(closeSliding).toHaveBeenCalled()
  await waitFor(() => expect(screen.queryByRole("menu")).toBeNull())
})

test("Cleanup opens the Cleanup page and closes a sliding sidebar", async () => {
  const closeSliding = vi.fn()
  setup({}, {}, closeSliding)
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Cleanup/ }))
  expect(window.location.hash).toBe("#/cleanup")
  expect(closeSliding).toHaveBeenCalled()
})

test("Tips opens the Tips page and closes a sliding sidebar", async () => {
  const closeSliding = vi.fn()
  setup({}, {}, closeSliding)
  fireEvent.click(await screen.findByRole("menuitem", { name: "Tips" }))
  expect(window.location.hash).toBe("#/tips")
  expect(closeSliding).toHaveBeenCalled()
})

test("Restart server opens the restart dialog", async () => {
  setup()
  fireEvent.click(await screen.findByRole("menuitem", { name: "Restart server" }))
  expect(await screen.findByRole("dialog")).toBeTruthy()
})

test("mode none shows no Install row", async () => {
  setup()
  await screen.findByRole("menuitem", { name: "Tips" })
  expect(screen.queryByRole("menuitem", { name: /Install app/ })).toBeNull()
})

test("Force refresh always shows, last, and a click hands the connected flag to forceRefresh", async () => {
  setup()
  fireEvent.click(await screen.findByRole("menuitem", { name: "Force refresh" }))
  expect(forceRefresh).toHaveBeenCalledWith(true)
})

test("Force refresh shows with standalone faked, and offline passes connected false", async () => {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: q.includes("standalone"),
    media: q,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    setup({}, {}, () => {}, false)
    fireEvent.click(await screen.findByRole("menuitem", { name: "Force refresh" }))
    expect(forceRefresh).toHaveBeenCalledWith(false)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("prompt mode lists Install app above Force refresh under their own separator, with the desktop caption, and a click prompts", async () => {
  install.state = { mode: "prompt", desktopCaption: true }
  setup()
  const row = await screen.findByRole("menuitem", { name: /Install app/ })
  expect(row.textContent).toContain("Chrome / Edge")
  const menu = screen.getByRole("menu")
  expect(menu.querySelectorAll('[role="separator"]')).toHaveLength(2)
  const items = [...menu.querySelectorAll('[role^="menuitem"]')]
  expect(items[items.length - 2]).toBe(row)
  fireEvent.click(row)
  expect(install.promptInstall).toHaveBeenCalledTimes(1)
})

test("prompt mode without the desktop caption shows a bare Install app row", async () => {
  install.state = { mode: "prompt", desktopCaption: false }
  setup()
  expect((await screen.findByRole("menuitem", { name: /Install app/ })).textContent?.trim()).toBe(
    "Install app",
  )
})

test("ios mode opens the Share steps sheet and Done closes it", async () => {
  install.state = { mode: "ios", desktopCaption: false }
  setup()
  fireEvent.click(await screen.findByRole("menuitem", { name: /Install app/ }))
  const dialog = await screen.findByRole("dialog")
  expect(dialog.textContent).toContain("Share")
  expect(dialog.textContent).toContain("Add to Home Screen")
  expect(install.promptInstall).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole("button", { name: "Done" }))
  expect(screen.queryByRole("dialog")).toBeNull()
})

test("mac-safari mode shows File then Add to Dock", async () => {
  install.state = { mode: "mac-safari", desktopCaption: false }
  setup()
  fireEvent.click(await screen.findByRole("menuitem", { name: /Install app/ }))
  const text = (await screen.findByRole("dialog")).textContent ?? ""
  expect(text.indexOf("File")).toBeGreaterThan(-1)
  expect(text.indexOf("Add to Dock")).toBeGreaterThan(text.indexOf("File"))
})

test("a SecurityError registration failure replaces the Install row with a hint linking the certificate", async () => {
  install.state = { mode: "prompt", desktopCaption: false }
  registration.state = { state: "failed", error: "SecurityError" }
  setup({}, {}, () => {}, true, { cert: TEST_CERT })
  const link = await screen.findByRole("link", { name: "Install the certificate" })
  expect(link.getAttribute("href")).toBe("/gx-root.cer")
  expect(screen.queryByRole("menuitem", { name: /Install app/ })).toBeNull()
})

test("no registration failure shows no root-trust hint", async () => {
  setup({}, {}, () => {}, true, { cert: TEST_CERT })
  await screen.findByRole("menuitem", { name: "Tips" })
  expect(screen.queryByRole("link", { name: "Install the certificate" })).toBeNull()
})

test("another registration error shows no root-trust hint and keeps the Install row", async () => {
  install.state = { mode: "prompt", desktopCaption: false }
  registration.state = { state: "failed", error: "TypeError" }
  setup({}, {}, () => {}, true, { cert: TEST_CERT })
  await screen.findByRole("menuitem", { name: /Install app/ })
  expect(screen.queryByRole("link", { name: "Install the certificate" })).toBeNull()
})

test("the ios sheet text does not mention trust", async () => {
  install.state = { mode: "ios", desktopCaption: false }
  setup()
  fireEvent.click(await screen.findByRole("menuitem", { name: /Install app/ }))
  expect((await screen.findByRole("dialog")).textContent).not.toMatch(/trust/i)
})

test("the Menu trigger is three vertical dots", () => {
  setup()
  const svg = screen.getByRole("button", { name: "Menu", hidden: true }).querySelector("svg")!
  expect(svg.querySelectorAll("circle")).toHaveLength(3)
  expect(svg.querySelector("path")).toBeNull()
})
