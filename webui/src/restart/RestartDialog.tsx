import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import type { RestartCheckReport } from "../generated/server"
import { useLatest } from "../hooks"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import {
  fetchDevBuild,
  fetchRestartCheck,
  postDevBuildCancel,
  postDevBuildStart,
  postRestart,
  type FetchDevBuild,
  type FetchRestartCheck,
  type PostDevBuildCancel,
  type PostDevBuildStart,
  type PostRestart,
} from "./api"
import { DevBuildCard } from "./DevBuildCard"
import { useDevBuild } from "./useDevBuild"

export const RESTART_TIMEOUT_MS = 60_000

interface Props {
  /** The live snapshot's instance id; a change after the click means the new server is up. */
  liveInstance?: string
  check?: FetchRestartCheck
  restart?: PostRestart
  fetchBuild?: FetchDevBuild
  startBuild?: PostDevBuildStart
  cancelBuild?: PostDevBuildCancel
  /** Injected so tests can allow exactly one reload. */
  reload?: () => void
  onClose: () => void
}

const failing = (r: RestartCheckReport) => r.projects.filter((p) => !p.ok)

/**
 * Confirms a server restart: runs the check on mount and again after a good Dev build, then sends
 * the confirmed values.
 */
export function RestartDialog({
  liveInstance,
  check = fetchRestartCheck,
  restart = postRestart,
  fetchBuild = fetchDevBuild,
  startBuild = postDevBuildStart,
  cancelBuild = postDevBuildCancel,
  reload = () => window.location.reload(),
  onClose,
}: Props) {
  const devBuild = useDevBuild(fetchBuild, startBuild, cancelBuild)
  const [report, setReport] = useState<RestartCheckReport>()
  const [checkError, setCheckError] = useState<string>()
  const [notice, setNotice] = useState<string>()
  const [sending, setSending] = useState(false)
  const [restarting, setRestarting] = useState(false)
  const [timedOut, setTimedOut] = useState(false)
  const [log, setLog] = useState<string>()
  /** True while a check after a good build is out; the first check is not one. */
  const [rechecking, setRechecking] = useState(false)
  // The instance the click was made against; the reload fires when the live one differs.
  const clickedInstance = useRef<string | undefined>(undefined)

  const checker = useLatest(check)
  // The newest check; anything that answers an older one is dropped. `startedAt` is monotonic.
  const latest = useRef({ n: 0, startedAt: -Infinity })
  const runCheck = () => {
    const n = latest.current.n + 1
    latest.current = { n, startedAt: performance.now() }
    const apply = (next: () => void) => {
      if (n !== latest.current.n) return
      next()
      setRechecking(false)
    }
    checker.current().then(
      (r) =>
        apply(() => {
          setReport(r)
          setCheckError(undefined)
        }),
      (e) =>
        apply(() => {
          // An older report would leave Restart on with stale values.
          setReport(undefined)
          setCheckError(String(e?.message ?? e))
        }),
    )
  }

  useEffect(runCheck, [])

  // A good build that ended after the latest check started makes that check stale. A layout effect,
  // so Restart is never painted as enabled on the old values.
  const rechecked = useRef(new Set<string | undefined>())
  const { ended } = devBuild
  useLayoutEffect(() => {
    if (restarting || ended?.state !== "done" || ended.ended_ago_ms === undefined) return
    // Two durations, so the server's clock is never compared with the browser's.
    if (ended.ended_ago_ms >= ended.readAt - latest.current.startedAt) return
    if (rechecked.current.has(ended.build_id)) return
    rechecked.current.add(ended.build_id)
    setRechecking(true)
    setNotice(undefined)
    runCheck()
  })

  useEffect(() => {
    if (!restarting) return
    const t = setTimeout(() => setTimedOut(true), RESTART_TIMEOUT_MS)
    return () => clearTimeout(t)
  }, [restarting])

  const reloaded = useRef(false)
  useEffect(() => {
    if (
      !restarting ||
      reloaded.current ||
      !liveInstance ||
      liveInstance === clickedInstance.current
    )
      return
    reloaded.current = true
    reload()
  }, [restarting, liveInstance, reload])

  const begin = (instance: string, restartLog?: string) => {
    clickedInstance.current = instance
    if (restartLog) setLog(restartLog)
    setRestarting(true)
  }

  const click = async () => {
    if (!report) return
    setSending(true)
    setNotice(undefined)
    const sentAt = latest.current.n
    try {
      const res = await restart({
        new_version: report.new_version ?? "",
        config_ok: report.config.ok,
        failing_projects: failing(report).map((p) => p.name),
      })
      if (res.started || res.restarting) {
        begin(report.instance, res.restart_log || report.restart_log)
      } else if (sentAt === latest.current.n) {
        if (res.report) setReport(res.report)
        setNotice(res.message)
      }
    } catch {
      // The server may have gone down before it answered.
      begin(report.instance)
    } finally {
      setSending(false)
    }
  }

  // During a second check the earlier report is stale: nothing it says about the new version shows.
  const current = rechecking ? undefined : report
  const ok = current?.status === "ok"
  const configBad = ok && !current.config.ok
  const disabledError =
    current &&
    (!ok
      ? { text: current.error || "The restart check failed.", hint: current.hint }
      : configBad
        ? { text: current.config.error || "The config is not valid.", hint: undefined }
        : undefined)
  const badProjects = current ? failing(current) : []
  const anyway = ok && badProjects.length > 0
  const nextVersion = rechecking ? "..." : ok ? current.new_version : undefined
  const logPath = log ?? report?.restart_log

  return (
    <Modal label="Restart server" onClose={onClose} w="md" p="4" gap="3" overflowY="auto">
      <Text fontWeight="600">Restart server</Text>
      {restarting ? (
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
      ) : !report && !checkError && !rechecking ? (
        <Text role="status">
          <Spinner size="sm" /> Checking...
        </Text>
      ) : checkError && !rechecking ? (
        <Text role="alert">{`The restart check failed: ${checkError}. Run \`gx server restart\` instead.`}</Text>
      ) : (
        <Box display="flex" flexDirection="column" gap="2">
          {report && <Text>{`Running version: ${report.running_version}`}</Text>}
          {nextVersion !== undefined && (
            <Text data-mock-part="next-version">{`Next version: ${nextVersion}`}</Text>
          )}
          {ok && current.new_version === current.running_version && <Text>Versions match</Text>}
          {disabledError && (
            <Text role="alert">{`${disabledError.text}${disabledError.hint ? ` ${disabledError.hint}.` : " Run `gx server restart` instead."}`}</Text>
          )}
          {anyway && (
            <Box role="alert">
              <Text>A migration dry run failed for:</Text>
              {badProjects.map((p) => (
                <Text key={p.name}>{`${p.name}: ${p.error ?? "failed"}`}</Text>
              ))}
              <Text>
                After the restart the project is in Migration block. You can retry the migration
                from the strip.
              </Text>
            </Box>
          )}
          {report && report.agents > 0 && (
            <>
              <Text>{`${report.agents} ${report.agents === 1 ? "agent is" : "agents are"} running. Agents keep running through the restart.`}</Text>
              {report.projects.some((p) => p.pending > 0) && (
                <Text>A migration runs while the agents work.</Text>
              )}
            </>
          )}
          {notice && <Text role="alert">{notice}</Text>}
        </Box>
      )}
      {!restarting && devBuild.visible && <DevBuildCard {...devBuild} checking={rechecking} />}
      {!restarting && (
        <Box display="flex" gap="2" justifyContent="flex-end">
          <Button
            data-mock-part="restart-button"
            tone={anyway ? "deadlocked" : "running"}
            disabled={!current || !!disabledError || sending || !!devBuild.running}
            onClick={click}
          >
            {sending && <Spinner size="sm" />}
            {anyway ? "Restart anyway" : "Restart"}
          </Button>
          <Button data-mock-part="close-button" emphasis="ghost" onClick={onClose}>
            {devBuild.running ? "Close" : "Cancel"}
          </Button>
        </Box>
      )}
    </Modal>
  )
}
