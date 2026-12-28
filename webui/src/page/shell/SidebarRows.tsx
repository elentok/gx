import { Box, chakra } from "@chakra-ui/react"
import { Fragment, useState, type ReactNode } from "react"
import { FaRegCircleCheck, FaRegCirclePlay } from "react-icons/fa6"
import { useLocation, useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../../connection"
import { useEpicList, type FetchEpicList } from "../../epics/list"
import { useFetched } from "../../useFetched"
import {
  fetchFollowUps as defaultFetchFollowUps,
  type FetchFollowUps,
} from "../../followups/followups"
import { FollowUpDefaultLimit, type FollowUpList } from "../../generated/followuplist"
import { JudgeRows } from "../../shell/JudgeRows"
import {
  agentNavId,
  buildSidebar,
  projectGroups,
  rowItemKind,
  rowNavId,
  viewOfWorkspace,
  type SidebarAgent,
  type SidebarRow,
  type SidebarStatus,
} from "../../workspaces/sidebarModel"
import type { Workspace } from "../../generated/server"
import { ItemMenu, liveOfDesign, type ItemRef } from "../workspaces/itemActions"
import { agentKindOf } from "../../actions/entity"
import { agentSection } from "../design/SessionControls"
import { useWide } from "../../useWide"
import { canManage } from "../../agents/sessionWrites"
import { useWorkspaces } from "../../workspaces/useActiveWorkspace"
import { ProgressRing } from "../../ui/progress-ring/ProgressRing"
import { MenuSlot } from "../../ui/Star"
import { CHAT_ATTR, NAV_ATTR } from "../../shell/SidebarKeys"
import { GROUP_ON_HOLD, GROUP_OTHER } from "../../select/selectModel"
import { SelectBox, useSidebarSelect } from "./SidebarSelect"
import { useAltHeld } from "../../shell/useShortcuts"

export const rowStyle = {
  display: "flex",
  alignItems: "center",
  gap: "2",
  minH: "34px",
  px: "3",
  textDecoration: "none",
  color: "inherit",
  _hover: { bg: "sidebar.hover" },
  // The ring is drawn by RowFrame so it covers the whole row, not just this link.
  "data-focus-ring": "none",
} as const

/** A status word with its tone; a judge row's Failed adds `paused`, which a card status never has. */
export type StatusWords = Omit<SidebarStatus, "tone"> & { tone: SidebarStatus["tone"] | "paused" }

export const statusColor = (status: StatusWords, dim?: boolean) =>
  dim || status.tone === "muted"
    ? "text.faint"
    : `tone.${status.tone === "ready" ? "running" : status.tone}.fg`

/** A two-line row's link: the minimum height and the padding make the 46px, not the text's line heights. */
export const twoLineRowStyle = { ...rowStyle, minH: "46px", py: "5px" } as const

/** The mock's row hook: `row-<project>-<slug of the title>`, `none` for no project, the slug cut at 28. */
const mockSlug = (title: string) =>
  title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 28)

export const rowMockPart = (project: string, title: string) =>
  `row-${project || "none"}-${mockSlug(title)}`

/** Mock capture refuses a repeated part name, so a later same-named row in `rows` gets `--2`, `--3`. */
function rowMockParts(rows: readonly { project: string; title: string }[]) {
  const seen = new Map<string, number>()
  return new Map(
    rows.map((r) => {
      const name = rowMockPart(r.project, r.title)
      const n = (seen.get(name) ?? 0) + 1
      seen.set(name, n)
      return [r, n === 1 ? name : `${name}--${n}`]
    }),
  )
}

const agentMockPart = (label: string) => `agent-${mockSlug(label)}`

function Status({ status, dim, fixed }: { status: StatusWords; dim?: boolean; fixed?: boolean }) {
  return (
    <Box
      as="span"
      fontSize="12px"
      title={status.title}
      color={statusColor(status, dim)}
      whiteSpace="nowrap"
      overflow="hidden"
      textOverflow="ellipsis"
      flexShrink={fixed ? 0 : undefined}
    >
      {status.words}
    </Box>
  )
}

