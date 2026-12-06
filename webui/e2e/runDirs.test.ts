// @vitest-environment node
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { afterEach, beforeEach, describe, expect, it } from "vitest"
import { pruneRunDirs, runDirName } from "./runDirs"

describe("runDirName", () => {
  it("generates an id and stores it in the env when unset", () => {
    const env: NodeJS.ProcessEnv = {}
    const id = runDirName(env, new Date("2026-12-06T14:05:09.123Z"))
    expect(id).toBe(`run-20261206T140509Z-${process.pid}`)
    expect(env.GX_E2E_RUN).toBe(id)
  })

  it("keeps a set id", () => {
    const env: NodeJS.ProcessEnv = { GX_E2E_RUN: "run-mine" }
    expect(runDirName(env)).toBe("run-mine")
    expect(env.GX_E2E_RUN).toBe("run-mine")
  })
})

describe("pruneRunDirs", () => {
  let dir: string
  beforeEach(() => {
    dir = mkdtempSync(join(tmpdir(), "rundirs-"))
  })
  afterEach(() => rmSync(dir, { recursive: true, force: true }))
  const make = (...names: string[]) => {
    for (const n of names) mkdirSync(join(dir, n))
  }
  const left = (...names: string[]) => names.filter((n) => existsSync(join(dir, n)))

  it("keeps the newest 5 including the current run and ignores other entries", () => {
    const runs = ["run-1", "run-2", "run-3", "run-4", "run-5", "run-6", "run-7"]
    make(...runs, "other")
    writeFileSync(join(dir, "notes.txt"), "x")
    pruneRunDirs(dir, "run-7")
    expect(left(...runs)).toEqual(["run-3", "run-4", "run-5", "run-6", "run-7"])
    expect(left("other", "notes.txt")).toEqual(["other", "notes.txt"])
  })

  it("never removes the current run, even when it sorts oldest", () => {
    const runs = ["run-2", "run-3", "run-4", "run-5", "run-6", "run-7"]
    make("run-1", ...runs)
    pruneRunDirs(dir, "run-1")
    expect(left("run-1", ...runs)).toEqual(["run-1", "run-4", "run-5", "run-6", "run-7"])
  })

  it("accepts a current run that does not exist yet", () => {
    make("run-1", "run-2")
    pruneRunDirs(dir, "run-9")
    expect(left("run-1", "run-2")).toEqual(["run-1", "run-2"])
  })

  it("is not an error when the results directory is missing", () => {
    expect(() => pruneRunDirs(join(dir, "none"), "run-1")).not.toThrow()
  })
})
