import { Box, Spinner, Text } from "@chakra-ui/react"
import { useState, type RefObject } from "react"
import { tildePath } from "../agents/homePath"
import { fetchWorktrees, type FetchWorktrees } from "../agents/newSession"
import { PROJECTS_LOAD_ERROR, useWorktrees, worktreeRows } from "../agents/worktreeRows"
import { useSnapshotField } from "../connection"
import type { SessionResult } from "../generated/server"
import { WorktreePicker, type Option } from "../page/agents/WorktreePicker"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { refusalText, useWrite } from "../useWrite"

/** Where a chat whose folder is gone continues: a folder that exists, or a new worktree's name. */
export type FolderChoice = { dir: string } | { worktree: string }

export interface FolderDialogProps {
  title: string
  /** The old folder, which no longer exists. */
  dir: string
  project: string
  restore: (choice: FolderChoice) => Promise<SessionResult>
  onRestored: (res: SessionResult) => void
  onClose: () => void
  /** Gets focus back when the dialog is closed. */
  opener?: RefObject<HTMLElement | null>
  fetchTrees?: FetchWorktrees
}

export function FolderDialog({
  title,
  dir,
  project,
  restore,
  onRestored,
  onClose,
  opener,
  fetchTrees = fetchWorktrees,
}: FolderDialogProps) {
  const { trees, loadError } = useWorktrees(fetchTrees)
  const home = useSnapshotField((snap) => snap.home)
  const [choice, setChoice] = useState<Option>()
  const write = useWrite<SessionResult>({ toastRefusal: false, toastError: false })
  const { rows, preselected } = worktreeRows(trees?.find((t) => t.project === project))
  const picked = choice && !choice.create ? choice : preselected
  const failure = loadError
    ? PROJECTS_LOAD_ERROR
    : (write.error ?? (write.refusal && refusalText(write.refusal)))

  const close = () => {
    opener?.current?.focus()
    onClose()
  }
  const submit = () =>
    picked &&
    write.run(() => restore(choice?.create ? { worktree: choice.create } : { dir: picked.path }), {
      onDone: onRestored,
    })
  const label = `Restore ${title}`

  return (
    // Closing would not stop the request: it would still restore, and a failure would be lost.
    <Modal
      label={label}
      onClose={close}
      closeOnEscape={!write.pending}
      closeOnBackdrop={!write.pending}
      w="min(420px, 100%)"
      p="4"
      data-mock-part="folder-picker"
    >
      <Text fontWeight="700">{label}</Text>
      <Text fontSize="sm" color="text.muted" overflowWrap="anywhere">
        Its folder {tildePath(dir, home)} is gone. Pick where the chat continues.
      </Text>
      <WorktreePicker
        kind="line"
        rows={rows}
        picked={picked}
        creating={choice?.create}
        onPick={setChoice}
      />
      {failure && (
        <Text role="alert" fontSize="sm" color="tone.deadlocked.fg">
          {failure}
        </Text>
      )}
      <Box display="flex" justifyContent="flex-end" gap="2" mt="2">
        <Button emphasis="secondary" size="sm" disabled={write.pending} onClick={close}>
          Cancel
        </Button>
        <Button size="sm" tone="running" disabled={!picked || write.pending} onClick={submit}>
          {write.pending && <Spinner size="sm" />}
          Restore
        </Button>
      </Box>
    </Modal>
  )
}
