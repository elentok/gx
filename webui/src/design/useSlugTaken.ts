import { useEffect, useState } from "react"
import { useLatest } from "../hooks"
import type { CheckSlugTaken } from "./drafts"
import { slugProblem } from "./draftSlug"

/** The check runs git on the server, so it waits for a pause in the typing. */
export const SLUG_CHECK_MS = 300

export const slugTakenText = (project: string, slug: string) =>
  `${JSON.stringify(slug)} is already used by an epic in ${project}`

/**
 * The warning when the project already has an epic of this name. No project, an empty or invalid
 * slug, `enabled` false and a failed check all warn of nothing: Start still refuses a taken name.
 */
export function useSlugTaken(
  project: string,
  slug: string,
  check: CheckSlugTaken,
  enabled = true,
): string | undefined {
  const key =
    enabled && project && slug && !slugProblem(slug) ? JSON.stringify([project, slug]) : ""
  const [takenKey, setTakenKey] = useState("")
  const latest = useLatest({ check, project, slug })
  useEffect(() => {
    if (!key) return
    // An answer for an earlier slug or project is dropped.
    let live = true
    const timer = setTimeout(() => {
      const { check, project, slug } = latest.current
      check(project, slug).then(
        (taken) => live && setTakenKey(taken ? key : ""),
        () => live && setTakenKey(""),
      )
    }, SLUG_CHECK_MS)
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [key])
  return key && takenKey === key ? slugTakenText(project, slug) : undefined
}
