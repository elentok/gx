import { Box, chakra, Text } from "@chakra-ui/react"
import { ARCHIVE_HREF } from "../hrefs"
import { HeaderLink } from "../page/HeaderLink"
import { useEffect, useRef, useState } from "react"
import { useLocation, useNavigate } from "react-router"
import { useOnChange } from "../hooks"
import { MissingBanner } from "../checks/MissingBanner"
import { SetupDialog } from "../checks/SetupDialog"
import { postSaveChecks, type SaveChecks } from "../checks/setup"
import { fetchChecksStatus, type FetchChecksStatus } from "../checks/status"
import { useConnectionContext, useConnectionState } from "../connection"
import { CardKindFollowUps, type SessionInfo, type Workspace } from "../generated/server"
import { useLatest } from "../hooks"
import { usePageKeys } from "../select/pageKeys"
import { rowOfCard, type SelectAction } from "../select/selectModel"
import { SidebarBulkActions } from "../shell/SidebarBulkActions"
import { SelectBar, useSelectApi, type SelectApi } from "../shell/SidebarSelect"
import { startNewDesign } from "../design/newDesign"
import { followUpsFocus } from "../workspaces/followUpsBadge"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { MultiFilter } from "../ui/multi-filter/MultiFilter"
import { TextBox } from "../ui/text-box/TextBox"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useWorkspaces } from "../workspaces/useActiveWorkspace"
import { EpicCard } from "./EpicCard"
import { useEpicList, type FetchEpicList } from "./list"
import { activeProjectFilter, readStoredProjects, writeStoredProjects } from "./storedProjects"
import { sectionsOf, type Section } from "./view"

const TICK_MS = 30_000

/** One page clock for every card's time label; it runs only while `active`. */
function usePageClock(active: boolean): number {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!active) return
    setNow(Date.now())
    const id = setInterval(() => setNow(Date.now()), TICK_MS)
    return () => clearInterval(id)
  }, [active])
  return now
}

/** No Stop or Remove: cards have no sessions to act on. */
const PAGE_ACTIONS: SelectAction[] = ["move", "hold", "unhold", "archive"]

function SectionBlock({
  section,
  now,
  open,
  workspaces,
  sessions,
  select,
  onToggle,
  onChanged,
}: {
  section: Section
  now: number
  open: boolean
  workspaces: Workspace[]
  sessions: SessionInfo[]
  select: SelectApi
  onToggle: () => void
  onChanged: () => void
}) {
  const id = `epics-${section.key}`
  return (
    <Box role="region" aria-labelledby={id} mt="6">
      <Box as="h2" id={id} m="0" mb="3">
        <Box
          as="button"
          display="flex"
          alignItems="center"
          gap="2"
          cursor="pointer"
          fontFamily="condensed"
          fontSize="24px"
          fontWeight="600"
          aria-expanded={open}
          onClick={onToggle}
        >
          <Box aria-hidden>{open ? "▾" : "▸"}</Box>
          <Box aria-hidden w="10px" h="10px" borderRadius="full" bg={`tone.${section.tone}.fg`} />
          {section.title}
          <Text as="span" color="text.muted">
            {section.rows.length}
          </Text>
        </Box>
      </Box>
      {open && (
        <Box
          display="grid"
          gap="20px"
          gridTemplateColumns="repeat(auto-fill, minmax(min(100%, 360px), 1fr))"
        >
          {section.rows.map((r) => (
            <EpicCard
              key={r.address}
              row={r}
              now={now}
              workspaces={workspaces}
              sessions={sessions}
              onChanged={onChanged}
              select={
                select.state.on && rowOfCard(r).selectable
                  ? {
                      checked: select.state.keys.includes(r.address),
                      onToggle: () => select.toggle(r.address),
                    }
                  : undefined
              }
            />
          ))}
        </Box>
      )}
    </Box>
  )
}

