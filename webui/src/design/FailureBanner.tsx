import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useState, type ComponentProps } from "react"
import type { SignInApi } from "../claude/api"
import { openClaudeSignIn } from "../claude/signInOpen"
import { useClaudeCheck } from "../claude/useClaudeCheck"
import { useConnectionContext } from "../connection"
import {
  FailureLoginKeychainLocked,
  FailureLoginLoggedOut,
  FailureKindAuth,
  FailureKindBlocked,
  FailureKindCrashed,
  FailureKindEnded,
  FailureKindStalled,
  ReasonSessionDirGone,
  ReasonSessionNoResume,
  type SessionFailure,
  type SessionInfo,
} from "../generated/server"
import { ReasonStale } from "../ticket/answer"
import { Button } from "../ui/button/Button"
import { BannerFrame } from "./BannerFrame"
import { BlockedNotice, isBlockedWhy } from "./BlockedNotice"
import { postKeys, type PostKeys } from "./keys"
import { fetchPermission, type FetchPermission } from "./permission"
import { postResumeSession, stateToken, type OpenFlow, type ResumeSession } from "./open"
import { postPrompt, type PostPrompt } from "./prompt"
import type { FetchScreen } from "./screen"
import { ScreenModal } from "./ScreenModal"
import { startNew, useDesignWrite } from "./SessionControls"

/** Crashed and ended sessions are gone: the banner takes the composer's place. */
export const replacesComposer = (f?: SessionFailure) =>
  f?.kind === FailureKindCrashed || f?.kind === FailureKindEnded

/** A finished Design ends its session on purpose, so only the other failures still show. */
export const visibleFailure = (f?: SessionFailure, done?: boolean) =>
  done && f?.kind === FailureKindEnded ? undefined : f

/** Auth and stalled are read from the transcript, which only Claude sessions have. */
export const needsTranscript = (f: SessionFailure) =>
  f.kind === FailureKindAuth || f.kind === FailureKindStalled

type ButtonName =
  | "Restore"
  | "New session"
  | "Screen"
  | "Show screen"
  | "Retry"
  | "Log in to Claude"
  | "Check again"

/** The login rows a Retry cannot get past, each with the button that can. */
const LOGIN_FIXES: Record<string, ButtonName> = {
  [FailureLoginLoggedOut]: "Log in to Claude",
  [FailureLoginKeychainLocked]: "Check again",
}

const BUTTONS: Record<string, ButtonName[]> = {
  [FailureKindCrashed]: ["Restore", "New session"],
  [FailureKindEnded]: ["Restore", "New session"],
  [FailureKindAuth]: ["Retry"],
  [FailureKindStalled]: ["Screen", "New session"],
  [FailureKindBlocked]: ["Show screen"],
}

export interface FailureActions {
  /** The Design's epic address, for New session. */
  address: string
  open?: OpenFlow
  /** Off drops only New session: the Agents page has no flow address, and a Done Triage starts no session. */
  newSession?: boolean
  resume?: ResumeSession
  fetchScreen?: FetchScreen
}

/**
 * A Codex approval is answered on the real dialog, and so is a Queue prompt with no chat card:
 * the web offers only the screen. An error is not a prompt, so it keeps its label.
 */
const isScreenOnly = (f: SessionFailure, s: SessionInfo) =>
  f.kind === FailureKindBlocked &&
  (s.queue ? f.why !== "error" : f.why === "permission" && s.harness === "codex")

/** Why the session needs the person, with a button named after what they do about it. */
export function FailureBanner(props: ComponentProps<typeof FailureRow>) {
  // Keyed so that a "Check again" message does not outlive the login state it was about.
  return <FailureRow key={props.failure.login} {...props} />
}

