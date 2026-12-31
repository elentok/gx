// @vitest-environment node
import { describe, expect, it } from "vitest"
import { type ModelLabel, modelName, modelShortName, modelStatsName } from "./modelName"

describe("modelName", () => {
  const rows: [string, string | undefined, string][] = [
    ["claude-sonnet-5-5", "claude", "Claude Sonnet 5.5"],
    ["us.anthropic.claude-opus-5-5", undefined, "Claude Opus 5.5"],
    ["us.anthropic.claude-sonnet-5-5", "claude", "Claude Sonnet 5.5"],
    ["anthropic.claude-opus-4-1-20250805-v1:0", undefined, "Claude Opus 4.1"],
    ["claude-sonnet-5-5", undefined, "Claude Sonnet 5.5"],
    ["claude-opus-4-1-20250805", "claude", "Claude Opus 4.1"],
    ["claude-opus-5[1m]", undefined, "Claude Opus 5 (1M)"],
    ["sonnet[1m]", undefined, "Claude Sonnet (1M)"],
    ["claude-opus-5[other]", undefined, "Claude Opus 5"],
    ["sonnet", undefined, "Claude Sonnet"],
    ["opus", "claude", "Claude Opus"],
    ["haiku", undefined, "Claude Haiku"],
    ["fable", undefined, "Claude Fable"],
    ["claude-3-5-sonnet-20241022", undefined, "claude-3-5-sonnet-20241022"],
    ["claude-3-5-sonnet-20241022", "claude", "Claude claude-3-5-sonnet-20241022"],
    ["gpt-6.1-sol", undefined, "Codex GPT-6.1-Sol"],
    ["gpt-6.1-sol", "codex", "Codex GPT-6.1-Sol"],
    ["", "claude", "Claude CLI default"],
    ["", "codex", "Codex CLI default"],
    ["my-model", "codex", "Codex my-model"],
    ["no model", undefined, "no model"],
  ]

  it.each(rows)("%j with harness %j reads %j", (id, harness, want) => {
    expect(modelName(id, harness)).toBe(want)
  })

  const shortRows: [string, string | undefined, string][] = [
    ["claude-sonnet-5-5", "claude", "Sonnet 5.5"],
    ["us.anthropic.claude-opus-5-5", undefined, "Opus 5.5"],
    ["claude-opus-5[1m]", undefined, "Opus 5 (1M)"],
    ["opus", "claude", "Opus"],
    ["fable", "claude", "Fable"],
    ["gpt-5.5-codex", "codex", "GPT-5.5-Codex"],
    ["claude-3-5-sonnet-20241022", "claude", "claude-3-5-sonnet-20241022"],
    ["my-model", "codex", "my-model"],
    ["", "claude", "Claude CLI default"],
  ]

  it.each(shortRows)("short %j with harness %j reads %j", (id, harness, want) => {
    expect(modelShortName(id, harness)).toBe(want)
  })

  it.each([
    ["claude-opus-5-6", "claude", "Opus 5.6"],
    ["claude-haiku-4-5-20251001", "claude", "Haiku 4.5"],
    ["claude-sonnet-5", "claude", "Sonnet 5"],
    ["gpt-6.2-sol", "codex", "GPT 6.2 Sol"],
    ["gpt-5.3-codex", "codex", "GPT 5.3 Codex"],
    ["codex-auto-review", "codex", "Codex auto review"],
    ["", "claude", "Unknown"],
    ["claude-unheard-of-9", "claude", "claude-unheard-of-9"],
    ["my-model", "codex", "my-model"],
  ])("on Stats %j of %s reads %j", (id, harness, want) => {
    expect(modelStatsName(id, harness)).toBe(want)
  })

  it("rejects a raw string where a ModelLabel is expected", () => {
    const show = (_label: ModelLabel) => undefined
    // @ts-expect-error a raw string is not a ModelLabel
    show("Claude Sonnet 5.5")
    show(modelName("sonnet"))
  })
})
