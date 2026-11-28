import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { Button } from "../ui/button/Button"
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

export function DevBuildCard({ checkout, readError, message, running, disabled, start }: DevBuild) {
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
          disabled={!running && disabled}
          onClick={running ? undefined : start}
        >
          {running ? "Cancel build" : "Build"}
        </Button>
      </Box>
      {running && <RunningLine {...running} />}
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
    </Box>
  )
}
