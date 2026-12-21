import { Box, Spinner, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useRef, useState } from "react"
import { LuX } from "react-icons/lu"
import { useConnectionContext } from "../connection"
import {
  ClaudeSignInStateBadCode,
  ClaudeSignInStateCancelled,
  ClaudeSignInStateChecking,
  ClaudeSignInStateExpired,
  ClaudeSignInStateFailed,
  ClaudeCheckOutcomeLoggedOut,
  ClaudeCheckOutcomeOK,
  ClaudeSignInStateLink,
  ClaudeSignInStateLocked,
  ClaudeSignInStateStarting,
  ClaudeSignInStateSuccess,
  ReasonSignInSaved,
  type ClaudeSignIn,
  type ClaudeSignInResult,
} from "../generated/claudelogin"
import { useRefetchOnEvents } from "../refetch"
import { Button } from "../ui/button/Button"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { signInApi, type SignInApi } from "./api"
import { OLD_PASSWORD_HINT, UNLOCK_INSTRUCTION } from "./copy"
import { SignInAccount } from "./SignInAccount"
import { closeClaudeSignIn, useClaudeSignInOpen } from "./signInOpen"
import { SignInSteps } from "./SignInSteps"
import { useClaudeCheck } from "./useClaudeCheck"

const TITLE = "Log in to Claude"

// A dialog that shows one of these keeps it, whatever later reads return.
const ENDED = new Set<string>([
  ClaudeSignInStateSuccess,
  ClaudeSignInStateFailed,
  ClaudeSignInStateExpired,
  ClaudeSignInStateLocked,
])

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** Draws the sign-in dialog while `openClaudeSignIn` has it open. Mounted once, in AppShell. */
export function SignInHost({ api = signInApi }: { api?: SignInApi }) {
  return useClaudeSignInOpen() ? <SignInDialog api={api} onClose={closeClaudeSignIn} /> : null
}

