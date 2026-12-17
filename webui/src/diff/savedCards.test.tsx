import { expect, test } from "vitest"
import type { DiffComment } from "../generated/diffwire"
import type { MatchPage } from "./commentMatch"
import type { PatchPart } from "./DiffFileCard"
import { savedAnnotations } from "./savedCards"

const text = "@@ -1,5 +1,5 @@\n x\n x\n x\n x\n x\n"
const page: MatchPage = { commits: [], tickets: new Map(), uncommitted: true }

const comment = (over: Partial<DiffComment>): DiffComment => ({
  id: "c",
  target: "worktree:w",
  path: "a.go",
  side: "new",
  startLine: 2,
  endLine: 3,
  quoted: [],
  text: "t",
  createdAt: "",
  ...over,
})

const wholeRange: PatchPart[] = [{ text }]
const uncommittedView: PatchPart[] = [{ text, uncommitted: true }]
const onUncommitted = comment({ commit: "uncommitted" })
const onWholeRange = comment({ id: "w" })

const drawn = (c: DiffComment, parts: PatchPart[]) =>
  savedAnnotations([c], page, "a.go", parts).length

test("a Comment on uncommitted edits draws only in the uncommitted view", () => {
  expect(drawn(onUncommitted, uncommittedView)).toBe(1)
  expect(drawn(onUncommitted, wholeRange)).toBe(0)
})

test("a whole-range Comment draws only in the whole-range view", () => {
  expect(drawn(onWholeRange, wholeRange)).toBe(1)
  expect(drawn(onWholeRange, uncommittedView)).toBe(0)
})
