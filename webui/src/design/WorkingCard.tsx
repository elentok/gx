import { Box, chakra, Text } from "@chakra-ui/react"
import { useContext, useEffect, useState } from "react"
import { LuChevronRight } from "react-icons/lu"
import type { SessionChatResponse, SessionTask } from "../generated/server"
import { subagentHref } from "../hrefs"
import { SubagentOriginContext } from "../subagentOrigin"
import { Button } from "../ui/button/Button"
import { Card } from "../ui/card/Card"
import { withKeys } from "../uniqueKeys"
import { CallLabel } from "./CallLabel"
import { TaskCommand } from "./TaskCommandBlock"
import {
  countsText,
  elapsedText,
  orderRows,
  taskCounts,
  taskDetails,
  taskKey,
  taskMark,
  type TaskCounts,
  type TaskMark,
} from "./taskRows"
import { WorkingRow, type WorkingStep } from "./WorkingRow"

type FinishedMark = Exclude<TaskMark, "running">

const GLYPH: Record<FinishedMark, string> = {
  done: "✓",
  failed: "✕",
  killed: "✕",
  finished: "–",
}

const GLYPH_COLOR: Record<FinishedMark, string> = {
  done: "tone.done.fg",
  failed: "tone.paused.fg",
  killed: "tone.paused.fg",
  finished: "text.faint",
}

function StatusMark({ mark }: { mark: TaskMark }) {
  if (mark === "running") {
    return (
      <Box
        role="img"
        aria-label="running"
        w="7px"
        h="7px"
        flexShrink="0"
        borderRadius="full"
        bg="tone.running.fg"
        alignSelf="center"
        animation="taskPulse 1.6s ease-in-out infinite"
      />
    )
  }
  return (
    <Text
      as="span"
      role="img"
      aria-label={mark}
      w="7px"
      flexShrink="0"
      fontSize="xs"
      color={GLYPH_COLOR[mark]}
    >
      {GLYPH[mark]}
    </Text>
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
      {`${task.label} ↗`}
    </chakra.a>
  )
}

function SummaryLine({ counts }: { counts: TaskCounts }) {
  const parts: { mark: FinishedMark; n: number; word: string }[] = [
    { mark: "done", n: counts.done, word: "done" },
    { mark: "failed", n: counts.failed, word: "failed" },
    { mark: "killed", n: counts.killed, word: "killed" },
    { mark: "finished", n: counts.finished, word: "finished" },
  ]
  return (
    <Text data-mock-part="summary-line" fontSize="sm" color="text.faint" {...ELLIPSIS}>
      {parts
        .filter((p) => p.n > 0)
        .map((p, i) => (
          <span key={p.mark}>
            {i > 0 && " · "}
            <Text as="span" color={GLYPH_COLOR[p.mark]}>
              {GLYPH[p.mark]}
            </Text>
            {` ${p.n} ${p.word}`}
          </span>
        ))}
    </Text>
  )
}

type FoldLevel = "line" | "summary" | "full"

const NEXT_LEVEL: Record<FoldLevel, FoldLevel> = { line: "summary", summary: "full", full: "line" }
const LEVEL_NAME: Record<FoldLevel, string> = {
  line: "One line",
  summary: "Running + summary",
  full: "Expanded",
}
const LEVEL_ROTATE: Record<FoldLevel, string> = { line: "0deg", summary: "45deg", full: "90deg" }

/** A saved "collapsed" (the old two-state value) reads as one line; anything unknown as the default. */
function readLevel(key: string): FoldLevel {
  try {
    const v = localStorage.getItem(key)
    if (v === "line" || v === "collapsed") return "line"
    if (v === "full") return "full"
  } catch {
    // Storage is unavailable: use the default.
  }
  return "summary"
}

