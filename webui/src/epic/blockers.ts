import {
  CardKindImplementation,
  EpicListFinished,
  SectionNeedsYou,
  type EpicList,
  type EpicListRow,
} from "../generated/server"
import { sectionTitle } from "../epics/view"
import { slugOf } from "../slug"

export interface BlockerCandidate {
  /** The Slice or implementation epic's address: what a blocker entry holds. */
  address: string
  name: string
  /** The state the picker shows on the right. */
  state: string
}

// A card with Slices (a Design card, or a joined Implementation card) stands for each of them; any
// other Implementation card for its own epic.
const addressesOf = (row: EpicListRow): string[] => {
  if (row.slices?.length) return row.slices
  if (row.card_kind === CardKindImplementation) return [row.address]
  return []
}

/**
 * The picker's sentence for a refused cycle. Both names come from the error: the blocker is the one
 * the server named and the chain starts at the epic being edited.
 */
export const cycleSentence = ({ blocker, chain }: { blocker?: string; chain?: string[] }) =>
  `Can’t add ${blocker}: it already waits on ${chain?.[0]}. That would be a cycle.`

/** The loop epics of this epic's project that it could wait on: not itself (its Design card still lists the other Slices), not Merged. */
export function candidates(list: EpicList | null, address: string): BlockerCandidate[] {
  const project = address.slice(0, address.indexOf(":"))
  const out: BlockerCandidate[] = []
  for (const row of list?.epics ?? []) {
    if (row.project !== project || row.state === EpicListFinished) continue
    const state =
      row.section === SectionNeedsYou ? (row.state_pill ?? "") : sectionTitle(row.section)
    for (const a of addressesOf(row)) {
      if (a !== address) out.push({ address: a, name: slugOf(a), state })
    }
  }
  return out
}
