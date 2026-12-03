import { Box, Spinner, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useRef, useState } from "react"
import { LuX } from "react-icons/lu"
import { useConnectionContext } from "../connection"
import {
  ClaudeSignInStateLink,
  ClaudeSignInStateStarting,
  type ClaudeSignIn,
  type ClaudeSignInResult,
} from "../generated/claudelogin"
import { useRefetchOnEvents } from "../refetch"
import { Button } from "../ui/button/Button"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { signInApi, type SignInApi } from "./api"
import { closeClaudeSignIn, useClaudeSignInOpen } from "./signInOpen"
import { SignInSteps } from "./SignInSteps"

const TITLE = "Log in to Claude"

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
        (e: unknown) => setProblem(e instanceof Error ? e.message : String(e)),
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

  const starting = !problem && (!signIn || signIn.state === ClaudeSignInStateStarting)
  const link = signIn?.state === ClaudeSignInStateLink ? signIn.link : undefined
  return (
    <BottomSheet
      label={TITLE}
      onClose={closeClaudeSignIn}
      gap="3"
      desktop={{ w: "460px" }}
      data-mock-part="dialog"
    >
      <Box display="flex" alignItems="center" gap="2" data-mock-part="head">
        <Text flex="1" fontFamily="condensed" fontSize="lg" fontWeight="600">
          {TITLE}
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
      {link && <SignInSteps link={link} code={code} onCodeChange={setCode} />}
      {problem && (
        <Text role="alert" color="tone.paused.fg" overflowWrap="anywhere">
          {problem}
        </Text>
      )}
      <Box display="flex" justifyContent="flex-end" gap="2" mt="2" data-mock-part="actions">
        <Button emphasis="ghost" tone="muted" onClick={cancel}>
          Cancel sign-in
        </Button>
        {problem && <Button onClick={start}>Start again</Button>}
        {link && <Button disabled={!code.trim()}>Log in</Button>}
      </Box>
    </BottomSheet>
  )
}
