import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { renderThemed } from "../ui/render"
import { toaster } from "../ui/toaster"
import { NodeMissingStrip } from "./NodeMissingStrip"

afterEach(cleanup)

const title = "node is not on the gx server's PATH"

function setup(missing?: boolean) {
  let state = { snapshot: { node_missing: missing }, connected: true } as unknown as ConnectionState
  const subs = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      subs.add(fn)
      return () => subs.delete(fn)
    },
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <NodeMissingStrip />
    </ConnectionContext.Provider>,
  )
  return (next?: boolean) =>
    act(() => {
      state = { ...state, snapshot: { ...state.snapshot!, node_missing: next } } as ConnectionState
      for (const fn of subs) fn()
    })
}

test("missing node shows an amber strip with the title and detail, and no toast", () => {
  setup(true)
  const row = screen.getByRole("status")
  expect(row.getAttribute("data-tone")).toBe("waiting")
  expect(row.getAttribute("data-mock-part")).toBe("strip-node")
  expect(screen.getByText(title)).toBeTruthy()
  expect(
    screen.getByText(
      "Installing web dependencies will fail. Run `gx server install` from a shell that has node.",
    ),
  ).toBeTruthy()
  expect(screen.getByRole("button", { name: "Close" }).getAttribute("data-mock-part")).toBe(
    "close-node",
  )
  expect(toaster.getVisibleToasts()).toHaveLength(0)
})

test("Close hides the strip, and the same value keeps it hidden", () => {
  const setMissing = setup(true)
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  expect(screen.queryByText(title)).toBeNull()

  setMissing(true)
  expect(screen.queryByText(title)).toBeNull()
})

test("a closed strip shows again after node comes back and goes missing again", () => {
  const setMissing = setup(true)
  fireEvent.click(screen.getByRole("button", { name: "Close" }))

  setMissing(undefined)
  expect(screen.queryByText(title)).toBeNull()
  setMissing(true)
  expect(screen.getByText(title)).toBeTruthy()
})

test("node on the PATH, no strip", () => {
  setup()
  expect(screen.queryByRole("status")).toBeNull()
})
