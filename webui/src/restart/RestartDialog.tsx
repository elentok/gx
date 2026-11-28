import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import type { RestartCheckReport } from "../generated/server"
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
import { useRestartCheck } from "./useRestartCheck"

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
  const [sending, setSending] = useState(false)
  const [restarting, setRestarting] = useState(false)
  const [timedOut, setTimedOut] = useState(false)
  const [log, setLog] = useState<string>()
  // The instance the click was made against; the reload fires when the live one differs.
  const clickedInstance = useRef<string | undefined>(undefined)
  const { view, applyRefusal } = useRestartCheck(check, devBuild.ended, restarting)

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

  const rechecking = view.state === "rechecking"
  // During a second check the earlier report is stale: nothing it says about the new version shows.
  const current = view.state === "report" ? view.report : undefined
  const report = view.state === "rechecking" ? view.stale : current

  const click = async () => {
    if (!current) return
    setSending(true)
    const refuse = applyRefusal()
    try {
      const res = await restart({
        new_version: current.new_version ?? "",
        config_ok: current.config.ok,
        failing_projects: failing(current).map((p) => p.name),
      })
      if (res.started || res.restarting) {
        begin(current.instance, res.restart_log || current.restart_log)
      } else {
        refuse(res)
      }
    } catch {
      // The server may have gone down before it answered.
      begin(current.instance)
    } finally {
      setSending(false)
    }
  }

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
      ) : view.state === "loading" ? (
        <Text role="status">
          <Spinner size="sm" /> Checking...
        </Text>
      ) : view.state === "error" ? (
        <Text role="alert">{`The restart check failed: ${view.error}. Run \`gx server restart\` instead.`}</Text>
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
          {view.state === "report" && view.notice && <Text role="alert">{view.notice}</Text>}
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
