import { Box, Spinner, Text } from "@chakra-ui/react"
import { useState } from "react"
import { ReasonRestartBlocked } from "../generated/ops"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import {
  fetchDevBuild,
  fetchRestartBlockers,
  fetchRestartCheck,
  postDevBuildCancel,
  postDevBuildStart,
  postRestart,
  type FetchDevBuild,
  type FetchRestartBlockers,
  type FetchRestartCheck,
  type PostDevBuildCancel,
  type PostDevBuildStart,
  type PostRestart,
} from "./api"
import { DevBuildCard } from "./DevBuildCard"
import { BlockersNote, CheckPhase, disabledError, failedDryRuns, Restarting } from "./RestartPhases"
import { useDevBuild } from "./useDevBuild"
import { useRestartBlockers } from "./useRestartBlockers"
import { useRestartCheck } from "./useRestartCheck"

interface Props {
  /** The live snapshot's instance id; a change after the click means the new server is up. */
  liveInstance?: string
  check?: FetchRestartCheck
  fetchBlockers?: FetchRestartBlockers
  restart?: PostRestart
  fetchBuild?: FetchDevBuild
  startBuild?: PostDevBuildStart
  cancelBuild?: PostDevBuildCancel
  /** Injected so tests can allow exactly one reload. */
  reload?: () => void
  onClose: () => void
}

/**
 * Confirms a server restart: runs the check on mount, again after a good Dev build or on Check
 * again, then sends the confirmed values.
 */
export function RestartDialog({
  liveInstance,
  check = fetchRestartCheck,
  fetchBlockers = fetchRestartBlockers,
  restart = postRestart,
  fetchBuild = fetchDevBuild,
  startBuild = postDevBuildStart,
  cancelBuild = postDevBuildCancel,
  reload = () => window.location.reload(),
  onClose,
}: Props) {
  const devBuild = useDevBuild(fetchBuild, startBuild, cancelBuild)
  const [sending, setSending] = useState(false)
  // Set once the restart is under way; there is no way back from it.
  const [restarting, setRestarting] = useState<{ instance: string; logPath?: string }>()
  const { view, recheck, applyRefusal } = useRestartCheck(check, devBuild.ended, !!restarting)

  const { blockers, refresh } = useRestartBlockers(fetchBlockers, !restarting)

  const current = view.state === "report" ? view.report : undefined
  const blocked = !current || !!disabledError(current) || blockers.length > 0
  const anyway = !!current && failedDryRuns(current).length > 0

  const click = async () => {
    if (!current) return
    setSending(true)
    const refuse = applyRefusal()
    try {
      const res = await restart({
        new_version: current.new_version ?? "",
        config_ok: current.config.ok,
        failing_projects: failedDryRuns(current).map((p) => p.name),
      })
      if (res.started || res.restarting) {
        setRestarting({
          instance: current.instance,
          logPath: res.restart_log || current.restart_log,
        })
      } else if (res.reason === ReasonRestartBlocked) {
        // The note below says why, and goes away with the work; the message would not.
        refresh()
      } else {
        refuse(res)
      }
    } catch {
      // The server may have gone down before it answered.
      setRestarting({ instance: current.instance, logPath: current.restart_log })
    } finally {
      setSending(false)
    }
  }

  return (
    <Modal label="Restart server" onClose={onClose} w="md" p="4" gap="3" overflowY="auto">
      <Text fontWeight="600">Restart server</Text>
      {restarting ? (
        <Restarting
          clickedInstance={restarting.instance}
          logPath={restarting.logPath}
          liveInstance={liveInstance}
          reload={reload}
        />
      ) : (
        <>
          <CheckPhase view={view} onRecheck={recheck} />
          {devBuild.visible && (
            <DevBuildCard {...devBuild} checking={view.state === "rechecking"} />
          )}
          <BlockersNote blockers={blockers} />
          <Box display="flex" gap="2" justifyContent="flex-end">
            <Button
              data-mock-part="restart-button"
              tone={anyway ? "deadlocked" : "running"}
              disabled={blocked || sending || !!devBuild.running}
              onClick={click}
            >
              {sending && <Spinner size="sm" />}
              {anyway ? "Restart anyway" : "Restart"}
            </Button>
            <Button data-mock-part="close-button" emphasis="ghost" onClick={onClose}>
              {devBuild.running ? "Close" : "Cancel"}
            </Button>
          </Box>
        </>
      )}
    </Modal>
  )
}
