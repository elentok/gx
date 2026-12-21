import { Box, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useMemo, useRef } from "react"
import { useLocation } from "react-router"
import { isActionable } from "../agents/rules"
import { useConnectionContext, useConnectionState } from "../connection"
import { useEpicList, isCurrent, type FetchEpicList } from "../epics/list"
import {
  CardKindDesign,
  CardKindImplementation,
  PlacementChat,
  PlacementEpic,
  PlacementOther,
  SectionFinished,
  SectionNeedsYou,
  SectionOnHold,
  SectionReadyToDesign,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type SessionInfo,
  type SessionPlacement,
  type Workspace,
} from "../generated/server"
import { ItemMenu, itemOfCard, type ItemRef } from "../workspaces/itemActions"
import { useConfirmRequest } from "../actions/confirmRequest"
import { liveSessions } from "../design/view"
import { useOnChange } from "../hooks"
import { agentHref, chatDraftHref, currentAddress, draftHref } from "../hrefs"
import { MenuSlot } from "../ui/Star"
import { ChatDraftIcon, DraftIcon } from "./SidebarRows"
import { epicRow, jumpText, Menu, type ListRowData, type ListSection } from "../nav/JumpMenu"
import { useWide } from "../useWide"
import {
  cardStatus,
  draftStatus,
  sessionStatus,
  type SidebarStatus,
} from "../workspaces/sidebarModel"
import { setJumpOpen, useJumpOpen } from "./jumpOpen"
import { useDismissLayer } from "./useDismissLayer"

const isCard = (r: EpicListRow) =>
  r.card_kind === CardKindDesign || r.card_kind === CardKindImplementation

// The slot is as wide as a ring or draft icon, so chat names line up with the other rows.
const dot = (
  <Box aria-hidden boxSize="26px" display="grid" placeItems="center" flex="none">
    <Box boxSize="control" borderRadius="full" bg="text.dim" />
  </Box>
)

function Words({ status }: { status: SidebarStatus }) {
  return (
    <Text
      as="span"
      fontSize="13px"
      flex="none"
      color={status.tone === "muted" ? "text.faint" : `tone.${status.tone}.fg`}
    >
      {status.words}
    </Text>
  )
}

/** Words, then the item's "..." menu when it has one. A click on the menu must not pick the row. */
function trailingOf(status: SidebarStatus, item: ItemRef | undefined, workspaces: Workspace[]) {
  return (
    <>
      <Words status={status} />
      {item && (
        <Box flex="none" onClick={(e) => e.stopPropagation()}>
          <MenuSlot starred={item.starred}>
            <ItemMenu item={item} workspaces={workspaces} modal />
          </MenuSlot>
        </Box>
      )}
    </>
  )
}

function agentRow(
  s: SessionInfo,
  where = "",
  item?: ItemRef,
  workspaces: Workspace[] = [],
): ListRowData {
  const name = s.name || s.ticket || s.id
  return {
    key: s.id,
    title: name,
    ...jumpText(name, s.project, where, s.ticket),
    href: agentHref(s.id),
    lead: dot,
    trailing: trailingOf(sessionStatus(s), item, workspaces),
  }
}

function draftRow(d: DesignDraftRow, where: string, workspaces: Workspace[]): ListRowData {
  const item: ItemRef = {
    key: d.member_key,
    name: d.label,
    kind: "draft",
    workspace: d.workspace,
    starred: d.starred,
    draft: d,
  }
  return {
    key: d.member_key,
    title: d.label,
    ...jumpText(d.label, d.project, where),
    href: draftHref(d.id),
    lead: <DraftIcon />,
    trailing: trailingOf(draftStatus(), item, workspaces),
  }
}

function chatDraftRow(d: ChatDraftRow, where: string, workspaces: Workspace[]): ListRowData {
  const item: ItemRef = {
    key: d.member_key,
    name: d.label,
    kind: "chat-draft",
    workspace: d.workspace,
    starred: d.starred,
  }
  return {
    key: d.member_key,
    title: d.label,
    ...jumpText(d.label, d.project, where),
    href: chatDraftHref(d.id),
    lead: <ChatDraftIcon />,
    trailing: trailingOf(draftStatus(), item, workspaces),
  }
}

export interface PaletteInput {
  rows: EpicListRow[]
  sessions: SessionInfo[]
  placements: SessionPlacement[]
  drafts?: DesignDraftRow[]
  chatDrafts?: ChatDraftRow[]
  workspaces?: Workspace[]
  workspace: string
  current: string
}

