import { describe, expect, it } from "vitest"
import { checkError, checksErrors, checksToModel, modelToChange, modelToChecks } from "./checks"

const roundTrip = (value: Record<string, unknown>) => modelToChecks(checksToModel(value))

describe("checks model round trips", () => {
  it.each([
    ["off", { lint: false }],
    ["one command", { format: "gofmt -l {files}" }],
    ["changed + full", { typecheck: { changed: "tsc {files}", full: "tsc" } }],
    ["full only", { lint: { full: "golangci-lint run" } }],
    ["changed + full + always", { lint: { changed: "a", full: "b", always: ["x", "y"] } }],
    [
      "test limits",
      { test: { full: "go test", limits: { suite: "4m", hang: "1m", slow: "20s" } } },
    ],
    [
      "test per-tool slow",
      { test: { changed: "a", full: "b", limits: { slow: { go: "5s", vitest: "2s" } } } },
    ],
    ["every kind", { format: "f", lint: false, typecheck: { full: "t" }, test: "go test" }],
  ])("%s", (_name, value) => {
    expect(roundTrip(value)).toEqual(value)
  })

  it("an absent value or key is the default form", () => {
    const model = checksToModel(undefined)
    expect(model.forms.lint.mode).toBe("default")
    expect(modelToChecks(model)).toBeUndefined()
  })

  it("an all-default editor produces a remove change", () => {
    expect(modelToChange(checksToModel({}))).toEqual({ key: "checks", remove: true })
  })

  it("a set editor produces a set change", () => {
    expect(modelToChange(checksToModel({ lint: false }))).toEqual({
      key: "checks",
      value: { lint: false },
    })
  })
})

describe("keys the editor does not own", () => {
  const guards = { sizeguard: { max: 3 } }

  it("keeps setup, guards and unknown keys when another kind changes", () => {
    const model = checksToModel({ lint: "x", guards, setup: ["pnpm i"], other: 1 })
    model.forms.lint.command = "y"
    expect(modelToChecks(model)).toEqual({
      lint: "y",
      guards,
      setup: ["pnpm i"],
      other: 1,
    })
  })

  it.each([
    ["setup only", { setup: ["pnpm i"] }],
    ["guards only", { guards }],
  ])("%s round trips and is not a remove change", (_name, value) => {
    expect(roundTrip(value)).toEqual(value)
    expect(modelToChange(checksToModel(value))).toEqual({ key: "checks", value })
  })

  it("an empty value is still a remove change", () => {
    expect(modelToChange(checksToModel({}))).toEqual({ key: "checks", remove: true })
  })
})

describe("model shape", () => {
  it("keeps the kinds under forms and saves a mixed setup unchanged while showing its strings", () => {
    const setup = ["pnpm i", 1, null, "go mod download"]
    const model = checksToModel({ lint: "x", setup })
    expect(Object.keys(model.forms)).toEqual(["format", "lint", "typecheck", "test"])
    expect(model.setup).toEqual(["pnpm i", "go mod download"])
    expect(modelToChecks(model)).toEqual({ lint: "x", setup })
  })

  it.each([
    ["absent", {}],
    ["not an array", { setup: "pnpm i" }],
  ])("parses an %s setup as empty", (_name, value) => {
    expect(checksToModel(value).setup).toEqual([])
  })
})

describe("slow limit", () => {
  it("keeps the per-tool map form and drops emptied tools", () => {
    const model = checksToModel({
      test: { full: "x", limits: { slow: { go: "5s", vitest: "2s" } } },
    })
    expect(model.forms.test.slowIsMap).toBe(true)
    model.forms.test.slowMap.go = ""
    expect(modelToChecks(model)).toEqual({
      test: { full: "x", limits: { slow: { vitest: "2s" } } },
    })
  })

  it("keeps a single duration as a string", () => {
    const model = checksToModel({ test: { full: "x", limits: { slow: "9s" } } })
    expect(model.forms.test.slowIsMap).toBe(false)
    expect(modelToChecks(model)).toEqual({ test: { full: "x", limits: { slow: "9s" } } })
  })

  it("clearing a field removes that limit, and the limits object when none are left", () => {
    const model = checksToModel({ test: { full: "x", limits: { suite: "4m", slow: "9s" } } })
    model.forms.test.slow = ""
    expect(modelToChecks(model)).toEqual({ test: { full: "x", limits: { suite: "4m" } } })
    model.forms.test.suite = ""
    expect(modelToChecks(model)).toEqual({ test: { full: "x" } })
  })

  it("clearing every map entry removes slow", () => {
    const model = checksToModel({ test: { full: "x", limits: { slow: { go: "5s" } } } })
    model.forms.test.slowMap.go = ""
    expect(modelToChecks(model)).toEqual({ test: { full: "x" } })
  })

  it("a one-command test with limits saves as the object form", () => {
    const model = checksToModel({ test: "go test" })
    model.forms.test.suite = "4m"
    expect(modelToChecks(model)).toEqual({
      test: { changed: "go test", full: "go test", limits: { suite: "4m" } },
    })
  })

  it("limits apply to the test kind only", () => {
    const model = checksToModel({ lint: { full: "x" } })
    model.forms.lint.suite = "4m"
    expect(modelToChecks(model)).toEqual({ lint: { full: "x" } })
  })
})

describe("always", () => {
  it("is written only on the changed + full form", () => {
    const model = checksToModel({ lint: { changed: "a", full: "b", always: ["x"] } })
    model.forms.lint.mode = "one"
    model.forms.lint.command = "c"
    expect(modelToChecks(model)).toEqual({ lint: "c" })
    model.forms.lint.mode = "off"
    expect(modelToChecks(model)).toEqual({ lint: false })
  })
})

describe("validation", () => {
  it("flags changed without full", () => {
    const model = checksToModel({})
    model.forms.lint.mode = "pair"
    model.forms.lint.changed = "a"
    expect(checkError("lint", model.forms.lint)).toMatch(/full/)
    expect(checksErrors(model)).toHaveProperty("lint")
  })

  it("flags an empty command and an empty always entry", () => {
    const model = checksToModel({ lint: "x", format: { full: "f", always: [""] } })
    model.forms.lint.command = " "
    expect(checkError("lint", model.forms.lint)).toBeDefined()
    expect(checkError("format", model.forms.format)).toBeDefined()
  })

  it("flags limits on a default test kind", () => {
    const model = checksToModel({})
    model.forms.test.suite = "4m"
    expect(checkError("test", model.forms.test)).toBeDefined()
  })

  it("accepts every valid form", () => {
    const model = checksToModel({
      format: "f",
      lint: false,
      typecheck: { full: "t" },
      test: { changed: "a", full: "b" },
    })
    expect(checksErrors(model)).toEqual({})
  })
})
