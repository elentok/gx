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
  ClaudeSignInStateLink,
  ClaudeSignInStateStarting,
  ClaudeSignInStateSuccess,
  type ClaudeSignIn,
  type ClaudeSignInResult,
} from "../generated/claudelogin"
import { useRefetchOnEvents } from "../refetch"
import { Button } from "../ui/button/Button"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { signInApi, type SignInApi } from "./api"
import { SignInAccount } from "./SignInAccount"
import { closeClaudeSignIn, useClaudeSignInOpen } from "./signInOpen"
import { SignInSteps } from "./SignInSteps"

const TITLE = "Log in to Claude"

// A dialog that shows one of these keeps it, whatever later reads return.
const ENDED = new Set<string>([
  ClaudeSignInStateSuccess,
  ClaudeSignInStateFailed,
  ClaudeSignInStateExpired,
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
  useRefetchOnEvents(useConnectionContext(), read)
  // Any answer closes, "no-sign-in" included.
  const cancel = () => api.cancel().then(onClose, (e: unknown) => setProblem(errorText(e)))
  const startAgain = () => {
    watched.current = undefined
    setSignIn(undefined)
    setCode("")
    start()
  }

  const state = signIn?.state
  const checking = state === ClaudeSignInStateChecking
  const badCode = state === ClaudeSignInStateBadCode
  const success = state === ClaudeSignInStateSuccess
  const failed = state === ClaudeSignInStateFailed
  const expired = state === ClaudeSignInStateExpired
  const unsuccessful = failed || expired
  const starting = !problem && (!signIn || state === ClaudeSignInStateStarting)
  const link = state === ClaudeSignInStateLink || checking || badCode ? signIn?.link : undefined

  // A result outlives any later request, so its error is not shown.
  const requestFailed = !!problem && !link && !success && !unsuccessful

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
        : TITLE
  return (
    <BottomSheet
      label={title}
      onClose={onClose}
      gap="3"
      desktop={{ w: "460px" }}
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
        <Text fontSize="sm" color="text.muted">
          A sign-in stays open for 15 minutes. Your login did not change.
        </Text>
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
            <Button emphasis="ghost" tone="muted" onClick={unsuccessful ? onClose : cancel}>
              {unsuccessful ? "Close" : "Cancel sign-in"}
            </Button>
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
