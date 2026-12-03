import { Box, Spinner, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useRef, useState } from "react"
import { LuX } from "react-icons/lu"
import { useConnectionContext } from "../connection"
import {
  ClaudeSignInStateBadCode,
  ClaudeSignInStateChecking,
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

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** Draws the sign-in dialog while `openClaudeSignIn` has it open. Mounted once, in AppShell. */
export function SignInHost({ api = signInApi }: { api?: SignInApi }) {
  return useClaudeSignInOpen() ? <SignInDialog api={api} /> : null
}

// Closing unmounts this and so forgets the sign-in: it lives in memory only, as its link must not be stored.
function SignInDialog({ api }: { api: SignInApi }) {
  const [signIn, setSignIn] = useState<ClaudeSignIn>()
  const [problem, setProblem] = useState<string>()
  const [code, setCode] = useState("")
  const watched = useRef<string>(undefined)

  const request = useCallback(
    (call: () => Promise<ClaudeSignInResult>, onAnswer: (res: ClaudeSignInResult) => void) => {
      call().then(
        (res) => {
          setProblem(undefined)
          onAnswer(res)
        },
        (e: unknown) => setProblem(errorText(e)),
      )
    },
    [],
  )
  const start = useCallback(() => {
    setProblem(undefined)
    request(api.start, (res) => {
      watched.current = res.sign_in?.id
      setSignIn(res.sign_in)
    })
  }, [api, request])
  useEffect(start, [start])
  const read = useCallback(() => {
    if (!watched.current) return
    request(api.read, (res) => {
      if (res.sign_in?.id === watched.current) setSignIn(res.sign_in)
    })
  }, [api, request])
  useRefetchOnEvents(useConnectionContext(), read)
  const cancel = () => request(api.cancel, closeClaudeSignIn)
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
  const starting = !problem && (!signIn || state === ClaudeSignInStateStarting)
  const link = state === ClaudeSignInStateLink || checking || badCode ? signIn?.link : undefined

  // A ref, as a second press can land before the button is drawn disabled.
  const inFlight = useRef(false)
  const [sending, setSending] = useState(false)
  const trimmed = code.trim()
  const submit = async () => {
    if (!trimmed || checking || inFlight.current) return
    inFlight.current = true
    setSending(true)
    try {
      const res = await api.code(trimmed)
      // A refusal shows no text of its own: the sign-in as it is now says what happened.
      const now = res.refused ? await api.read() : res
      setProblem(undefined)
      const id = watched.current
      if (now.sign_in && now.sign_in.id === id) setSignIn(now.sign_in)
      else if (res.refused && id) {
        setSignIn({ id, state: ClaudeSignInStateFailed, reason: res.reason })
      }
    } catch (e) {
      setProblem(errorText(e))
    } finally {
      inFlight.current = false
      setSending(false)
    }
  }

  const title = success ? "Logged in to Claude" : failed ? "Login failed" : TITLE
  return (
    <BottomSheet
      label={title}
      onClose={closeClaudeSignIn}
      gap="3"
      desktop={{ w: "460px" }}
      data-mock-part="dialog"
    >
      <Box display="flex" alignItems="center" gap="2" data-mock-part="head">
        <Text flex="1" fontFamily="condensed" fontSize="lg" fontWeight="600">
          {title}
        </Text>
        <Button
          size="sm"
          emphasis="ghost"
          tone="muted"
          aria-label="Close"
          onClick={closeClaudeSignIn}
        >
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
      {problem && !link && (
        <Text role="alert" color="tone.paused.fg" overflowWrap="anywhere">
          {problem}
        </Text>
      )}
      <Box display="flex" justifyContent="flex-end" gap="2" mt="2" data-mock-part="actions">
        {success ? (
          <Button onClick={closeClaudeSignIn}>Done</Button>
        ) : (
          <>
            <Button emphasis="ghost" tone="muted" onClick={failed ? closeClaudeSignIn : cancel}>
              {failed ? "Close" : "Cancel sign-in"}
            </Button>
            {(failed || (problem && !link)) && <Button onClick={startAgain}>Start again</Button>}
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