/** A row's second line: the status, a dot and the project, each only when `line2` says so. The project takes the shrink. */
export function Line2({
  status,
  project,
  line2,
  dim,
  failed,
}: {
  status: StatusWords
  project: string
  line2: { status: boolean; project: boolean }
  dim?: boolean
  /** A project row's failed follow-ups: a red "N failed" leads the status. */
  failed?: number
}) {
  return (
    <Box
      as="span"
      display="flex"
      alignItems="center"
      gap="6px"
      fontSize="12px"
      lineHeight="16px"
      minH="16px"
    >
      {line2.status && !!failed && (
        <>
          <Status status={{ words: `${failed} failed`, tone: "paused" }} dim={dim} fixed />
          <Box as="span" aria-hidden="true" flexShrink={0} color="text.faint">
            ·
          </Box>
        </>
      )}
      {line2.status && <Status status={status} dim={dim} fixed />}
      {line2.status && line2.project && (
        <Box as="span" aria-hidden="true" flexShrink={0} color="text.faint">
          ·
        </Box>
      )}
      {line2.project && (
        <Box
          as="span"
          title={project}
          minW="0"
          color="text.faint"
          whiteSpace="nowrap"
          overflow="hidden"
          textOverflow="ellipsis"
        >
          {project}
        </Box>
      )}
    </Box>
  )
}

/** A row's text column: the ellipsized title over line 2. Card rows and judge rows share it. */
export function TwoLineText({
  title,
  bold,
  ...line2Props
}: { title: string; bold?: boolean } & React.ComponentProps<typeof Line2>) {
  return (
    <Box as="span" display="flex" flexDirection="column" flex="1 1 0" minW="0">
      <Box
        as="span"
        display="block"
        fontSize="14px"
        lineHeight="18px"
        overflow="hidden"
        textOverflow="ellipsis"
        whiteSpace="nowrap"
        fontWeight={bold ? "bold" : undefined}
      >
        {title}
      </Box>
      <Line2 {...line2Props} />
    </Box>
  )
}

/** The chat icon. While working, three dots inside the bubble bounce in turn (still under reduced motion). */
function ChatIcon({ working }: { working?: boolean }) {
  return (
    <Box
      as="span"
      display="grid"
      data-working={working ? "" : undefined}
      css={{
        "& circle": {
          transformBox: "fill-box",
          transformOrigin: "center",
          animation: "chatDot 1.2s ease-in-out infinite",
        },
        "& circle:nth-of-type(2)": { animationDelay: "0.15s" },
        "& circle:nth-of-type(3)": { animationDelay: "0.3s" },
        "@media (prefers-reduced-motion: reduce)": { "& circle": { animation: "none" } },
      }}
    >
      <svg
        width="26"
        height="26"
        viewBox="0 0 26 26"
        fill="none"
        stroke="var(--chakra-colors-chat)"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-label="Chat"
        role="img"
      >
        <path d="M5 7.5a2.5 2.5 0 0 1 2.5-2.5h11A2.5 2.5 0 0 1 21 7.5v7a2.5 2.5 0 0 1-2.5 2.5H12l-4 3.5V17h-.5A2.5 2.5 0 0 1 5 14.5v-7z" />
        {working && (
          <g data-testid="chat-dots" fill="var(--chakra-colors-chat)" stroke="none">
            <circle cx="9.5" cy="11" r="1.3" />
            <circle cx="13" cy="11" r="1.3" />
            <circle cx="16.5" cy="11" r="1.3" />
          </g>
        )}
      </svg>
    </Box>
  )
}

/** The Design draft icon: a dashed page outline in the Design purple. */
export function DraftIcon() {
  return (
    <Box as="span" display="grid">
      <svg
        width="26"
        height="26"
        viewBox="0 0 26 26"
        fill="none"
        stroke="var(--chakra-colors-kind-design-fg)"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-label="Design draft"
        role="img"
      >
        <rect x="5.5" y="4.5" width="15" height="17" rx="2.5" strokeDasharray="3 2.4" />
        <path d="M9 10h8M9 13.5h8M9 17h4" />
      </svg>
    </Box>
  )
}

/** The chat draft icon: a dashed page outline in the chat pink. */
export function ChatDraftIcon() {
  return (
    <Box as="span" display="grid">
      <svg
        width="26"
        height="26"
        viewBox="0 0 26 26"
        fill="none"
        stroke="var(--chakra-colors-chat)"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-label="Chat draft"
        role="img"
      >
        <rect x="5.5" y="4.5" width="15" height="17" rx="2.5" strokeDasharray="3 2.4" />
        <path d="M9 10h8M9 13.5h8M9 17h4" />
      </svg>
    </Box>
  )
}

