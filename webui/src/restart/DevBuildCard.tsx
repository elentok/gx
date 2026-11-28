import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { ReasonDevBuildTargetMismatch, type DevBuildStatus } from "../generated/server"
import { Button } from "../ui/button/Button"
import { DevBuildOutput } from "./DevBuildOutput"
import { formatBuildTime } from "./formatBuildTime"
import type { DevBuild } from "./useDevBuild"

/** The elapsed time is the server's plus the monotonic time since its answer, never the browser's clock. */
function RunningLine({ durationMs, readAt }: NonNullable<DevBuild["running"]>) {
  const [now, setNow] = useState(() => performance.now())
  useEffect(() => {
    const t = setInterval(() => setNow(performance.now()), 1000)
    return () => clearInterval(t)
  }, [])
  // `now` is older than a read that has just arrived.
  const elapsed = durationMs + Math.max(0, now - readAt)
  return (
    <Text data-mock-part="status" fontSize="sm">
      <Spinner size="sm" /> {`Building... ${formatBuildTime(elapsed)}`}
    </Text>
  )
}

function ResultLine({
  state,
  duration_ms,
  exit_code,
  reason,
  checking,
}: NonNullable<DevBuild["ended"]> & { checking: boolean }) {
  const time = formatBuildTime(duration_ms ?? 0)
  const [text, color] =
    state === "done"
      ? [`Build done in ${time}.`, "tone.done.fg"]
      : state === "failed"
        ? [
            `Build failed after ${time} (${exit_code === undefined ? reason : `exit code ${exit_code}`}).`,
            "tone.deadlocked.fg",
          ]
        : [`Build cancelled after ${time}.`, "text.muted"]
  return (
    <Box>
      <Text color={color}>{text}</Text>
      {checking && (
        <Text>
          <Spinner size="sm" /> Checking the new version...
        </Text>
      )}
    </Box>
  )
}

function OffLine({ off_code, off_reason, install_target, restart_binary }: DevBuildStatus) {
  return (
    // A reason holds `go`'s own lines.
    <Text role="alert" color="tone.deadlocked.fg" whiteSpace="pre-wrap">
      {off_code === ReasonDevBuildTargetMismatch ? (
        <>
          Build is off. <code>make install</code>
          {` writes to ${install_target}, but a restart starts ${restart_binary}.`}
        </>
      ) : (
        off_reason
      )}
    </Text>
  )
}

export function DevBuildCard({
  checkout,
  readError,
  message,
  buildId,
  output,
  logPath,
  running,
  ended,
  off,
  disabled,
  start,
  cancel,
  checking,
}: DevBuild & { checking: boolean }) {
  const again = ended && ended.state !== "done"
  return (
    <Box
      data-mock-part="build-card"
      display="flex"
      flexDirection="column"
      gap="2"
      p="3"
      borderWidth="1px"
      borderColor="border"
      borderRadius="control"
      bg="surface.raised"
      // A reason or a message may hold a long path with nowhere to break.
      overflowWrap="anywhere"
    >
      <Box display="flex" alignItems="center" justifyContent="space-between" gap="3">
        <Box minW="0">
          <Text fontWeight="600" fontSize="sm">
            Dev build
          </Text>
          <Text fontFamily="mono" fontSize="11px" color="text.dim" wordBreak="break-all">
            {checkout}
          </Text>
        </Box>
        <Button
          data-mock-part="build-button"
          emphasis="secondary"
          size="sm"
          flexShrink={0}
          // A running build can still be cancelled while the check is out.
          disabled={disabled || (checking && !running)}
          onClick={running ? cancel : start}
        >
          {running ? "Cancel build" : again ? "Build again" : "Build"}
        </Button>
      </Box>
      {running && <RunningLine {...running} />}
      {(off || ended) && (
        <Box
          data-mock-part="status"
          display="flex"
          flexDirection="column"
          gap="2"
          fontSize="sm"
          // Alone, the part is the error itself.
          color={ended ? undefined : "tone.deadlocked.fg"}
        >
          {off && <OffLine {...off} />}
          {ended && <ResultLine {...ended} checking={checking} />}
        </Box>
      )}
      {readError && (
        <Text role="alert" color="tone.deadlocked.fg">
          {`Could not read the Dev build: ${readError}`}
        </Text>
      )}
      {message && (
        <Text role="alert" color="tone.deadlocked.fg">
          {message}
        </Text>
      )}
      <DevBuildOutput
        key={buildId}
        lines={output}
        logPath={logPath}
        failed={ended?.state === "failed"}
      />
    </Box>
  )
}
