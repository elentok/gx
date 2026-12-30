import { Box, Spinner, Text } from "@chakra-ui/react"
import { useNavigate } from "react-router"
import type { FetchDefaultHarnesses } from "../../agents/newSession"
import { isExited } from "../../agents/sessionWrites"
import type { StartScan } from "../../checks/setup"
import { useProjectClaudeGate } from "../../claude/useClaudeGate"
import { useSnapshotField } from "../../connection"
import { CheckScanSessionPrefix } from "../../generated/checkscan"
import { agentPath } from "../../hrefs"
import { Button } from "../../ui/button/Button"
import { refusalText, useWrite } from "../../useWrite"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"

/** Hands the check config to an Agent: starting its chat leaves the dialog and any edits in it. */
export function ScanPanel({
  project,
  startScan,
  fetchDefaults,
  onClose,
}: {
  project: string
  startScan: StartScan
  fetchDefaults?: FetchDefaultHarnesses
  onClose: () => void
}) {
  const navigate = useNavigate()
  // Its own write, so a starting scan leaves the save buttons usable.
  const { run, pending, refusal, error } = useWrite()
  const problem = refusal ? refusalText(refusal) : error
  const liveId = useSnapshotField(
    (s) => s.sessions?.find((x) => x.name === CheckScanSessionPrefix + project && !isExited(x))?.id,
  )
  // A starting scan's session can reach the snapshot before its start call answers.
  const chatId = pending ? undefined : liveId
  const claudeGate = useProjectClaudeGate(project, fetchDefaults)
  // Opening a chat that already runs needs no login.
  const gate = chatId ? null : claudeGate
  const off = pending || !!gate
  const openChat = (id: string) => {
    onClose()
    navigate(agentPath(id))
  }
  const scan = () =>
    chatId
      ? openChat(chatId)
      : run(() => startScan({ project }), {
          onDone: (res) => {
            if (res.session) openChat(res.session.id)
            else onClose()
          },
        })
  return (
    <Box
      data-mock-part="scan-panel"
      display="grid"
      gap="2"
      p="3"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="control"
      bg="surface"
    >
      <Box display="flex" flexWrap="wrap" alignItems="center" gap="3">
        <Text flex="1 1 16rem" fontSize="sm" color="text.muted">
          {chatId
            ? "A scan chat for this project is already open."
            : "An Agent reads the repo, tries the commands and proposes a config in a chat."}
        </Text>
        {/* aria-disabled, not disabled: a natively disabled button drops the keyboard focus. */}
        <Button
          tone="running"
          data-mock-part="scan-button"
          aria-disabled={off || undefined}
          // With pointer events off, a click lands on the dialog and takes the focus.
          _disabled={{ opacity: 0.5, cursor: "default", pointerEvents: "auto" }}
          onClick={off ? undefined : scan}
        >
          {pending && <Spinner size="sm" />}
          {chatId ? "Open scan chat" : "Scan with an Agent"}
        </Button>
      </Box>
      {gate && (
        <Box data-mock-part="scan-login">
          <ClaudeGateNote gate={gate} />
        </Box>
      )}
      {problem && (
        <Text
          role="alert"
          data-mock-part="scan-problem"
          fontSize="sm"
          color="tone.deadlocked.fg"
          overflowWrap="anywhere"
        >
          {problem}
        </Text>
      )}
    </Box>
  )
}
