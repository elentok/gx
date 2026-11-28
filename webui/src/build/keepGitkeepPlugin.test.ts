// @vitest-environment node
import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import type { ResolvedConfig } from "vite"
import { afterEach, beforeEach, describe, expect, it } from "vitest"
import { keepGitkeepPlugin } from "./keepGitkeepPlugin"

let root: string

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "keep-gitkeep-"))
})

afterEach(() => {
  rmSync(root, { recursive: true, force: true })
})

function runRenderStart(outDir: string) {
  const plugin = keepGitkeepPlugin()
  const configResolved = plugin.configResolved as (config: ResolvedConfig) => void
  configResolved({ root, build: { outDir } } as ResolvedConfig)
  const hook = plugin.renderStart as { handler: () => void }
  hook.handler()
}

describe("keepGitkeepPlugin", () => {
  it.each(["relative", "absolute"])(
    "removes everything but .gitkeep from a %s output folder",
    (kind) => {
      const dist = join(root, "dist")
      mkdirSync(join(dist, "assets", "nested"), { recursive: true })
      writeFileSync(join(dist, ".gitkeep"), "")
      writeFileSync(join(dist, "index.html"), "stale")
      writeFileSync(join(dist, ".hidden"), "stale")
      writeFileSync(join(dist, "assets", "nested", "old.js"), "stale")

      runRenderStart(kind === "absolute" ? dist : "dist")

      expect(readdirSync(dist)).toEqual([".gitkeep"])
    },
  )

  it("accepts a missing output folder", () => {
    expect(() => runRenderStart("dist")).not.toThrow()
    expect(existsSync(join(root, "dist"))).toBe(false)
  })

  it("runs on build only, before Vite copies public/", () => {
    const plugin = keepGitkeepPlugin()
    expect(plugin.apply).toBe("build")
    expect(plugin.renderStart).toMatchObject({ order: "pre" })
    expect(plugin.enforce).toBeUndefined()
  })
})
