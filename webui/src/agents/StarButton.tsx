import { Box } from "@chakra-ui/react"
import { useState, type Ref } from "react"
import { LuStar } from "react-icons/lu"
import type { Link } from "../generated/server"
import { Button } from "../ui/button/Button"
import { StarGlyph } from "../ui/Star"
import { showToast } from "../ui/toaster"
import { refusalText, writeErrorText } from "../useWrite"
import { postStarLink, postUnstarLink } from "./sessionWrites"

/** Stars and unstars a chat's links, one write per link at a time. */
export function useStarLinks(sessionId: string, refetch: () => void) {
  // Not `useWrite`: it runs one write at a time, and each star button has its own.
  const [pending, setPending] = useState<ReadonlySet<string>>(new Set())

  /** Returns whether the link is starred after the write. */
  const toggle = async ({ url, starred }: Link) => {
    setPending((urls) => new Set(urls).add(url))
    let now = starred
    try {
      const res = await (starred ? postUnstarLink : postStarLink)({ id: sessionId, url })
      if (res.refused) showToast({ type: "error", title: refusalText(res) })
      else now = !starred
    } catch (err) {
      showToast({ type: "error", title: writeErrorText(err) })
    }
    setPending((urls) => new Set([...urls].filter((u) => u !== url)))
    refetch()
    return now
  }

  return { pending, toggle }
}

export function StarButton({
  link,
  connected,
  off,
  onClick,
  ref,
}: {
  link: Link
  connected: boolean
  off: boolean
  onClick: () => void
  ref?: Ref<HTMLButtonElement>
}) {
  const verb = link.starred ? "Unstar" : "Star"
  return (
    // A link list row opens the link on any click inside it. A disabled button lets the click and
    // the hover through, so the wrapper takes both.
    <Box
      as="span"
      onClick={(e) => e.stopPropagation()}
      title={connected ? undefined : `Offline. ${verb} turns on when gx reconnects.`}
    >
      <Button
        emphasis="ghost"
        tone="muted"
        aria-label={`${verb} ${link.label || link.url}`}
        disabled={off}
        ref={ref}
        onClick={onClick}
      >
        {link.starred ? (
          <Box as="span" color="tone.waiting.fg">
            <StarGlyph />
          </Box>
        ) : (
          <LuStar />
        )}
      </Button>
    </Box>
  )
}
