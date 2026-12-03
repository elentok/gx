import { apiFetch } from "../apiFetch"
import { postJSON } from "../auth/http"
import type { ClaudeCheckResult, ClaudeSignInResult } from "../generated/claudelogin"
import { WriteError } from "../useWrite"

const BASE = "/v1/web/claude-login/sign-in/"

export interface SignInApi {
  /** Returns the open sign-in, or starts one. */
  start: () => Promise<ClaudeSignInResult>
  cancel: () => Promise<ClaudeSignInResult>
  read: () => Promise<ClaudeSignInResult>
  code: (code: string) => Promise<ClaudeSignInResult>
  /** "Check again": reads the login now. */
  check: () => Promise<ClaudeCheckResult>
}

// The answers carry the sign-in link, so nothing here may cache or store them.
export const signInApi: SignInApi = {
  start: () => postJSON(`${BASE}start`),
  cancel: () => postJSON(`${BASE}cancel`),
  read: async () => {
    const res = await apiFetch(BASE)
    if (!res.ok) throw new WriteError(`Request failed (HTTP ${res.status}).`)
    return res.json()
  },
  code: (code) => postJSON(`${BASE}code`, { code }),
  check: () => postJSON("/v1/web/claude-login/check"),
}