/**
 * The jump palette's sections. Empty filter: the active workspace's Designs, epics and chats, then
 * Needs you for the rest. The sections marked `hiddenUntilSearch` hold everything else.
 */
export function buildPalette({
  rows,
  sessions,
  placements,
  drafts = [],
  chatDrafts = [],
  workspaces = [],
  workspace,
  current,
}: PaletteInput): ListSection[] {
  const byId = new Map(sessions.map((s) => [s.id, s]))
  const placed = placements.flatMap((p) => {
    const s = byId.get(p.session)
    return s ? [{ p, s }] : []
  })
  const cards = rows.filter(isCard)
  const mine = (r: EpicListRow) => r.workspace === workspace
  const row = (r: EpicListRow, where?: string): ListRowData => {
    return {
      ...epicRow(r, isCurrent(r, current), where),
      trailing: trailingOf(cardStatus(r), cardItem(r), workspaces),
    }
  }
  // A Design's Stop ends its one live session, so the item carries that session and the count.
  const cardItem = (r: EpicListRow): ItemRef | undefined => {
    const item = itemOfCard(r)
    if (item?.kind !== "design") return item
    const live = liveSessions(r.address, sessions)
    return { ...item, liveSessions: live.length, session: live[0] }
  }
  const elsewhere = (r: EpicListRow) => (mine(r) ? undefined : r.workspace)
  const held = (r: EpicListRow) => r.section === SectionOnHold
  const staged = (r: EpicListRow) =>
    r.section === SectionReadyToDesign || r.section === SectionFinished
  const open = cards.filter((r) => !held(r) && !staged(r))

  const chats = placed.filter(({ p }) => p.kind === PlacementChat)
  const chatRow = ({ p, s }: { p: SessionPlacement; s: SessionInfo }) =>
    agentRow(
      s,
      p.workspace === workspace ? "" : (p.workspace ?? ""),
      p.workspace
        ? {
            key: s.id,
            name: s.name || s.ticket || s.id,
            kind: "chat",
            workspace: p.workspace,
            starred: p.starred,
            session: s,
          }
        : undefined,
      workspaces,
    )
  const epicName = (epic: string) =>
    cards.find((r) => r.address === epic || r.addresses?.includes(epic))?.name ?? epic

  // Starred rows leave their old section for the first one. A row's key is its card address, session id or member key.
  const starredIn = new Map<string, string>()
  for (const r of cards)
    if (itemOfCard(r)?.starred && r.workspace) starredIn.set(r.address, r.workspace)
  for (const { p, s } of chats) if (p.starred && p.workspace) starredIn.set(s.id, p.workspace)
  for (const d of [...drafts, ...chatDrafts])
    if (d.starred) starredIn.set(d.member_key, d.workspace)

  const sections: ListSection[] = [
    {
      key: "designs",
      title: "Designs",
      rows: open.filter((r) => mine(r) && r.card_kind === CardKindDesign).map((r) => row(r)),
    },
    {
      key: "design-drafts",
      title: "Design drafts",
      rows: drafts.filter((d) => d.workspace === workspace).map((d) => draftRow(d, "", workspaces)),
    },
    {
      key: "chat-drafts",
      title: "Chat drafts",
      rows: chatDrafts
        .filter((d) => d.workspace === workspace)
        .map((d) => chatDraftRow(d, "", workspaces)),
    },
    {
      key: "epics",
      title: "Epics",
      rows: open.filter((r) => mine(r) && r.card_kind !== CardKindDesign).map((r) => row(r)),
    },
    {
      key: "chats",
      title: "Chats",
      rows: chats.filter(({ p }) => p.workspace === workspace).map(chatRow),
    },
    {
      key: "needs-you",
      title: "Needs you elsewhere",
      rows: [
        ...open
          .filter((r) => !mine(r) && r.section === SectionNeedsYou)
          .map((r) => row(r, elsewhere(r))),
        ...chats.filter(({ p, s }) => p.workspace !== workspace && isActionable(s)).map(chatRow),
        ...placed
          .filter(({ p, s }) => p.kind === PlacementOther && isActionable(s))
          .map(({ s }) => agentRow(s)),
      ],
    },
    {
      key: "elsewhere",
      title: "Other workspaces",
      hiddenUntilSearch: true,
      rows: [
        ...open
          .filter((r) => !mine(r) && r.section !== SectionNeedsYou)
          .map((r) => row(r, elsewhere(r))),
        ...chats.filter(({ p, s }) => p.workspace !== workspace && !isActionable(s)).map(chatRow),
        ...drafts
          .filter((d) => d.workspace !== workspace)
          .map((d) => draftRow(d, d.workspace, workspaces)),
        ...chatDrafts
          .filter((d) => d.workspace !== workspace)
          .map((d) => chatDraftRow(d, d.workspace, workspaces)),
      ],
    },
    {
      key: "on-hold",
      title: "On hold",
      hiddenUntilSearch: true,
      rows: cards.filter(held).map((r) => row(r, elsewhere(r))),
    },
    {
      key: "ready-to-design",
      title: "Ready to design",
      hiddenUntilSearch: true,
      rows: cards
        .filter((r) => !held(r) && r.section === SectionReadyToDesign)
        .map((r) => row(r, elsewhere(r))),
    },
    {
      key: "finished",
      title: "Finished",
      hiddenUntilSearch: true,
      rows: cards
        .filter((r) => !held(r) && r.section === SectionFinished)
        .map((r) => row(r, elsewhere(r))),
    },
    {
      key: "agents",
      title: "Agents",
      hiddenUntilSearch: true,
      rows: [
        ...placed
          .filter(({ p }) => p.kind === PlacementEpic && !!p.epic)
          .map(({ p, s }) => agentRow(s, epicName(p.epic ?? ""))),
        ...placed
          .filter(({ p, s }) => p.kind === PlacementOther && !isActionable(s))
          .map(({ s }) => agentRow(s)),
      ],
    },
  ]
  if (starredIn.size === 0) return sections

  const order = [workspace, ...workspaces.map((w) => w.name).filter((n) => n !== workspace)]
  const rank = (ws: string) => {
    const i = order.indexOf(ws)
    return i < 0 ? order.length : i
  }
  const starred = sections
    .flatMap((s, si) => s.rows.map((r, ri) => ({ r, si, ri })))
    .filter(({ r }) => starredIn.has(r.key))
    .sort(
      (a, b) =>
        rank(starredIn.get(a.r.key) ?? "") - rank(starredIn.get(b.r.key) ?? "") ||
        a.si - b.si ||
        a.ri - b.ri,
    )
    .map(({ r }) => r)
  return [
    { key: "starred", title: "Starred", rows: starred },
    ...sections.map((s) => ({ ...s, rows: s.rows.filter((r) => !starredIn.has(r.key)) })),
  ]
}