function WrenchIcon({ status }: { status: SidebarStatus }) {
  return (
    <Box as="span" data-testid="fix-wrench" flex="none" display="grid" color={statusColor(status)}>
      <svg
        width="18"
        height="18"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-label="Fix agent"
        role="img"
      >
        <path d="M13.5 3a4 4 0 0 0-3.6 5.5L3.5 15a1.8 1.8 0 0 0 2.5 2.5l6.5-6.4A4 4 0 0 0 17 6.5l-2.5 2.5-2-.5-.5-2z" />
      </svg>
    </Box>
  )
}

/** The Triage icon: an inbox tray, coloured by status. */
function InboxIcon({ status }: { status: SidebarStatus }) {
  const working = status.tone === "running"
  return (
    <Box
      as="span"
      data-testid="triage-icon"
      data-working={working ? "" : undefined}
      flex="none"
      display="grid"
      color={statusColor(status)}
      css={{
        "& circle": {
          transformBox: "fill-box",
          transformOrigin: "center",
          animation: "inboxDrop 1.2s ease-in infinite",
        },
        "@media (prefers-reduced-motion: reduce)": { "& circle": { animation: "none" } },
      }}
    >
      <svg
        width="18"
        height="18"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-label="Triage"
        role="img"
      >
        <path d="M2.5 11.5l2.2-6.2A1.5 1.5 0 0 1 6.1 4.3h7.8a1.5 1.5 0 0 1 1.4 1l2.2 6.2" />
        <path d="M2.5 11.5v3.2a1.5 1.5 0 0 0 1.5 1.5h12a1.5 1.5 0 0 0 1.5-1.5v-3.2h-4.2a2.3 2.3 0 0 1-2.3 1.8h-2a2.3 2.3 0 0 1-2.3-1.8z" />
        {working && (
          <circle
            data-testid="triage-drop"
            cx="10"
            cy="6.5"
            r="1.4"
            fill="currentColor"
            stroke="none"
          />
        )}
      </svg>
    </Box>
  )
}

function Chevron({
  open,
  onToggle,
  label,
}: {
  open: boolean
  onToggle: () => void
  label: string
}) {
  return (
    <chakra.button
      type="button"
      data-chevron
      tabIndex={-1}
      aria-label={label}
      aria-expanded={open}
      onClick={onToggle}
      boxSize="16px"
      display="grid"
      placeItems="center"
      color="text.faint"
      cursor="pointer"
      flex="none"
    >
      <svg
        width="12"
        height="12"
        viewBox="0 0 12 12"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden
        style={{ transform: open ? "rotate(90deg)" : "none" }}
      >
        <path d="M4.5 2.5 8 6l-3.5 3.5" />
      </svg>
    </chakra.button>
  )
}

// A row's frame (the mock's `padding 0 6px 0 4px`): 3px edge, 4px left padding, the chevron cell, then the icon slot.
// The nested guide line sits in the icon column, 3px left of its centre so a Fix agent's wrench is not drawn over it.
// `left` on an absolute child is measured from the padding edge, so the 3px border is not counted.
export const CHEVRON_W = 20
const GUIDE_X = `calc(4px + ${CHEVRON_W}px + 13px - 3px - 0.75px)`

/** The frame both a top-level row and a nested agent row share: hover group, current background and edge. */
export function RowFrame({
  current,
  selected,
  children,
}: {
  current: boolean
  selected?: boolean
  children: ReactNode
}) {
  return (
    <Box
      className="group"
      data-gx-action="sidebar-row"
      data-selected={selected ? "" : undefined}
      position="relative"
      display="flex"
      alignItems="center"
      pl="1"
      pr="6px"
      bg={selected ? "sidebar.selected" : current ? "sidebar.current" : undefined}
      borderLeftWidth="3px"
      borderLeftColor={current ? "tone.running.fg" : "transparent"}
      borderRadius="control"
      css={{
        "&:has([data-nav]:focus-visible)": {
          boxShadow: "inset 0 0 0 2px {colors.tone.running.fg} !important",
        },
      }}
    >
      {children}
    </Box>
  )
}

/** The row's checkbox in select mode, in its own cell so the columns stay aligned. */
function RowCheck({ id, label }: { id: string; label: string }) {
  const sel = useSidebarSelect()
  return (
    <Box flex="none" display="flex" alignItems="center" pr="1">
      <SelectBox
        checked={sel.state.keys.includes(id)}
        label={`Select ${label}`}
        onToggle={() => sel.toggle(id)}
      />
    </Box>
  )
}

