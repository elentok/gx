import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { DesignPageMenu } from "../design/DesignPageMenu"
import { useRefetchOnLive } from "../design/useRefetchOnLive"
import { designSession, liveSessions } from "../design/view"
import { ActionRow, useEpicActions } from "../epic/EpicPage"
import { useEpicList, type FetchEpicList } from "../epics/list"
import type { EpicDetail } from "../generated/server"
import { archiveHref, epicHref } from "../hrefs"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { slugOf } from "../slug"
import { Button } from "../ui/button/Button"
import { useWide } from "../useWide"

/** Registry ids neither Map page menu lists. */
const HIDDEN_ACTIONS: string[] = []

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
  useRefetchOnLive(live, refetch)
  return (
    <MapHeader
      address={address}
      detail={detail}
      href={epicHref}
      menu={
        <DesignPageMenu
          address={address}
          name={slugOf(address)}
          // The card speaks for this page only while its active (first) address is this map.
          card={list?.epics?.find((e) => e.addresses?.[0] === address)}
          deletable={detail.deletable}
          shown={designSession(address, sessions)}
          live={live}
          onSelect={() => {}}
          writers={{}}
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
}: {
  address: string
  detail: EpicDetail
  href: (address: string) => string
  menu: ReactNode
}) {
  const navigate = useNavigate()
  const wide = useWide()
  const open = (label: string, target: string) => (
    <Button tone="muted" emphasis="secondary" onClick={() => navigate(href(target).slice(1))}>
      {label}
    </Button>
  )
  return (
    <Box data-mock-part="header">
      <PageHeader
        title={slugOf(address)}
        icon={<PageIcon kind="design" />}
        subtitle="Map"
        actions={menu}
        meta={
          <Box data-mock-part="open-buttons">
            <ActionRow wide={wide}>
              {open("Open design", address)}
              {detail.impl_address && open("Open implementation epic", detail.impl_address)}
            </ActionRow>
          </Box>
        }
      />
    </Box>
  )
}
