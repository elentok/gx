import { Box, chakra, Spinner as ChakraSpinner, Popover, Portal, Text } from "@chakra-ui/react"
import { useContext, useEffect, useState, type ReactNode } from "react"
import { LuBot, LuCheck, LuChevronDown, LuChevronRight, LuFile, LuTerminal } from "react-icons/lu"
import type { SessionChatResponse, SessionTask } from "../generated/server"
import { subagentHref } from "../hrefs"
import { SubagentOriginContext } from "../subagentOrigin"
import { Button } from "../ui/button/Button"
import { withKeys } from "../uniqueKeys"
import { CallLabel } from "./CallLabel"
import { TaskCommand } from "./TaskCommandBlock"
import {
  elapsedText,
  formatElapsed,
  orderRows,
  taskCounts,
  taskDetails,
  taskKey,
  taskMark,
  type TaskMark,
} from "./taskRows"
import { WorkingRow, type WorkingStep } from "./WorkingRow"
import { useKeyboardCompact } from "../page/useKeyboardOpen"

const MARK_COLOR: Record<TaskMark, string> = {
  running: "tone.running.fg",
  done: "tone.done.fg",
  failed: "tone.paused.fg",
  killed: "tone.paused.fg",
  finished: "text.faint",
}

/** A robot for a subagent, a terminal for a command, a file for any other tool. */
function KindIcon({ task }: { task: SessionTask }) {
  const color = MARK_COLOR[taskMark(task)]
  const [Icon, name] =
    task.kind === "subagent"
      ? ([LuBot, "robot"] as const)
      : task.kind === "shell" || task.kind === "call"
        ? ([LuTerminal, "terminal"] as const)
        : ([LuFile, "file"] as const)
  return (
    <Box
      as="span"
      role="img"
      aria-label={name}
      data-mark={taskMark(task)}
      color={color}
      flexShrink="0"
      display="inline-flex"
      alignSelf="center"
      fontSize="md"
    >
      <Icon />
    </Box>
  )
}

const ELLIPSIS = {
  minW: "0",
  whiteSpace: "nowrap",
  overflow: "hidden",
  textOverflow: "ellipsis",
} as const

function SubagentName({ task, sessionId }: { task: SessionTask; sessionId: string }) {
  const origin = useContext(SubagentOriginContext)
  if (!task.call_id) {
    return (
      <Text as="span" {...ELLIPSIS} color="tone.running.fg" title={task.label}>
        {task.label}
      </Text>
    )
  }
  return (
    <chakra.a
      href={subagentHref(sessionId, task.call_id, origin)}
      {...ELLIPSIS}
      color="tone.running.fg"
      textDecoration="none"
      _hover={{ textDecoration: "underline" }}
      title={task.label}
    >
      {task.label}
    </chakra.a>
  )
}

/** Only "full" is saved as open; any other value (including old levels) reads as the one line. */
function readExpanded(key: string): boolean {
  try {
    return localStorage.getItem(key) === "full"
  } catch {
    return false
  }
}

const BUTTON_SIZE = "36px"

type Tone = "waiting" | "paused" | "running" | "muted"

// Amber wins over red, so `paused` here means failed and not waiting.
const TONE_BG: Record<Tone, string> = {
  waiting: "color-mix(in srgb, var(--chakra-colors-tone-waiting-fg) 12%, transparent)",
  paused: "color-mix(in srgb, var(--chakra-colors-tone-paused-fg) 10%, transparent)",
  running: "tone.running.bg",
  muted: "surface.raised",
}

function LeadDot({ label, tone }: { label: string; tone: "waiting" | "paused" }) {
  return (
    <Box
      role="img"
      aria-label={label}
      w="8px"
      h="8px"
      flexShrink="0"
      borderRadius="full"
      bg={`tone.${tone}.fg`}
    />
  )
}

function LeadRow({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <Box
      display="flex"
      alignItems="center"
      gap="2"
      flex="1"
      minW="0"
      fontSize="sm"
      color="text.muted"
    >
      {icon}
      {children}
    </Box>
  )
}

/** The mock's card label: 12px mono at weight 500, like a command line. */
const MONO_LABEL = { fontFamily: "mono", fontSize: "xs", fontWeight: "500" } as const