function TaskRow({
  task,
  sessionId,
  now,
  open,
  onToggle,
  mockPart,
}: {
  task: SessionTask
  sessionId: string
  now: number
  open: boolean
  onToggle: () => void
  mockPart?: string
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
      <StatusMark mark={mark} />
      <Box as="span" display="flex" flex="1" minW="0">
        {subagent && running ? (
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
      data-mock-part={mockPart}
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
        <Box as="p" display="flex" pl="15px" fontSize="xs" color="text.dim" {...ELLIPSIS}>
          <CallLabel label={task.current_call} path={task.current_call_path} />
        </Box>
      )}
      {open && expandable && (
        <Box pl="15px" minW="0">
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

/**
 * The block under the chat: the Working row as its header while `working` is set, then the tasks the agent
 * waits on. The open rows and the clock live above `Card`, whose live and still variants are different
 * element trees: state below it would reset when the turn ends.
 */
type WorkingCardProps = Pick<SessionChatResponse, "tasks" | "current" | "others"> & {
  working?: WorkingStep
  /** Chat already shows the Working status. Keep the card for tasks. */
  tasksOnly?: boolean
  sessionId: string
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
  tasksOnly,
}: WorkingCardProps) {
  const storageKey = `gx.working-card.v1.${sessionId}`
  const [level, setLevel] = useState<FoldLevel>(() => readLevel(storageKey))
  const hasTasks = tasks.length > 0
  const counts = taskCounts(tasks)
  const showRunning = hasTasks && level !== "line"
  const anyRunning = showRunning && counts.running > 0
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
  const workingHeader = tasksOnly ? undefined : working
  if (!workingHeader && !hasTasks) return null
  let subagents = 0
  let finished = 0
  const rowPart = (t: SessionTask) => {
    if (t.finished) return `done-row-${++finished}`
    return t.kind === "subagent" ? `subagent-row-${++subagents}` : undefined
  }
  const cycle = () => {
    const next = NEXT_LEVEL[level]
    setLevel(next)
    try {
      localStorage.setItem(storageKey, next)
    } catch {
      // The fold still works when storage is unavailable.
    }
  }
  const hint = `${LEVEL_NAME[level]}, click for ${LEVEL_NAME[NEXT_LEVEL[level]]}`
  const chevron = hasTasks && (
    <Button
      type="button"
      emphasis="ghost"
      tone="muted"
      size="sm"
      data-mock-part="chevron"
      flexShrink="0"
      marginStart="auto"
      w="8"
      px="0"
      justifyContent="center"
      fontSize="lg"
      aria-label={hint}
      title={hint}
      onClick={cycle}
    >
      <Box as="span" aria-hidden="true" rotate={LEVEL_ROTATE[level]}>
        <LuChevronRight />
      </Box>
    </Button>
  )
  const rowList = orderRows(withKeys(tasks, taskKey)).filter(({ item }) =>
    level === "full" ? true : !item.finished,
  )
  const summaryOnly = !workingHeader && level === "summary" && counts.running === 0
  const showSummary = level === "summary" && counts.ended > 0
  const showList = showRunning && rowList.length > 0
  const idleTitle =
    level === "line" ? (
      <Text as="span" fontSize="sm" color="text.muted" {...ELLIPSIS}>
        {countsText(counts)}
      </Text>
    ) : summaryOnly ? (
      <SummaryLine counts={counts} />
    ) : (
      <Text as="span" fontSize="sm" color="text.muted">
        Tasks
      </Text>
    )
  return (
    <Card tone="muted" live={!!working} maxHeight="40dvh" data-mock-part="working-card">
      <Box display="flex" alignItems="center" gap="2" data-mock-part="header">
        {workingHeader ? (
          <>
            <WorkingRow {...workingHeader} current={current} others={others} inCard />
            {hasTasks && level === "line" && (
              <Text as="span" fontSize="xs" color="text.dim" flex="0 1 auto" {...ELLIPSIS}>
                {countsText(counts)}
              </Text>
            )}
          </>
        ) : (
          <Box display="flex" flex="1" minW="0">
            {idleTitle}
          </Box>
        )}
        {chevron}
      </Box>
      {(showList || (showSummary && !summaryOnly)) && (
        <Box
          display="flex"
          flexDirection="column"
          gap="2"
          minH="0"
          {...(working && { mt: "2", pt: "2", borderTopWidth: "1px", borderColor: "border" })}
        >
          {showList && (
            /* The padding and equal negative margin keep an open row's bleed and the focus rings unclipped. */
            <Box
              role="list"
              aria-label="Tasks"
              display="flex"
              flexDirection="column"
              gap="2"
              fontSize="sm"
              minH="0"
              overflowY="auto"
              p="2"
              m="-2"
            >
              {rowList.map(({ key, item: t }) => (
                <TaskRow
                  key={key}
                  task={t}
                  sessionId={sessionId}
                  now={now}
                  open={openRows.has(key)}
                  onToggle={() => toggleRow(key)}
                  mockPart={rowPart(t)}
                />
              ))}
            </Box>
          )}
          {showSummary && !summaryOnly && <SummaryLine counts={counts} />}
        </Box>
      )}
    </Card>
  )
}