export function IconSlot({ children }: { children?: ReactNode }) {
  return (
    <Box
      data-testid="icon-slot"
      w="26px"
      flex="none"
      display="flex"
      alignItems="center"
      justifyContent="center"
    >
      {children}
    </Box>
  )
}

/** A nested agent row on the parent row's columns: empty chevron cell, icon slot (wrench for a Fix agent), title, status, menu slot. */
function AgentLink({
  agent,
  last,
  nested = true,
}: {
  agent: SidebarAgent
  last: boolean
  /** False under Other: no parent row, so no guide line. */
  nested?: boolean
}) {
  const current = agent.href === `#${useLocation().pathname}`
  const navigate = useNavigate()
  // A Queue agent is gx-driven: Copy ID only, no Agent block, and no select checkbox.
  const managed = canManage(agent.session)
  const wide = useWide()
  const sel = useSidebarSelect()
  const selecting = sel.state.on
  return (
    <RowFrame current={current} selected={selecting && sel.state.keys.includes(agent.id)}>
      {nested && (
        <Box
          data-testid="nested-guide"
          aria-hidden
          position="absolute"
          left={GUIDE_X}
          top="0"
          bottom={last ? "50%" : "0"}
          w="1.5px"
          bg="border"
        />
      )}
      <Box w={`${CHEVRON_W}px`} flex="none" />
      {selecting && managed && <RowCheck id={agent.id} label={agent.label} />}
      <chakra.a
        href={agent.href}
        {...{ [NAV_ATTR]: agentNavId(agent.id) }}
        aria-current={current ? "page" : undefined}
        {...rowStyle}
        flex="1"
        minW="0"
        px="0"
        minH="36px"
      >
        <IconSlot>
          {agent.fix ? (
            <WrenchIcon status={agent.status} />
          ) : (
            agent.session.flow === "triage" && <InboxIcon status={agent.status} />
          )}
        </IconSlot>
        <Box
          as="span"
          flex="1"
          minW="0"
          overflow="hidden"
          textOverflow="ellipsis"
          whiteSpace="nowrap"
          fontSize="13px"
          fontWeight={agent.unread ? "bold" : undefined}
        >
          {agent.label}
        </Box>
        <Status status={agent.status} />
      </chakra.a>
      <Box flex="none">
        <NumberedMenuSlot>
          <ItemMenu
            item={{
              key: agent.id,
              name: agent.label,
              kind: "chat",
              workspace: "",
              session: agent.session,
              // Nested agents are never plain chats: no Rename, Move, Switch model or Promote.
              agent: agentKindOf(agent.session) === "chat" ? "managed" : undefined,
            }}
            workspaces={[]}
            lead={managed ? agentSection(agent.session, wide) : undefined}
            onRemoved={() => current && navigate("/agents")}
          />
        </NumberedMenuSlot>
      </Box>
    </RowFrame>
  )
}

/**
 * The menu-button slot: the row's Alt+n number replaces the "..." button while Alt is held. Only this leaf watches Alt.
 * The menu stays mounted either way, so Alt never closes it or the dialogs it opened; only the trigger is hidden.
 * The button shows on its own row's hover (the row frame carries the "group" class), so a nested row and its parent never share one.
 */
function NumberedMenuSlot({
  number,
  starred,
  children,
}: {
  number?: number
  starred?: boolean
  children: ReactNode
}) {
  const showNumber = useAltHeld() && number !== undefined
  const over = showNumber && (
    <Box
      as="span"
      data-testid="row-number"
      position="absolute"
      inset="0"
      display="grid"
      placeItems="center"
      fontSize="12px"
      color="text.dim"
    >
      {number}
    </Box>
  )
  return (
    <MenuSlot starred={starred} over={over || undefined}>
      {children}
    </MenuSlot>
  )
}

