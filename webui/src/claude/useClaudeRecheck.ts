import { useEffect } from "react"
import { useConnectionContext } from "../connection"
import type { SignInApi } from "./api"
import { useClaudeCheck } from "./useClaudeCheck"

/** "Check again" on a live page: the new login state comes from the snapshot, not from the result. */
export function useClaudeRecheck(call?: SignInApi["check"]) {
  const connection = useConnectionContext()
  const recheck = useClaudeCheck(call)
  useEffect(() => {
    if (recheck.result) connection.refresh()
  }, [recheck.result, connection])
  return recheck
}
