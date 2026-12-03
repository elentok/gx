import { expect, test } from "vitest"
import { exactCount, exactMoney, shortCount, shortMoney } from "./format"

test.each([
  [0, "0", "0"],
  [4.333, "4.3", "4.333"],
  [999, "999", "999"],
  [1000, "1K", "1,000"],
  [137453, "137.5K", "137,453"],
  [1500000, "1.5M", "1,500,000"],
])("count %d is %s short and %s exact", (n, short, exact) => {
  expect(shortCount(n)).toBe(short)
  expect(exactCount(n)).toBe(exact)
})

test.each([
  [4.3, "$4.30", "$4.30"],
  [812.45, "$812.45", "$812.45"],
  [999.999, "$1K", "$1,000.00"],
  [1000, "$1K", "$1,000.00"],
  [1234.56, "$1.2K", "$1,234.56"],
])("money %d has its short and exact form", (n, short, exact) => {
  expect(shortMoney(n)).toBe(short)
  expect(exactMoney(n)).toBe(exact)
})