function Row({
  row,
  mockPart,
  current,
  active,
  workspaces,
}: {
  row: SidebarRow
  mockPart?: string
  current: boolean
  active: string
  workspaces: Workspace[]
}) {
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()
  const nested = row.agents.length > 0
  const kind = rowItemKind(row.kind)
  const item: ItemRef = {
    key: row.key,
    name: row.title,
    kind,
    workspace: active,
    holdRefusal: row.holdRefusal,
    rebaseOffer: row.rebaseOffer,
    held: row.held,
    starred: row.starred,
    map: row.map,
    session: row.session,
    draft: row.draft,
    ...(kind === "design" ? liveOfDesign(row.sessions ?? []) : {}),
  }
  // The removed item's page is gone; leave it for the list, as the agent page does.
  const onRemoved = () => {
    if (current) navigate(kind === "draft" ? "/epics" : "/agents")
  }
  const sel = useSidebarSelect()
  const selecting = sel.state.on
  return (
    <li data-mock-part={mockPart}>
      <RowFrame current={current} selected={selecting && sel.state.keys.includes(row.key)}>
        <Box w={`${CHEVRON_W}px`} flex="none">
          {nested && (
            <Chevron
              open={open}
              onToggle={() => setOpen(!open)}
              label={`${open ? "Collapse" : "Expand"} ${row.title}`}
            />
          )}
        </Box>
        {selecting && <RowCheck id={row.key} label={row.title} />}
        <chakra.a
          href={row.href}
          {...{
            [NAV_ATTR]: rowNavId(row.key),
            ...(row.kind === "chat" ? { [CHAT_ATTR]: "" } : {}),
          }}
          aria-current={current ? "page" : undefined}
          {...twoLineRowStyle}
          flex="1"
          minW="0"
          px="0"
        >
          <IconSlot>
            {row.kind === "chat" ? (
              <ChatIcon working={row.status.tone === "running"} />
            ) : row.kind === "draft" ? (
              <DraftIcon />
            ) : row.kind === "chat-draft" ? (
              <ChatDraftIcon />
            ) : (
              <Box position="relative" flex="none">
                {row.status.tone === "ready" ? (
                  <Box data-testid="ready-icon" display="grid" color={statusColor(row.status)}>
                    <FaRegCirclePlay size={20} aria-hidden />
                  </Box>
                ) : row.status.tone === "done" ? (
                  <Box data-testid="merged-icon" display="grid" color={statusColor(row.status)}>
                    <FaRegCircleCheck size={20} aria-hidden />
                  </Box>
                ) : (
                  <ProgressRing
                    progress={row.ring ?? 0}
                    kind={row.kind}
                    size="sidebar"
                    tone={row.status.tone}
                    live={row.status.tone === "running"}
                    arc={row.arc}
                  />
                )}
                <Box
                  data-testid="kind-dot"
                  position="absolute"
                  right="-2px"
                  bottom="-2px"
                  boxSize="8px"
                  borderRadius="full"
                  borderWidth="1.5px"
                  borderColor="sidebar"
                  bg={`kind.${row.kind}.fg`}
                />
              </Box>
            )}
          </IconSlot>
          <TwoLineText
            title={row.title}
            bold={row.unread}
            status={row.status}
            project={row.project}
            line2={row.line2}
            dim={row.held}
          />
        </chakra.a>
        <Box flex="none">
          <NumberedMenuSlot number={row.number} starred={row.starred}>
            <ItemMenu item={item} workspaces={workspaces} onRemoved={onRemoved} roving />
          </NumberedMenuSlot>
        </Box>
      </RowFrame>
      {nested && open && (
        <Box as="ul" listStyleType="none" m="0" p="0">
          {row.agents.map((a, i) => (
            <li key={a.id} data-mock-part={agentMockPart(a.label)}>
              <AgentLink agent={a} last={i === row.agents.length - 1} />
            </li>
          ))}
        </Box>
      )}
    </li>
  )
}

/** A separator for a By project or By status group. */
export function GroupHeader({ title }: { title: string }) {
  return (
    <li role="presentation" data-part="group-header">
      <Box
        px="3"
        pt="3"
        pb="1"
        borderTopWidth="1px"
        borderColor="border"
        mt="1"
        fontSize="11px"
        letterSpacing="0.08em"
        textTransform="uppercase"
        color="text.muted"
      >
        {title}
      </Box>
    </li>
  )
}

function Section({
  id,
  group,
  title,
  children,
}: {
  id: string
  group: string
  title: string
  children: ReactNode
}) {
  const sel = useSidebarSelect()
  const open = !!sel.sectionOpen[group]
  const gs = sel.groupState(group)
  return (
    <li>
      <Box display="flex" alignItems="center" pr="3">
        {sel.state.on && (
          <Box pl="3" flex="none" display="flex">
            <SelectBox
              checked={gs === "all"}
              mixed={gs === "some"}
              label={`Select all in ${title}`}
              onToggle={() => sel.toggleGroup(group)}
            />
          </Box>
        )}
        <chakra.button
          type="button"
          {...{ [NAV_ATTR]: `section:${id}` }}
          aria-expanded={open}
          onClick={() => sel.setSectionOpen(group, !open)}
          display="flex"
          alignItems="center"
          gap="1"
          flex="1"
          px="3"
          minH="36px"
          color="text.dim"
          fontSize="12px"
          cursor="pointer"
        >
          <svg
            width="12"
            height="12"
            viewBox="0 0 12 12"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.6"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden
            style={{ transform: open ? "rotate(90deg)" : "none" }}
          >
            <path d="M4.5 2.5 8 6l-3.5 3.5" />
          </svg>
          {title}
        </chakra.button>
      </Box>
      {open && (
        <Box as="ul" listStyleType="none" m="0" p="0">
          {children}
        </Box>
      )}
    </li>
  )
}

