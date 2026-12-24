// @vitest-environment node
/// <reference types="vite/client" />
import { expect, it } from "vitest"
import { featureParts, sharedParts } from "./catalog"
import { galleryEntries } from "./registry"

type Module = Record<string, unknown>

const sharedModules = import.meta.glob<Module>(
  [
    "../{ui,page}/**/*.{ts,tsx}",
    "!**/*.test.{ts,tsx}",
    // Test helpers.
    "!../ui/render.tsx",
    "!../ui/expandable-text/testing.ts",
  ],
  { eager: true },
)
const allModules = import.meta.glob<Module>(["../**/*.tsx", "!**/*.test.tsx"])

// A component is a PascalCase function, or a memo or forwardRef object. Contexts are objects too.
const isComponent = (value: unknown) => {
  if (typeof value === "function") return true
  const kind = String((value as { $$typeof?: symbol } | null)?.$$typeof)
  return kind === "Symbol(react.memo)" || kind === "Symbol(react.forward_ref)"
}

const partsOf = (file: string, module: Module) =>
  Object.entries(module).flatMap(([exported, value]) => {
    const name = exported === "default" ? (value as { name: string }).name : exported
    return /^[A-Z].*[a-z]/.test(name) && !name.endsWith("Provider") && isComponent(value)
      ? [`${file}#${name}`]
      : []
  })

const rows = [...sharedParts, ...featureParts]
const keys = rows.map((r) => `${r.file}#${r.name}`)
const repeated = (list: string[]) => list.filter((v, i) => list.indexOf(v) !== i)

it("has a row for every shared part", () => {
  const parts = Object.entries(sharedModules).flatMap(([path, module]) =>
    partsOf(path.replace("../", ""), module),
  )
  expect(parts.length).toBeGreaterThan(0)
  expect(
    parts.filter((p) => !keys.includes(p)),
    "add a row for each to sharedParts in src/gallery/catalog.ts",
  ).toEqual([])
})

it("has no row for a part that does not exist", async () => {
  const gone: string[] = []
  for (const { file, name } of rows) {
    const load = allModules[`../${file}`]
    if (!load || !partsOf(file, await load()).includes(`${file}#${name}`)) {
      gone.push(`${file}#${name}`)
    }
  }
  expect(gone, "fix or remove these rows in src/gallery/catalog.ts").toEqual([])
})

it("has one row per part, and only shared folders in sharedParts", () => {
  expect(repeated(keys)).toEqual([])
  expect(sharedParts.filter((r) => !/^(ui|page)\//.test(r.file))).toEqual([])
  expect(featureParts.filter((r) => /^(ui|page)\//.test(r.file))).toEqual([])
})

it("attaches every gallery entry to exactly one row", () => {
  const entries = [...new Set(galleryEntries.map((e) => e.name))]
  const attached = rows.flatMap((r) => r.gallery ?? [])
  expect(
    entries.filter((name) => !attached.includes(name)),
    "name each entry in the gallery list of a row in src/gallery/catalog.ts",
  ).toEqual([])
  expect(repeated(attached)).toEqual([])
  expect(attached.filter((name) => !entries.includes(name))).toEqual([])
})
