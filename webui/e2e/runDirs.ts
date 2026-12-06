import { existsSync, readdirSync, rmSync } from "node:fs"
import { join } from "node:path"

const prefix = "run-"
const keepRuns = 5

// Playwright clears its output directory when a run starts, so each run gets its own.
// The config is loaded again in every worker; they must see the id the main process chose.
export function runDirName(env: NodeJS.ProcessEnv = process.env, now = new Date()): string {
  if (!env.GX_E2E_RUN) {
    const stamp = now
      .toISOString()
      .replace(/[-:]/g, "")
      .replace(/\.\d+Z$/, "Z")
    env.GX_E2E_RUN = `${prefix}${stamp}-${process.pid}`
  }
  return env.GX_E2E_RUN
}

// Removes old run directories, keeping the newest `keep` and always the current one.
export function pruneRunDirs(resultsDir: string, current: string, keep = keepRuns): void {
  if (!existsSync(resultsDir)) return
  const runs = readdirSync(resultsDir)
    .filter((n) => n.startsWith(prefix) && n !== current)
    .sort()
  for (const name of runs.slice(0, Math.max(0, runs.length - (keep - 1)))) {
    rmSync(join(resultsDir, name), { recursive: true, force: true })
  }
}
