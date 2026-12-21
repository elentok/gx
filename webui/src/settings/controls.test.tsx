import { describe, expect, it } from "vitest"
import type { SettingsEntry } from "../generated/server"
import { EnvEditor } from "./EnvEditor"
import { ProjectEnvEditor } from "./ProjectEnvEditor"
import { descriptorFor, isCardGroup } from "./controls"

const entry = (type: string): SettingsEntry => ({
  key: "a.b",
  path: ["a", "b"],
  type,
  section: "S",
  category: "C",
  group: "G",
  description: "d",
  set: false,
})

describe("descriptorFor", () => {
  it("gives env-list its own error line, default text and project control", () => {
    const d = descriptorFor("env-list")
    expect(d?.ownsError).toBe(true)
    expect(d?.defaultText).toBe("none")
    expect(d?.inherited).toBe(false)
    expect(d?.control).toBe(EnvEditor)
    expect(d?.projectControl).toBe(ProjectEnvEditor)
    expect(d?.projectDescription?.("gx")).toContain("`gx`")
    expect(d?.projectTexts(entry("env-list"), "gx").back).toBe("Remove project variables")
  })

  it("gives string the plain control and no env-only text", () => {
    const d = descriptorFor("string")
    expect(d?.ownsError).toBeFalsy()
    expect(d?.defaultText).toBeUndefined()
    expect(d?.projectControl).toBeUndefined()
    expect(d?.projectDescription).toBeUndefined()
    expect(d?.bulletParts).toBeUndefined()
    expect(d?.inherited).toBe(true)
  })

  it("has no descriptor for a type shown read-only", () => {
    expect(descriptorFor("object")).toBeUndefined()
  })

  it("draws the card only for a group holding an env-list", () => {
    expect(isCardGroup([entry("string"), entry("env-list")])).toBe(true)
    expect(isCardGroup([entry("string")])).toBe(false)
  })
})
