import { expect, test } from "vitest"
import type { KeptTickets } from "../generated/server"
import { filterKept, keptLabel, keptRows, pickedRow } from "./keptTickets"

const reply: KeptTickets = {
  tickets: [
    { address: "gx:follow-ups/1048", title: "Flaky login test" },
    { address: "gx:web-ui/04", title: "Unbuilt ticket made from a follow-up" },
    { address: "gx:backlog/12", title: "Open backlog ticket" },
    { address: "gx:follow-ups/1050", title: "Same batch sibling" },
  ],
}

test("every ticket of the reply is a row with its label", () => {
  expect(keptRows(reply).map((r) => [r.address, r.label])).toEqual([
    ["gx:follow-ups/1048", "follow-up 1048"],
    ["gx:web-ui/04", "web-ui/04"],
    ["gx:backlog/12", "backlog/12"],
    ["gx:follow-ups/1050", "follow-up 1050"],
  ])
})

test("search narrows by title or label, and one row can be picked", () => {
  const rows = keptRows(reply)
  expect(filterKept(rows, "  BACKLOG ").map((r) => r.address)).toEqual(["gx:backlog/12"])
  expect(filterKept(rows, "follow-up 1048").map((r) => r.address)).toEqual(["gx:follow-ups/1048"])
  expect(filterKept(rows, "")).toHaveLength(4)
  expect(pickedRow(rows, "gx:web-ui/04")?.title).toBe("Unbuilt ticket made from a follow-up")
  expect(pickedRow(rows, null)).toBeUndefined()
})

test("no reply gives no rows", () => {
  expect(keptRows(null)).toEqual([])
  expect(keptLabel("gx:follow-ups/7")).toBe("follow-up 7")
  expect(keptLabel("gx:follow-ups-archived/7")).toBe("follow-up 7")
})
