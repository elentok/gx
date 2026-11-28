import { existsSync, readdirSync, rmSync } from "node:fs"
import { join, resolve } from "node:path"
import type { Plugin } from "vite"

// Replaces build.emptyOutDir, which cannot keep a file: the tracked .gitkeep must
// stay even when a build is interrupted.
export function keepGitkeepPlugin(): Plugin {
  let outDir = "dist"
  return {
    name: "keep-gitkeep",
    apply: "build",
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
    },
    renderStart: {
      // Vite copies public/ in its own "pre" renderStart hook, which runs after
      // this one only while the handler is synchronous and the plugin has no `enforce`.
      order: "pre",
      handler() {
        if (!existsSync(outDir)) return
        for (const name of readdirSync(outDir)) {
          if (name !== ".gitkeep") rmSync(join(outDir, name), { recursive: true, force: true })
        }
      },
    },
  }
}
