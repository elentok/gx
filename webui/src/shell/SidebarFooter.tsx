import { Box, chakra, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { useEpicList } from "../epics/list"
import type { Workspace } from "../generated/server"
import { STATS_HREF } from "../hrefs"
import { GxMenu, type MenuEntry } from "../ui/menu/Menu"
import { Tray } from "../ui/tray/Tray"
import { LimitsTray } from "../usage/LimitsTray"
import { badgeLine, inWorkspace } from "../workspaces/followUpsBadge"
import { useDevice } from "../useWide"
import { FooterButton, interactiveStyle } from "./FooterButton"
import { hoverTint } from "./IconButton"
import { GearMenu } from "./GearMenu"
import { startNewChatDraft, startNewDesign } from "../design/newDesign"
import { openNewAgent } from "./newItemOpen"
import { useShell } from "./ShellContext"

const icon = (children: ReactNode) => (
  <svg
    width="20"
    height="20"
    viewBox="0 0 20 20"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.6"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden
  >
    {children}
  </svg>
)
const EpicsIcon = () =>
  icon(<path d="M3.5 3.5h5v5h-5zM11.5 3.5h5v5h-5zM3.5 11.5h5v5h-5zM11.5 11.5h5v5h-5z" />)
const StatsIcon = () => icon(<path d="M4 16V9M10 16V4M16 16v-5" />)
const PausedIcon = () => icon(<path d="M7 5v10M13 5v10" />)
const OfflineIcon = () =>
  icon(
    <path d="M3 3l14 14M5 9a7 7 0 0 1 4-2M15 9a7 7 0 0 0-2-1.5M8 12.5a3 3 0 0 1 4 0M10 16v.01" />,
  )

function FooterLink({
  href,
  label,
  badge,
  children,
}: {
  href: string
  label: string
  badge?: number
  children: ReactNode
}) {
  return (
    <FooterButton
      as="a"
      href={href}
      title={label}
      aria-label={badge ? `${label} · ${badge} ${badge === 1 ? "needs" : "need"} you` : label}
      badge={badge ? { tone: "waiting", text: badge } : undefined}
      {...interactiveStyle}
    >
      {children}
    </FooterButton>
  )
}

/** The Epics icon: a menu of the Epics page, the Archive and the open follow-ups per project, with the needs-you count as its badge. */
function EpicsMenu({ needsYou, workspace }: { needsYou: number; workspace?: string }) {
  const navigate = useNavigate()
  const shell = useShell()
  const conn = useConnectionContext()
  const { list } = useEpicList(undefined, conn)
  const go = (path: string) => () => {
    navigate(path)
    shell?.closeSliding()
  }
  const lines = inWorkspace(list?.follow_ups ?? [], workspace).map(badgeLine)
  const followUps: MenuEntry[] = lines.length
    ? [
        { kind: "separator" },
        {
          kind: "content",
          value: "follow-ups-heading",
          content: (
            <Text
              px="3"
              py="1"
              fontSize="xs"
              letterSpacing="0.08em"
              textTransform="uppercase"
              color="text.muted"
            >
              Follow-ups
            </Text>
          ),
        },
        ...lines.map(
          (l): MenuEntry => ({
            value: `follow-ups:${l.project}`,
            label: (
              <Box as="span" display="flex" alignItems="center" gap="3" minW="240px">
                <Text as="span" flex="1">
                  {l.project}
                </Text>
                <Text as="span" fontSize="xs" fontWeight="400" color="text.muted">
                  {l.text}
                </Text>
                <Text
                  as="span"
                  px="2"
                  borderRadius="full"
                  bg="surface"
                  borderWidth="1px"
                  borderColor="border"
                  fontSize="xs"
                >
                  {l.count}
                </Text>
              </Box>
            ),
            onSelect: () => {
              navigate(l.path, { state: l.state })
              shell?.closeSliding()
            },
          }),
        ),
      ]
    : []
  return (
    <GxMenu
      placement="top-end"
      trigger={
        <FooterButton
          title="Epics"
          aria-label={
            needsYou ? `Epics · ${needsYou} ${needsYou === 1 ? "needs" : "need"} you` : "Epics"
          }
          badge={needsYou ? { tone: "waiting", text: needsYou } : undefined}
          {...interactiveStyle}
        >
          <EpicsIcon />
        </FooterButton>
      }
      items={[
        {
          value: "epics",
          label: "Epics",
          hint: list?.epics?.length,
          inlineHint: true,
          onSelect: go("/epics"),
        },
        { value: "archive", label: "Archive", onSelect: go("/archive") },
        { value: "closed-chats", label: "Closed chats", onSelect: go("/closed-chats") },
        { value: "backlog", label: "Backlog", onSelect: go("/backlog") },
        { value: "one-offs", label: "One-offs", onSelect: go("/one-offs") },
        { value: "presentations", label: "Presentations", onSelect: go("/presentations") },
        { value: "initiatives", label: "Initiatives", onSelect: go("/initiatives") },
        { value: "projects", label: "Projects", onSelect: go("/projects") },
        { kind: "separator" },
        { value: "schedules", label: "Scheduled prompts", onSelect: go("/schedules") },
        ...followUps,
      ]}
    />
  )
}

/** One problem the status button reports: what it is, and why it appeared. */
interface Problem {
  key: string
  title: string
  detail: string
  tone: "paused" | "muted"
  icon: ReactNode
}

/** The one footer button for the paused and offline states. Its menu says why each one appeared, and links to the Stats page it replaces. */
function StatusMenu({ problems }: { problems: Problem[] }) {
  const navigate = useNavigate()
  const shell = useShell()
  if (problems.length === 0) return null
  const top = problems[0]
  const label = problems.map((p) => p.title).join("; ")
  const reasons: MenuEntry[] = problems.map((p) => ({
    value: p.key,
    label: (
      <Box as="span" display="flex" alignItems="center" gap="3" minW="240px" maxW="300px">
        <Box as="span" flex="none" color={`tone.${p.tone}.fg`}>
          {p.icon}
        </Box>
        <Box as="span" display="flex" flexDirection="column" whiteSpace="normal">
          <Text as="span">{p.title}</Text>
          <Text as="span" fontSize="xs" fontWeight="400" color="text.muted">
            {p.detail}
          </Text>
        </Box>
      </Box>
    ),
    onSelect: () => {},
  }))
  const items: MenuEntry[] = [
    ...reasons,
    { kind: "separator" },
    {
      value: "stats",
      label: "Stats and health",
      onSelect: () => {
        navigate(STATS_HREF)
        shell?.closeSliding()
      },
    },
  ]
  return (
    <GxMenu
      placement="top-end"
      trigger={
        <FooterButton
          title={label}
          aria-label={label}
          data-part="status"
          color={`tone.${top.tone}.fg`}
          cursor="pointer"
          {...hoverTint}
        >
          {top.icon}
        </FooterButton>
      }
      items={items}
    />
  )
}

export function SidebarFooter({
  onNewWorkspace = () => {},
  activeWorkspace,
}: {
  onNewWorkspace?: () => void
  activeWorkspace?: Workspace
}) {
  const conn = useConnectionContext()
  const { snapshot, connected } = useConnectionState(conn)
  const health = snapshot?.health
  const needsYou = snapshot?.needs_you_total ?? 0
  const desktop = useDevice() === "desktop"
  const candidates: (Problem | false)[] = [
    !connected && {
      key: "offline",
      title: "Disconnected from the server",
      detail: "The sidebar shows the last data it received. It reconnects on its own.",
      tone: "muted" as const,
      icon: <OfflineIcon />,
    },
    snapshot?.mode === "paused" && {
      key: "paused",
      title: "Server queue is paused",
      detail: "No new tickets start until the queue resumes.",
      tone: "paused" as const,
      icon: <PausedIcon />,
    },
  ]
  const problems = candidates.filter((p): p is Problem => !!p)
  return (
    <Box
      as="footer"
      data-part="sidebar-footer"
      flex="none"
      display="flex"
      flexDirection="column"
      gap="1"
      p="2"
      borderTopWidth="1px"
      borderColor="border"
    >
      <Box display="flex" alignItems="center" gap="1" flexWrap={desktop ? "nowrap" : "wrap"}>
        <GxMenu
          placement="top-start"
          trigger={
            <chakra.button
              type="button"
              h="34px"
              px="3"
              flex="none"
              whiteSpace="nowrap"
              borderRadius="control"
              bg="surface.raised"
              borderWidth="1px"
              borderColor="hairline"
              color="text"
              cursor="pointer"
              {...hoverTint}
            >
              + New
            </chakra.button>
          }
          items={[
            { value: "design", label: "New design", onSelect: () => void startNewDesign() },
            { value: "agent", label: "New chat", onSelect: openNewAgent },
            {
              value: "chat-draft",
              label: "New chat draft",
              onSelect: () => void startNewChatDraft(),
            },
            { kind: "separator" },
            { value: "workspace", label: "New workspace…", onSelect: onNewWorkspace },
          ]}
        />
        <Box flex="1" />
        <EpicsMenu needsYou={needsYou} workspace={activeWorkspace?.name} />
        {/* The row has no room for one more box, so the status button takes the Stats link's place while it shows. */}
        {problems.length === 0 && (
          <FooterLink href={STATS_HREF} label="Stats and health">
            <StatsIcon />
          </FooterLink>
        )}
        {health && <Tray health={health} connected={connected} />}
        <LimitsTray conn={conn} />
        <Box display="flex" alignItems="center" gap="1" flex="none" ml="auto">
          <StatusMenu problems={problems} />
          <GearMenu activeWorkspace={activeWorkspace} />
        </Box>
      </Box>
    </Box>
  )
}