function RunningLead({
  icon,
  running,
  elapsed,
}: {
  icon: ReactNode
  running: SessionTask[]
  elapsed: string
}) {
  return (
    <LeadRow icon={icon}>
      <Text as="span" {...ELLIPSIS} {...MONO_LABEL}>
        {running.length === 1 ? running[0]!.label : `${running.length} running`}
      </Text>
      <Text
        as="span"
        fontSize="xs"
        fontFamily="mono"
        color="text.dim"
        whiteSpace="nowrap"
        css={{ fontVariantNumeric: "tabular-nums" }}
      >
        {elapsed}
      </Text>
    </LeadRow>
  )
}

/** A finished row in the popover: a plain line, with no link and nothing to open. */
function FinishedRow({ task, now }: { task: SessionTask; now: number }) {
  return (
    <Box role="listitem" display="flex" gap="2" alignItems="baseline" minW="0" color="text.faint">
      <KindIcon task={task} />
      <Text as="span" flex="1" {...ELLIPSIS} title={task.label}>
        {task.label}
      </Text>
      <Text
        as="span"
        fontSize="xs"
        color="text.dim"
        whiteSpace="nowrap"
        css={{ fontVariantNumeric: "tabular-nums" }}
      >
        {elapsedText(task, now)}
      </Text>
    </Box>
  )
}

function TaskRow({
  task,
  sessionId,
  now,
  open,
  onToggle,
}: {
  task: SessionTask
  sessionId: string
  now: number
  open: boolean
  onToggle: () => void
}) {
  const mark = taskMark(task)
  const running = mark === "running"
  const subagent = task.kind === "subagent"
  const details = subagent ? undefined : taskDetails(task, now)
  const blockCommand = task.kind === "shell" || task.kind === "call" ? task.command : undefined
  const expandable = !!details || !!blockCommand
  // With no description, the server sends the start of the command as the label.
  const labelIsCode = !!task.command?.startsWith(task.label)
  const line = (
    <>
      <KindIcon task={task} />
      <Box as="span" display="flex" flex="1" minW="0">
        {subagent ? (
          <SubagentName task={task} sessionId={sessionId} />
        ) : (
          <Text
            as="span"
            {...ELLIPSIS}
            fontFamily={labelIsCode ? "mono" : undefined}
            title={task.label}
          >
            {task.label}
          </Text>
        )}
      </Box>
      <Text
        as="span"
        fontSize="xs"
        color="text.dim"
        whiteSpace="nowrap"
        css={{ fontVariantNumeric: "tabular-nums" }}
      >
        {elapsedText(task, now)}
      </Text>
    </>
  )
  const flex = { display: "flex", gap: "2", alignItems: "baseline", minW: "0" } as const
  return (
    <Box
      role="listitem"
      minW="0"
      color={running ? "text.muted" : "text.faint"}
      borderRadius="control"
      {...(open && { bg: "surface.hover", px: "2", mx: "-2" })}
    >
      {expandable ? (
        <chakra.button
          type="button"
          aria-expanded={open}
          onClick={onToggle}
          {...flex}
          w="100%"
          cursor="pointer"
          borderRadius="control"
          _hover={{ bg: "surface.hover" }}
          textAlign="left"
          color="inherit"
        >
          {line}
        </chakra.button>
      ) : (
        <Box {...flex}>{line}</Box>
      )}
      {subagent && running && task.current_call && (
        <Box as="p" display="flex" pl="6" fontSize="xs" color="text.dim" {...ELLIPSIS}>
          <CallLabel label={task.current_call} path={task.current_call_path} />
        </Box>
      )}
      {open && expandable && (
        <Box pl="6" minW="0">
          {details && (
            <Box
              fontSize="xs"
              color="text.faint"
              overflowWrap="anywhere"
              data-testid="task-details"
            >
              {details.command && (
                <Text as="span" fontFamily="mono" color="text.dim">
                  {details.command}
                  <br />
                </Text>
              )}
              {details.text}
            </Box>
          )}
          {blockCommand && <TaskCommand command={blockCommand} />}
        </Box>
      )}
    </Box>
  )
}

