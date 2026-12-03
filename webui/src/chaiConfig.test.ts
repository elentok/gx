import { expect, it } from "vitest"

// An agent reads a failed assertion's values from the test log, so the config must not truncate them.
it("keeps every value in a failed assertion message", () => {
  const values = Array.from({ length: 12 }, (_, i) => `value-number-${i}`)
  let message = ""
  try {
    expect(values).toEqual([])
  } catch (err) {
    message = (err as Error).message
  }
  for (const value of values) {
    expect(message).toContain(value)
  }
  expect(message).not.toContain("…(")
})