// The sidebar body: the active workspace's rows, its collapsed On hold, then the global Other.
export function useSidebarModel(
  fetcher: FetchEpicList | undefined,
  active: string,
  followUps?: FollowUpList | null,
) {
  const conn = useConnectionContext()
  const { list } = useEpicList(fetcher, conn)
  const snapshot = useConnectionState(conn).snapshot
  if (!list?.epics) return undefined
  const view = viewOfWorkspace(snapshot?.workspaces?.find((w) => w.name === active))
  return buildSidebar({
    rows: list.epics,
    sessions: snapshot?.sessions ?? [],
    placements: snapshot?.placements ?? [],
    drafts: snapshot?.design_drafts,
    chatDrafts: snapshot?.chat_drafts,
    workspace: active,
    view,
    followUps: followUps ?? undefined,
  })
}

export function SidebarRows({
  fetcher,
  fetchFollowUps = defaultFetchFollowUps,
  active,
}: {
  fetcher?: FetchEpicList
  fetchFollowUps?: FetchFollowUps
  active: string
}) {
  const conn = useConnectionContext()
  const { workspaces } = useWorkspaces(conn)
  const pathname = useLocation().pathname
  // The Follow-ups page's fetch and cache entry for every project, so there is no second state rule.
  const { data: followUps } = useFetched(
    "follow-ups",
    () => fetchFollowUps(FollowUpDefaultLimit, ""),
    conn,
    { id: "" },
  )
  const model = useSidebarModel(fetcher, active, followUps)
  if (!model) return null
  const byProject = model.judges.some((j) => j.group !== undefined)
  const groups = byProject ? projectGroups(model) : []
  // In page order, so the first of a name on the page keeps the plain one.
  const parts = rowMockParts([
    ...(byProject
      ? groups.flatMap((g) => [...g.rows, ...g.judges])
      : [...model.rows, ...model.judges]),
    ...model.held,
  ])
  const renderRow = (r: SidebarRow) => (
    <Row
      row={r}
      mockPart={parts.get(r)}
      current={r.href === `#${pathname}`}
      active={active}
      workspaces={workspaces}
    />
  )
  return (
    <>
      {byProject ? (
        groups.map((g) => (
          <Fragment key={g.group}>
            <GroupHeader title={g.group} />
            {g.rows.map((r) => (
              <Fragment key={r.key}>{renderRow(r)}</Fragment>
            ))}
            <JudgeRows judges={g.judges} mockParts={parts} />
          </Fragment>
        ))
      ) : (
        <>
          {model.rows.map((r, i) => (
            <Fragment key={r.key}>
              {r.group !== undefined && r.group !== model.rows[i - 1]?.group && (
                <GroupHeader title={r.group} />
              )}
              {renderRow(r)}
            </Fragment>
          ))}
          {/* Under a status header they would read as part of the last group. */}
          {model.judges.length > 0 && model.rows.some((r) => r.group !== undefined) && (
            <GroupHeader title="Follow-ups" />
          )}
          <JudgeRows judges={model.judges} mockParts={parts} />
        </>
      )}
      {model.held.length > 0 && (
        <Section id="hold" group={GROUP_ON_HOLD} title={`On hold (${model.held.length})`}>
          {model.held.map((r) => (
            <Fragment key={r.key}>{renderRow(r)}</Fragment>
          ))}
        </Section>
      )}
      {model.other.length > 0 && (
        <Section id="other" group={GROUP_OTHER} title="Other">
          {model.other.map((a, i) => (
            <li key={a.id} data-mock-part={agentMockPart(a.label)}>
              <AgentLink agent={a} last={i === model.other.length - 1} nested={false} />
            </li>
          ))}
        </Section>
      )}
    </>
  )
}