/** Cmd/Ctrl+K on every page, in text fields too. A popover on tablet and desktop, a full screen on a phone. */
export function JumpPalette({ fetcher, active }: { fetcher?: FetchEpicList; active: string }) {
  const conn = useConnectionContext()
  const { list } = useEpicList(fetcher, conn)
  const snapshot = useConnectionState(conn).snapshot
  const pathname = useLocation().pathname
  const phone = !useWide()
  const open = useJumpOpen()
  const setOpen = setJumpOpen
  const root = useRef<HTMLDivElement>(null)
  const close = useCallback(() => setJumpOpen(false), [])
  const { isTop, hasLayer } = useDismissLayer({ open, close, root, phone })

  useEffect(() => () => setJumpOpen(false), [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        if (open ? isTop() : !hasLayer()) setOpen((o) => !o)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [open, isTop, hasLayer])

  const rows = list?.epics
  const sessions = snapshot?.sessions
  const placements = snapshot?.placements
  const workspaces = snapshot?.workspaces
  const drafts = snapshot?.design_drafts
  const chatDrafts = snapshot?.chat_drafts
  const current = currentAddress(pathname)
  const sections = useMemo(
    () =>
      buildPalette({
        rows: rows ?? [],
        sessions: sessions ?? [],
        placements: placements ?? [],
        drafts,
        chatDrafts,
        workspaces,
        workspace: active,
        current,
      }),
    [rows, sessions, placements, drafts, chatDrafts, workspaces, active, current],
  )
  // A confirm started from a row is a modal, so the palette steps aside before it opens.
  const confirming = useConfirmRequest() !== null
  useOnChange(confirming, (now) => {
    if (now) setOpen(false)
  })
  if (!open) return null
  return (
    <Box ref={root} display="contents" data-gx-action="jump-menu">
      <Menu
        sections={sections}
        label="Jump to"
        placeholder="Jump to…"
        phone={phone}
        twoLine
        floating
        onClose={() => setOpen(false)}
      />
    </Box>
  )
}
