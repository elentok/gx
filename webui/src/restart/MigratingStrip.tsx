import { LuDatabase } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { Strip } from "../ui/strip/Strip"

/** One row while the live snapshot says migrating. Blocks nothing; goes when migration ends. */
export function MigratingStrip() {
  const { snapshot } = useConnectionState(useConnectionContext())
  if (!snapshot?.migrating) return null
  const p = snapshot.migration_progress
  const title = p
    ? `Migrating tickets: ${p.project} (${p.place} of ${p.projects} projects), step ${p.step} of ${p.steps}`
    : "Migrating tickets"
  return <Strip tone="waiting" icon={<LuDatabase />} title={title} part="migrating" />
}
