import { useConnectionContext, useConnectionState } from "../connection"
import { Strip } from "../ui/strip/Strip"

/** One plain line while the live snapshot says migrating. Blocks nothing; goes when migration ends. */
export function MigratingStrip() {
  const { snapshot } = useConnectionState(useConnectionContext())
  if (!snapshot?.migrating) return null
  const p = snapshot.migration_progress
  return (
    <Strip tone="waiting">
      {p
        ? `Migrating tickets: ${p.project} (${p.place} of ${p.projects} projects), step ${p.step} of ${p.steps}`
        : "Migrating tickets"}
    </Strip>
  )
}
