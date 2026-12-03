import { useEffect, useState } from "react"
import { LuClock } from "react-icons/lu"
import {
  ClaudeWarningPhaseBefore,
  ClaudeWarningPhaseToday,
  type ClaudeWarning,
} from "../generated/claudelogin"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import { formatShownDate } from "./shownDate"
import { openClaudeSignIn } from "./signInOpen"
import { readHide, writeHide } from "./warningHide"

/** The early warning that the Claude login ends soon. `end` is the login's end. */
export function ExpiryStrip({ warning, end }: { warning: ClaudeWarning; end: string }) {
  const [hide, setHide] = useState(readHide)
  useEffect(() => {
    if (!hide) return
    const timer = setTimeout(() => setHide(null), hide.until - Date.now())
    return () => clearTimeout(timer)
  }, [hide])

  // Only the server's "before" phase may be hidden, so the shown date ends any hide.
  const before = warning.phase === ClaudeWarningPhaseBefore
  if (before && hide?.end === end) return null

  const { title, detail } = copy(warning)
  return (
    <Strip
      tone="waiting"
      icon={<LuClock />}
      title={title}
      detail={detail}
      part="expires"
      onClose={before ? () => setHide(writeHide(end)) : undefined}
      actions={
        <Button size="sm" tone="waiting" onClick={openClaudeSignIn}>
          Log in again
        </Button>
      }
    />
  )
}

function copy({ phase, days_left, shown_date }: ClaudeWarning) {
  if (phase === ClaudeWarningPhaseBefore) {
    return {
      title: `Claude login may end in ${days_left} ${days_left === 1 ? "day" : "days"}`,
      detail: `Log in again before ${formatShownDate(shown_date)} so agents keep running.`,
    }
  }
  if (phase === ClaudeWarningPhaseToday) {
    return {
      title: "Claude login may end today",
      detail: "Log in again now so agents keep running.",
    }
  }
  return { title: "Claude login may have ended", detail: "Log in again so agents keep running." }
}
