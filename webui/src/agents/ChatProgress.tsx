import { Box, Text, chakra } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { LuTrash2 } from "react-icons/lu"
import {
  closeConfirm,
  currentConfirm,
  openConfirm,
  useConfirmRequest,
  type ConfirmRequest,
} from "../actions/confirmRequest"
import { useConnectionContext } from "../connection"
import type { ProgressList, SessionChatResponse } from "../generated/server"
import { useLatest } from "../hooks"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import type { SteppedModel } from "../stepped/model"
import { Progress, StepsSheet } from "../stepped/Progress"
import { Button } from "../ui/button/Button"
import { ProgressRing } from "../ui/progress-ring/ProgressRing"
import { useDevice } from "../useWide"
import { postRemoveProgress } from "./sessionWrites"
import { StarButton, useStarLinks } from "./StarButton"

const closedKey = (sessionId: string) => `gx.chatProgress.closed.${sessionId}`

// Storage is a convenience; without it the panel only reopens after a reload.
function readClosed(sessionId: string): boolean {
  try {
    return localStorage.getItem(closedKey(sessionId)) === "1"
  } catch {
    return false
  }
}

function writeClosed(sessionId: string, closed: boolean) {
  try {
    if (closed) localStorage.setItem(closedKey(sessionId), "1")
    else localStorage.removeItem(closedKey(sessionId))
  } catch {
    // See above.
  }
}

function modelOf(list: ProgressList, sessionId: string): SteppedModel {
  const steps = list.steps.map((s) => ({ step: s.name, label: s.name, state: s.state }))
  const passed = steps.filter((s) => s.state === "done" || s.state === "skipped").length
  const notes = list.steps.flatMap((s) => {
    if (!s.detail) return []
    return [[s.name, s.state === "stopped" ? `Stopped: ${s.detail}` : s.detail]]
  })
  return {
    flow: "chat",
    key: sessionId,
    steps,
    ringPercent: Math.round((100 * passed) / steps.length),
    done: !!list.finished,
    tickets: [],
    notes: Object.fromEntries(notes),
  }
}

/** The step the closed line names: where the work stands. */
function shownStep({ steps }: ProgressList): number {
  for (const state of ["stopped", "current", "todo"]) {
    const at = steps.findIndex((s) => s.state === state)
    if (at >= 0) return at
  }
  return steps.length - 1
}

/**
 * The Progress column beside a chat and its header ring button, or once the person closed them for
 * this chat, the one line above the message box. Below desktop, or when condensed, the line is
 * always there and opens a sheet instead. All are empty without a step list.
 */
