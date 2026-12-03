import { useState } from "react"
import type { ClaudeCheckResult } from "../generated/claudelogin"
import { useWrite } from "../useWrite"
import { signInApi, type SignInApi } from "./api"

/** "Check again": the call, what it found, and the text to show for it. */
export function useClaudeCheck(call: SignInApi["check"] = signInApi.check) {
  const { run, pending, error } = useWrite()
  const [result, setResult] = useState<ClaudeCheckResult>()
  const check = () => {
    setResult(undefined)
    run(call, { onDone: setResult })
  }
  return { check, pending, result, message: error ?? result?.message }
}