function FailureRow({
  failure,
  session,
  lastMessage,
  post = postPrompt,
  onStale,
  resume = postResumeSession,
  fetchScreen,
  address,
  open,
  restore: canRestore = true,
  newSession: canNewSession = true,
  keys = postKeys,
  readPermission = fetchPermission,
  check,
}: {
  failure: SessionFailure
  session: SessionInfo
  /** Off drops Restore and New session. */
  restore?: boolean
  /** The id of the last chat message the page saw, for Retry's stale guard. */
  lastMessage?: string
  post?: PostPrompt
  onStale?: () => void
  keys?: PostKeys
  readPermission?: FetchPermission
  check?: SignInApi["check"]
} & FailureActions) {
  const connection = useConnectionContext()
  const recheck = useClaudeCheck(check)
  // The new login state comes from the snapshot, not from the result.
  useEffect(() => {
    if (recheck.result) connection.refresh()
  }, [recheck.result, connection])
  const loginFix = failure.login && LOGIN_FIXES[failure.login]
  const { run, pending } = useDesignWrite()
  const [clicked, setClicked] = useState<ButtonName>()
  const [screen, setScreen] = useState(false)
  // A refusal that no retry can fix: the page stops offering Restore, as it does after a quick re-crash.
  const [cannotRestore, setCannotRestore] = useState(false)
  const sessionId = session.id
  const restoreHidden = failure.recrashed || cannotRestore

  const restore = () =>
    run(async () => {
      const res = await resume({ id: sessionId, state: stateToken(session) })
      if (
        res.refused &&
        (res.reason === ReasonSessionDirGone || res.reason === ReasonSessionNoResume)
      )
        setCannotRestore(true)
      return res
    })

  const retry = () =>
    run(async () => {
      const res = await post({ id: sessionId, text: "continue", last_message: lastMessage })
      if (res.refused && res.reason === ReasonStale) onStale?.()
      return res
    })

  const click = (name: ButtonName) => {
    switch (name) {
      case "Restore":
        setClicked(name)
        restore()
        break
      case "New session":
        setClicked(name)
        startNew(run, address, session, open)
        break
      case "Screen":
      case "Show screen":
        setScreen(true)
        break
      case "Retry":
        setClicked(name)
        retry()
        break
      case "Log in to Claude":
        openClaudeSignIn()
        break
      case "Check again":
        recheck.check()
        break
    }
  }
  const buttons = [...(BUTTONS[failure.kind] ?? []), ...(loginFix ? [loginFix] : [])].filter(
    (name) =>
      (canRestore || (name !== "Restore" && name !== "New session")) &&
      (canNewSession || name !== "New session") &&
      !(name === "Restore" && restoreHidden),
  )
  const screenOnly = isScreenOnly(failure, session)
  // A Queue agent is answered by its queue, so it gets no answers here. A prompt that is only
  // answered on the screen shows the notice with Screen alone.
  const why =
    failure.kind === FailureKindBlocked &&
    (!session.queue || screenOnly) &&
    isBlockedWhy(failure.why)
      ? failure.why
      : undefined

  return (
    <>
      {why ? (
        <BlockedNotice
          why={why}
          screenOnly={screenOnly}
          failure={failure}
          sessionId={sessionId}
          keys={keys}
          readPermission={readPermission}
          onScreen={() => setScreen(true)}
        />
      ) : (
        <BannerFrame
          kind={failure.kind}
          borderColor="tone.deadlocked.fg"
          flexDirection="column"
          gap="2"
        >
          <Box display="flex" flexDirection="column" gap="1" minW="0">
            <Text fontWeight="700" color="tone.deadlocked.fg">
              {failure.label}
            </Text>
            {failure.text && <Text fontSize="sm">{failure.text}</Text>}
            {recheck.message && <Text fontSize="sm">{recheck.message}</Text>}
          </Box>
          {buttons.length > 0 && (
            <Box display="flex" gap="2" flex="none">
              {buttons.map((name) => {
                const onlyWayOn = name === "New session" && restoreHidden
                const checking = name === "Check again" && recheck.pending
                return (
                  <Button
                    key={name}
                    type="button"
                    emphasis={onlyWayOn ? "main" : "secondary"}
                    tone={onlyWayOn ? "running" : undefined}
                    disabled={pending || checking || (name === "Retry" && !!loginFix)}
                    onClick={() => click(name)}
                  >
                    {(checking || (pending && clicked === name)) && <Spinner size="sm" />}
                    {name}
                  </Button>
                )
              })}
            </Box>
          )}
        </BannerFrame>
      )}
      {screen && (
        <ScreenModal
          target={sessionId}
          fetcher={fetchScreen}
          session={session}
          onClose={() => setScreen(false)}
        />
      )}
    </>
  )
}

/** A step gx could not finish, such as a Continue that never started: its reason, so it shows outside the log. */
export function GxStopped({ reason }: { reason: string }) {
  return (
    <Box
      role="region"
      aria-label="gx stopped"
      borderWidth="1px"
      borderColor="tone.waiting.fg"
      borderRadius="box"
      p="3"
      display="flex"
      flexDirection="column"
      gap="1"
    >
      <Text fontWeight="700" color="tone.waiting.fg">
        gx stopped
      </Text>
      <Text fontSize="sm">{reason}</Text>
      <Text fontSize="sm" color="text.muted">
        Continue tries again.
      </Text>
    </Box>
  )
}
