import { Box } from "@chakra-ui/react"
import { useState } from "react"
import { toggleAfk } from "../afk"
import { type FetchCleanup, safeCount, useCleanupCount } from "../cleanup/cleanup"
import { copyText } from "../clipboard"
import { useConnectionContext, useConnectionState } from "../connection"
import {
  SortActivity,
  SortName,
  WorkspaceGroupNone,
  WorkspaceGroupProject,
  WorkspaceGroupStatus,
  type Workspace,
  type WorkspaceView,
} from "../generated/server"
import { CLEANUP_HREF, SETTINGS_HREF, TIPS_HREF } from "../hrefs"
import { forceRefresh } from "../pwa/forceRefresh"
import { CertLink, useCert } from "../auth/cert"
import { useInstall } from "../pwa/install"
import { useWorkerRegistration } from "../pwa/registerWorker"
import { RestartDialog } from "../restart/RestartDialog"
import { GxMenu, type MenuEntry } from "../ui/menu/Menu"
import { guarded } from "../ui/reportWriteFailure"
import { showToast } from "../ui/toaster"
import { postDevFrontend as defaultPostDevFrontend, useDev } from "../dev"
import { DevDetails } from "../dev/DevPopover"
import { DEV_LOOK } from "../dev/DevPill"
import { setBionicReading, useBionicReading } from "../bionicReading"
import { setViMode, useViMode } from "../vimode"
import { postWorkspace } from "../workspaces/postWorkspace"
import { viewOfWorkspace } from "../workspaces/sidebarModel"
import { FooterButton, interactiveStyle } from "./FooterButton"
import { InstallSheet } from "./InstallSheet"
import { useShell } from "./ShellContext"

interface Props {
  postDevFrontend?: (on: boolean) => Promise<void>
  postView?: (workspace: string, view: WorkspaceView) => Promise<unknown>
  /** The active workspace once it resolves; Sort & group stays disabled until then. */
  activeWorkspace?: Workspace
  fetchCleanup?: FetchCleanup
}

const GROUP_OPTIONS = [
  { value: WorkspaceGroupProject, label: "Project" },
  { value: WorkspaceGroupStatus, label: "Status" },
  { value: WorkspaceGroupNone, label: "No grouping" },
]

const SORT_OPTIONS = [
  { value: SortName, label: "Name" },
  { value: SortActivity, label: "Last activity" },
]

const defaultPostView = (workspace: string, view: WorkspaceView) =>
  postWorkspace("view", { name: workspace, view })

const copyVersion = async (build: string) => {
  const ok = await copyText(build, null)
  showToast(
    ok ? { type: "info", title: "Version copied" } : { type: "error", title: "Could not copy" },
  )
}

const versionEntries = (build: string): MenuEntry[] => [
  { kind: "separator" },
  {
    value: "version",
    label: (
      <Box
        as="span"
        color="text.faint"
        fontSize="12px"
        // A taller line box than the item's own text would make this row taller than its siblings.
        lineHeight="1"
        whiteSpace="nowrap"
        data-testid="server-build"
        data-mock-part="version-item"
      >
        gx {build}
      </Box>
    ),
    onSelect: () => void copyVersion(build),
  },
]

function DotsIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="currentColor" aria-hidden>
      <circle cx="10" cy="4.5" r="1.7" />
      <circle cx="10" cy="10" r="1.7" />
      <circle cx="10" cy="15.5" r="1.7" />
    </svg>
  )
}

