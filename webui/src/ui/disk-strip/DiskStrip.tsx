import { Spinner } from "@chakra-ui/react"
import { LuHardDrive } from "react-icons/lu"
import { Button } from "../button/Button"
import { Strip } from "../strip/Strip"

// One low disk: its name, free space and a "Clean now" button. A held disk says new tickets wait.
export function DiskStrip({
  name,
  free,
  held,
  cleaning,
  pending,
  problem,
  onClean,
}: {
  name: string
  /** Free space, already formatted. */
  free: string
  held: boolean
  /** A clean runs on this disk, started here or elsewhere. */
  cleaning: boolean
  /** The clean call from this page is in flight. */
  pending: boolean
  /** Why the last clean refused or failed. */
  problem?: string
  onClean: () => void
}) {
  const busy = cleaning || pending
  const tone = held ? "paused" : "waiting"
  return (
    <Strip
      tone={tone}
      icon={<LuHardDrive />}
      part={held ? "disk-held" : "disk-low"}
      title={
        held ? `${name} is low: ${free} free, new tickets held` : `${name} is low: ${free} free`
      }
      problem={problem}
      actions={
        <Button size="sm" emphasis="secondary" tone={tone} disabled={busy} onClick={onClean}>
          {busy && <Spinner size="sm" />}
          Clean now
        </Button>
      }
    />
  )
}
