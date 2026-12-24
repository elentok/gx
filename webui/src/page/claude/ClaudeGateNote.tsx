import { Box, Text } from "@chakra-ui/react"
import type { SignInApi } from "../../claude/api"
import { ClaudeFixButton } from "./ClaudeFixButton"
import type { ClaudeGate } from "../../claude/useClaudeGate"
import { useClaudeRecheck } from "../../claude/useClaudeRecheck"

interface Props {
  gate: ClaudeGate
  check?: SignInApi["check"]
}

/** Why a start button is disabled, with the button that fixes it. It fills the space beside that button. */
export function ClaudeGateNote(props: Props) {
  // Keyed so that a "Check again" message does not outlive the login state it was about.
  return <Note key={props.gate.fix} {...props} />
}

function Note({ gate, check }: Props) {
  const recheck = useClaudeRecheck(check)
  return (
    <Box flex="1" minW="0" display="flex" flexDirection="column" alignItems="flex-end" gap="1">
      <Box display="flex" flexWrap="wrap" justifyContent="flex-end" alignItems="center" gap="2">
        <Text fontSize="sm" color="tone.waiting.fg" textAlign="right">
          {gate.title}
        </Text>
        <ClaudeFixButton fix={gate.fix} recheck={recheck} size="sm" />
      </Box>
      {recheck.message && (
        <Text role="status" fontSize="sm" textAlign="right">
          {recheck.message}
        </Text>
      )}
    </Box>
  )
}
