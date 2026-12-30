import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import {
  RestartBlockerKindAgentStarting,
  RestartBlockerKindMerge,
  RestartBlockerKindMockCheck,
  type RestartBlocker,
  type RestartBlockerKind,
} from "../generated/ops"
import type { RestartCheckReport } from "../generated/server"
import { Button } from "../ui/button/Button"
import type { RestartCheckView } from "./useRestartCheck"

export const RESTART_TIMEOUT_MS = 60_000

/** The projects whose migration dry run failed. A report that is not "ok" says nothing of them. */
export const failedDryRuns = (r: RestartCheckReport) =>
  r.status === "ok" ? r.projects.filter((p) => !p.ok) : []

/** Why a restart on this report is off, or undefined when it is allowed. */
export function disabledError(r: RestartCheckReport) {
  if (r.status !== "ok") {
    const hint = r.hint ? ` ${r.hint}.` : ""
    return `${r.error || "The restart check failed."}${hint}`
  }
  if (!r.config.ok) return r.config.error || "The config is not valid."
  return undefined
}

export function CheckPhase({ view, onRecheck }: { view: RestartCheckView; onRecheck: () => void }) {
  switch (view.state) {
    case "loading":
      return (
        <Text role="status">
          <Spinner size="sm" /> Checking...
        </Text>
      )
    case "error":
      return (
        <Box display="flex" flexDirection="column" gap="2">
          <Text role="alert">{`The restart check failed: ${view.error}.`}</Text>
          <CheckAgain onClick={onRecheck} />
        </Box>
      )
    case "rechecking":
      // The earlier report is stale: nothing it says about the new version shows.
      return (
        <Box display="flex" flexDirection="column" gap="2">
          {view.stale && <RunningVersion report={view.stale} />}
          <NextVersion version="..." />
          {view.stale && <Agents report={view.stale} />}
        </Box>
      )
    case "report":
      return <Report report={view.report} notice={view.notice} onRecheck={onRecheck} />
  }
}

const CheckAgain = ({ onClick }: { onClick: () => void }) => (
  <Button emphasis="secondary" size="sm" alignSelf="flex-start" onClick={onClick}>
    Check again
  </Button>
)

interface ReportProps {
  report: RestartCheckReport
  notice?: string
  onRecheck: () => void
}

function Report({ report, notice, onRecheck }: ReportProps) {
  const ok = report.status === "ok"
  const error = disabledError(report)
  const failed = failedDryRuns(report)
  return (
    <Box display="flex" flexDirection="column" gap="2">
      <RunningVersion report={report} />
      {ok && report.new_version !== undefined && <NextVersion version={report.new_version} />}
      {ok && report.new_version === report.running_version && <Text>Versions match</Text>}
      {error && <Text role="alert">{error}</Text>}
      {error && <CheckAgain onClick={onRecheck} />}
      {failed.length > 0 && (
        <Box role="alert">
          <Text>A migration dry run failed for:</Text>
          {failed.map((p) => (
            <Text key={p.name}>{`${p.name}: ${p.error ?? "failed"}`}</Text>
          ))}
          <Text>
            After the restart the project is in Migration block. You can retry the migration from
            the strip.
          </Text>
        </Box>
      )}
      <Agents report={report} />
      {notice && <Text role="alert">{notice}</Text>}
    </Box>
  )
}

const RunningVersion = ({ report }: { report: RestartCheckReport }) => (
  <Text>{`Running version: ${report.running_version}`}</Text>
)

const NextVersion = ({ version }: { version: string }) => (
  <Text data-mock-part="next-version">{`Next version: ${version}`}</Text>
)

function Agents({ report: { agents, projects } }: { report: RestartCheckReport }) {
  if (agents <= 0) return null
  return (
    <>
      <Text>{`${agents} ${agents === 1 ? "agent is" : "agents are"} running. Agents keep running through the restart.`}</Text>
      {projects.some((p) => p.pending > 0) && <Text>A migration runs while the agents work.</Text>}
    </>
  )
}

const BLOCKER_NAMES: Record<RestartBlockerKind, string> = {
  [RestartBlockerKindMockCheck]: "Mock check",
  [RestartBlockerKindMerge]: "Merge",
  [RestartBlockerKindAgentStarting]: "Agent starting",
}

/** Why Restart is off while work is running; nothing when there is none. */
export function BlockersNote({ blockers }: { blockers: RestartBlocker[] }) {
  if (blockers.length === 0) return null
  return (
    <Box role="status" overflowWrap="anywhere">
      <Text>
        Restart is off while this work is running, because the server would wait for it to finish:
      </Text>
      {blockers.map((b) => (
        <Text key={`${b.kind} ${b.label}`}>{`• ${BLOCKER_NAMES[b.kind]}: ${b.label}`}</Text>
      ))}
      <Text>The button turns on by itself when the work is done.</Text>
    </Box>
  )
}

interface RestartingProps {
  /** The instance the click was made against; the reload fires when the live one differs. */
  clickedInstance: string
  liveInstance?: string
  logPath?: string
  reload: () => void
}

/** Waits for the new server, and says so when it does not return in time. */
export function Restarting({ clickedInstance, liveInstance, logPath, reload }: RestartingProps) {
  const [timedOut, setTimedOut] = useState(false)

  useEffect(() => {
    const t = setTimeout(() => setTimedOut(true), RESTART_TIMEOUT_MS)
    return () => clearTimeout(t)
  }, [])

  const reloaded = useRef(false)
  useEffect(() => {
    if (reloaded.current || !liveInstance || liveInstance === clickedInstance) return
    reloaded.current = true
    reload()
  }, [clickedInstance, liveInstance, reload])

  return (
    <Box display="flex" flexDirection="column" gap="2" role="status">
      <Text>
        <Spinner size="sm" /> Restarting...
      </Text>
      {timedOut && (
        <Text>
          {`The server did not return. It may have failed to start. Check the restart log at ${logPath ?? "the restart log"}, or run \`gx server start\`. This page keeps checking.`}
        </Text>
      )}
    </Box>
  )
}
