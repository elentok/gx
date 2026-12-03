import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, type ReactNode } from "react"
import type { SignInApi } from "../claude/api"
import { formatShownDate } from "../claude/shownDate"
import { openClaudeSignIn } from "../claude/signInOpen"
import { useClaudeCheck } from "../claude/useClaudeCheck"
import { useConnectionContext, useSnapshotField } from "../connection"
import {
  ClaudeLoginStateKeychainLocked,
  ClaudeLoginStateLoggedOut,
  ClaudeWarningPhasePassed,
  type ClaudeLogin,
} from "../generated/claudelogin"
import type { Tone } from "../ui/tone"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { Group } from "./parts"

/** The "Claude" settings group. Draws nothing where gx does not watch the Claude login. */
export function ClaudeGroup({ check }: { check?: SignInApi["check"] }) {
  const login = useSnapshotField((s) => s.claude_login)
  if (!login) return null
  return (
    <Group label="Claude" part="claude-group">
      {/* Its own component, so leaving the locked state drops the check's message. */}
      {login.state === ClaudeLoginStateKeychainLocked ? (
        <LockedRow check={check} />
      ) : (
        <SignInRow login={login} />
      )}
    </Group>
  )
}

function LockedRow({ check }: { check?: SignInApi["check"] }) {
  const connection = useConnectionContext()
  const { check: recheck, pending, result, message } = useClaudeCheck(check)
  // The new login state comes from the snapshot, not from the result.
  useEffect(() => {
    if (result) connection.refresh()
  }, [result, connection])
  return (
    <LoginRow
      chip="Keychain locked"
      tone="paused"
      detail="On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”. The keychain may still use an old Mac password."
      problem={message}
      action={
        <Button size="sm" disabled={pending} onClick={recheck}>
          {pending && <Spinner size="sm" />}
          Check again
        </Button>
      }
    />
  )
}

/** Every state but the locked keychain: the first match wins. */
function SignInRow({ login }: { login: ClaudeLogin }) {
  const { chip, tone, detail, button } = rowFor(login)
  return (
    <LoginRow
      chip={chip}
      tone={tone}
      detail={detail}
      action={
        <Button
          size="sm"
          emphasis={tone === "done" ? "secondary" : "main"}
          onClick={openClaudeSignIn}
        >
          {button}
        </Button>
      }
    />
  )
}

function rowFor(login: ClaudeLogin): {
  chip: string
  tone: Tone
  detail: string
  button: string
} {
  if (login.sign_in_open) {
    return {
      chip: "Signing in",
      tone: "running",
      detail: "A sign-in is open.",
      button: "Continue sign-in",
    }
  }
  if (login.state === ClaudeLoginStateLoggedOut) {
    return {
      chip: "Logged out",
      tone: "paused",
      detail: "Claude tickets are paused.",
      button: "Log in to Claude",
    }
  }
  const plan = login.plan && `${login.plan.charAt(0).toUpperCase()}${login.plan.slice(1)} plan`
  const account = {
    detail: [login.email, plan].filter(Boolean).join(" · "),
    button: "Log in again",
  }
  const { warning } = login
  if (!warning) return { chip: "Logged in", tone: "done", ...account }
  const chip =
    warning.phase === ClaudeWarningPhasePassed
      ? "May have ended"
      : `May end ${formatShownDate(warning.shown_date)}`
  return { chip, tone: "waiting", ...account }
}

function LoginRow({
  chip,
  tone,
  detail,
  problem,
  action,
}: {
  chip: string
  tone: Tone
  detail: string
  problem?: string
  action: ReactNode
}) {
  return (
    <Box display="flex" alignItems="center" flexWrap="wrap" gap="3" px="4" py="3" minH="52px">
      <Box flex="1" minW="200px">
        <Box display="flex" alignItems="center" flexWrap="wrap" gap="2">
          <Text fontWeight="600">Claude login</Text>
          <Chip tone={tone}>{chip}</Chip>
        </Box>
        {detail && (
          <Text fontSize="sm" color="text.muted">
            {detail}
          </Text>
        )}
        {problem && (
          <Text role="alert" fontSize="sm" color="tone.paused.fg">
            {problem}
          </Text>
        )}
      </Box>
      {action}
    </Box>
  )
}
