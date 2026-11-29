import { useNavigate } from "react-router"
import { RetroStateSkipped, type Retro, type RetroState } from "../generated/server"
import { ticketHref } from "../hrefs"
import { Button } from "../ui/button/Button"

export const retroStateWords: Record<RetroState, string> = {
  queued: "queued",
  running: "running",
  "needs-you": "needs you",
  done: "done",
  skipped: "skipped",
}

// Opens the Retro's ticket page. A skipped Retro has no ticket, so its button is disabled.
export function RetroButton({ label = "Retro", retro }: { label?: string; retro?: Retro }) {
  const navigate = useNavigate()
  if (!retro) return null
  return (
    <Button
      tone="muted"
      emphasis="secondary"
      disabled={retro.state === RetroStateSkipped}
      onClick={() => navigate(ticketHref(retro.address ?? "").slice(1))}
    >
      {`${label}: ${retroStateWords[retro.state]}`}
    </Button>
  )
}
