import { Box, Spinner, Text } from "@chakra-ui/react"
import { useState } from "react"
import { LuTriangleAlert } from "react-icons/lu"
import { useConnectionContext, useConnectionState } from "../connection"
import { useDesignWrite } from "../design/SessionControls"
import { FixAgentDialog } from "../epic/FixAgentDialog"
import type { FixAgent } from "../epic/fixAgent"
import type { MigrationFailure } from "../generated/server"
import { Button } from "../ui/button/Button"
import { Strip } from "../ui/strip/Strip"
import { postRetryMigration, type RetryMigration } from "./api"

// The server's own prompt adds the harness preamble; this is what the person can copy.
const promptFor = (f: MigrationFailure) =>
  `The migration of project ${f.project} failed with: ${f.error}\nAfter fixing it, run \`${f.retry_command}\` to retry.`

function FailureRow({
  failure,
  fixAgent,
  retry,
}: {
  failure: MigrationFailure
  fixAgent?: FixAgent
  retry: RetryMigration
}) {
  const [fixing, setFixing] = useState(false)
  const { run, pending } = useDesignWrite()
  return (
    <>
      <Strip
        tone="paused"
        icon={<LuTriangleAlert />}
        part="migration"
        title={`${failure.project}: Migration blocked`}
        detail={
          <>
            {/* The global reset sets break-word on each element, so the Strip's value is not inherited. */}
            <Text overflowWrap="anywhere">{failure.error}</Text>
            <Box as="code" fontFamily="mono" overflowWrap="anywhere">
              {failure.retry_command}
            </Box>
          </>
        }
        actions={
          <>
            <Button
              size="sm"
              emphasis="secondary"
              tone="paused"
              disabled={pending}
              onClick={() => run(() => retry({ project: failure.project }))}
            >
              {pending && <Spinner size="sm" />}
              Retry migration
            </Button>
            <Button size="sm" tone="paused" onClick={() => setFixing(true)}>
              Fix agent
            </Button>
          </>
        }
      />
      {fixing && (
        <FixAgentDialog
          prompt={promptFor(failure)}
          request={{ project: failure.project }}
          fixAgent={fixAgent}
          onClose={() => setFixing(false)}
        />
      )}
    </>
  )
}

/** One row per saved failed migration in the live snapshot; a row goes when the record clears. */
export function FailedMigrationStrip({
  fixAgent,
  retry = postRetryMigration,
}: {
  fixAgent?: FixAgent
  retry?: RetryMigration
}) {
  const { snapshot } = useConnectionState(useConnectionContext())
  return (
    <>
      {(snapshot?.migration_failures ?? []).map((f) => (
        <FailureRow key={f.project} failure={f} fixAgent={fixAgent} retry={retry} />
      ))}
    </>
  )
}
