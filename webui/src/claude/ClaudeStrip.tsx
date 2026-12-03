import { Spinner } from "@chakra-ui/react"
import { useEffect } from "react"
import { LuLock, LuLogOut } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { ClaudeLoginStateKeychainLocked, ClaudeLoginStateLoggedOut } from "../generated/claudelogin"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import type { SignInApi } from "./api"
import { ExpiryStrip } from "./ExpiryStrip"
import { openClaudeSignIn } from "./signInOpen"
import { useClaudeCheck } from "./useClaudeCheck"

/** The one app-wide row for every Claude login notice. */
export function ClaudeStrip({ check }: { check?: SignInApi["check"] }) {
  const { snapshot } = useConnectionState(useConnectionContext())
  const login = snapshot?.claude_login
  // Its own component, so leaving the locked state unmounts it and drops the check's message.
  if (login?.state === ClaudeLoginStateKeychainLocked) return <LockedStrip check={check} />
  if (login?.state !== ClaudeLoginStateLoggedOut) {
    // The server sends a warning only while the login is not blocked.
    if (!login?.warning || !login.expires_at) return null
    return <ExpiryStrip warning={login.warning} end={login.expires_at} />
  }
  return (
    <Strip
      tone="paused"
      icon={<LuLogOut />}
      title="Claude is logged out"
      detail="Claude tickets are paused until you log in."
      part="logged-out"
      actions={
        <Button size="sm" tone="paused" onClick={openClaudeSignIn}>
          Log in to Claude
        </Button>
      }
    />
  )
}

function LockedStrip({ check }: { check?: SignInApi["check"] }) {
  const connection = useConnectionContext()
  const { check: recheck, pending, result, message } = useClaudeCheck(check)
  // The new login state comes from the snapshot, not from the result.
  useEffect(() => {
    if (result) connection.refresh()
  }, [result, connection])
  return (
    <Strip
      tone="paused"
      icon={<LuLock />}
      title="The keychain on the gx Mac is locked"
      detail="gx starts no new Claude tickets. On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”. The keychain may still use an old Mac password."
      problem={message}
      part="keychain"
      actions={
        <Button size="sm" tone="paused" disabled={pending} onClick={recheck}>
          {pending && <Spinner size="sm" />}
          Check again
        </Button>
      }
    />
  )
}
