import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { PAGE_HEADER_BOTTOM_VAR } from "./usePublishHeaderBottom"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { ShellContext } from "../shell/ShellContext"
import { DeviceContext, type Device, WideContext } from "../useWide"
import { PageHeader } from "./PageHeader"

const render = (node: React.ReactNode, wide = true) =>
  renderThemed(<WideContext.Provider value={wide}>{node}</WideContext.Provider>)

test("renders icon, title, subtitle, actions and meta bar", () => {
  const { getByRole, getByTestId, queryByTestId } = render(
    <PageHeader
      title="slow-tests"
      icon={<i>icon</i>}
      subtitle="a line"
      actions={<u>menu</u>}
      meta={<b>meta</b>}
    />,
  )
  expect(getByRole("heading", { level: 1 }).textContent).toBe("slow-tests")
  expect(getByTestId("page-header-icon").textContent).toBe("icon")
  expect(getByTestId("page-header-subtitle").textContent).toBe("a line")
  expect(getByTestId("page-header-actions").textContent).toBe("menu")
  expect(getByTestId("page-header-meta").textContent).toBe("meta")
  expect(queryByTestId("page-header-caret")).toBeNull()
  expect(getByRole("heading", { level: 1 }).parentElement).toBe(
    getByTestId("page-header-subtitle").parentElement,
  )
})

test("inside the shell the page icon is dropped on every device, leaving the mascot alone", () => {
  const shell = {
    sidebarOpen: false,
    toggle: () => {},
    close: () => {},
    closeSliding: () => {},
    claimHeader: () => () => {},
  }
  const state = {
    snapshot: { needs_you_total: 0 },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const at = (device: Device) =>
    renderThemed(
      <DeviceContext.Provider value={device}>
        <ConnectionContext.Provider value={conn}>
          <ShellContext.Provider value={shell}>
            <PageHeader title="t" icon={<i>icon</i>} />
          </ShellContext.Provider>
        </ConnectionContext.Provider>
      </DeviceContext.Provider>,
    )
  for (const device of ["desktop", "tablet", "phone"] as const) {
    const { queryByTestId, getByRole, unmount } = at(device)
    expect(queryByTestId("page-header-icon")).toBeNull()
    expect(getByRole("button", { name: "Show sidebar" })).toBeTruthy()
    unmount()
  }
})

test("the title is a 19px heading in the text font, not a button", () => {
  const { getByRole, queryByRole } = render(<PageHeader title="t" icon={<i />} />)
  const style = getComputedStyle(getByRole("heading", { level: 1 }))
  expect(style.fontSize).toBe("19px")
  expect(style.fontFamily).toBe("inherit")
  expect(queryByRole("button")).toBeNull()
})

test("the subtitle truncates on one line", () => {
  const { getByTestId } = render(<PageHeader title="t" subtitle={"x".repeat(300)} />)
  const style = getComputedStyle(getByTestId("page-header-subtitle"))
  expect(style.whiteSpace).toBe("nowrap")
  expect(style.textOverflow).toBe("ellipsis")
  expect(style.overflow).toBe("hidden")
})

test("the ring comes before the menu button in actions", () => {
  const { getByTestId } = render(
    <PageHeader
      title="t"
      actions={
        <>
          <i>ring</i>
          <u>menu</u>
        </>
      }
    />,
  )
  expect(getByTestId("page-header-actions").textContent).toBe("ringmenu")
})

test("no subtitle, no meta renders no empty rows", () => {
  const { queryByTestId } = render(<PageHeader title="t" icon={<i>i</i>} />)
  expect(queryByTestId("page-header-subtitle")).toBeNull()
  expect(queryByTestId("page-header-meta")).toBeNull()
  expect(queryByTestId("page-header-actions")).toBeNull()
})

test("separator draws a hairline without a meta bar, and not twice with one", () => {
  const a = render(<PageHeader title="t" separator />)
  expect(a.getByTestId("page-header-separator")).toBeTruthy()
  a.unmount()
  const b = render(<PageHeader title="t" separator meta="m" />)
  expect(b.queryByTestId("page-header-separator")).toBeNull()
})

afterEach(() => vi.restoreAllMocks())

test.each([
  ["a rich header", <i key="i" />],
  ["a bare heading", undefined],
])("%s publishes its row's visible bottom edge until it unmounts", (_name, icon) => {
  let bottom = 80
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
    () => ({ bottom }) as DOMRect,
  )
  const published = () => document.documentElement.style.getPropertyValue(PAGE_HEADER_BOTTOM_VAR)
  const { unmount, container } = render(<PageHeader title="t" icon={icon} />)
  expect(published()).toBe("80px")

  bottom = 30
  // A scroll event does not bubble, so this one is seen only by a capture listener.
  container.dispatchEvent(new Event("scroll"))
  expect(published()).toBe("30px")

  bottom = 50
  window.dispatchEvent(new Event("resize"))
  expect(published()).toBe("50px")

  bottom = -20
  window.dispatchEvent(new Event("scroll"))
  expect(published()).toBe("0px")

  unmount()
  expect(published()).toBe("")
})

test("a bare title renders children", () => {
  const { getByText, getByRole } = render(
    <PageHeader title="old">
      <p>child</p>
    </PageHeader>,
  )
  expect(getByRole("heading", { level: 1 }).textContent).toBe("old")
  expect(getByText("child")).toBeTruthy()
})
