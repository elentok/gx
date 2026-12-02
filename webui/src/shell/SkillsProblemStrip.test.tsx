import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { renderThemed } from "../ui/render"
import { toaster } from "../ui/toaster"
import { SkillsProblemStrip } from "./SkillsProblemStrip"

afterEach(cleanup)

const title = "gx could not install its skills"

function setup(problem?: string) {
  let state = {
    snapshot: { skills_install_problem: problem },
    connected: true,
  } as unknown as ConnectionState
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
      <SkillsProblemStrip />
    </ConnectionContext.Provider>,
  )
  return (next?: string) =>
    act(() => {
      state = {
        ...state,
        snapshot: { ...state.snapshot!, skills_install_problem: next },
      } as ConnectionState
      for (const fn of subs) fn()
    })
}

test("a recorded problem shows an amber strip with the text, and no toast", () => {
  setup("install refused: ~/.claude/skills/gx.md")
  const row = screen.getByRole("status")
  expect(row.getAttribute("data-tone")).toBe("waiting")
  expect(row.getAttribute("data-mock-part")).toBe("strip-skills")
  expect(screen.getByText(title)).toBeTruthy()
  expect(screen.getByText("install refused: ~/.claude/skills/gx.md")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Close" }).getAttribute("data-mock-part")).toBe(
    "close-skills",
  )
  expect(toaster.getVisibleToasts()).toHaveLength(0)
})

test("Close hides the strip, and the same problem keeps it hidden", () => {
  const setProblem = setup("install refused")
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  expect(screen.queryByText(title)).toBeNull()

  setProblem("install refused")
  expect(screen.queryByText(title)).toBeNull()
})

test("a changed text reopens a closed strip", () => {
  const setProblem = setup("install refused")
  fireEvent.click(screen.getByRole("button", { name: "Close" }))

  setProblem("permission denied")
  expect(screen.getByText("permission denied")).toBeTruthy()
})

test("a closed strip shows again after a clean install and the same problem", () => {
  const setProblem = setup("install refused")
  fireEvent.click(screen.getByRole("button", { name: "Close" }))

  setProblem(undefined)
  expect(screen.queryByText(title)).toBeNull()
  setProblem("install refused")
  expect(screen.getByText(title)).toBeTruthy()
})

test("no problem, no strip", () => {
  setup("")
  expect(screen.queryByRole("status")).toBeNull()
})
