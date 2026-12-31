import { Box, Text } from "@chakra-ui/react"
import { tildePath } from "../agents/homePath"
import { useSnapshotField } from "../connection"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { KINDS, rowTitle, type Picked } from "./cleanup"

export const counted = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

function sentences(picked: Picked[]) {
  const goes = new Set(picked.flatMap((p) => p.parts.map((part) => part.kind)))
  return [
    goes.has("chat") && "Removed chats cannot be brought back.",
    goes.has("chat") && goes.has("epic") && "Archived epics can.",
    goes.has("worktree") && "Ignored files in removed worktrees, such as node_modules, are lost.",
  ]
    .filter(Boolean)
    .join(" ")
}

// A part of an epic row has its own name; a chat part is named by its session id, which says nothing.
const losses = (picked: Picked[], home: string | undefined) =>
  picked.flatMap(({ row, parts }) =>
    parts
      .filter((p) => p.lost)
      .map((p) => ({
        key: `${row.id}:${p.kind}:${p.name}`,
        name: row.kind === "epic" && p.kind !== "chat" ? p.name : rowTitle(row, home),
        work: p.lost,
      })),
  )

export function CleanConfirm({
  picked,
  pending,
  onConfirm,
  onClose,
}: {
  picked: Picked[]
  pending: boolean
  onConfirm: () => void
  onClose: () => void
}) {
  const title = `Clean up ${counted(picked.length, "item", "items")}?`
  const after = sentences(picked)
  const home = useSnapshotField((snap) => snap.home)
  const lost = losses(picked, home)
  return (
    <Modal label={title} onClose={onClose} w="md" p="4" gap="3" overflowY="auto" fontSize="14px">
      <Text fontWeight="600">{title}</Text>
      <Box>
        {KINDS.map((k) => {
          const n = picked.filter((p) => p.row.kind === k.kind).length
          return n > 0 && <Text key={k.kind}>{counted(n, k.kind, k.title.toLowerCase())}</Text>
        })}
      </Box>
      {after && <Text color="text.muted">{after}</Text>}
      {lost.length > 0 && (
        <Box
          data-mock-part="lost-work"
          p="2"
          borderRadius="control"
          borderWidth="1px"
          borderColor="tone.deadlocked.fg"
          bg="tone.deadlocked.bg"
          maxH="180px"
          overflowY="auto"
          flexShrink="0"
        >
          <Text fontWeight="600">Lost for good:</Text>
          {lost.map((l) => (
            <Text key={l.key} overflowWrap="anywhere">
              {`${tildePath(l.name, home)}: ${l.work}`}
            </Text>
          ))}
        </Box>
      )}
      <Box data-mock-part="confirm-actions" display="flex" justifyContent="flex-end" gap="2">
        <Button tone="deadlocked" fontSize="14px" disabled={pending} onClick={onConfirm}>
          Clean up
        </Button>
        <Button emphasis="ghost" fontSize="14px" onClick={onClose}>
          Cancel
        </Button>
      </Box>
    </Modal>
  )
}
