import { LuDownload } from "react-icons/lu"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"

// Module level: each page mounts its own top bar, so a per-mount baseline
// would reset on navigation and hide the strip.
let firstBuild: string | undefined
let lastBuild: string | undefined

export function resetBuildBaseline() {
  firstBuild = lastBuild = undefined
}

/**
 * True once the server's build differs from the first one this page load saw.
 * Pass only a live build, never a cached one; with none, the last answer holds.
 */
export function useBuildChanged(build?: string): boolean {
  if (build) {
    firstBuild ??= build
    lastBuild = build
  }
  return lastBuild !== firstBuild
}

export function NewVersionStrip({
  reload = () => window.location.reload(),
}: {
  reload?: () => void
}) {
  return (
    <Strip
      tone="running"
      icon={<LuDownload />}
      part="version"
      title="New version, reload"
      actions={
        <Button tone="running" size="sm" onClick={reload}>
          Reload
        </Button>
      }
    />
  )
}
