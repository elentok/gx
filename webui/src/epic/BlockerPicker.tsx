import { Text } from "@chakra-ui/react"
import { useState } from "react"
import { ReasonBlockedByCycle, type EpicBlockerResult } from "../generated/server"
import { slugOf } from "../slug"
import { PickerPanel, PickerRow } from "../page/epic/PickerPanel"
import { refusalText, useWrite } from "../useWrite"
import { candidates, cycleSentence } from "./blockers"
import { postBlockerAdd, postBlockerRemove } from "./blockerWrite"
import type { EpicList } from "../epics/list"

/**
 * The inline panel under the Blocked by row: one row per loop epic of the project, a click toggles
 * it. Each click sends the one add or remove, never the list, so the server keeps the entries the
 * page does not show. A refusal or failure stays in the open panel.
 */
export function BlockerPicker({
  list,
  address,
  ticked,
  refetch,
}: {
  list: EpicList | null
  address: string
  /** Addresses of the current blockers. */
  ticked: Set<string>
  refetch: () => void
}) {
  const [query, setQuery] = useState("")
  const { run, refusal, error } = useWrite<EpicBlockerResult>({ toastRefusal: false })
  const q = query.trim().toLowerCase()
  const rows = candidates(list, address).filter((c) => c.name.toLowerCase().includes(q))
  const cycle = refusal?.reason === ReasonBlockedByCycle && refusal.blocker && refusal.chain?.length
  const failure = cycle ? cycleSentence(refusal) : refusal ? refusalText(refusal) : error
  return (
    <PickerPanel
      testId="blocker-picker"
      name="blocker-search"
      searchLabel="Search epics"
      query={query}
      onQuery={setQuery}
      failure={failure}
      maxW="380px"
    >
      {rows.map((c) => {
        const on = ticked.has(c.address)
        return (
          <PickerRow
            key={c.address}
            title={`${on ? "☑" : "☐"} ${c.name}`}
            label={c.state}
            onClick={() =>
              void run(
                () =>
                  on ? postBlockerRemove(address, c.address) : postBlockerAdd(address, c.address),
                { onDone: refetch },
              )
            }
          />
        )
      })}
      <Text fontSize="13px" color="text.dim" px="2" py="1">
        {`${slugOf(address)}: this epic`}
      </Text>
    </PickerPanel>
  )
}
