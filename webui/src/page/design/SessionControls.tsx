import { Box, Spinner, Text } from "@chakra-ui/react"
import type { FetchDefaultHarnesses } from "../../agents/newSession"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"
import { useProjectClaudeGate } from "../../claude/useClaudeGate"
import { projectOf } from "../../diff/diffUrl"
import { useConnectionContext } from "../../connection"
import { CodexRoleDesign, type DesignOpenRequest, type SessionInfo } from "../../generated/server"
import { askForModel, type CodexRefusal } from "../../shell/modelPickerOpen"
import { Button } from "../../ui/button/Button"
import type { MenuEntry } from "../../ui/menu/Menu"
import { agentDetails } from "../../design/agentDetails"
import { useWrite, type Refusable } from "../../useWrite"
import {
  postOpenDesign,
  stateToken,
  type DesignStartOptions,
  type OpenFlow,
} from "../../design/open"

/** The shared write hook, with a connection refresh after every accepted write. */
export function useDesignWrite<Refused extends Refusable = Refusable>(
  options?: Parameters<typeof useWrite>[0],
) {
  const conn = useConnectionContext()
  const { run, pending, refusal, error } = useWrite<Refused>(options)
  const runThenRefresh: typeof run = (call, opts) =>
    run(call, {
      ...opts,
      onDone: (res) => {
        conn.refresh()
        opts?.onDone?.(res)
      },
    })
  return { run: runThenRefresh, pending, refusal, error }
}

export const Failure = ({ children }: { children: string }) =>
  children ? (
    <Text role="alert" fontSize="sm" color="tone.deadlocked.fg">
      {children}
    </Text>
  ) : null

/** Starts the flow's session. `onStarted` runs once it exists, e.g. to go to the Design page. */
export function StartDesignButton({
  address,
  open = postOpenDesign,
  onStarted,
  label = "Start design session",
  refused,
  startOptions,
  fetchDefaults,
}: {
  address: string
  open?: OpenFlow
  onStarted?: () => void
  label?: string
  /** The v1 refusal of a start already tried. */
  refused?: CodexRefusal
  startOptions?: DesignStartOptions
  fetchDefaults?: FetchDefaultHarnesses
}) {
  const { run, pending } = useDesignWrite()
  const gate = useProjectClaudeGate(projectOf(address), fetchDefaults, startOptions?.harness)
  const start = () => {
    // Only the Design's own model can be picked here. A worker model is a Setting the person may
    // have changed since, so that one is just tried again.
    const body = { epic: address, ...startOptions }
    if (refused?.role !== CodexRoleDesign) return open(body)
    return askForModel(refused, (pick) => open({ ...body, ...pick }))
  }
  return (
    <Box display="flex" alignItems="center" gap="2">
      {gate && <ClaudeGateNote gate={gate} />}
      <Button
        tone="running"
        disabled={pending || !!gate}
        onClick={() => run(start, { onDone: onStarted })}
      >
        {pending && <Spinner size="sm" />}
        {label}
      </Button>
    </Box>
  )
}

/** Opens a new session for the Design; asks first, and sends the state token, when the shown one is live. */
export function startNew(
  run: ReturnType<typeof useDesignWrite>["run"],
  address: string,
  shown: SessionInfo,
  open: OpenFlow = postOpenDesign,
) {
  const isLive = shown.status.state !== "exited"
  if (isLive && !window.confirm("Stop the current session and start a new one?")) return
  const body: DesignOpenRequest = {
    epic: address,
    new: true,
    ...(isLive ? { state: stateToken(shown) } : {}),
  }
  run(() => open(body))
}

/** The live sessions: pick one to show it, or stop one that is not shown. */
export function liveSessionEntries(
  live: SessionInfo[],
  shown: SessionInfo,
  pending: boolean,
  onSelect: (id: string) => void,
  onStop: (s: SessionInfo) => void,
  /** The Design page's Stop opens a confirm, so its menu closes. */
  closeOnStop = false,
): MenuEntry[] {
  const heading: MenuEntry = {
    kind: "content",
    value: "live-sessions",
    content: (
      <Text
        px="3"
        pt="2"
        pb="0.5"
        fontFamily="mono"
        fontSize="11px"
        letterSpacing="0.07em"
        textTransform="uppercase"
        color="text.muted"
      >
        Live sessions · {live.length}
      </Text>
    ),
  }
  return [
    heading,
    ...live.flatMap((s): MenuEntry[] => {
      const name = s.name || s.id
      const isShown = s.id === shown.id
      return [
        {
          value: `session-${s.id}`,
          label: name,
          hint: isShown ? "✓" : undefined,
          inlineHint: true,
          current: isShown,
          onSelect: () => onSelect(s.id),
        },
        ...(isShown
          ? []
          : [
              {
                value: `stop-${s.id}`,
                label: `Stop ${name}`,
                danger: true,
                closeOnSelect: closeOnStop,
                disabled: pending,
                onSelect: () => onStop(s),
              },
            ]),
      ]
    }),
  ]
}

/**
 * The menu's Agent block for what the footer line leaves out (Tier, the switched note, and Effort on a phone); none when it has no rows.
 */
export function agentSection(session: SessionInfo, wide: boolean): MenuEntry[] | undefined {
  const agent = agentDetails(session)
  const rows: AgentRow[] = []
  if (agent.tier) rows.push({ key: "Tier", value: agent.tier })
  if (!wide && agent.effort) rows.push({ key: "Effort", value: agent.effort })
  if (agent.switched) rows.push({ note: "switched by hand" })
  return rows.length > 0
    ? [{ kind: "content", value: "agent", content: <AgentBlock rows={rows} /> }]
    : undefined
}

type AgentRow = { key: string; value: string } | { note: string }

function AgentBlock({ rows }: { rows: AgentRow[] }) {
  return (
    <Box>
      <Text
        fontFamily="mono"
        fontSize="11px"
        letterSpacing="0.07em"
        textTransform="uppercase"
        color="text.muted"
        px="3"
        pt="2"
        pb="0.5"
      >
        Agent
      </Text>
      {rows.map((row) => (
        <Box
          key={"note" in row ? row.note : row.key}
          display="flex"
          // The model name is long; it sits under its label rather than wrapping beside it.
          flexDirection={"key" in row && row.key === "Model" ? "column" : "row"}
          justifyContent="space-between"
          gap="3"
          px="3"
          py="5px"
          fontSize="13.5px"
          color="text.dim"
        >
          {"key" in row && <span>{row.key}</span>}
          <Text as="b" fontFamily="mono" fontSize="13px" fontWeight="500" color="text">
            {"note" in row ? row.note : row.value}
          </Text>
        </Box>
      ))}
    </Box>
  )
}
