import { Box, Portal, Spinner } from "@chakra-ui/react"
import { useCallback, useEffect, useRef, useState } from "react"
import { LuLink } from "react-icons/lu"
import type { Link, SessionChatResponse } from "../generated/server"
import { Menu, type ListRowData } from "../nav/JumpMenu"
import { useDismissLayer } from "../shell/useDismissLayer"
import { Button } from "../ui/button/Button"
import { useDevice } from "../useWide"
import { registerLinksOpener } from "./linksOpener"
import { StarButton, useStarLinks } from "./StarButton"

/** The chat header's "Links" button and the searchable list it opens. */
export function ChatLinks({
  sessionId,
  chat,
  notFound,
  refetch,
  connected,
  starredOnly,
}: {
  sessionId: string
  chat: SessionChatResponse | undefined
  notFound: boolean
  refetch: () => void
  connected: boolean
  /** The page hides the chat's old messages, so their links go too, except the starred ones. */
  starredOnly: boolean
}) {
  const [open, setOpen] = useState(false)
  const opener = useRef<HTMLElement>(null)
  const root = useRef<HTMLDivElement>(null)
  const phone = useDevice() === "phone"
  const { pending, toggle } = useStarLinks(sessionId, refetch)
  // The button to focus once it shows this state: a link that changes section gets a new node.
  const follow = useRef<{ url: string; starred: boolean }>(undefined)
  const show = useCallback(() => {
    follow.current = undefined
    opener.current = document.activeElement as HTMLElement | null
    setOpen(true)
  }, [])
  const close = useCallback(() => {
    setOpen(false)
    opener.current?.focus()
  }, [])
  useDismissLayer({ open, close, root, phone })
  useEffect(() => registerLinksOpener(show), [show])

  const toggleStar = async (l: Link) => {
    follow.current = { url: l.url, starred: await toggle(l) }
  }

  const row = (l: Link): ListRowData => {
    const title = l.label || l.url
    const off = !connected || pending.has(l.url)
    return {
      key: l.url,
      title,
      subtitle: l.label ? l.url.replace(/^https?:\/\//, "") : "",
      searchText: `${l.label} ${l.url}`,
      href: l.url,
      onSelect: () => window.open(l.url, "_blank", "noopener"),
      trailing: (
        <StarButton
          link={l}
          connected={connected}
          off={off}
          ref={(el: HTMLButtonElement | null) => {
            const to = follow.current
            if (!el || off || to?.url !== l.url || to.starred !== l.starred) return
            follow.current = undefined
            el.focus()
          }}
          onClick={() => void toggleStar(l)}
        />
      ),
    }
  }
  const links = (chat?.links ?? []).filter((l) => !starredOnly || l.starred)

  return (
    <>
      <Button emphasis="ghost" tone="muted" aria-label="Links" onClick={show}>
        <LuLink />
      </Button>
      {open && (
        // In the body: the header is hidden while a phone's keyboard is open, which the search box opens.
        <Portal>
          <Box ref={root} display="contents">
            <Menu
              sections={[
                { key: "starred", title: "Starred", rows: links.filter((l) => l.starred).map(row) },
                { key: "links", title: "Links", rows: links.filter((l) => !l.starred).map(row) },
              ]}
              label="Links"
              placeholder="Search links…"
              phone={phone}
              floating
              twoLine
              onClose={close}
              empty={
                chat || notFound ? (
                  "No links yet. Web addresses from the chat show up here."
                ) : (
                  <Box
                    display="flex"
                    justifyContent="center"
                    role="progressbar"
                    aria-label="Loading links"
                  >
                    <Spinner size="xl" borderWidth="3px" color="tone.muted.fg" />
                  </Box>
                )
              }
            />
          </Box>
        </Portal>
      )}
    </>
  )
}
