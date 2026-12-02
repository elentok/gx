import { act, cleanup, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { Snapshot } from "../snapshot"
import { renderThemed } from "../ui/render"
import { MigratingStrip } from "./MigratingStrip"

afterEach(cleanup)

function setup(migrating: boolean) {
  let state = {
    snapshot: { migrating, seq: 1 },
    connected: true,
    refresh: () => {},
  } as unknown as ConnectionState
  const subs = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      subs.add(fn)
      return () => subs.delete(fn)
    },
    refresh: () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MigratingStrip />
      <p>page body</p>
    </ConnectionContext.Provider>,
  )
  return (next: boolean, progress?: Snapshot["migration_progress"]) =>
    act(() => {
      const snapshot = { ...state.snapshot!, migrating: next, migration_progress: progress }
      state = { ...state, snapshot } as ConnectionState
      for (const fn of subs) fn()
    })
}

test("shows the line while migrating and does not block the page", () => {
  setup(true)
  expect(screen.getByText("Migrating tickets")).toBeTruthy()
  expect(screen.getByText("page body")).toBeTruthy()
})

test("names the project, its place and the step, and follows each new snapshot", () => {
  const set = setup(true)
  set(true, { project: "gx", place: 2, projects: 5, step: 3, steps: 12 })
  expect(screen.getByText("Migrating tickets: gx (2 of 5 projects), step 3 of 12")).toBeTruthy()
  set(true)
  expect(screen.getByText("Migrating tickets")).toBeTruthy()
})

test("absent when not migrating", () => {
  setup(false)
  expect(screen.queryByText("Migrating tickets")).toBeNull()
  expect(screen.getByText("page body")).toBeTruthy()
})

test("goes when migration ends", () => {
  const set = setup(true)
  set(false)
  expect(screen.queryByText("Migrating tickets")).toBeNull()
})
