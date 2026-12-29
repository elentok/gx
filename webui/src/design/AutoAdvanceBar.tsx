import { Box, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import type { SessionInfo } from "../generated/server"
import { slugOf } from "../slug"
import { Button } from "../ui/button/Button"
import type { Refusable } from "../useWrite"
import { stateToken, type CancelAutoAdvance, type SetAutoAdvance, type SetAutoQueue } from "./open"
import type { AutoSwitch } from "../page/design/ComposerMenu"

export type RunCall = (call: () => Promise<Refusable>) => Promise<void>

// Counts down to the server's deadline; undefined with no countdown running.
function useCountdown(at: string | undefined) {
  const deadline = at ? Date.parse(at) : undefined
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (deadline === undefined) return
    setNow(Date.now())
    const t = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(t)
  }, [deadline])
  return deadline === undefined ? undefined : Math.max(0, Math.ceil((deadline - now) / 1000))
}

// One countdown line with its Cancel; nothing with no countdown running.
function CountdownRow({
  at,
  text,
  cancelName,
  disabled,
  onCancel,
}: {
  at: string | undefined
  text: (secondsLeft: number) => string
  cancelName?: string
  disabled: boolean
  onCancel: () => void
}) {
  const secondsLeft = useCountdown(at)
  if (secondsLeft === undefined) return null
  return (
    <Box
      display="flex"
      gap="3"
      alignItems="center"
      justifyContent="space-between"
      minH="44px"
      pl="12px"
      pr="6px"
      borderWidth="1px"
      borderColor="tone.waiting.fg"
      borderRadius="box"
      data-part="countdown-strip"
      data-mock-part="countdown-strip"
    >
      <Text color="tone.waiting.fg" whiteSpace="nowrap">
        {text(secondsLeft)}
      </Text>
      <Button
        emphasis="secondary"
        aria-label={cancelName}
        disabled={disabled}
        h="36px"
        px="12px"
        borderRadius="control"
        onClick={onCancel}
      >
        Cancel
      </Button>
    </Box>
  )
}

// The session's ticket is `project:epic/NN`; the countdown names the epic.
function epicName(session: SessionInfo): string {
  const address = session.ticket ?? ""
  return slugOf(address.split("/")[0])
}

// "Continuing in Ns" and "Queuing <epic> in Ns", each with its Cancel; they stack when both run. Only the Auto-queue Cancel carries a name, so "Cancel" stays the auto-advance one. A step held for the Claude login has no Cancel.
export function AutoCountdown({
  session,
  disabled,
  run,
  cancelAutoAdvance,
  cancelAutoQueue,
}: {
  session: SessionInfo
  disabled: boolean
  run: RunCall
  cancelAutoAdvance: CancelAutoAdvance
  cancelAutoQueue: CancelAutoAdvance
}) {
  // An empty box would keep the composer's column over the card shown.
  if (!session.auto_advance_waiting && !session.auto_advance_at && !session.auto_queue_at)
    return null
  const state = stateToken(session)
  return (
    <Box display="flex" flexDirection="column" gap="1">
      {session.auto_advance_waiting && (
        <Text color="tone.waiting.fg" px="1">
          Auto-advance is waiting for the Claude login.
        </Text>
      )}
      <CountdownRow
        at={session.auto_advance_at}
        text={(s) => `Continuing in ${s}s`}
        disabled={disabled}
        onCancel={() => run(() => cancelAutoAdvance({ id: session.id, state }))}
      />
      <CountdownRow
        at={session.auto_queue_at}
        text={(s) => `Queuing ${epicName(session)} in ${s}s`}
        cancelName="Cancel auto-queue"
        disabled={disabled}
        onCancel={() => run(() => cancelAutoQueue({ id: session.id, state }))}
      />
    </Box>
  )
}

// The two switches the composer menu lists.
export function autoSwitches({
  session,
  disabled,
  run,
  setAutoAdvance,
  setAutoQueue,
}: {
  session: SessionInfo
  disabled: boolean
  run: RunCall
  setAutoAdvance: SetAutoAdvance
  setAutoQueue: SetAutoQueue
}): AutoSwitch[] {
  const state = stateToken(session)
  return [
    {
      label: "Auto-advance",
      description: "Go to the next step after a short countdown.",
      on: session.auto_advance,
      disabled,
      onFlip: () => run(() => setAutoAdvance({ id: session.id, state, off: session.auto_advance })),
    },
    {
      label: "Auto-queue",
      description: "Queue the implementation epic when it's ready.",
      on: session.auto_queue,
      disabled,
      onFlip: () => run(() => setAutoQueue({ id: session.id, state, on: !session.auto_queue })),
    },
  ]
}
