import { expect, test } from "vitest"
import {
  dailyFullCheckRequest,
  harnessOptions,
  tierOptions,
  isDirty,
  newForm,
  parseLateLimit,
  refusalField,
  SHORTCUTS,
  toCreateRequest,
  toEditRequest,
  toggleDay,
  validate,
} from "./form"

test("the Daily full check request runs every day at 02:00 with a 2 hour late limit", () => {
  expect(dailyFullCheckRequest("demo")).toEqual({
    name: "Daily full check",
    action: "daily-full-check",
    prompt: "",
    days: ["sun", "mon", "tue", "wed", "thu", "fri", "sat"],
    times: ["02:00"],
    project: "demo",
    harness: "",
    tier: "",
    late_limit_hours: 2,
  })
})

const filled = () => ({ ...newForm(), name: "Morning", prompt: "Summarise" })

test("the three shortcuts set the days", () => {
  const by = Object.fromEntries(SHORTCUTS.map((s) => [s.label, s.days]))
  expect(by.Weekdays).toEqual(["mon", "tue", "wed", "thu", "fri"])
  expect(by["Every day"]).toHaveLength(7)
  expect(by.Weekends).toEqual(["sat", "sun"])
})

test("a new Schedule starts on weekdays at 07:00 in scratch with 2 hours", () => {
  const f = newForm()
  expect(f.days).toEqual(["mon", "tue", "wed", "thu", "fri"])
  expect(f.times).toEqual(["07:00"])
  expect(f.project).toBe("scratch")
  expect(f.lateLimit).toBe("2")
})

test("the tier options are the Default then every tier", () => {
  expect(tierOptions.map((o) => o.value)).toEqual(["", "light", "worker", "strongest"])
})

test("the first harness option is the Default and means unset", () => {
  expect(harnessOptions("claude")[0]).toEqual({ value: "", label: "Default (claude)" })
  expect(harnessOptions("").map((o) => o.value)).toEqual(["", "claude", "codex"])
})

test("the late limit takes a decimal and refuses 0, negatives and text", () => {
  expect(parseLateLimit("1.5")).toBe(1.5)
  expect(parseLateLimit("0.25")).toBe(0.25)
  expect(parseLateLimit("0")).toBeUndefined()
  expect(parseLateLimit("-1")).toBeUndefined()
  expect(parseLateLimit("")).toBeUndefined()
  expect(parseLateLimit("abc")).toBeUndefined()
})

test("each missing field gives its own error", () => {
  expect(validate(filled())).toEqual({})
  expect(validate({ ...filled(), name: " " }).name).toBeTruthy()
  expect(validate({ ...filled(), prompt: "" }).prompt).toBeTruthy()
  expect(validate({ ...filled(), days: [] }).days).toBeTruthy()
  expect(validate({ ...filled(), times: [] }).times).toBeTruthy()
  expect(validate({ ...filled(), times: ["25:00"] }).times).toBeTruthy()
  expect(validate({ ...filled(), lateLimit: "0" }).lateLimit).toBeTruthy()
})

test("validation and requests depend on the action", () => {
  const shell = { ...filled(), action: "shell" as const, prompt: "" }
  expect(validate(shell).prompt).toBe("Enter a command.")
  expect(validate({ ...shell, prompt: "make test" })).toEqual({})
  for (const action of ["cleanup", "daily-full-check"] as const) {
    const f = { ...filled(), action, prompt: "left over" }
    expect(validate({ ...f, prompt: "" })).toEqual({})
    expect(toCreateRequest(f)).toMatchObject({ action, prompt: "" })
    expect(toEditRequest("gx", "x", f).prompt).toBe("")
  }
  expect(toCreateRequest({ ...shell, prompt: "make test" })).toMatchObject({
    action: "shell",
    prompt: "make test",
  })
})

test("dirty compares every field", () => {
  const a = filled()
  expect(isDirty(a, { ...a })).toBe(false)
  expect(isDirty(a, { ...a, name: "x" })).toBe(true)
  expect(isDirty(a, { ...a, times: ["07:00", "08:00"] })).toBe(true)
  expect(isDirty(a, { ...a, harness: "codex" })).toBe(true)
  expect(isDirty(a, { ...a, tier: "strongest" })).toBe(true)
  expect(isDirty(a, { ...a, lateLimit: "3" })).toBe(true)
})

test("toggleDay adds and removes", () => {
  expect(toggleDay(["mon"], "tue")).toEqual(["mon", "tue"])
  expect(toggleDay(["mon", "tue"], "mon")).toEqual(["tue"])
})

test("the requests put days in week order and collapse duplicate times", () => {
  const f = {
    ...filled(),
    days: ["fri", "mon"],
    times: ["21:00", "07:00", "21:00"],
    lateLimit: "1.5",
  }
  expect(toCreateRequest(f)).toEqual({
    name: "Morning",
    action: "agent-prompt",
    prompt: "Summarise",
    days: ["mon", "fri"],
    times: ["07:00", "21:00"],
    project: "scratch",
    harness: "",
    tier: "",
    late_limit_hours: 1.5,
  })
  const edit = toEditRequest("gx", "morning", f)
  expect(edit).toMatchObject({ project: "gx", slug: "morning", days: ["mon", "fri"] })
  expect(edit).not.toHaveProperty("new_project")
})

test("a refusal maps to its field", () => {
  expect(refusalField("empty-name")).toBe("name")
  expect(refusalField("invalid-late-limit")).toBe("lateLimit")
  expect(refusalField("slug-exists")).toBeUndefined()
})
