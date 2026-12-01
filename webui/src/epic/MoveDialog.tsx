import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import type { QueueResult } from "../generated/server"
import {
  fetchBacklogChoices,
  postReadyMoveFollowUp,
  type FetchBacklogs,
  type PostFollowUp,
} from "../followups/followUpWrites"
import { Button } from "../ui/button/Button"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { Modal } from "../ui/modal/Modal"
import { refusalText, useWrite } from "../useWrite"

/**
 * Moves a follow-up out of a Ready epic into one of the project's Backlogs, with a note. The first
 * Backlog is picked at open. A refusal stays in the dialog.
 */
export function MoveDialog({
  address,
  title,
  hint,
  post = postReadyMoveFollowUp,
  fetchBacklogs = fetchBacklogChoices,
  onDone,
  onClose,
}: {
  address: string
  title: string
  hint: string
  post?: PostFollowUp
  fetchBacklogs?: FetchBacklogs
  onDone: (res: QueueResult) => void
  onClose: () => void
}) {
  const [backlogs, setBacklogs] = useState<string[]>([])
  const [picked, setPicked] = useState<string>()
  const [note, setNote] = useState("")
  const [loadError, setLoadError] = useState<string>()
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })

  useEffect(() => {
    let live = true
    fetchBacklogs(address).then(
      (b) => {
        if (!live) return
        if (b.refused) return setLoadError(refusalText(b))
        setBacklogs(b.backlogs ?? [])
        setPicked((b.backlogs ?? [])[0])
      },
      (e: unknown) =>
        live && setLoadError(e instanceof Error ? e.message : "Could not load Backlogs."),
    )
    return () => {
      live = false
    }
  }, [address, fetchBacklogs])

  const failure = refusal ? refusalText(refusal) : (error ?? loadError)
  return (
    <Modal
      label="Move to a backlog"
      onClose={onClose}
      data-mock-part="dialog"
      w="480px"
      p="4"
      gap="3"
      borderRadius="12px"
      maxH="calc(100vh - 32px)"
      overflowY="auto"
    >
      <Text fontFamily="condensed" fontWeight="600" fontSize="xl">
        Move to a backlog
      </Text>
      <Text>{title}</Text>
      <Box role="radiogroup" aria-label="Backlog" display="flex" flexDirection="column" gap="2">
        {backlogs.map((b) => {
          const on = b === picked
          return (
            <chakra.button
              key={b}
              type="button"
              role="radio"
              aria-checked={on}
              h="44px"
              px="3"
              textAlign="left"
              fontWeight="600"
              borderRadius="8px"
              cursor="pointer"
              bg={on ? "tone.done.fg" : "tone.muted.bg"}
              color={on ? "surface" : "text"}
              onClick={() => setPicked(b)}
            >
              {b}
            </chakra.button>
          )
        })}
      </Box>
      <PromptBox
        name="move-note"
        label="Note"
        title="Note"
        placeholder="Note (optional)"
        radius="12px"
        rows={2}
        value={note}
        onChange={setNote}
      />
      <Text fontSize="sm" color="text.muted">
        {hint}
      </Text>
      {failure && (
        <Text role="alert" fontSize="sm" color="tone.paused.fg">
          {failure}
        </Text>
      )}
      <Box display="flex" justifyContent="flex-end" gap="2">
        <Button emphasis="secondary" onClick={onClose}>
          Cancel
        </Button>
        <Button
          tone="running"
          disabled={pending || !picked}
          onClick={() => void run(() => post({ address, backlog: picked, note }), { onDone })}
        >
          Move
        </Button>
      </Box>
    </Modal>
  )
}
