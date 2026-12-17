import { afterEach, expect, test, vi } from "vitest"
import type { DiffCommentAdd } from "../generated/diffwire"
import { quotedLines } from "./commentDraft"
import { addDiffComment, fetchDiffComments, narrowingFields } from "./commentsApi"

afterEach(() => vi.unstubAllGlobals())

function stubFetch(res: Response) {
  const f = vi.fn(async (_url: string, _init?: RequestInit) => res)
  vi.stubGlobal("fetch", f)
  return f
}

const add: DiffCommentAdd = {
  project: "p",
  target: "epic:e",
  path: "a.go",
  side: "new",
  startLine: 1,
  endLine: 2,
  quoted: ["x"],
  text: "hi",
}

test("the list fetch sends the project and target and returns the answer", async () => {
  const body = { targets: [{ key: "epic:e", label: "e", comments: [] }] }
  const f = stubFetch(new Response(JSON.stringify(body)))
  const got = await fetchDiffComments("p", { target: "refs", first: "a", second: "b" })
  const url = new URL(String(f.mock.calls[0][0]), "http://x")
  expect(url.pathname).toBe("/v1/diff/comments")
  expect(Object.fromEntries(url.searchParams)).toEqual({
    project: "p",
    target: "refs",
    first: "a",
    second: "b",
  })
  expect(got).toEqual(body)
})

test("the add post sends the Comment and returns the saved one", async () => {
  const saved = { ...add, id: "c1", createdAt: "2026-01-01T00:00:00Z" }
  const f = stubFetch(new Response(JSON.stringify(saved)))
  const got = await addDiffComment(add)
  expect(f.mock.calls[0][1]?.method).toBe("POST")
  expect(JSON.parse(String(f.mock.calls[0][1]?.body))).toEqual(add)
  expect(got).toEqual({ kind: "saved", comment: saved })
})

test("a refusal comes back as the exact reason text", async () => {
  stubFetch(new Response("The comment is empty.\n", { status: 400 }))
  expect(await addDiffComment(add)).toEqual({ kind: "refused", reason: "The comment is empty." })
})

test("a narrowed commit view records the short SHA and the ticket", () => {
  expect(
    narrowingFields({ ticket: "e/01", narrowing: ["0123456789abcdef"], uncommittedPicked: false }),
  ).toEqual({ commit: "0123456", ticket: "e/01" })
})

test("an uncommitted-edits view records the marker, never a SHA", () => {
  expect(
    narrowingFields({ ticket: "e/01", narrowing: ["uncommitted"], uncommittedPicked: true }),
  ).toEqual({ commit: "uncommitted", ticket: "e/01" })
})

test("a view with no narrowing records neither", () => {
  expect(narrowingFields({ uncommittedPicked: false })).toEqual({})
})

const GAP_PATCH = "@@ -5,2 +5,2 @@\n five\n-six\n+SIX\n"
const GAP_FILE = "one\ntwo\nthree\nfour\nfive\nSIX\nseven\n"

test("quotedLines takes lines outside the patch from the file", () => {
  expect(quotedLines(GAP_PATCH, "new", 2, 3, GAP_FILE)).toEqual(["two", "three"])
  expect(quotedLines(GAP_PATCH, "new", 4, 6, GAP_FILE)).toEqual(["four", "five", "SIX"])
})
