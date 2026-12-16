import { expect, test } from "vitest"
import type { EpicListRow } from "../generated/server"
import { candidates, cycleSentence } from "./blockers"

const row = (over: Partial<EpicListRow>): EpicListRow =>
  ({
    address: "gx:x",
    project: "gx",
    name: "x",
    state: "running",
    card_kind: "implementation",
    section: "implementing",
    ...over,
  }) as EpicListRow

test("a joined card stands for its Slice address and a Needs you card shows its pill", () => {
  const list = {
    epics: [
      row({
        address: "gx:c",
        card_kind: "design",
        addresses: ["gx:c-impl", "gx:c"],
        slices: ["gx:c-impl"],
      }),
      row({ address: "gx:p", section: "needs-you", state_pill: "Paused" }),
      row({ address: "gx:m", card_kind: "design", addresses: ["gx:m"] }),
      row({ address: "gx:f", card_kind: "follow-ups" }),
    ],
    follow_ups: [],
  }
  expect(candidates(list, "gx:me")).toEqual([
    { address: "gx:c-impl", name: "c-impl", state: "Implementing" },
    { address: "gx:p", name: "p", state: "Paused" },
  ])
})

test("a Needs you card with no pill shows the section title, one with a pill keeps the pill word", () => {
  const list = {
    epics: [
      row({ address: "gx:r", section: "needs-you", removed: true }),
      row({ address: "gx:p", section: "needs-you", state_pill: "Paused" }),
    ],
    follow_ups: [],
  }
  expect(candidates(list, "gx:me")).toEqual([
    { address: "gx:r", name: "r", state: "Needs you" },
    { address: "gx:p", name: "p", state: "Paused" },
  ])
})

test("a 2-Slice card gives one candidate per Slice and hides only the page's own epic", () => {
  const list = {
    epics: [
      row({
        address: "gx:two",
        card_kind: "design",
        addresses: ["gx:two", "gx:two-a", "gx:two-b"],
        slices: ["gx:two-a", "gx:two-b"],
      }),
    ],
    follow_ups: [],
  }
  expect(candidates(list, "gx:other").map((c) => c.address)).toEqual(["gx:two-a", "gx:two-b"])
  expect(candidates(list, "gx:two-b")).toEqual([
    { address: "gx:two-a", name: "two-a", state: "Implementing" },
  ])
})

test("a joined Implementation card with Slices gives its Slices, not the Design address", () => {
  const list = {
    epics: [
      row({
        address: "gx:two",
        card_kind: "implementation",
        addresses: ["gx:two-a", "gx:two", "gx:two-b"],
        slices: ["gx:two-a", "gx:two-b"],
      }),
    ],
    follow_ups: [],
  }
  expect(candidates(list, "gx:other").map((c) => c.address)).toEqual(["gx:two-a", "gx:two-b"])
})

test("no list gives no candidates", () => {
  expect(candidates(null, "gx:me")).toEqual([])
})

test("the cycle sentence names the error's blocker and this epic, for any chain length", () => {
  const want = "Can’t add b: it already waits on me. That would be a cycle."
  expect(cycleSentence({ blocker: "b", chain: ["me", "b", "me"] })).toBe(want)
  expect(cycleSentence({ blocker: "b", chain: ["me", "b", "c", "d", "me"] })).toBe(want)
})
