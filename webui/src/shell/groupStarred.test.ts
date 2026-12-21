import { describe, expect, it } from "vitest"
import type { ListRowData, ListSection } from "../nav/JumpMenu"
import type { Workspace } from "../generated/server"
import { groupStarred } from "./groupStarred"

const row = (key: string) => ({ key, title: key }) as unknown as ListRowData
const section = (key: string, keys: string[], extra: object = {}): ListSection =>
  ({ key, title: key, rows: keys.map(row), ...extra }) as unknown as ListSection
const ws = (...names: string[]) => names.map((name) => ({ name })) as unknown as Workspace[]
const keys = (s: ListSection | undefined) => s?.rows.map((r) => r.key)

describe("groupStarred", () => {
  it("returns the input sections when nothing is starred", () => {
    const sections = [section("a", ["a1"])]
    expect(groupStarred(sections, new Map(), "w", ws("w"))).toBe(sections)
  })

  it("moves starred rows into a first Starred section and keeps other fields", () => {
    const out = groupStarred(
      [section("a", ["a1", "a2"], { hiddenUntilSearch: true })],
      new Map([["a1", "w"]]),
      "w",
      ws("w"),
    )
    expect(out.map((s) => s.key)).toEqual(["starred", "a"])
    expect(out[0]?.title).toBe("Starred")
    expect(keys(out[0])).toEqual(["a1"])
    expect(keys(out[1])).toEqual(["a2"])
    expect(out[1]?.hiddenUntilSearch).toBe(true)
  })

  it("orders by active workspace, then workspaces order, unknown last", () => {
    const out = groupStarred(
      [section("a", ["x", "y", "z", "u"])],
      new Map([
        ["x", "w1"],
        ["y", "w2"],
        ["z", "active"],
        ["u", "nope"],
      ]),
      "active",
      ws("w1", "w2", "active"),
    )
    expect(keys(out[0])).toEqual(["z", "x", "y", "u"])
  })

  it("keeps section then row order on ties", () => {
    const out = groupStarred(
      [section("a", ["a1", "a2"]), section("b", ["b1"])],
      new Map([
        ["b1", "w"],
        ["a2", "w"],
        ["a1", "w"],
      ]),
      "w",
      ws("w"),
    )
    expect(keys(out[0])).toEqual(["a1", "a2", "b1"])
  })

  it("adds nothing for a stale starredIn key", () => {
    const out = groupStarred([section("a", ["a1"])], new Map([["gone", "w"]]), "w", ws("w"))
    expect(keys(out[0])).toEqual([])
    expect(keys(out[1])).toEqual(["a1"])
  })

  it("keeps a fully starred section with no rows", () => {
    const out = groupStarred([section("a", ["a1"])], new Map([["a1", "w"]]), "w", ws("w"))
    expect(out.map((s) => s.key)).toEqual(["starred", "a"])
    expect(keys(out[1])).toEqual([])
  })
})
