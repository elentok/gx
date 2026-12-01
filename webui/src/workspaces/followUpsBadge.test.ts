// @vitest-environment node
import { expect, test } from "vitest"
import type { FollowUpCount } from "../generated/server"
import { badgeLine, badgeText, badgeTotal, inWorkspace } from "./followUpsBadge"

const count = (over: Partial<FollowUpCount> = {}): FollowUpCount => ({
  project: "gx",
  open: 3,
  bugs: 2,
  ideas: 1,
  other: 0,
  triage: "none",
  left: 0,
  ...over,
})

test("the badge sums the open follow-ups over every project", () => {
  expect(badgeTotal([count({ open: 12 }), count({ project: "webapp", open: 4 })])).toBe(16)
  expect(badgeTotal([])).toBe(0)
})

test("a line shows the split and the count, and targets the Epics card", () => {
  const line = badgeLine(count({ open: 15, bugs: 12, ideas: 3 }))
  expect(line).toMatchObject({
    text: "12 bugs · 3 ideas",
    count: 15,
    path: "/epics",
    state: { focus: "follow-ups:gx" },
  })
  expect(badgeLine(count()).text).toBe("2 bugs · 1 idea")
  expect(badgeLine(count({ open: 5, bugs: 2, ideas: 1, other: 2 })).text).toBe(
    "2 bugs · 1 idea · 2 other",
  )
})

test("a line stays the plain count whatever the Triage field says", () => {
  for (const triage of ["running", "waiting", "stopped"] as const) {
    expect(badgeLine(count({ triage, left: 12 }))).toMatchObject({
      text: "2 bugs · 1 idea",
      count: 3,
      path: "/epics",
      state: { focus: "follow-ups:gx" },
    })
  }
})

test("the badge shows no number at zero, the number to 99 and 99+ above", () => {
  expect(badgeText(0)).toBe("")
  expect(badgeText(99)).toBe("99")
  expect(badgeText(100)).toBe("99+")
})

test("a workspace covers only the projects listing it; no workspace covers all", () => {
  const counts = [
    count({ project: "a", workspaces: ["Default"] }),
    count({ project: "b", workspaces: ["Side"] }),
    count({ project: "c", workspaces: ["Default", "Side"] }),
    count({ project: "d" }),
  ]
  const projects = (w?: string) => inWorkspace(counts, w).map((c) => c.project)
  expect(projects("Side")).toEqual(["b", "c"])
  expect(projects("Default")).toEqual(["a", "c"])
  expect(projects()).toEqual(["a", "b", "c", "d"])
  expect(badgeTotal(inWorkspace(counts, "Side"))).toBe(6)
})