// Closing unmounts this and so forgets the sign-in: it lives in memory only, as its link must not be stored.
export function SignInDialog({ api, onClose }: { api: SignInApi; onClose: () => void }) {
  const [signIn, setSignIn] = useState<ClaudeSignIn>()
  const [problem, setProblem] = useState<string>()
  const [code, setCode] = useState("")
  const watched = useRef<ClaudeSignIn>(undefined)
  const sent = useRef(0)
  const answered = useRef(0)

  // Undefined for a failed request, and for one that a later request has answered before.
  const ask = useCallback(async (call: () => Promise<ClaudeSignInResult>) => {
    const seq = ++sent.current
    try {
      const res = await call()
      if (seq < answered.current) return
      answered.current = seq
      setProblem(undefined)
      return res
    } catch (e) {
      if (seq > answered.current) setProblem(errorText(e))
    }
  }, [])
  const watch = useCallback(
    (next: ClaudeSignIn | undefined) => {
      const current = watched.current
      if (current && ENDED.has(current.state)) return
      // No sign-in closes only a dialog that was watching one.
      if (next ? next.state === ClaudeSignInStateCancelled : current) return onClose()
      if (!next) return
      if (current && current.id !== next.id) setCode("")
      watched.current = next
      setSignIn(next)
    },
    [onClose],
  )
  const start = useCallback(async () => {
    setProblem(undefined)
    const res = await ask(api.start)
    if (!res) return
    watched.current = undefined
    watch(res.sign_in)
  }, [api, ask, watch])
  useEffect(() => {
    start()
  }, [start])
  const read = useCallback(async () => {
    if (!watched.current) return
    const res = await ask(api.read)
    if (res) watch(res.sign_in)
  }, [api, ask, watch])
  const connection = useConnectionContext()
  useRefetchOnEvents(connection, read)
  // Any answer closes, "no-sign-in" included, except "sign-in-saved": the login is saved and
  // still being checked, so the dialog keeps watching until success.
  const cancel = () =>
    api.cancel().then(
      (res) => {
        if (res.refused && res.reason === ReasonSignInSaved) return
        onClose()
      },
      (e: unknown) => setProblem(errorText(e)),
    )
  const startAgain = useCallback(() => {
    watched.current = undefined
    setSignIn(undefined)
    setCode("")
    start()
  }, [start])
  const { check, pending: rechecking, result: checked, message } = useClaudeCheck(api.check)
  // An effect, so a result that lands after the dialog is closed starts no sign-in.
  useEffect(() => {
    if (checked?.result === ClaudeCheckOutcomeLoggedOut) startAgain()
    if (checked?.result !== ClaudeCheckOutcomeOK || !watched.current) return
    const { email, plan, tickets_waiting } = checked
    const { id } = watched.current
    watched.current = { id, state: ClaudeSignInStateSuccess, email, plan, tickets_waiting }
    setSignIn(watched.current)
    connection.refresh()
  }, [checked, startAgain, connection])

  const state = signIn?.state
  const checking = state === ClaudeSignInStateChecking
  const badCode = state === ClaudeSignInStateBadCode
  const success = state === ClaudeSignInStateSuccess
  const failed = state === ClaudeSignInStateFailed
  const expired = state === ClaudeSignInStateExpired
  const unsuccessful = failed || expired
  const locked = state === ClaudeSignInStateLocked
  const starting = !problem && (!signIn || state === ClaudeSignInStateStarting)
  const link = state === ClaudeSignInStateLink || checking || badCode ? signIn?.link : undefined

  // A result outlives any later request, so its error is not shown.
  const requestFailed = !!problem && !link && !success && !unsuccessful && !locked

  // A ref, as a second press can land before the button is drawn disabled.
  const inFlight = useRef(false)
  const [sending, setSending] = useState(false)
  const trimmed = code.trim()
  const submit = async () => {
    if (!trimmed || checking || inFlight.current) return
    inFlight.current = true
    setSending(true)
    const res = await ask(() => api.code(trimmed))
    // A refusal shows no text of its own: the sign-in as it is now says what happened.
    const now = res?.refused ? await ask(api.read) : res
    if (now) watch(now.sign_in)
    inFlight.current = false
    setSending(false)
  }

  const title = success
    ? "Logged in to Claude"
    : failed
      ? "Login failed"
      : expired
        ? "Sign-in expired"
        : locked
          ? "The keychain is locked"
          : TITLE
  return (
    <BottomSheet
      label={title}
      onClose={onClose}
      gap="3"
      desktop={{ w: "460px" }}
      // The whole height, so the buttons stay in view above the on-screen keyboard.
      phone={{ maxH: "full" }}
      // The panel's padding already sets the handle off from the top edge.
      handleProps={{ mt: "0" }}
      data-mock-part="dialog"
    >
      <Box display="flex" alignItems="center" gap="2" data-mock-part="head">
        <Text flex="1" fontFamily="condensed" fontSize="lg" fontWeight="600">
          {title}
        </Text>
        <Button size="sm" emphasis="ghost" tone="muted" aria-label="Close" onClick={onClose}>
          <LuX aria-hidden />
        </Button>
      </Box>
      {starting && (
        <Box display="flex" justifyContent="center" py="6">
          <Spinner
            size="lg"
            color="tone.muted.fg"
            role="status"
            aria-label="Starting sign-in"
            data-mock-part="spinner"
          />
        </Box>
      )}
      {link && (
        <SignInSteps
          link={link}
          code={code}
          onCodeChange={setCode}
          onSubmit={submit}
          checking={checking}
          badCode={badCode}
          problem={problem ?? (badCode ? signIn?.problem : undefined)}
        />
      )}
      {success && (
        <>
          <SignInAccount email={signIn?.email} plan={signIn?.plan} />
          {signIn?.tickets_waiting && (
            <Text fontSize="sm" color="text.muted">
              Paused tickets start again by themselves.
            </Text>
          )}
        </>
      )}
      {failed && (
        <Text
          role="alert"
          fontSize="sm"
          color="tone.paused.fg"
          whiteSpace="pre-wrap"
          overflowWrap="anywhere"
          data-mock-part="problem"
        >
          {signIn?.reason}
        </Text>
      )}
      {expired && (
        <Text fontSize="sm" color="text.muted" data-mock-part="reason">
          A sign-in stays open for 15 minutes. Your login did not change.
        </Text>
      )}
      {locked && (
        <>
          <Text fontSize="sm" data-mock-part="instruction">
            {UNLOCK_INSTRUCTION}
          </Text>
          {message && (
            <Text role="alert" fontSize="sm" color="tone.paused.fg" overflowWrap="anywhere">
              {message}
            </Text>
          )}
          <Text fontSize="sm" color="text.muted">
            Claude cannot save a new login until then. {OLD_PASSWORD_HINT}
          </Text>
        </>
      )}
      {requestFailed && (
        <Text role="alert" color="tone.paused.fg" overflowWrap="anywhere">
          {problem}
        </Text>
      )}
      <Box display="flex" justifyContent="flex-end" gap="2" mt="2" data-mock-part="actions">
        {success ? (
          <Button onClick={onClose}>Done</Button>
        ) : (
          <>
            <Button
              emphasis="ghost"
              tone="muted"
              onClick={unsuccessful || locked ? onClose : cancel}
            >
              {unsuccessful || locked ? "Close" : "Cancel sign-in"}
            </Button>
            {locked && (
              <Button disabled={rechecking} onClick={check}>
                Check again
              </Button>
            )}
            {(unsuccessful || requestFailed) && <Button onClick={startAgain}>Start again</Button>}
            {link && (
              <Button disabled={!trimmed || checking || sending} onClick={submit}>
                {checking ? "Logging in…" : "Log in"}
              </Button>
            )}
          </>
        )}
      </Box>
    </BottomSheet>
  )
}
