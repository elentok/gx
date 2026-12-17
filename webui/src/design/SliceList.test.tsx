import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { EpicSlice } from "../generated/epicslice"
import type { QueueResult } from "../generated/server"
import { detailOf, map, render, stepsAt } from "./DesignPage.testutil"

const { showToast } = vi.hoisted(() => ({ showToast: vi.fn() }))
vi.mock("../ui/toaster", async (orig) => ({
  ...(await orig<typeof import("../ui/toaster")>()),
  showToast,
}))

afterEach(() => {
  cleanup()
  showToast.mockClear()
})

const slice = (n: number, over: Partial<EpicSlice> = {}): EpicSlice => ({
  address: `gx:a-impl-${n}`,
  exists: true,
  archived: false,
  arrows: true,
  up_live: true,
  down_live: true,
  ...over,
})

// Facts the position would not suggest: row 1 has a live up, row 2 has a greyed down.
const slices = [
  slice(1, { up_live: true, down_live: false }),
  slice(2, { up_live: false, down_live: true }),
  slice(3, { arrows: false, up_live: undefined, down_live: undefined }),
]

function setup(reply: QueueResult) {
  const reorderSlices = vi.fn(async () => reply)
  const epic = vi.fn(async () => ({
    kind: "ok" as const,
    detail: detailOf({ steps: stepsAt(6), slices }),
  }))
  render([map("a")], [], "/d/gx:a", detailOf(), { reorderSlices, epic })
  return { reorderSlices, epic }
}

const rowOf = async (n: number) => {
  fireEvent.click(await screen.findByRole("button", { name: /^Slices \(\d+\)$/ }))
  return within(await screen.findByRole("list", { name: "Slices" })).getAllByRole("listitem")[n - 1]
}

test("buttons are drawn exactly as the facts say", async () => {
  setup({})
  const state = async (n: number) => {
    const row = await rowOf(n)
    return ["up", "down"].map((d) => {
      const b = within(row).queryByRole("button", { name: `Move a-impl-${n} ${d}` })
      return b === null ? "none" : (b as HTMLButtonElement).disabled ? "grey" : "live"
    })
  }
  expect(await state(1)).toEqual(["live", "grey"])
  expect(await state(2)).toEqual(["grey", "live"])
  expect(await state(3)).toEqual(["none", "none"])
})

test("a press sends the full new order and an accepted reply refetches", async () => {
  const { reorderSlices, epic } = setup({})
  await rowOf(2)
  const before = epic.mock.calls.length
  fireEvent.click(within(await rowOf(2)).getByRole("button", { name: "Move a-impl-2 down" }))
  await waitFor(() =>
    expect(reorderSlices).toHaveBeenCalledWith({
      design: "gx:a",
      epics: ["a-impl-1", "a-impl-3", "a-impl-2"],
    }),
  )
  await waitFor(() => expect(epic.mock.calls.length).toBeGreaterThan(before))
  expect(screen.queryByRole("alert")).toBeNull()
})

test("a refusal shows at the pressed row, outlines the button, with no toast", async () => {
  setup({ refused: true, message: "a-impl-2 needs a-impl-1" })
  fireEvent.click(within(await rowOf(2)).getByRole("button", { name: "Move a-impl-2 down" }))
  const alert = await screen.findByRole("alert")
  expect(alert.textContent).toBe("a-impl-2 needs a-impl-1")
  expect(within(await rowOf(2)).getByRole("alert")).toBe(alert)
  expect(screen.queryAllByRole("alert")).toHaveLength(1)
  expect(showToast).not.toHaveBeenCalled()
})

test("the next press clears the refusal", async () => {
  const reply: QueueResult[] = [{ refused: true, message: "no" }, {}]
  const reorderSlices = vi.fn(async () => reply.shift() as QueueResult)
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), slices }), { reorderSlices })
  const press = async (n: number, d: string) =>
    fireEvent.click(within(await rowOf(n)).getByRole("button", { name: `Move a-impl-${n} ${d}` }))
  await press(2, "down")
  await screen.findByRole("alert")
  await press(2, "down")
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull())
})
