import { expect, test } from "vitest"
import { DetailPage } from "./DetailPage"
import { formatTitle, type PageTitle } from "./title"

test.each<[PageTitle, string]>([
  [{ kind: "Epics" }, "Epics · gx"],
  [{ kind: "Stats" }, "Stats · gx"],
  [{ kind: "Agents" }, "Agents · gx"],
  [{ kind: "Epic", name: "my-epic" }, "my-epic · Epic · gx"],
  [{ kind: "Design", name: "my-epic" }, "my-epic · Design · gx"],
  [{ kind: "Diff", name: "gx:my-epic" }, "gx:my-epic · Diff · gx"],
  [{ kind: "Diff" }, "Diff · gx"],
  [{ kind: "Triage", name: "gx" }, "gx · Triage · gx"],
  [{ kind: "Ticket", name: "demo:mixed-epic/02" }, "demo:mixed-epic/02 · Ticket · gx"],
  [{ kind: "Ticket", name: "" }, "Ticket · gx"],
  [{ kind: "Epic", name: "" }, "Epic · gx"],
  [{ kind: "Design", name: "" }, "Design · gx"],
])("%j formats as %s", (title, expected) => {
  expect(formatTitle(title)).toBe(expected)
})

test.each<[number, string]>([
  [0, "Epics · gx"],
  [2, "(2) Epics · gx"],
])("%i actionable sessions format as %s", (count, expected) => {
  expect(formatTitle({ kind: "Epics" }, count)).toBe(expected)
})

test("the separator is a space, U+00B7 and a space", () => {
  expect(formatTitle({ kind: "Epic", name: "a" })).toBe("a · Epic · gx")
})

test("a name holding the separator or a colon passes through unchanged", () => {
  expect(formatTitle({ kind: "Ticket", name: "a · b: c" })).toBe("a · b: c · Ticket · gx")
})

test.each(["Epic", "Design", "Ticket"] as const)("the name leads every %s title", (kind) => {
  expect(formatTitle({ kind, name: "the-name" }).startsWith("the-name · ")).toBe(true)
})

// tsc alone enforces this; the runtime assertion only keeps the value used.
test("a kind that needs a name requires one", () => {
  // @ts-expect-error name is required
  const missing: PageTitle = { kind: "Epic" }
  expect(missing).toBeTruthy()
})

// Never rendered: tsc alone enforces that the page frame's title prop stays required.
test("the page frame's title prop stays required", () => {
  // @ts-expect-error title is required
  const missing = <DetailPage>x</DetailPage>
  expect(missing).toBeTruthy()
})