/** One "N done" row; it opens a popover, with a triangle pointing at the row, listing the finished tasks. */
function DoneFold({ tasks, now }: { tasks: SessionTask[]; now: number }) {
  return (
    <Popover.Root
      positioning={{ placement: "top", gutter: 8, fitViewport: true, overflowPadding: 8 }}
      lazyMount
      unmountOnExit
    >
      <Popover.Trigger asChild>
        <chakra.button
          type="button"
          display="flex"
          alignItems="center"
          gap="2"
          w="100%"
          minH="34px"
          cursor="pointer"
          color="text.faint"
          borderRadius="control"
          _hover={{ bg: "surface.hover" }}
          textAlign="left"
          data-mock-part="fold"
        >
          <Box
            as="span"
            color="tone.done.fg"
            display="inline-flex"
            fontSize="md"
            aria-hidden="true"
          >
            <LuCheck />
          </Box>
          <Text as="span" flex="1">{`${tasks.length} done`}</Text>
          <Box as="span" display="inline-flex" aria-hidden="true">
            <LuChevronRight />
          </Box>
        </chakra.button>
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label="Finished"
            data-mock-part="popover"
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="14px"
            boxShadow="0 8px 30px color-mix(in srgb, var(--chakra-colors-bg) 60%, transparent)"
            color="text"
            w="22rem"
            maxW="calc(100vw - 1rem)"
            maxH="min(60dvh, var(--available-height))"
            overflowY="auto"
            p="10px"
            fontSize="sm"
          >
            <Popover.Arrow
              css={{
                "--arrow-size": "12px",
                "--arrow-background": "var(--chakra-colors-surface-raised)",
              }}
            >
              <Popover.ArrowTip borderWidth="1px" borderColor="border" />
            </Popover.Arrow>
            <Box display="flex" flexDirection="column" gap="2">
              {withKeys(tasks, taskKey).map(({ key, item: t }) => (
                <FinishedRow key={key} task={t} now={now} />
              ))}
            </Box>
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}

/**
 * The block under the chat: the Working row as its header while `working` is set, then the tasks the agent
 * waits on. The open rows and the clock live above `Card`, whose live and still variants are different
 * element trees: state below it would reset when the turn ends.
 */
type WorkingCardProps = Pick<SessionChatResponse, "tasks" | "current" | "others"> & {
  working?: WorkingStep
  /** An action at the end of the card header. */
  action?: ReactNode
  sessionId: string
  /** An open question or permission request: the card turns amber and offers Answer. */
  waiting?: { line: string; onAnswer: () => void } | Record<string, never>
}

export function WorkingCard(props: WorkingCardProps) {
  return <SessionWorkingCard key={props.sessionId} {...props} />
}

function SessionWorkingCard({
  working,
  tasks = [],
  current,
  others,
  sessionId,
  action,
  waiting,
}: WorkingCardProps) {
  const storageKey = `gx.working-card.v1.${sessionId}`
  const [wanted, setOpen] = useState(() => readExpanded(storageKey))
  // With the keyboard open the card stays one row; the person's fold choice comes back after.
  const compact = useKeyboardCompact()
  const open = wanted && !compact
  const hasTasks = tasks.length > 0
  const counts = taskCounts(tasks)
  const anyRunning = counts.running > 0
  const [now, setNow] = useState(() => Date.now())
  const [openRows, setOpenRows] = useState<ReadonlySet<string>>(new Set())
  const toggleRow = (key: string) =>
    setOpenRows((s) => {
      const next = new Set(s)
      if (!next.delete(key)) next.add(key)
      return next
    })
  useEffect(() => {
    if (!anyRunning) return
    setNow(Date.now())
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [anyRunning])
  if (!working && !hasTasks && !waiting) return null
  const toggle = () => {
    const next = !wanted
    setOpen(next)
    try {
      localStorage.setItem(storageKey, next ? "full" : "line")
    } catch {
      // The fold still works when storage is unavailable.
    }
  }
  const failed = counts.failed > 0
  const active = !!working || anyRunning
  // Amber wins over red: the person's answer comes before a failed task.
  const tone = waiting ? "waiting" : failed ? "paused" : active ? "running" : "muted"
  const hint = open ? "Collapse tasks" : "Expand tasks"
  const chevron = hasTasks && (
    <Button
      type="button"
      emphasis="ghost"
      tone="muted"
      size="sm"
      data-mock-part="chevron"
      flexShrink="0"
      h={BUTTON_SIZE}
      minW={BUTTON_SIZE}
      px="0"
      justifyContent="center"
      fontSize="lg"
      aria-label={hint}
      aria-expanded={open}
      title={hint}
      onClick={toggle}
    >
      <Box as="span" aria-hidden="true" rotate={open ? "180deg" : "0deg"}>
        <LuChevronDown />
      </Box>
    </Button>
  )
  // Running, failed and stopped tasks list on their own; the rest fold into "N done".
  const isFolded = (t: SessionTask) => ["done", "finished"].includes(taskMark(t))
  const rowList = orderRows(withKeys(tasks, taskKey))
  const attention = rowList.filter((r) => !isFolded(r.item))
  const folded = rowList.filter((r) => isFolded(r.item)).map((r) => r.item)
  const running = tasks.filter((t) => !t.finished)
  const firstStart = Math.min(...running.map((t) => Date.parse(t.started_at)))
  // The dot is for waiting and failed cards; only a running card spins.
  const icon =
    tone === "waiting" || tone === "paused" ? (
      <LeadDot label={tone === "waiting" ? "waiting" : "failed"} tone={tone} />
    ) : tone === "running" ? (
      <ChakraSpinner size="sm" flexShrink="0" color="tone.running.fg" />
    ) : null
  const lead = waiting ? (
    <LeadRow icon={icon}>
      <Text as="span" fontWeight="bold" {...ELLIPSIS}>
        Waiting for you
      </Text>
    </LeadRow>
  ) : anyRunning ? (
    <RunningLead icon={icon} running={running} elapsed={formatElapsed(now - firstStart)} />
  ) : working && !failed ? (
    <Box flex="1" minW="0">
      <WorkingRow {...working} current={current} others={others} inCard />
    </Box>
  ) : (
    <LeadRow icon={icon}>
      <Text as="span" {...ELLIPSIS} {...MONO_LABEL}>
        {working ? "Working" : "Tasks"}
      </Text>
    </LeadRow>
  )
  return (
    <Box
      data-tone={tone}
      data-mock-part="working-card"
      borderWidth="1px"
      borderColor={tone === "muted" ? "border" : `tone.${tone}.fg`}
      bg={TONE_BG[tone]}
      borderRadius="14px"
      display="flex"
      flexDirection="column"
      minH="0"
      maxH="40dvh"
      ps="3"
      pe="1.5"
    >
      <Box
        display="flex"
        alignItems="center"
        gap="1"
        h="48px"
        flexShrink="0"
        data-mock-part="header"
      >
        {lead}
        {action}
        {chevron}
      </Box>
      {waiting && "line" in waiting && (
        <Box
          data-mock-part="waiting-question"
          display="flex"
          alignItems="center"
          gap="2"
          borderWidth="1px"
          borderColor="tone.waiting.fg"
          borderRadius="12px"
          bg="color-mix(in srgb, var(--chakra-colors-tone-waiting-fg) 14%, transparent)"
          ps="2.5"
          pe="1.5"
          py="1.5"
          mt="1.5"
          mb="2"
          me="1.5"
        >
          <Text as="span" flex="1" fontSize="sm" {...ELLIPSIS} title={waiting.line}>
            {waiting.line}
          </Text>
          <Button
            type="button"
            emphasis="ghost"
            size="sm"
            h="32px"
            bg="tone.waiting.fg"
            _hover={{ bg: "tone.waiting.fg", opacity: 0.9 }}
            onClick={waiting.onAnswer}
          >
            <Text as="span" color="surface" fontWeight="bold">
              Answer
            </Text>
          </Button>
        </Box>
      )}
      {open && hasTasks && (
        <Box minH="0" display="flex" flexDirection="column" pb="2" pe="1.5">
          {/* The padding and equal negative margin keep an open row's bleed and the focus rings unclipped. */}
          <Box
            role="list"
            aria-label="Tasks"
            data-mock-part="rows"
            display="flex"
            flexDirection="column"
            gap="2"
            fontSize="sm"
            minH="0"
            overflowY="auto"
            p="2"
            m="-2"
          >
            {attention.map(({ key, item: t }) => (
              <TaskRow
                key={key}
                task={t}
                sessionId={sessionId}
                now={now}
                open={openRows.has(key)}
                onToggle={() => toggleRow(key)}
              />
            ))}
            {folded.length > 0 && (
              <Box role="listitem">
                <DoneFold tasks={folded} now={now} />
              </Box>
            )}
          </Box>
        </Box>
      )}
    </Box>
  )
}
