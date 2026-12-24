import { Box, Spinner, Text } from "@chakra-ui/react"
import { useState, type ComponentProps } from "react"
import type { SignInApi } from "../../claude/api"
import { ClaudeFixButton } from "../claude/ClaudeFixButton"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"
import { useClaudeGate, type ClaudeFix } from "../../claude/useClaudeGate"
import { useClaudeRecheck } from "../../claude/useClaudeRecheck"
import {
  FailureLoginKeychainLocked,
  FailureLoginLoggedOut,
  FailureKindAuth,
  FailureKindBlocked,
  FailureKindCrashed,
  FailureKindEnded,
  FailureKindRateLimit,
  FailureKindStalled,
  ReasonSessionDirGone,
  ReasonSessionNoResume,
  type SessionFailure,
  type SessionInfo,
  type SessionResult,
} from "../../generated/server"
import { ReasonStale } from "../../ticket/answer"
import { Button } from "../../ui/button/Button"
import { BannerFrame, WHITE_PRIMARY } from "../../design/BannerFrame"
import { BlockedNotice, isBlockedWhy } from "../../design/BlockedNotice"
import { postKeys, type PostKeys } from "../../design/keys"
import { fetchPermission, type FetchPermission } from "../../design/permission"
import { postResumeSession, stateToken, type OpenFlow, type ResumeSession } from "../../design/open"
import { postPrompt, type PostPrompt } from "../../design/prompt"
import type { FetchScreen } from "../../design/screen"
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

type ButtonName = "Restore" | "Restart" | "Screen" | "Show screen" | "Retry"

/** The login rows a Retry cannot get past, each with the fix that can. */
const LOGIN_FIXES: Record<string, ClaudeFix> = {
  [FailureLoginLoggedOut]: "login",
  [FailureLoginKeychainLocked]: "check",
}

const BUTTONS: Record<string, ButtonName[]> = {
  [FailureKindCrashed]: ["Restore", "Restart"],
  [FailureKindEnded]: ["Restore", "Restart"],
  [FailureKindAuth]: ["Retry"],
  [FailureKindStalled]: ["Screen", "Restart"],
  [FailureKindBlocked]: ["Show screen"],
}

export const canRetryRateLimit = (failure: SessionFailure | undefined, session: SessionInfo) =>
  failure?.kind === FailureKindRateLimit && session.harness === "codex" && !!session.design

export interface FailureActions {
  /** The Design's epic address, for New session. */
  address: string
  open?: OpenFlow
  /** Off drops only New session: the Agents page has no flow address, and a Done Triage starts no session. */
  newSession?: boolean
  /** Off drops Restore and New session. */
  restore?: boolean
  resume?: ResumeSession
  fetchScreen?: FetchScreen
  /** Restart that needs no flow address (the Agents page): it keeps Restart when `newSession` is off. */
  onRestart?: (session: SessionInfo) => Promise<SessionResult>
}

const CRASHED_TEXT = "The process exited. Your history is kept."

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
  onRestart,
  keys = postKeys,
  readPermission = fetchPermission,
  check,
}: {
  failure: SessionFailure
  session: SessionInfo
  /** The id of the last chat message the page saw, for Retry's stale guard. */
  lastMessage?: string
  post?: PostPrompt
  onStale?: () => void
  keys?: PostKeys
  readPermission?: FetchPermission
  check?: SignInApi["check"]
} & FailureActions) {
  const recheck = useClaudeRecheck(check)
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
      const res = await post({
        id: sessionId,
        last_message: lastMessage,
        ...(canRetryRateLimit(failure, session)
          ? { text: "", retry_rate_limit: stateToken(session) }
          : { text: "continue" }),
      })
      if (res.refused && res.reason === ReasonStale) onStale?.()
      return res
    })

  const click = (name: ButtonName) => {
    switch (name) {
      case "Restore":
        setClicked(name)
        restore()
        break
      case "Restart":
        setClicked(name)
        if (onRestart) run(() => onRestart(session))
        else startNew(run, address, session, open)
        break
      case "Screen":
      case "Show screen":
        setScreen(true)
        break
      case "Retry":
        setClicked(name)
        retry()
        break
    }
  }
  const choices: ButtonName[] = canRetryRateLimit(failure, session)
    ? ["Retry"]
    : (BUTTONS[failure.kind] ?? [])
  const buttons = choices.filter(
    (name) =>
      (canRestore || (name !== "Restore" && name !== "Restart")) &&
      (canNewSession || !!onRestart || name !== "Restart") &&
      !(name === "Restore" && restoreHidden),
  )
  const claudeGate = useClaudeGate(session.harness)
  const newGate = buttons.includes("Restart") ? claudeGate : undefined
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
          agent={session.harness === "codex" ? "Codex" : "The session"}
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
          // The mock's red banner: a 10% tint, 14px corners, 14px text.
          bg="color-mix(in srgb, var(--chakra-colors-tone-paused-fg) 10%, transparent)"
          borderRadius="box"
          fontSize="sm"
          flexDirection="column"
          gap="1.5"
        >
          <Box display="flex" flexDirection="column" gap="0.5" minW="0">
            <Text fontWeight="600">{failure.label}</Text>
            {(failure.text || (failure.kind === FailureKindCrashed && onRestart)) && (
              <Text fontSize="sm" color="text.muted">
                {failure.text || CRASHED_TEXT}
              </Text>
            )}
            {recheck.message && <Text fontSize="sm">{recheck.message}</Text>}
          </Box>
          {/* A login failure already has its fix button here, so the box takes no second one. */}
          {newGate && !loginFix && <ClaudeGateNote gate={newGate} check={check} />}
          {(buttons.length > 0 || loginFix) && (
            <Box display="flex" gap="1.5" flex="none">
              {buttons.map((name) => {
                const onlyWayOn = name === "Restart" && restoreHidden
                return (
                  <Button
                    key={name}
                    type="button"
                    emphasis={onlyWayOn || name === "Restore" ? "main" : "secondary"}
                    tone={onlyWayOn ? "running" : undefined}
                    h="36px"
                    px="12px"
                    borderRadius="control"
                    {...(name === "Restore" ? WHITE_PRIMARY : {})}
                    disabled={
                      pending ||
                      (name === "Retry" && !!loginFix) ||
                      (name === "Restart" && !!newGate)
                    }
                    onClick={() => click(name)}
                  >
                    {pending && clicked === name && <Spinner size="sm" />}
                    {name}
                  </Button>
                )
              })}
              {loginFix && <ClaudeFixButton fix={loginFix} recheck={recheck} disabled={pending} />}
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
