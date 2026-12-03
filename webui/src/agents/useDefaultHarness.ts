import { useEffect, useState } from "react"
import {
  fetchDefaultHarnesses,
  type DefaultHarnesses,
  type FetchDefaultHarnesses,
} from "./newSession"
import { HARNESSES, type Harness } from "./tierOptions"

/**
 * The harness the server picks for a start in this project: its override, else the global default,
 * else Claude. An unfinished or failed read also means Claude.
 */
export function useDefaultHarness(
  project: string,
  fetchDefaults: FetchDefaultHarnesses = fetchDefaultHarnesses,
  enabled = true,
): Harness {
  const [defaults, setDefaults] = useState<DefaultHarnesses>()
  useEffect(() => {
    if (!enabled) return
    let live = true
    fetchDefaults().then(
      (d) => live && setDefaults(d),
      () => {},
    )
    return () => {
      live = false
    }
  }, [fetchDefaults, enabled])
  const id = defaults?.projects?.find((p) => p.project === project)?.harness || defaults?.default
  return HARNESSES.find((h) => h.id === id)?.id ?? "claude"
}
