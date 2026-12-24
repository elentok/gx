import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { DesignPageMenu } from "../page/design/DesignPageMenu"
import { useRefetchOnLive } from "../design/useRefetchOnLive"
import { designSession, liveSessions } from "../design/view"
import { ActionRow, useEpicActions } from "../epic/EpicPage"
import { sliceOpenButtons } from "../epic/sliceButtons"
import { useEpicList, type FetchEpicList } from "../epics/list"
import type { EpicDetail } from "../generated/server"
import { archiveHref, epicHref, mapHref, routePath } from "../hrefs"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { slugOf } from "../slug"
import { Button } from "../ui/button/Button"
import { StarMark } from "../ui/Star"
import { useWide } from "../useWide"
import { postArchive } from "../workspaces/itemWriters"

/** Registry ids neither Map page menu lists. */
const HIDDEN_ACTIONS = ["view-map"]

interface HeaderProps {
  address: string
  detail: EpicDetail
  refetch: () => void
}

/** The header of a live map: the menu holds the Design's actions. */
export function LiveMapHeader({
  address,
  detail,
  refetch,
  fetchList,
}: HeaderProps & { fetchList?: FetchEpicList }) {
  const conn = useConnectionContext()
  const sessions = useConnectionState(conn).snapshot?.sessions ?? []
  const { list } = useEpicList(fetchList, conn)
  const live = liveSessions(address, sessions)
  const card = list?.epics?.find((e) => e.addresses?.[0] === address)
  useRefetchOnLive(live, refetch)
  const navigate = useNavigate()
  // The new entry can have a suffixed address, while the old address may name an older archived map.
  const archive = async (epic: string, opts: Parameters<typeof postArchive>[1]) => {
    const res = await postArchive(epic, opts)
    // The window's URL, not this render's: a server event can unmount this header before the answer.
    const onThisMap = [mapHref(address), mapHref(address, true)].includes(window.location.hash)
    if (!opts.dryRun && !res.refused && res.new_address && onThisMap)
      navigate(routePath(mapHref(res.new_address, true)), { replace: true })
    return res
  }
  return (
    <MapHeader
      address={address}
      detail={detail}
      href={epicHref}
      starred={card?.starred}
      menu={
        <DesignPageMenu
          address={address}
          name={slugOf(address)}
          // The card speaks for this page only while its active (first) address is this map.
          card={card}
          deletable={detail.deletable}
          shown={designSession(address, sessions)}
          live={live}
          onSelect={() => {}}
          writers={{ archive }}
          noChat
          hide={HIDDEN_ACTIONS}
        />
      }
    />
  )
}

/** The header of an archived map. It reads no epic list: an active epic can have the same address. */
export function ArchivedMapHeader({ address, detail, refetch }: HeaderProps) {
  const { menu } = useEpicActions(address, detail, undefined, refetch, HIDDEN_ACTIONS)
  return <MapHeader address={address} detail={detail} href={archiveHref} menu={menu} />
}

function MapHeader({
  address,
  detail,
  href,
  menu,
  starred,
}: {
  address: string
  detail: EpicDetail
  href: (address: string) => string
  menu: ReactNode
  /** Only the live header passes it: Archive clears the star. */
  starred?: boolean
}) {
  const navigate = useNavigate()
  const wide = useWide()
  const open = (label: string, target: string) => (
    <Button
      key={target + label}
      tone="muted"
      emphasis="secondary"
      onClick={() => navigate(href(target).slice(1))}
    >
      {label}
    </Button>
  )
  return (
    <Box data-mock-part="header">
      <PageHeader
        title={slugOf(address)}
        inline={starred ? <StarMark /> : undefined}
        icon={<PageIcon kind="design" />}
        subtitle="Map"
        actions={menu}
        meta={
          <Box data-mock-part="open-buttons">
            <ActionRow wide={wide}>
              {open("Open design", address)}
              {sliceOpenButtons(detail.slices ?? []).map((b) => open(b.label, b.address))}
            </ActionRow>
          </Box>
        }
      />
    </Box>
  )
}
