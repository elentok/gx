import { expect, test, vi } from "vitest"
import type { DiffComment } from "../generated/diffwire"
import { createPatchCache, matchComment, type MatchPage, type PatchSource } from "./commentMatch"

const patchOf = (start: number, lines: number) =>
  `@@ -${start},${lines} +${start},${lines} @@\n${" x\n".repeat(lines)}`

const comment = (over: Partial<DiffComment> = {}): DiffComment => ({
  id: "c",
  target: "epic:e",
  path: "a.go",
  side: "new",
  startLine: 3,
  endLine: 4,
  quoted: [],
  text: "t",
  createdAt: "",
  ...over,
})

const SHA1 = "1111111aaaa"
const SHA2 = "2222222bbbb"
const page: MatchPage = {
  commits: [SHA1, SHA2],
  tickets: new Map([["e/01", [SHA1, SHA2]]]),
  uncommitted: true,
}

/** Every part holds lines 1-10, unless `holds` names the parts that do. */
function source(holds?: string[]): PatchSource {
  return (part) => ({
    state: "ready",
    patch: !holds || holds.includes(part) ? patchOf(1, 10) : patchOf(1, 2),
  })
}

test("a commit Comment whose SHA is in the list matches that commit", () => {
  const got = matchComment(comment({ commit: "1111111" }), page, source())
  expect(got).toEqual({ kind: "matched", parts: [SHA1], part: SHA1 })
})

test("a commit Comment whose SHA is gone with no ticket is not in this diff", () => {
  expect(matchComment(comment({ commit: "9999999" }), page, source())).toEqual({ kind: "absent" })
})

test("a commit Comment whose SHA is gone falls to the ticket narrowing", () => {
  const got = matchComment(comment({ commit: "9999999", ticket: "e/01" }), page, source())
  expect(got).toMatchObject({ kind: "matched", parts: [SHA1, SHA2] })
})

test("a ticket Comment with no ticket narrowing never matches, even when the range holds the lines", () => {
  const ranged: PatchSource = (part) =>
    part === "range" ? { state: "ready", patch: patchOf(1, 10) } : { state: "pending" }
  for (const ticket of ["e/cancelled", "e/open"]) {
    expect(matchComment(comment({ ticket }), page, ranged)).toEqual({ kind: "absent" })
  }
})

test("a ticket address in the key counts as the ticket", () => {
  const got = matchComment(comment({ target: "demo\x00ticket:e/01" }), page, source())
  expect(got).toMatchObject({ kind: "matched", parts: [SHA1, SHA2] })
})

test("a done ticket Comment on the Epic range matches the ticket narrowing", () => {
  const got = matchComment(comment({ ticket: "e/01" }), page, source([SHA2]))
  expect(got).toEqual({ kind: "matched", parts: [SHA1, SHA2], part: SHA2 })
})

test("a Comment written on uncommitted edits uses the uncommitted row", () => {
  const got = matchComment(comment({ commit: "uncommitted" }), page, source())
  expect(got).toMatchObject({ kind: "matched", parts: ["uncommitted"] })
})

test("a Comment with no commit and no ticket uses the whole range", () => {
  const got = matchComment(comment(), page, source())
  expect(got).toEqual({ kind: "matched", parts: ["range"], part: "range" })
})

test("the first part in commit order that holds the lines wins", () => {
  const got = matchComment(comment({ ticket: "e/01" }), page, source([SHA1, SHA2]))
  expect(got).toMatchObject({ part: SHA1 })
})

test("a line in a gap between hunks counts as held", () => {
  const patch = `${patchOf(1, 2)}${patchOf(20, 2)}`
  const got = matchComment(comment({ startLine: 10, endLine: 10 }), page, () => ({
    state: "ready",
    patch,
  }))
  expect(got.kind).toBe("matched")
})

test("a line of an unloaded large file counts as held", () => {
  const got = matchComment(comment({ startLine: 999, endLine: 999 }), page, () => ({
    state: "ready",
    patch: undefined,
  }))
  expect(got.kind).toBe("matched")
})

test("a Comment no part holds is not in this diff", () => {
  expect(matchComment(comment({ ticket: "e/01" }), page, source([]))).toEqual({ kind: "absent" })
})

test("a pending or failed patch gives no answer, never not-in-this-diff", () => {
  for (const state of ["pending", "failed"] as const) {
    expect(matchComment(comment(), page, () => ({ state }))).toEqual({ kind: "pending" })
  }
})

const req = (over = {}) => ({
  project: "p",
  part: SHA1,
  firstSha: "a",
  secondSha: "b",
  path: "a.go",
  ...over,
})

test("an ask is pending until the fetch lands, then answers from the cache once", async () => {
  const fetch = vi.fn(async () => "PATCH")
  const onChange = vi.fn()
  const cache = createPatchCache(fetch, onChange)
  expect(cache.ask(req())).toEqual({ state: "pending" })
  await vi.waitFor(() => expect(onChange).toHaveBeenCalled())
  expect(cache.ask(req())).toMatchObject({ state: "ready", patch: "PATCH" })
  expect(fetch).toHaveBeenCalledTimes(1)
})

test("a failed fetch gives no answer and is called again on the next refetch", async () => {
  const fetch = vi.fn().mockRejectedValueOnce(new Error("x")).mockResolvedValue("OK")
  const onChange = vi.fn()
  const cache = createPatchCache(fetch, onChange)
  cache.ask(req())
  await vi.waitFor(() => expect(cache.ask(req()).state).toBe("failed"))
  expect(fetch).toHaveBeenCalledTimes(1)
  cache.refetch()
  cache.ask(req())
  await vi.waitFor(() => expect(cache.ask(req())).toMatchObject({ state: "ready", patch: "OK" }))
  expect(fetch).toHaveBeenCalledTimes(2)
})

test("a worktree refetch drops the worktree's patches and fetches them again", async () => {
  const fetch = vi.fn(async () => "P")
  const cache = createPatchCache(fetch)
  cache.ask(req({ worktree: true }))
  cache.ask(req({ part: SHA2 }))
  await vi.waitFor(() => expect(cache.ask(req({ worktree: true })).state).toBe("ready"))
  await vi.waitFor(() => expect(cache.ask(req({ part: SHA2 })).state).toBe("ready"))
  cache.refetch()
  cache.ask(req({ worktree: true }))
  cache.ask(req({ part: SHA2 }))
  expect(fetch).toHaveBeenCalledTimes(3)
})

test("an unloaded large file is held without a fetch", () => {
  const fetch = vi.fn(async () => "P")
  expect(createPatchCache(fetch).ask(req({ unloaded: true }))).toEqual({
    state: "ready",
    patch: undefined,
  })
  expect(fetch).not.toHaveBeenCalled()
})
