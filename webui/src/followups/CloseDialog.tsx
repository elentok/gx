import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import type { KeptTickets, QueueResult } from "../generated/server"
import { filterKept, keptRows, pickedRow } from "../ticket/keptTickets"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { PickerPanel, PickerRow } from "../epic/PickerPanel"
import { refusalText, useWrite } from "../useWrite"
import {
  fetchKeptTickets,
  postCloseFollowUp,
  type FetchKept,
  type PostFollowUp,
} from "./followUpWrites"

const REASONS = [
  { id: "not-worth-it", label: "Not worth it" },
  { id: "fixed", label: "Already fixed" },
  { id: "obsolete", label: "Obsolete" },
  { id: "duplicate", label: "Duplicate" },
]

/**
 * Closes a follow-up with a reason and a note; a Duplicate also needs the kept ticket. A refusal
 * stays in the dialog. `hint` is an optional line under the title.
 */
export function CloseDialog({
  address,
  title,
  hint,
  post = postCloseFollowUp,
  fetchKept = fetchKeptTickets,
  onDone,
  onClose,
}: {
  address: string
  title: string
  hint?: string
  post?: PostFollowUp
  fetchKept?: FetchKept
  onDone: (res: QueueResult) => void
  onClose: () => void
}) {
  const [reason, setReason] = useState("not-worth-it")
  const [note, setNote] = useState("")
  const [query, setQuery] = useState("")
  const [picked, setPicked] = useState<string | null>(null)
  const [kept, setKept] = useState<KeptTickets | null>(null)
  const [keptError, setKeptError] = useState<string>()
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const duplicate = reason === "duplicate"

  useEffect(() => {
    if (!duplicate || kept) return
    let live = true
    fetchKept(address).then(
      (k) => live && (k.refused ? setKeptError(refusalText(k)) : setKept(k)),
      (e: unknown) =>
        live && setKeptError(e instanceof Error ? e.message : "Could not load tickets."),
    )
    return () => {
      live = false
    }
  }, [duplicate, kept, address, fetchKept])

  const all = keptRows(kept)
  const choice = pickedRow(all, picked)
  const failure = refusal ? refusalText(refusal) : (error ?? keptError)
  return (
    <Modal
      label="Close follow-up"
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
        Close follow-up
      </Text>
      <Text>{title}</Text>
      <Box role="radiogroup" aria-label="Reason" display="flex" flexDirection="column" gap="2">
        {REASONS.map((r) => {
          const on = r.id === reason
          return (
            <chakra.button
              key={r.id}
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
              onClick={() => setReason(r.id)}
            >
              {r.label}
            </chakra.button>
          )
        })}
      </Box>
      {duplicate && (
        <PickerPanel
          testId="kept-picker"
          mockPart="ticket-picker"
          name="kept-search"
          searchLabel="Search tickets"
          query={query}
          onQuery={setQuery}
          listMaxH="320px"
        >
          {filterKept(all, query).map((r) => (
            <PickerRow
              key={r.address}
              title={r.title}
              label={r.label}
              selected={r.address === picked}
              onClick={() => setPicked(r.address)}
            />
          ))}
        </PickerPanel>
      )}
      <PromptBox
        name="close-note"
        label="Note"
        title="Note"
        placeholder="Note (optional)"
        radius="12px"
        rows={2}
        value={note}
        onChange={setNote}
      />
      {hint && (
        <Text fontSize="sm" color="text.muted">
          {hint}
        </Text>
      )}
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
          disabled={pending || (duplicate && !choice)}
          onClick={() =>
            void run(
              () =>
                post({
                  address,
                  close_reason: reason,
                  note,
                  ...(duplicate && choice ? { kept: choice.address } : {}),
                }),
              { onDone },
            )
          }
        >
          Close follow-up
        </Button>
      </Box>
    </Modal>
  )
}
