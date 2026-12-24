import { Spinner } from "@chakra-ui/react"
import type { ComponentProps } from "react"
import { Button } from "../../ui/button/Button"
import { openClaudeSignIn } from "../../claude/signInOpen"
import type { ClaudeFix } from "../../claude/useClaudeGate"
import type { useClaudeRecheck } from "../../claude/useClaudeRecheck"

/** The button that gets past a blocked Claude login. The caller holds the recheck, so it can place the message. */
export function ClaudeFixButton({
  fix,
  recheck,
  disabled,
  ...look
}: {
  fix: ClaudeFix
  recheck: ReturnType<typeof useClaudeRecheck>
} & Pick<ComponentProps<typeof Button>, "disabled" | "emphasis" | "size">) {
  const checking = fix === "check" && recheck.pending
  return (
    <Button
      type="button"
      emphasis="secondary"
      {...look}
      disabled={disabled || checking}
      onClick={fix === "login" ? openClaudeSignIn : recheck.check}
    >
      {checking && <Spinner size="sm" />}
      {fix === "login" ? "Log in to Claude" : "Check again"}
    </Button>
  )
}
