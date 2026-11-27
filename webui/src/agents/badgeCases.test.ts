import { readFileSync } from "node:fs"
import { resolve } from "node:path"
import { describe, expect, it } from "vitest"
import type { SessionInfo } from "../generated/server"
import { actionableCount } from "./rules"

// The same table server/push_wire_test.go runs through badgeCount.
const cases: { name: string; sessions: SessionInfo[]; actionable: number }[] = JSON.parse(
  readFileSync(resolve(process.cwd(), "../server/wire/testdata/badge_cases.json"), "utf8"),
)

describe("actionableCount", () => {
  it.each(cases)("matches the server's badgeCount: $name", (c) => {
    expect(actionableCount(c.sessions)).toBe(c.actionable)
  })
})
