import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { describe, expect, it } from "vitest"

const srcDir = join(__dirname, "..")
// The switcher CSS must stay byte-equal to the gx-prototype snippet, which has fixed radii.
const allowed = new Set(["dev/PrototypeSwitcher.css.ts"])
// theme.ts defines the radius values, so only its token definitions may hold pixels.
const tokenDefinitions = /^\s*(tiny|control|box): \{ value: "\d+px" \},$/gm

const names = ["tiny", "control", "box"]
const allowedValues = new Set([
  ...names,
  ...names.map((n) => `{radii.${n}}`),
  "calc(var(--chakra-radii-box) - 1px)",
  "full",
  "0",
])

// A radius prop or CSS property, then its value: a string, a JSX expression or the rest of the line.
const radiusValue =
  /(?:\b(?:border\w*Radius|rounded\w*|radius)|border-(?:[a-z]+-){0,2}radius)\s*[:=]\s*("[^"\n]*"|'[^'\n]*'|`[^`\n]*`|\{(?:[^{}]|\{[^{}]*\})*\}|[^,;\n}]*)/g
const literal = /"([^"]*)"|'([^']*)'|`([^`]*)`|(?<![\w.-])(\d+(?:\.\d+)?(?:px|rem|em|%)?)(?![\w-])/g

function violations(source: string): string[] {
  const found: string[] = []
  for (const [, value] of source.replace(tokenDefinitions, "").matchAll(radiusValue)) {
    // A string compared against in a condition is not a radius.
    const values = value.replace(/[!=]==?\s*("[^"]*"|'[^']*'|\d+)/g, "")
    for (const m of values.matchAll(literal)) {
      const text = m[1] ?? m[2] ?? m[3] ?? m[4]
      if (!allowedValues.has(text)) found.push(text)
    }
  }
  return found
}

function componentSources(): string[] {
  return readdirSync(srcDir, { recursive: true, encoding: "utf8" })
    .map((p) => p.split("\\").join("/"))
    .filter((p) => /\.tsx?$/.test(p) && !/\.test\.tsx?$/.test(p) && !allowed.has(p))
}

describe("radius guard", () => {
  it("finds no hand-written radius values in component sources", () => {
    const offenders = componentSources().flatMap((p) =>
      violations(readFileSync(join(srcDir, p), "utf8")).map((v) => `${p}: radius ${v}`),
    )
    expect(offenders).toEqual([])
  })

  it("scans the theme", () => {
    expect(componentSources()).toContain("ui/theme.ts")
  })

  it.each([
    ['<Box borderRadius="8px" />', ["8px"]],
    ['<Box borderRadius="md" />', ["md"]],
    ['<Box rounded="xl" />', ["xl"]],
    ['<Box borderTopRadius="lg" />', ["lg"]],
    ['const look = { borderRadius: "6px" }', ["6px"]],
    ["const look = { borderRadius: 6 }", ["6"]],
    ["<img style={{ borderRadius: 6 }} />", ["6"]],
    ['<Box borderRadius={wrap ? "14px" : "full"} />', ["14px"]],
    ['<Box borderRadius={{ base: "box", md: "10px" }} />', ["10px"]],
    ['function Box({ radius = "12px" }) {}', ["12px"]],
    [
      'const l = { borderRadius: "calc(var(--chakra-radii-md) - 1px)" }',
      ["calc(var(--chakra-radii-md) - 1px)"],
    ],
    ["const css = `border-top-left-radius: 4px;`", ["4px"]],
  ])("fails on %s", (source, expected) => {
    expect(violations(source)).toEqual(expected)
  })

  it.each([
    '<Box borderRadius="box" rounded="control" borderBottomRadius="0" />',
    '<Box borderRadius={thin ? "tiny" : "full"} />',
    '<Box borderRadius={mode === "wide" ? "box" : undefined} />',
    'const look = { borderRadius: "{radii.control}" }',
    "<Box borderRadius={radius} />",
    "type Props = { radius?: string }",
  ])("accepts %s", (source) => {
    expect(violations(source)).toEqual([])
  })
})
