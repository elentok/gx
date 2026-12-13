import type { Fixture } from "./fixture"
import { readFile } from "node:fs/promises"

/** One agent launch in the `env-vars` scenario's launch log. */
export interface EnvLaunch {
  harness: string
  cwd: string
  args: string[]
  env: Record<string, string>
}

/** Every launch in the log so far; a missing log is no launches. */
export async function envLaunches(fixture: Fixture): Promise<EnvLaunch[]> {
  const text = await readFile(fixture.envVars!.launch_log, "utf8").catch(() => "")
  return text
    .split("\n")
    .filter((l) => l.trim() !== "")
    .map((l) => JSON.parse(l) as EnvLaunch)
}

/** The first launch matching `want`, or undefined; poll this with `expect.poll`. */
export async function launchWhere(
  fixture: Fixture,
  want: (l: EnvLaunch) => boolean,
): Promise<EnvLaunch | undefined> {
  return (await envLaunches(fixture)).find(want)
}
