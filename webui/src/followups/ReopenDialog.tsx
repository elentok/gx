import { Box, Text } from "@chakra-ui/react"
import { useState } from "react"
import type { QueueResult } from "../generated/server"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { refusalText, useWrite } from "../useWrite"
import type { PostFollowUp } from "./followUpWrites"

/** Reopens a closed follow-up with a note for the new judge; a refusal stays in the dialog. */
export function ReopenDialog({
  address,
  title,
  post,
  onDone,
  onClose,
}: {
  address: string
  title: string
  post: PostFollowUp
  onDone: (res: QueueResult) => void
  onClose: () => void
}) {
  const [note, setNote] = useState("")
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const failure = refusal ? refusalText(refusal) : error
  return (
    <Modal
      label="Reopen follow-up"
      onClose={onClose}
      data-mock-part="dialog"
      w="480px"
      p="4"
      gap="3"
      borderRadius="12px"
    >
      <Text fontFamily="condensed" fontWeight="600" fontSize="xl">
        Reopen follow-up
      </Text>
      <Text>{title}</Text>
      <Text fontSize="sm" color="text.muted">
        A new judge checks it again. It cannot close the follow-up a second time.
      </Text>
      <PromptBox
        name="reopen-note"
        label="Note for the new judge"
        title="Note for the new judge"
        placeholder="Note for the new judge (optional)"
        radius="12px"
        rows={3}
        value={note}
        onChange={setNote}
      />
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
          disabled={pending}
          onClick={() => void run(() => post({ address, note }), { onDone })}
        >
          Reopen
        </Button>
      </Box>
    </Modal>
  )
}
