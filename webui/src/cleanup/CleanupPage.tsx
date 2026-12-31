import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { tildePath } from "../agents/homePath"
import type { FetchDefaultHarnesses } from "../agents/newSession"
import { isExited } from "../agents/sessionWrites"
import { useProjectClaudeGate } from "../claude/useClaudeGate"
import { useConnectionContext, useConnectionState } from "../connection"
import { useOnChange } from "../hooks"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { SectionHeading } from "../page/SectionHeading"
import { Button } from "../ui/button/Button"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useFetchedReady } from "../useReady"
import { useCoarsePointer } from "../useWide"
import { useWrite } from "../useWrite"
import { CleanBar } from "./CleanBar"
import { CleanConfirm } from "./CleanConfirm"
import {
  cleanRequest,
  isTicked,
  KINDS,
  pick,
  postClean as defaultClean,
  postCleanup as defaultPost,
  startCleanupScan,
  useCleanup,
  VERDICTS,
  type CleanupJob,
  type CleanupRow,
  type FetchCleanup,
  type Picked,
  type PostClean,
  type PostCleanup,
  type StartCleanupScan,
  type Ticks,
} from "./cleanup"
import { KindCard, type CardView } from "./KindCard"
import { Notice } from "./Notice"
import { Pill } from "./Pill"
import { ProjectNotices } from "./ProjectNotices"
import type { SetTicks } from "./TickBox"

const cardKey = (row: { verdict: string; kind: string }) => `${row.verdict}:${row.kind}`

const resultText = ({ removed, stayed }: CleanupJob) =>
  `Removed ${removed} ${removed === 1 ? "item" : "items"}.` +
  (stayed.length ? ` ${stayed.length} stayed, each says why below.` : "")

function AgentRunning({ project, chat }: { project: string; chat?: string }) {
  return (
    <Box display="flex" alignItems="center" gap="2">
      <Pill tone="waiting" size="sm">{`Agent running on ${project}`}</Pill>
      {chat && (
        <Button asChild size="sm" emphasis="ghost" tone="running">
          <Link to={`/agents/${chat}`}>Open its chat</Link>
        </Button>
      )}
    </Box>
  )
}

/** A component, so that each project asks for its own gate. */
function AgentStart({
  project,
  fetchDefaults,
  pending,
  onStart,
}: {
  project: string
  fetchDefaults?: FetchDefaultHarnesses
  pending: boolean
  onStart: () => void
}) {
  const gate = useProjectClaudeGate(project, fetchDefaults)
  return (
    <Box display="flex" flexWrap="wrap" alignItems="center" gap="2">
      <Button size="sm" emphasis="secondary" disabled={pending || !!gate} onClick={onStart}>
        Ask an agent about {project}
      </Button>
      {/* The wrapper keeps the note beside the button: alone it fills the row and aligns right. */}
      {gate && (
        <Box>
          <ClaudeGateNote gate={gate} />
        </Box>
      )}
    </Box>
  )
}