// The app menu: the old top bar's menu, opened from the sidebar footer.
export function GearMenu({
  postDevFrontend = defaultPostDevFrontend,
  postView = defaultPostView,
  activeWorkspace,
  fetchCleanup,
}: Props) {
  const dev = useDev()
  const conn = useConnectionContext()
  const { snapshot, connected } = useConnectionState(conn)
  // Set as the menu opens, so a hidden tab asks for nothing.
  const [counting, setCounting] = useState(false)
  const { data: cleanup, source } = useCleanupCount(fetchCleanup, conn, counting)
  // A cached list may be from before the scan that is running now.
  const safe = cleanup && source === "network" ? safeCount(cleanup) : undefined
  const shell = useShell()
  const [restartOpen, setRestartOpen] = useState(false)
  const [sheetOpen, setSheetOpen] = useState(false)
  const install = useInstall()
  const registration = useWorkerRegistration()
  const { cert } = useCert()
  const afk = snapshot?.afk ?? false
  const viMode = useViMode()
  const bionicReading = useBionicReading()
  const devOn = dev.state !== "off"
  const toggle = (label: string, value: string, on: boolean, flip: () => void): MenuEntry => ({
    kind: "checkbox",
    value,
    label,
    checked: on,
    closeOnSelect: false,
    indicator: "switch",
    onCheckedChange: flip,
  })
  const sort = sortAndGroup(activeWorkspace, postView, toggle)
  const devDetails: MenuEntry = {
    kind: "submenu",
    value: "dev-details",
    label: "Dev details",
    hint: DEV_LOOK[dev.state]?.status,
    inlineHint: true,
    items: [
      {
        kind: "content",
        value: "dev-details-body",
        content: <DevDetails dev={dev} showOff={false} showHeader={false} />,
      },
    ],
  }
  const trustHint =
    registration.state === "failed" && registration.error === "SecurityError" && cert
  const installEntries: MenuEntry[] = trustHint
    ? [
        {
          kind: "content",
          value: "root-trust-hint",
          content: (
            <Box px="3" py="1.5" fontSize="sm" color="text.muted">
              Can't install: this browser doesn't trust gx.{" "}
              <CertLink href={cert.cer_path}>Install the certificate</CertLink>
            </Box>
          ),
        },
      ]
    : install.mode === "none"
      ? []
      : [
          {
            value: "install",
            label: "Install app",
            hint: install.mode === "prompt" && install.desktopCaption ? "Chrome / Edge" : undefined,
            inlineHint: true,
            onSelect: () =>
              install.mode === "prompt" ? void install.promptInstall() : setSheetOpen(true),
          },
        ]
  return (
    <>
      <GxMenu
        placement="top-end"
        onOpenChange={(open) => setCounting(open && document.visibilityState !== "hidden")}
        trigger={
          <FooterButton aria-label="Menu" title="Menu" {...interactiveStyle}>
            <DotsIcon />
          </FooterButton>
        }
        items={[
          toggle("AFK", "afk", afk, () => toggleAfk(afk)),
          toggle("Vi mode", "vimode", viMode, () => setViMode(!viMode)),
          toggle("Bionic reading", "bionic-reading", bionicReading, () =>
            setBionicReading(!bionicReading),
          ),
          ...(dev.has_checkout
            ? [toggle("Dev mode", "devmode", devOn, () => guarded(postDevFrontend(!devOn)))]
            : []),
          ...(devOn ? [devDetails] : []),
          sort,
          { kind: "separator" },
          {
            value: "restart",
            label: "Restart server",
            onSelect: () => setRestartOpen(true),
          },
          {
            value: "settings",
            label: "More settings...",
            onSelect: () => {
              window.location.hash = SETTINGS_HREF
              shell?.closeSliding()
            },
          },
          {
            value: "cleanup",
            label: <span data-mock-part="cleanup-entry">Cleanup</span>,
            hint: safe === undefined ? undefined : `${safe} safe`,
            inlineHint: true,
            onSelect: () => {
              window.location.hash = CLEANUP_HREF
              shell?.closeSliding()
            },
          },
          {
            value: "tips",
            label: "Tips",
            onSelect: () => {
              window.location.hash = TIPS_HREF
              shell?.closeSliding()
            },
          },
          { kind: "separator" },
          ...installEntries,
          {
            value: "force-refresh",
            label: "Force refresh",
            onSelect: () => void forceRefresh(connected),
          },
          ...(snapshot?.build ? versionEntries(snapshot.build) : []),
        ]}
      />
      {sheetOpen && (install.mode === "ios" || install.mode === "mac-safari") && (
        <InstallSheet mode={install.mode} onClose={() => setSheetOpen(false)} />
      )}
      {restartOpen && (
        <RestartDialog liveInstance={snapshot?.instance} onClose={() => setRestartOpen(false)} />
      )}
    </>
  )
}

const sectionHeading = (value: string, label: string): MenuEntry => ({
  kind: "content",
  value,
  content: (
    <Box
      px="3"
      pt="1.5"
      pb="0.5"
      fontSize="11px"
      fontWeight="700"
      letterSpacing="0.04em"
      textTransform="uppercase"
      color="text.muted"
    >
      {label}
    </Box>
  ),
})

// The per-workspace "Sort & group" submenu: On top switches, then Group by and Sort radios.
function sortAndGroup(
  workspace: Workspace | undefined,
  postView: (workspace: string, view: WorkspaceView) => Promise<unknown>,
  toggle: (label: string, value: string, on: boolean, flip: () => void) => MenuEntry,
): MenuEntry {
  if (!workspace)
    return { value: "sort", label: "Sort & group", disabled: true, onSelect: () => {} }
  const view = viewOfWorkspace(workspace)
  const save = (patch: Partial<WorkspaceView>) =>
    guarded(postView(workspace.name, { ...view, ...patch }))
  return {
    kind: "submenu",
    value: "sort",
    label: `Sort & group · ${workspace.name}`,
    inlineHint: true,
    items: [
      sectionHeading("on-top-heading", "On top"),
      toggle("Needs you", "on-top-needs-you", view.needs_you_on_top, () =>
        save({ needs_you_on_top: !view.needs_you_on_top }),
      ),
      toggle("Starred", "on-top-starred", view.starred_on_top, () =>
        save({ starred_on_top: !view.starred_on_top }),
      ),
      { kind: "separator" },
      sectionHeading("group-heading", "Group by"),
      {
        kind: "radio-group",
        value: "group-by",
        current: view.group,
        onValueChange: (group) => save({ group }),
        options: GROUP_OPTIONS,
      },
      { kind: "separator" },
      sectionHeading("sort-heading", "Sort"),
      {
        kind: "radio-group",
        value: "sort-order",
        current: view.sort,
        onValueChange: (sort) => save({ sort }),
        options: SORT_OPTIONS,
      },
    ],
  }
}
