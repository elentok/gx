import { LuLogOut } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { ClaudeLoginStateLoggedOut } from "../generated/claudelogin"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import { openClaudeSignIn } from "./signInOpen"

/** The one app-wide row for every Claude login notice. */
export function ClaudeStrip() {
  const { snapshot } = useConnectionState(useConnectionContext())
  if (snapshot?.claude_login?.state !== ClaudeLoginStateLoggedOut) return null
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
