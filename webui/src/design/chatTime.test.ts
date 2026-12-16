import { expect, test } from "vitest"
import { formatChatTime } from "./chatTime"

const at = (y: number, m: number, d: number, h = 0, min = 0, s = 0) =>
  new Date(y, m - 1, d, h, min, s).toISOString()
const now = new Date(2026, 11, 15, 18, 0, 0)

test.each([
  ["same day", at(2026, 12, 15, 17, 42, 8), "17:42", "Today"],
  ["later today than now", at(2026, 12, 15, 23, 30), "23:30", "Today"],
  ["yesterday", at(2026, 12, 14, 9, 5), "09:05", "Yesterday"],
  ["older day this year", at(2026, 12, 12, 8, 0), "08:00", "Sat 12 Dec"],
  ["older year", at(2025, 12, 14, 8, 0), "08:00", "Sun 14 Dec 2025"],
  ["future day", at(2026, 12, 17, 8, 0), "08:00", "Thu 17 Dec"],
  ["future year", at(2027, 12, 17, 8, 0), "08:00", "Fri 17 Dec 2027"],
  ["end of yesterday", at(2026, 12, 14, 23, 59), "23:59", "Yesterday"],
  ["start of today", at(2026, 12, 15, 0, 0), "00:00", "Today"],
])("%s", (_name, iso, clock, label) => {
  const t = formatChatTime(iso, now)
  expect(t?.clock).toBe(clock)
  expect(t?.dayLabel).toBe(label)
})

test("midnight flips the label", () => {
  const midnight = new Date(2026, 11, 16, 0, 0, 0)
  expect(formatChatTime(at(2026, 12, 15, 23, 59), midnight)?.dayLabel).toBe("Yesterday")
  expect(formatChatTime(at(2026, 12, 16, 0, 0), midnight)?.dayLabel).toBe("Today")
})

test("full time and day key", () => {
  const t = formatChatTime(at(2026, 12, 15, 17, 42, 8), now)
  expect(t?.full).toBe("Tue 15 Dec 2026, 17:42:08")
  expect(t?.dayKey).toBe("2026-12-15")
})

test.each([
  ["Go zero time", "0001-01-01T00:00:00Z"],
  ["unparsable", "not a date"],
  ["Unix epoch", "1970-01-01T00:00:00Z"],
])("%s gives undefined", (_name, iso) => {
  expect(formatChatTime(iso, now)).toBeUndefined()
})