export function EpicsPage({
  fetchList,
  fetchChecks = fetchChecksStatus,
  saveChecks = postSaveChecks,
}: {
  fetchList?: FetchEpicList
  fetchChecks?: FetchChecksStatus
  saveChecks?: SaveChecks
}) {
  const conn = useConnectionContext()
  const sessions = useConnectionState(conn).snapshot?.sessions ?? []
  const { list, failed, source, retry } = useEpicList(fetchList, conn)
  useFetchedReady({ failed, source }, list?.epics.length === 0)
  // A failed read shows no banner: it is not worth an error state.
  const { data: checks, retry: rereadChecks } = useFetched("checks", fetchChecks, conn)
  const [bannerHidden, setBannerHidden] = useState(false)
  const [settingUp, setSettingUp] = useState<string>()
  const [query, setQuery] = useState("")
  const [toggled, setToggled] = useState<Set<string>>(new Set())
  const [workspace, setWorkspace] = useState<string>()
  const { workspaces } = useWorkspaces(conn)
  const [storedProjects, setStoredProjects] = useState(readStoredProjects)
  const now = usePageClock((list?.epics ?? []).some((e) => e.time_kind && e.time_start))
  const searching = query.trim() !== ""
  // Every project, even one with no epics yet; the epics' own projects cover an older server.
  const projects = [
    ...new Set([...(list?.projects ?? []), ...(list?.epics ?? []).map((e) => e.project)]),
  ].sort()
  const filterProjects = activeProjectFilter(storedProjects, projects)
  const missing = (checks?.projects ?? []).filter(
    (p) => p.missing && (filterProjects === undefined || filterProjects.includes(p.project)),
  )
  const setupProject = checks?.projects.find((p) => p.project === settingUp)
  // The choice lives in this page's state only; a workspace that is gone acts as "All workspaces".
  const filterWorkspace = workspaces.some((w) => w.name === workspace) ? workspace : undefined
  const sections = list
    ? sectionsOf(
        list.epics,
        query,
        list.recently_finished,
        filterProjects,
        filterWorkspace,
        list.follow_ups,
      )
    : []
  const shown = sections.filter((s) => s.rows.length > 0)
  const chooseProjects = (chosen: string[]) => {
    setStoredProjects(chosen)
    writeStoredProjects(chosen)
  }
  // A filter match opens a collapsed section; without one, the toggle flips the default.
  const isOpen = (s: Section) => searching || s.collapsedByDefault === toggled.has(s.key)
  const toggle = (key: string) =>
    setToggled((t) => {
      const next = new Set(t)
      if (!next.delete(key)) next.add(key)
      return next
    })
  // This page's own select mode: it ends with the page, unlike the sidebar's. Cards in a collapsed section are not visible to Select all.
  const selectRows = shown.flatMap((s) => s.rows.map((r) => rowOfCard(r, isOpen(s))))
  const names = new Map(shown.flatMap((s) => s.rows.map((r) => [r.address, r.name] as const)))
  const select = useSelectApi(selectRows, names, !!list)
  const area = useRef<HTMLDivElement>(null)
  usePageKeys(area, select)
  // Route state `focus` names a card (the sidebar's follow-ups popover): open its section once, then scroll to it.
  const location = useLocation()
  const navigate = useNavigate()
  const focus = (location.state as { focus?: string } | null)?.focus
  // A one-time note from the page that sent us here (a removed draft). It is kept in state, then cleared from the history entry so a reload does not show it again.
  const [note] = useState(() => (location.state as { note?: string } | null)?.note)
  // Latest-value refs let the effect run once on arrival without listing them as dependencies.
  const arrival = useLatest({ navigate, pathname: location.pathname, note, focus })
  useEffect(() => {
    const { navigate, pathname, note, focus } = arrival.current
    // A late effect must not override a newer navigation. An empty hash is a memory router.
    const here = window.location.hash.split("?")[0]
    if (note && (here === "" || here === "#/epics"))
      navigate(pathname, { replace: true, state: { focus } })
  }, [])
  const focused = useRef<string | undefined>(undefined)
  const [scrollTo, setScrollTo] = useState<string>()
  useEffect(() => {
    if (!focus || !list || focused.current === focus) return
    const row = list.epics.find(
      (e) => e.card_kind === CardKindFollowUps && followUpsFocus(e.project) === focus,
    )
    if (!row) return
    focused.current = focus
    const section = sections.find((s) => s.key === row.section)
    if (section?.collapsedByDefault) setToggled((t) => new Set(t).add(section.key))
    setScrollTo(focus)
  }, [focus, list, sections])
  // A section opening or the list changing can add the card, so they re-run the lookup.
  useOnChange([scrollTo, toggled, list], () => {
    if (!scrollTo) return
    const card = [...document.querySelectorAll("[data-focus]")].find(
      (el) => el.getAttribute("data-focus") === scrollTo,
    )
    if (!card) return
    card.scrollIntoView?.({ block: "center" })
    setScrollTo(undefined)
  })
  const newDesign = (
    <Button
      emphasis="main"
      flexShrink="0"
      whiteSpace="nowrap"
      onClick={() => void startNewDesign()}
    >
      New design
    </Button>
  )
  const hasEpics = !!list && list.epics.length > 0

  return (
    <DetailPage title={{ kind: "Epics" }}>
      <Box ref={area} data-mock-part="page">
        <PageHeader
          title="Epics"
          icon={<PageIcon kind="epics" />}
          subtitle={
            list ? `${list.epics.length} ${list.epics.length === 1 ? "epic" : "epics"}` : undefined
          }
          actions={
            <>
              <HeaderLink href={ARCHIVE_HREF}>Archive</HeaderLink>
              {hasEpics && !select.state.on && (
                <Button
                  emphasis="secondary"
                  flexShrink="0"
                  whiteSpace="nowrap"
                  onClick={select.enter}
                >
                  Select
                </Button>
              )}
              {hasEpics && newDesign}
            </>
          }
        />
        {note && (
          <Text role="status" fontSize="sm" color="text.dim" mt="3">
            {note}
          </Text>
        )}
        <Box display="flex" alignItems="center" gap="4" mt="4">
          <TextBox
            kind="search"
            name="epics-filter"
            label="Filter epics"
            hideLabel
            placeholder="Filter epics"
            maxW="320px"
            flex="1"
            minW="0"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") setQuery("")
            }}
          />
          {projects.length > 1 && (
            <MultiFilter
              name="Project"
              plural="projects"
              options={projects}
              selected={filterProjects ?? []}
              onChange={chooseProjects}
            />
          )}
          {workspaces.length > 1 && (
            <chakra.select
              aria-label="Workspace"
              value={filterWorkspace ?? ""}
              onChange={(e) => setWorkspace(e.target.value)}
              bg="surface"
              borderWidth="1px"
              borderColor="border"
              borderRadius="control"
              px="3"
              h="40px"
              fontSize="16px"
              flexShrink="0"
              cursor="pointer"
            >
              <option value="">All workspaces</option>
              {workspaces.map((w) => (
                <option key={w.name} value={w.name}>
                  {w.name}
                </option>
              ))}
            </chakra.select>
          )}
        </Box>
        {select.state.on && (
          <SelectBar sel={select} sticky>
            <SidebarBulkActions sel={select} shown={PAGE_ACTIONS} />
          </SelectBar>
        )}
        {!bannerHidden && (
          <MissingBanner
            missing={missing}
            onSetUp={setSettingUp}
            onDismiss={() => setBannerHidden(true)}
          />
        )}
        {failed ? (
          <Box mt="6" display="flex" alignItems="center" gap="3">
            <Text color="text.muted">Could not load epics</Text>
            <Button emphasis="ghost" onClick={retry}>
              Retry
            </Button>
          </Box>
        ) : !list ? (
          <FullScreenLoader label="Loading epics" />
        ) : list.epics.length === 0 ? (
          <EmptyState title="No epics yet.">{newDesign}</EmptyState>
        ) : shown.length === 0 ? (
          <EmptyState title="No match" />
        ) : (
          shown.map((s) => (
            <SectionBlock
              key={s.key}
              section={s}
              now={now}
              open={isOpen(s)}
              workspaces={workspaces}
              sessions={sessions}
              select={select}
              onToggle={() => toggle(s.key)}
              onChanged={retry}
            />
          ))
        )}
        {setupProject && (
          <SetupDialog
            project={setupProject}
            save={saveChecks}
            onSaved={rereadChecks}
            onClose={() => setSettingUp(undefined)}
          />
        )}
      </Box>
    </DetailPage>
  )
}