export function useChatProgress({
  sessionId,
  name: chatName,
  list,
  chat,
  refetch,
  connected,
  focusFallback,
  condensed,
}: {
  condensed?: boolean
  sessionId: string
  /** The chat's title, which names the sheet. */
  name: string
  /** Takes focus when the sheet closes and the line that opened it is gone. */
  focusFallback: () => void
  /** Missing for a session that gets no panel: one without a step list, or not a Chat. */
  list: ProgressList | undefined
  chat: SessionChatResponse | undefined
  refetch: () => void
  connected: boolean
}) {
  // Holds the choice for this page when storage is unavailable, and repaints on it.
  const [choice, setChoice] = useState<{ sessionId: string; closed: boolean }>()
  // Set only by a click, so loading a chat that is already closed moves no focus.
  const toFocus = useRef(false)
  const focusOnClick = (el: HTMLButtonElement | null) => {
    if (!el || !toFocus.current) return
    toFocus.current = false
    el.focus()
  }
  const desktop = useDevice() === "desktop"
  const keyboardOpen = useKeyboardOpen()
  const beside = desktop && !condensed
  // Before useStepsSheet: their effects run in this order.
  const { askRemove, removing } = useRemoveProgress({ sessionId, list, focusFallback })
  const { lineRef, sheetOpen, openSheet, closeSheet } = useStepsSheet({
    sessionId,
    available: !beside && !!list?.steps.length,
    focusFallback,
  })
  const closed = choice?.sessionId === sessionId ? choice.closed : readClosed(sessionId)
  if (!list?.steps.length) return {}

  const choose = (closed: boolean) => {
    toFocus.current = true
    writeClosed(sessionId, closed)
    setChoice({ sessionId, closed })
  }
  const removeButton = <RemoveButton connected={connected} running={removing} onClick={askRemove} />
  const model = modelOf(list, sessionId)
  const stopped = list.steps.some((s) => s.state === "stopped")
  const ring = (
    <ProgressRing
      progress={model.ringPercent / 100}
      tone={stopped ? "paused" : model.done ? "done" : "running"}
      kind="implementation"
      size="compact"
    />
  )
  const starred = (
    <StarredLinks
      key={sessionId}
      sessionId={sessionId}
      chat={chat}
      refetch={refetch}
      connected={connected}
    />
  )
  if (!beside || closed) {
    const at = shownStep(list)
    const { name } = list.steps[at]!
    const line = (
      <chakra.button
        ref={(el: HTMLButtonElement | null) => {
          lineRef.current = el
          focusOnClick(el)
        }}
        type="button"
        data-mock-part="step-strip"
        aria-haspopup={beside ? undefined : "dialog"}
        onClick={() => (beside ? choose(false) : openSheet())}
        // With the keyboard up the chat needs the height, as with the header.
        display={keyboardOpen && !desktop ? "none" : "flex"}
        alignItems="center"
        gap="3"
        w="full"
        mb="2"
        px="3"
        py="2"
        bg="surface.raised"
        borderRadius="box"
        textAlign="left"
        cursor="pointer"
        fontSize="sm"
      >
        {ring}
        <Text as="span" fontWeight="700" color={stopped ? "tone.paused.fg" : "text"} flex="none">
          {name}
        </Text>
        <Text as="span" color="text.muted" truncate flex="1" minW="0">
          {model.notes?.[name]}
        </Text>
        <Text as="span" color="text.muted" flex="none">
          {at + 1} of {list.steps.length}
        </Text>
      </chakra.button>
    )
    const sheet = sheetOpen && (
      <StepsSheet
        model={model}
        ring={ring}
        label={chatName}
        tools={removeButton}
        footer={starred}
        onClose={closeSheet}
      />
    )
    return { line, sheet }
  }
  const button = (
    <Button
      ref={focusOnClick}
      emphasis="ghost"
      tone="muted"
      aria-label="Hide progress"
      data-mock-part="progress-button"
      onClick={() => choose(true)}
    >
      {ring}
    </Button>
  )
  const column = (
    <Box data-mock-part="panel" w="300px" flex="none" ml="4" minH="0" overflowY="auto">
      <Box bg="surface.raised">
        <Box display="flex" alignItems="center" justifyContent="space-between" px="3" pt="3">
          <Heading>Progress</Heading>
          {removeButton}
        </Box>
        <Progress model={model} flush />
        {starred}
      </Box>
    </Box>
  )
  return { button, column }
}

/** The "Remove progress?" confirm, from the trash button until the session is read without the list. */
function useRemoveProgress({
  sessionId,
  list,
  focusFallback,
}: {
  sessionId: string
  list: ProgressList | undefined
  focusFallback: () => void
}) {
  const conn = useConnectionContext()
  const request = useConfirmRequest()
  const focusLater = useLatest(focusFallback)
  // The remove confirm this hook opened, and the chat it is about.
  const removal = useRef<{ request: ConfirmRequest; sessionId: string }>(undefined)
  const [running, setRunning] = useState<ConfirmRequest>()
  // Also how a confirmed removal finishes: the confirm stays up until the session is read without the list.
  useEffect(() => {
    const mine = removal.current
    if (!mine) return
    const open = currentConfirm() === mine.request
    if (open && mine.sessionId === sessionId && list?.steps.length) return
    removal.current = undefined
    if (!open) return
    closeConfirm()
    if (mine.sessionId === sessionId) focusFallback()
  })
  // The confirm outlives the chat page, and nothing else can close a confirmed one.
  useEffect(
    () => () => {
      if (currentConfirm() === removal.current?.request) closeConfirm()
    },
    [],
  )
  const askRemove = (anchor: HTMLElement) => {
    const ask: ConfirmRequest = {
      actionId: "remove-progress",
      entityName: "progress",
      group: "danger",
      confirmLabel: "Remove",
      dismissLabel: "Cancel",
      title: "Remove progress?",
      body: { lines: ["The step list goes away. Starred links stay."] },
      surface: { mode: "anchor", anchor },
      // Used when the button is gone; focus already moved on stays where it is.
      focusAfter: () => {
        if (document.activeElement === document.body) focusLater.current()
        return document.activeElement as HTMLElement | null
      },
      onConfirm: async () => {
        setRunning(ask)
        let accepted = false
        try {
          const res = await postRemoveProgress({ id: sessionId })
          if (res.refused) return res
          accepted = true
        } finally {
          conn.refresh()
          if (!accepted) setRunning(undefined)
        }
        // Never settles: an effect above closes the confirm.
        return new Promise<never>(() => {})
      },
    }
    removal.current = { request: ask, sessionId }
    openConfirm(ask)
  }
  return { askRemove, removing: !!running && running === request }
}