export function CleanupPage({
  fetchCleanup,
  postCleanup = defaultPost,
  postClean = defaultClean,
  startScan = startCleanupScan,
  fetchDefaults,
}: {
  fetchCleanup?: FetchCleanup
  postCleanup?: PostCleanup
  postClean?: PostClean
  startScan?: StartCleanupScan
  fetchDefaults?: FetchDefaultHarnesses
}) {
  // The rows show the last results at once, so a scan that fails to start has nothing to report.
  useEffect(() => {
    void startScan().catch(() => {})
  }, [startScan])
  const conn = useConnectionContext()
  const snapshot = useConnectionState(conn).snapshot
  const sessions = snapshot?.sessions
  const coarse = useCoarsePointer()
  const [params, setParams] = useSearchParams()
  const project = params.get("project") ?? ""
  const { data, failed, source, retry } = useCleanup(fetchCleanup, conn)
  const [ticks, setTicks] = useState<Ticks>({})
  const [cards, setCards] = useState<Record<string, CardView>>({})
  const { run, pending } = useWrite()
  // The copy taken on open: what the dialog shows is what it sends, whatever a later read says.
  const [confirming, setConfirming] = useState<Picked[] | null>(null)
  const clean = useWrite()

  const job = data?.job
  const running = job?.running ? job : undefined
  const result = job && !job.running ? job : undefined
  const refusals = Object.fromEntries(result?.stayed.map((s) => [s.id, s.reason]) ?? [])
  // The count of cleans is in the key, as the same rows may be refused twice in a row.
  const [cleans, setCleans] = useState(0)
  useOnChange(
    `${cleans}\n${Object.keys(refusals).join("\n")}`,
    () => {
      const refused = data?.rows.filter((r) => r.id in refusals) ?? []
      if (refused.length === 0) return
      // An own tick of false, so the default ticks leave the row alone from now on.
      setTicks((t) => ({ ...t, ...Object.fromEntries(refused.map((r) => [r.id, false])) }))
      // A card the Person closed before opens again for its refusal.
      setCards((c) => ({
        ...c,
        ...Object.fromEntries(
          refused.map((r) => [cardKey(r), { ...c[cardKey(r)], open: undefined }]),
        ),
      }))
    },
    { immediate: true },
  )

  // Only the page that pressed the button follows the job with its focus.
  const [follow, setFollow] = useState<"progress" | "result">()
  const progressRef = useRef<HTMLParagraphElement>(null)
  const resultRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!follow || !job) return
    if (!job.running) {
      resultRef.current?.focus()
      setFollow(undefined)
    } else if (follow === "progress") {
      progressRef.current?.focus()
      setFollow("result")
    }
  }, [follow, job])

  const shown = (p: string) => !project || p === project
  const rows = data?.rows.filter((r) => shown(r.project)) ?? []
  const projects = data?.projects.filter((p) => shown(p.project)) ?? []
  // A refused row may be gone from the list, or filtered out, so its reason has no row to sit on.
  const rowless = result?.stayed.filter((s) => !rows.some((r) => r.id === s.id)) ?? []
  // Each project's live cleanup agent, by its ticket.
  const agents = new Map(
    projects.flatMap((p) => (p.agent_ticket ? [[p.project, p.agent_ticket]] : [])),
  )
  const chatOf = (ticket: string) => sessions?.find((s) => s.ticket === ticket && !isExited(s))?.id
  // A row id is `project:kind:name`, and a chat's name there is its session id.
  const stayedLabel = (id: string) => {
    const [p, kind, ...rest] = id.split(":")
    const name = rest.join(":")
    const chat = kind === "chat" ? sessions?.find((s) => s.id === name) : undefined
    return `${chat?.name || tildePath(name, snapshot?.home)} (${p})`
  }
  // No data: not one project has a result yet, whichever one is chosen.
  const loading =
    !data || (data.projects.length > 0 && data.projects.every((p) => p.state === "scanning"))
  useFetchedReady({ failed, source: loading ? null : source })
  // Not `!loading`: an empty project list is not loading, and has nothing to filter.
  const hasResult = data?.projects.some((p) => p.state !== "scanning")
  // No rows is not "nothing" while a scan may still find some, or a clean is running.
  const empty = !running && rows.length === 0 && projects.every((p) => p.state === "done")

  const onTick: SetTicks = (changed, on) =>
    setTicks((t) => ({ ...t, ...Object.fromEntries(changed.map((r) => [r.id, on])) }))
  const startAgent = (p: string) =>
    void run(() => postCleanup("agent", { project: p }), { onDone: retry })
  const addReview = (r: CleanupRow) =>
    void run(() => postCleanup("add-code-review", { project: r.project, epic: r.name }), {
      onDone: retry,
    })
  const ticked = rows.filter((r) => isTicked(r, ticks))
  const onPartTick = (key: string, on: boolean) => setTicks((t) => ({ ...t, [key]: on }))
  const startClean = (picked: Picked[]) =>
    void clean.run(
      async () => {
        await postClean(cleanRequest(picked))
        return {}
      },
      {
        onDone: () => {
          setConfirming(null)
          setCleans((n) => n + 1)
          // Not before this read: until then the last job's result may be on screen.
          void retry().then(() => setFollow("progress"))
        },
      },
    )

  return (
    <DetailPage title={{ kind: "Cleanup" }}>
      <PageHeader
        title="Cleanup"
        icon={<PageIcon kind="cleanup" />}
        subtitle="Old work in every project"
      />
      {/* With nothing anywhere there is nothing to filter; a chosen project needs the way back. */}
      {hasResult && (project || !empty) && (
        <Box mt="3">
          <chakra.select
            aria-label="Project"
            data-mock-part="project-filter"
            value={project}
            onChange={(e) => setParams(e.target.value ? { project: e.target.value } : {})}
            fontSize={coarse ? "16px" : "sm"}
            h="32px"
            px="2"
            borderWidth="1px"
            borderColor="border"
            borderRadius="control"
            bg="transparent"
          >
            <option value="">All projects</option>
            {data?.projects.map((p) => (
              <option key={p.project} value={p.project}>
                {p.project}
              </option>
            ))}
          </chakra.select>
        </Box>
      )}
      {!failed && result && (
        <Notice tone="running" ref={resultRef} role="status" tabIndex={-1}>
          {resultText(result)}
          {rowless.map((s) => (
            <Text key={s.id} mt="1" overflowWrap="anywhere">
              {stayedLabel(s.id)}: {s.reason}
            </Text>
          ))}
        </Notice>
      )}
      {!failed && !loading && <ProjectNotices projects={projects} chosen={project !== ""} />}
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load cleanup</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : loading ? (
        <FullScreenLoader label="Loading cleanup" />
      ) : empty ? (
        <Text mt="6" fontSize="sm" color="text.muted" data-mock-part="empty-note">
          Nothing to clean up. Items show here after 7 quiet days.
        </Text>
      ) : (
        VERDICTS.map((v) => {
          const of = rows.filter((r) => r.verdict === v.verdict)
          if (of.length === 0) return null
          return (
            <Box
              key={v.verdict}
              data-mock-part={`section-${v.mock}`}
              mt="5"
              role="region"
              aria-label={v.title}
              css={{ "& h2, & h2 *": { fontSize: "14px" } }}
            >
              <SectionHeading id={`cleanup-${v.verdict}`} tone={v.tone}>
                {`${v.title} · ${of.length}`}
              </SectionHeading>
              <Text color="text.muted" fontSize="13px" mb="2">
                {v.hint}
              </Text>
              {v.verdict === "unclear" && (
                <Box data-mock-part="agent-actions" display="flex" flexWrap="wrap" gap="2" my="2">
                  {[...new Set(of.map((r) => r.project))].map((p) => {
                    const ticket = agents.get(p)
                    return ticket ? (
                      <AgentRunning key={p} project={p} chat={chatOf(ticket)} />
                    ) : (
                      <AgentStart
                        key={p}
                        project={p}
                        fetchDefaults={fetchDefaults}
                        pending={pending}
                        onStart={() => startAgent(p)}
                      />
                    )
                  })}
                </Box>
              )}
              {KINDS.map((k) => {
                const inCard = of.filter((r) => r.kind === k.kind)
                if (inCard.length === 0) return null
                const card = cardKey({ verdict: v.verdict, kind: k.kind })
                return (
                  <KindCard
                    key={k.kind}
                    title={k.title}
                    mockPart={`group-${v.mock}-${k.title.toLowerCase()}`}
                    startOpen={v.verdict === "unclear"}
                    view={cards[card]}
                    onView={(changed) =>
                      setCards((c) => ({ ...c, [card]: { ...c[card], ...changed } }))
                    }
                    rows={inCard}
                    agents={agents}
                    refusals={refusals}
                    ticks={ticks}
                    onTick={onTick}
                    onPartTick={onPartTick}
                    pending={pending}
                    onAddReview={addReview}
                  />
                )
              })}
            </Box>
          )
        })
      )}
      {/* A running job keeps its bar with no rows left and while every project scans. */}
      {!failed && (running || (!loading && rows.length > 0)) && (
        <CleanBar
          count={ticked.length}
          onClean={() => setConfirming(ticked.map((r) => pick(r, ticks)))}
          running={running}
          progressRef={progressRef}
        />
      )}
      {/* Outside the branches above, so a new result cannot take the open dialog away. */}
      {confirming && (
        <CleanConfirm
          picked={confirming}
          pending={clean.pending}
          onConfirm={() => startClean(confirming)}
          onClose={() => setConfirming(null)}
        />
      )}
    </DetailPage>
  )
}
