import { Box, Spinner, Text } from "@chakra-ui/react"
import { useState, type FormEvent } from "react"
import { useNavigate } from "react-router"
import type { FetchDefaultHarnesses } from "../agents/newSession"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useProjectClaudeGate } from "../claude/useClaudeGate"
import { useConnectionContext } from "../connection"
import type { BacklogEpic } from "../generated/server"
import { agentPath } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { TextBox } from "../ui/text-box/TextBox"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { refusalText, useWrite } from "../useWrite"
import {
  fetchBacklog,
  postFinishMove,
  postStartDesign,
  type FetchBacklog,
  type PostFinishMove,
  type PostStartDesign,
} from "./backlog"

function StartDialog({
  project,
  backlog,
  start,
  fetchDefaults,
  onClose,
}: {
  project: string
  backlog: BacklogEpic
  start: PostStartDesign
  fetchDefaults?: FetchDefaultHarnesses
  onClose: () => void
}) {
  const navigate = useNavigate()
  const gate = useProjectClaudeGate(project, fetchDefaults)
  const [hint, setHint] = useState("")
  // The refusal stays in the dialog, so no toast.
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    // Enter submits the form without the button, so the button's disabled state is not enough.
    if (gate) return
    void run(() => start({ project, backlog: backlog.name, hint: hint.trim() || undefined }), {
      onDone: (res) => res.session && navigate(agentPath(res.session.id)),
    })
  }
  const problem = refusal ? refusalText(refusal) : error
  return (
    <BottomSheet label={`Start Design for ${backlog.name}`} onClose={onClose}>
      <Box as="form" onSubmit={submit} display="flex" flexDirection="column" gap="3" p="2">
        <Text as="h2" fontFamily="condensed" fontSize="xl" fontWeight="600">
          Start Design for {backlog.name}
        </Text>
        <TextBox
          kind="prose"
          name="hint"
          label="Hint"
          hideLabel
          placeholder="Optional: what should the theme be about?"
          value={hint}
          onChange={(e) => setHint(e.target.value)}
          rows={3}
        />
        {problem && (
          <Text role="alert" fontSize="sm" color="tone.waiting.fg">
            {problem}
          </Text>
        )}
        <Box display="flex" flexWrap="wrap" justifyContent="flex-end" alignItems="center" gap="2">
          {gate && <ClaudeGateNote gate={gate} />}
          <Button type="button" emphasis="ghost" tone="muted" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" tone="running" disabled={pending || !!gate}>
            {pending && <Spinner size="sm" />}
            Start
          </Button>
        </Box>
      </Box>
    </BottomSheet>
  )
}

function BacklogRow({
  project,
  backlog,
  onStart,
  finish,
  onChanged,
  blocked,
}: {
  project: string
  backlog: BacklogEpic
  blocked: boolean
  onStart: () => void
  finish: PostFinishMove
  onChanged: () => void
}) {
  const { run, pending } = useWrite()
  const move = backlog.unfinished
  return (
    <Box
      as="li"
      display="flex"
      alignItems="center"
      gap="3"
      py="2"
      borderBottomWidth="1px"
      borderColor="hairline"
    >
      <Text flex="1" minW="0" truncate fontWeight="600">
        {backlog.name}
      </Text>
      <Text color="text.muted" flexShrink="0">
        {backlog.open} open
      </Text>
      {move && (
        <Button
          emphasis="secondary"
          flexShrink="0"
          disabled={pending}
          onClick={() =>
            // The list names the map by address; the route takes its bare name.
            void run(
              () =>
                finish({ project, backlog: backlog.name, map: move.map.slice(project.length + 1) }),
              { onDone: onChanged },
            )
          }
        >
          Finish move
        </Button>
      )}
      <Button
        emphasis="main"
        flexShrink="0"
        disabled={backlog.open === 0 || blocked}
        onClick={onStart}
      >
        Start Design
      </Button>
    </Box>
  )
}

function ProjectSection({
  project,
  epics,
  finish,
  fetchDefaults,
  onChanged,
  onStart,
}: {
  project: string
  epics: BacklogEpic[]
  finish: PostFinishMove
  fetchDefaults?: FetchDefaultHarnesses
  onChanged: () => void
  onStart: (backlog: BacklogEpic) => void
}) {
  const gate = useProjectClaudeGate(project, fetchDefaults)
  return (
    <Box role="region" aria-label={project} mt="6">
      <Text as="h2" fontFamily="condensed" fontSize="24px" fontWeight="600" mb="2">
        {project}
      </Text>
      {gate && <ClaudeGateNote gate={gate} />}
      <Box as="ul" listStyleType="none" m="0" p="0">
        {epics.map((a) => (
          <BacklogRow
            key={a.address}
            project={project}
            backlog={a}
            blocked={!!gate}
            finish={finish}
            onChanged={onChanged}
            onStart={() => onStart(a)}
          />
        ))}
      </Box>
    </Box>
  )
}

export function BacklogPage({
  fetchList = fetchBacklog,
  start = postStartDesign,
  finish = postFinishMove,
  fetchDefaults,
}: {
  fetchList?: FetchBacklog
  start?: PostStartDesign
  finish?: PostFinishMove
  fetchDefaults?: FetchDefaultHarnesses
}) {
  const conn = useConnectionContext()
  const { data, failed, source, retry } = useFetched("backlog", fetchList, conn)
  const [starting, setStarting] = useState<{ project: string; backlog: BacklogEpic }>()
  // The sidebar workspace filter only affects the sidebar, so list every project.
  const projects = (data?.projects ?? []).filter((p) => p.epics.length > 0)
  useFetchedReady({ failed, source }, !!data && projects.length === 0)

  return (
    <DetailPage title={{ kind: "Backlog" }}>
      <PageHeader title="Backlog" icon={<PageIcon kind="backlog" />} />
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the backlog</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !data ? (
        <FullScreenLoader label="Loading backlog" />
      ) : projects.length === 0 ? (
        <EmptyState title="No epics yet." />
      ) : (
        projects.map((p) => (
          <ProjectSection
            key={p.project}
            project={p.project}
            epics={p.epics}
            finish={finish}
            fetchDefaults={fetchDefaults}
            onChanged={retry}
            onStart={(backlog) => setStarting({ project: p.project, backlog })}
          />
        ))
      )}
      {starting && (
        <StartDialog
          project={starting.project}
          backlog={starting.backlog}
          start={start}
          fetchDefaults={fetchDefaults}
          onClose={() => setStarting(undefined)}
        />
      )}
    </DetailPage>
  )
}