/** Whether the steps sheet is open, and where focus goes once it closes. */
function useStepsSheet({
  sessionId,
  available,
  focusFallback,
}: {
  sessionId: string
  /** False where there is no sheet: beside the column, or without a step list. */
  available: boolean
  focusFallback: () => void
}) {
  const lineRef = useRef<HTMLButtonElement | null>(null)
  const [openFor, setOpenFor] = useState<string>()
  const sheetOpen = openFor === sessionId && available
  const wasOpen = useRef<string>(undefined)
  // An effect, so one place serves Close, Escape and a list that went away, after the line settled.
  useEffect(() => {
    if (sheetOpen) {
      wasOpen.current = sessionId
      return
    }
    const openedFor = wasOpen.current
    if (openedFor === undefined) return
    wasOpen.current = undefined
    // Or a list that comes back would reopen the sheet on its own.
    setOpenFor(undefined)
    if (openedFor !== sessionId) return
    if (lineRef.current) lineRef.current.focus()
    else focusFallback()
  })
  return {
    lineRef,
    sheetOpen,
    openSheet: () => setOpenFor(sessionId),
    closeSheet: () => setOpenFor(undefined),
  }
}

function Heading({ children }: { children: string }) {
  return (
    <Text fontSize="13px" color="text.dim" textTransform="uppercase">
      {children}
    </Text>
  )
}

function RemoveButton({
  connected,
  running,
  onClick,
}: {
  connected: boolean
  running: boolean
  onClick: (anchor: HTMLElement) => void
}) {
  return (
    // A disabled button lets the hover through, so the wrapper holds the reason.
    <Box as="span" title={connected ? undefined : "Offline. Remove turns on when gx reconnects."}>
      <Button
        emphasis="ghost"
        tone="muted"
        aria-label="Remove progress"
        data-mock-part="remove-progress"
        disabled={!connected || running}
        onClick={(e) => onClick(e.currentTarget)}
      >
        <LuTrash2 />
      </Button>
    </Box>
  )
}

function StarredLinks({
  sessionId,
  chat,
  refetch,
  connected,
}: {
  sessionId: string
  chat: SessionChatResponse | undefined
  refetch: () => void
  connected: boolean
}) {
  const { pending, toggle } = useStarLinks(sessionId, refetch)
  const links = (chat?.links ?? []).filter((l) => l.starred)
  if (links.length === 0) return null
  return (
    <Box px="3" py="3" fontSize="sm">
      <Heading>Starred links</Heading>
      {links.map((l) => (
        <Box key={l.url} display="flex" alignItems="center" gap="1">
          <chakra.a
            href={l.url}
            target="_blank"
            rel="noreferrer"
            flex="1"
            minW="0"
            truncate
            color="tone.running.fg"
          >
            {l.label || l.url}
          </chakra.a>
          <StarButton
            link={l}
            connected={connected}
            off={!connected || pending.has(l.url)}
            onClick={() => void toggle(l)}
          />
        </Box>
      ))}
    </Box>
  )
}
