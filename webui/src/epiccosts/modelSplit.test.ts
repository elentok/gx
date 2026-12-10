import { expect, test } from "vitest"
import { modelShares } from "./modelSplit"

test("the cost no model covers is other", () => {
  const shares = modelShares([{ model: "claude-opus-4-8", cost: 8 }], 10)
  expect(shares.map((s) => `${s.label} ${s.percent}`)).toEqual(["opus-4-8 80", "other 20"])
})

test("a models sum above the saved cost is 100%, with no other", () => {
  const shares = modelShares(
    [
      { model: "claude-opus-4-8", cost: 6 },
      { model: "gpt-5.1-codex", cost: 6 },
    ],
    10,
  )
  expect(shares.map((s) => `${s.label} ${s.percent}`)).toEqual(["opus-4-8 50", "gpt-5.1-codex 50"])
})

test("no models is no split", () => {
  expect(modelShares(undefined, 3)).toEqual([])
})
