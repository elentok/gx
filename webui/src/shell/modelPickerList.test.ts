// @vitest-environment node
import { describe, expect, it } from "vitest"
import type { SessionModelRow, SessionModelsResponse } from "../generated/server"
import { buildPickerList, filterPickerList, resolveTierModel } from "./modelPickerList"

const row = (id: string, over: Partial<SessionModelRow> = {}): SessionModelRow => ({
  id,
  efforts: ["low", "medium", "high"],
  ...over,
})
const list = (...models: SessionModelRow[]): SessionModelsResponse => ({
  models,
  aliases: [],
  refreshing: false,
  default_model: "",
  default_effort: "",
})

const v = (major: number, minor: number) => ({ major, minor })
const MODELS = list(
  row("claude-opus-4-7", { family: "opus", version: v(4, 7), latest: "claude-opus-5-5" }),
  row("claude-opus-5-5", { family: "opus", version: v(5, 5) }),
  row("claude-sonnet-5-5", { family: "sonnet", version: v(5, 5) }),
  row("claude-haiku-4-5", { family: "haiku", version: v(4, 5) }),
  row("mystery"),
)
const ids = (rows: { id: string }[]) => rows.map((r) => r.id)
const claude = (model?: string) => ({ harness: "claude", model })

describe("buildPickerList", () => {
  it("keeps only each family's newest model in the short list, a family-less one behind More", () => {
    const l = buildPickerList(MODELS, claude())
    expect(ids(l.short)).toEqual(["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-4-5"])
    expect(ids(l.hidden)).toEqual(["claude-opus-4-7", "mystery"])
  })

  it("orders families by newest version with ties alphabetical, newest model first inside", () => {
    expect(ids(buildPickerList(MODELS, claude()).rows)).toEqual([
      "claude-opus-5-5",
      "claude-opus-4-7",
      "claude-sonnet-5-5",
      "claude-haiku-4-5",
      "mystery",
    ])
  })

  it("keeps the current model in the short list even when it is older", () => {
    const l = buildPickerList(MODELS, claude("claude-opus-4-7"))
    expect(ids(l.short)).toContain("claude-opus-4-7")
    expect(ids(l.hidden)).toEqual(["mystery"])
  })

  it("counts the hidden rows, and 0 when none are hidden", () => {
    expect(buildPickerList(MODELS, claude()).hidden).toHaveLength(2)
    const l = buildPickerList(list(MODELS.models[1], MODELS.models[2]), claude())
    expect(l.hidden).toHaveLength(0)
  })

  it("flags an older model that has a newer one as outdated", () => {
    const l = buildPickerList(MODELS, claude())
    expect(l.rows.filter((r) => r.outdated).map((r) => r.id)).toEqual(["claude-opus-4-7"])
  })

  it("gives a current model missing from the list its own checked row", () => {
    const l = buildPickerList(MODELS, claude("my-alias"))
    const own = l.rows.find((r) => r.id === "my-alias")
    expect(own?.current).toBe(true)
    expect(ids(l.short)).toContain("my-alias")
  })

  it.each([undefined, list()])("shows only the current model for the list %j", (models) => {
    const l = buildPickerList(models, claude("my-alias"))
    expect(ids(l.rows)).toEqual(["my-alias"])
    expect(l.hidden).toEqual([])
  })
})

describe("resolveTierModel", () => {
  const l = buildPickerList(MODELS, claude())

  it("resolves a family alias to the family's newest row", () => {
    expect(resolveTierModel(l, "opus", "claude")).toBe("claude-opus-5-5")
  })

  it.each([
    ["a listed id", "claude-opus-4-7", "claude"],
    ["an unknown model", "my-alias", "claude"],
    ["a Codex model", "opus", "codex"],
    ["no model", "", "claude"],
  ])("keeps %s unchanged", (_name, model, harness) => {
    expect(resolveTierModel(l, model, harness)).toBe(model)
  })
})

describe("filterPickerList", () => {
  const full = buildPickerList(MODELS, claude())

  it("finds Opus 5.5 for o55, case-insensitively", () => {
    expect(ids(filterPickerList(full, "o55").rows)[0]).toBe("claude-opus-5-5")
    expect(ids(filterPickerList(full, "O55").rows)[0]).toBe("claude-opus-5-5")
  })

  it("searches hidden models and returns one flat list with nothing hidden", () => {
    const r = filterPickerList(full, "myst")
    expect(ids(r.rows)).toEqual(["mystery"])
    expect(r.short).toEqual(r.rows)
    expect(r.hidden).toEqual([])
  })

  it("ranks the best fuzzyScore first and keeps list order on ties", () => {
    // "s5" spans "s 5" in "Opus 5.5", tighter than the "S...5" of "Sonnet 5.5".
    expect(ids(filterPickerList(full, "s5").rows).slice(0, 2)).toEqual([
      "claude-opus-5-5",
      "claude-sonnet-5-5",
    ])
    // Equal scores keep list order.
    expect(ids(filterPickerList(full, "5.5").rows)).toEqual([
      "claude-opus-5-5",
      "claude-sonnet-5-5",
    ])
  })

  it("gives an empty list when nothing matches", () => {
    expect(filterPickerList(full, "zzz").rows).toEqual([])
  })

  it.each(["", "   "])("returns the list untouched for the blank query %j", (q) => {
    expect(filterPickerList(full, q)).toBe(full)
  })
})
