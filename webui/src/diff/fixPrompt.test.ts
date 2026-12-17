import { expect, test } from "vitest"
import type { DiffComment } from "../generated/diffwire"
import { buildFixPrompt, FIX_PROMPT_OPENING } from "./fixPrompt"

function c(over: Partial<DiffComment> = {}): DiffComment {
  return {
    id: "1",
    target: "epic:gx:e",
    path: "a.go",
    side: "new",
    startLine: 3,
    endLine: 4,
    quoted: ["x := 1", "y := 2"],
    text: "Rename these.",
    createdAt: "",
    ...over,
  }
}

const SHA = "0123456789abcdef"

test("empty list gives no text", () => {
  expect(buildFixPrompt([], ["a.go"], "gx:e")).toBe("")
})

test("a Comment with no narrowing: opening, target, block, no origin line", () => {
  expect(buildFixPrompt([c()], ["a.go"], "gx:e")).toBe(
    `${FIX_PROMPT_OPENING}\n\nTarget: gx:e\n\n## 1. a.go, new side, lines 3-4\n\`\`\`\nx := 1\ny := 2\n\`\`\`\nRename these.`,
  )
})

test("the opening is exact", () => {
  expect(FIX_PROMPT_OPENING).toBe(
    "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason.",
  )
})

test("the Target line holds whatever label it is given", () => {
  for (const t of ["gx:e", "main...feature", "feature-branch"]) {
    expect(buildFixPrompt([c()], ["a.go"], t)).toContain(`\n\nTarget: ${t}\n\n`)
  }
})

test("the fence is longer than any backtick run in the quoted lines", () => {
  const out = buildFixPrompt([c({ quoted: ["a ```` b", "`"] })], ["a.go"], "t")
  expect(out).toContain("`````\na ```` b\n`\n`````\n")
})

test("a commit Comment with a ticket has one origin line", () => {
  const out = buildFixPrompt([c({ commit: SHA, ticket: "gx:e/03" })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on commit 0123456 (ticket gx:e/03)\n```")
  expect(out).not.toContain("Written on ticket")
})

test("a commit Comment with no ticket", () => {
  const out = buildFixPrompt([c({ commit: SHA })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on commit 0123456\n```")
})

test("uncommitted edits", () => {
  const out = buildFixPrompt([c({ commit: "uncommitted" })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on uncommitted edits\n```")
})

test("a ticket Comment with no commit", () => {
  const out = buildFixPrompt([c({ ticket: "gx:e/03" })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on ticket gx:e/03\n```")
})

test("a ticket address from the key it sits under", () => {
  const out = buildFixPrompt([c({ target: "demo\x00ticket:gx:e/07" })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on ticket gx:e/07\n```")
})

test("a ticket Comment on uncommitted edits: ticket line, then uncommitted line", () => {
  const out = buildFixPrompt([c({ ticket: "gx:e/03", commit: "uncommitted" })], ["a.go"], "t")
  expect(out).toContain("lines 3-4\nWritten on ticket gx:e/03\nWritten on uncommitted edits\n```")
})

test("order: file order, then start line, across narrowings and done tickets", () => {
  const out = buildFixPrompt(
    [
      c({ id: "1", path: "b.go", startLine: 1, text: "t1" }),
      c({ id: "2", path: "a.go", startLine: 9, endLine: 9, text: "t2", commit: SHA }),
      c({
        id: "3",
        path: "a.go",
        startLine: 2,
        endLine: 2,
        text: "t3",
        target: "demo\x00ticket:gx:e/01",
      }),
    ],
    ["a.go", "b.go"],
    "t",
  )
  const heads = out.split("\n").filter((l) => l.startsWith("## "))
  expect(heads).toEqual([
    "## 1. a.go, new side, lines 2-2",
    "## 2. a.go, new side, lines 9-9",
    "## 3. b.go, new side, lines 1-4",
  ])
})
