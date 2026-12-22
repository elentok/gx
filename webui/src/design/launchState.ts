import { useEffect, useState } from "react"
import { tierOptions, type Harness } from "../agents/tierOptions"
import type { ProjectWorktrees } from "../generated/server"
import { useLatest } from "../hooks"
import { DEFAULT_TIER, type TierId } from "../tiers"
import { fetchLaunchDefaults, type FetchDefaults, type LaunchDefaults } from "./chatDraftDefaults"
import type { ChatSettings } from "./useChatDraftAutosave"

/** The draft launch state the Chat, Design and New session pickers share. */
export type LaunchSettings = Pick<ChatSettings, "harness" | "model" | "effort">

/** What the harness launches with when model and effort stay empty; empty until known. */
export function useLaunchDefaults(
  harness: Harness,
  fetcher: FetchDefaults = fetchLaunchDefaults,
): LaunchDefaults {
  const [got, setGot] = useState<{ harness: Harness } & LaunchDefaults>()
  // The fetcher is fixed for the page's life.
  const latestFetch = useLatest(fetcher)
  useEffect(() => {
    let live = true
    latestFetch.current(harness).then(
      (d) => live && setGot({ harness, ...d }),
      () => {},
    )
    return () => {
      live = false
    }
  }, [harness])
  // Another harness's defaults are never shown while this one loads.
  return got?.harness === harness ? got : { model: "", effort: "" }
}

/**
 * The model and effort a draft without overrides launches with: the tier's model, or the probe's
 * default when the project configures none. The probe's effort is for its default model; for Claude
 * chats it can also come from the CLI's global effort setting, which applies to model aliases.
 */
export function tierLaunch(
  tree: ProjectWorktrees | undefined,
  harness: Harness,
  defaults: LaunchDefaults,
  { tier = DEFAULT_TIER, chat = false }: { tier?: TierId; chat?: boolean } = {},
): LaunchDefaults {
  const tierModel = tierOptions(tree, harness).find((t) => t.id === tier)?.model
  const model = tierModel || defaults.model
  const useProbeEffort = model === defaults.model || (chat && harness === "claude")
  const effort = tree?.tier_efforts?.[harness]?.[tier] || (useProbeEffort ? defaults.effort : "")
  return { model, effort }
}

/** A tab click resets the model and the effort to Default, in every draft. */
export const harnessReset = (harness: Harness): LaunchSettings => ({
  harness,
  model: "",
  effort: "",
})

/**
 * An effort step. The server refuses an effort with no model, so a step on the Default row pins the
 * tier's model; with none known nothing is pinned, and no step is saved.
 */
export function effortPatch(
  settings: Pick<LaunchSettings, "model">,
  effort: string,
  tierModel: string,
): Partial<LaunchSettings> {
  if (!settings.model) return tierModel ? { effort, model: tierModel } : {}
  return { effort }
}
