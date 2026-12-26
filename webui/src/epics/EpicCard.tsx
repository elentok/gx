import { Box, Link, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useState, type ReactNode } from "react"
import type { FetchDefaultHarnesses } from "../agents/newSession"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useProjectClaudeGate } from "../claude/useClaudeGate"
import {
  CardActionAnswer,
  CardActionContinue,
  CardActionCreatePR,
  CardActionDesign,
  CardActionMarkMerged,
  CardActionMerge,
  CardActionOpen,
  CardActionOpenEpic,
  CardActionOpenPR,
  CardActionOpenTicket,
  CardActionQueue,
  CardActionStashMerge,
  CardActionTryAgain,
  CardActionRebaseTryAgain,
  CardActionRebaseResume,
  CardActionUnhold,
  CardKindDesign,
  CardKindOneOff,
  CardKindFollowUps,
  CardKindImplementation,
  SectionNeedsYou,
  SectionOnHold,
  type CardAction,
  type EpicListRow,
  type SessionInfo,
  type Workspace,
} from "../generated/server"
import { BackLinkLine } from "../page/initiatives/BackLinkLine"
import { PAGE_ATTR, PAGE_OPEN_ATTR } from "../select/pageKeys"
import { SelectBox } from "../page/shell/SidebarSelect"
import { followUpsFocus } from "../workspaces/followUpsBadge"
import {
  ItemMenu,
  itemOfAnyCard,
  postUnhold,
  type ItemWriters,
} from "../page/workspaces/itemActions"
import { costsHref, designHref, epicHref, followUpsProjectHref, ticketHref } from "../hrefs"
import { postOpenDesign, type OpenDesign } from "../design/open"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { useWrite } from "../useWrite"
import { launchOrVerdictText } from "../page/verdict/verdict"
import { ProgressRing } from "../ui/progress-ring/ProgressRing"
import { MenuSlot } from "../ui/Star"
import { EpicActionButton } from "../page/epics/EpicActionButton"
import { titleHref } from "./cardLinks"
import { timeLabel } from "./cardTime"
import { mergeToast } from "./MergeButton"
import { useEntityActions } from "../page/workspaces/itemActions"
import type { ActionWriters } from "../actions/useActions"
import {
  postEpicCreatePR,
  postEpicMarkMerged,
  postEpicMerge,
  postEpicStashMerge,
  postEpicTryAgain,
  postEpicRebaseTryAgain,
  postEpicRebaseResume,
  postQueueAdd,
  type PostEpicWrite,
} from "./queue"
import { stoppingStatus } from "../epic/waiting"
import { PrLine } from "./PrLine"
import {
  READY_FOR_REVIEW_REASON,
  RING_KIND,
  hasNoFractionYet,
  isLive,
  isReadyForReview,
  isReadyToQueue,
  isRemovedDone,
  isStopping,
  followUpsTone,
  needsYouTone,
  ringArc,
  ringProgress,
  ringTone,
} from "./ring"

function ringLabel(row: EpicListRow): string {
  if (hasNoFractionYet(row)) return "…"
  if (row.card_kind === CardKindDesign || row.card_kind === CardKindFollowUps)
    return `${row.ring_progress ?? 0}%`
  if (row.card_kind === CardKindImplementation) return `${row.done}/${row.total}`
  return ""
}

function secondsLeft(endsAt: string | undefined): number | undefined {
  return endsAt ? Math.max(0, Math.ceil((Date.parse(endsAt) - Date.now()) / 1000)) : undefined
}

function useCountdown(endsAt: string | undefined): number | undefined {
  const [seconds, setSeconds] = useState(() => secondsLeft(endsAt))
  useEffect(() => {
    setSeconds(secondsLeft(endsAt))
    if (!endsAt) return
    const id = setInterval(() => setSeconds(secondsLeft(endsAt)), 1000)
    return () => clearInterval(id)
  }, [endsAt])
  return seconds
}

export interface CardWrites {
  queue?: PostEpicWrite
  merge?: PostEpicWrite
  stashMerge?: PostEpicWrite
  tryAgain?: PostEpicWrite
  rebaseTryAgain?: PostEpicWrite
  rebaseResume?: PostEpicWrite
  createPR?: PostEpicWrite
  markMerged?: PostEpicWrite
  openDesign?: OpenDesign
  /** Goes to a hash route. */
  navigate?: (href: string) => void
  unhold?: ItemWriters["unhold"]
  fetchDefaults?: FetchDefaultHarnesses
}

/** A button that starts a Design agent. A component, so that only such a button asks for the gate. */
function ClaudeGated({
  project,
  fetchDefaults,
  children,
}: {
  project: string
  fetchDefaults?: FetchDefaultHarnesses
  children: (blocked: boolean) => ReactNode
}) {
  const gate = useProjectClaudeGate(project, fetchDefaults)
  return (
    <>
      {gate && <ClaudeGateNote gate={gate} />}
      {children(!!gate)}
    </>
  )
}

/**
 * Open on GitHub is the PR line's link, so the footer leaves it out. A failing PR is the exception: the mock's
 * footer is just Open PR beside Try again, and Mark as merged has no card button.
 */
const footerActions = (row: EpicListRow): CardAction[] => {
  // A rebase leaves the card only its own two exits.
  if (row.rebase_state) {
    return (row.actions ?? []).filter(
      (a) => a.kind === CardActionRebaseTryAgain || a.kind === CardActionRebaseResume,
    )
  }
  // Queue is on the epic page of a stopping epic.
  const all = (row.actions ?? []).filter((a) => !(isStopping(row) && a.kind === CardActionQueue))
  const create = all.find((a) => a.kind === CardActionCreatePR)
  // Create PR stands alone in a pr project and sits left of Merge, the main button, in a merge project.
  if (create) {
    const merges = all.filter((a) => a.kind === CardActionMerge || a.kind === CardActionStashMerge)
    return [create, ...merges]
  }
  const tryAgain = all.find((a) => a.kind === CardActionTryAgain)
  if (tryAgain) {
    const queue = all.filter((a) => a.kind === CardActionQueue)
    return [...all.filter((a) => a.kind === CardActionOpenPR), tryAgain, ...queue]
  }
  return all.filter((a) => a.kind !== CardActionOpenPR && a.kind !== CardActionMarkMerged)
}

const goTo = (href: string) => {
  window.location.hash = href
}

/** A failed rebase's exit, run through the registry so that the card asks what the epic page asks. */
function RebaseExit({
  action,
  address,
  state,
  writers,
}: {
  action: CardAction
  address: string
  state: string
  writers: Pick<ActionWriters, "rebaseTryAgain" | "rebaseResume">
}) {
  const { get } = useEntityActions(
    { kind: "epic", key: address, name: address.slice(address.indexOf(":") + 1) },
    [],
    {},
    { state, writers },
  )
  const exit = get(action.kind)
  return (
    <Button
      tone="running"
      emphasis={action.kind === CardActionRebaseResume ? "secondary" : "main"}
      disabled={exit?.disabled}
      onClick={(e) => exit?.run(e.currentTarget)}
    >
      {action.label}
    </Button>
  )
}

function ActionButtons({
  row,
  writes,
  onChanged,
}: {
  row: EpicListRow
  writes: CardWrites
  onChanged: () => void
}) {
  const {
    queue = postQueueAdd,
    merge = postEpicMerge,
    stashMerge = postEpicStashMerge,
    tryAgain = postEpicTryAgain,
    rebaseTryAgain = postEpicRebaseTryAgain,
    rebaseResume = postEpicRebaseResume,
    createPR = postEpicCreatePR,
    openDesign = postOpenDesign,
    navigate = goTo,
    unhold = postUnhold,
  } = writes
  const { run, pending } = useWrite()

  const thenChanged =
    (post: PostEpicWrite): PostEpicWrite =>
    async (body) => {
      const res = await post(body)
      if (!res.refused) onChanged()
      return res
    }

  const startDesign = (epic: string) =>
    run(() => openDesign({ epic }), { onDone: () => navigate(designHref(epic)) })

  const mainIndex = row.card_kind === CardKindFollowUps ? footerActions(row).length - 1 : 0

  function button(a: CardAction, i: number) {
    const target = a.target ?? row.address
    // On a Follow-ups card the step button is last, with Retry failed small beside it.
    const emphasis = i === mainIndex ? "main" : "secondary"
    if (a.kind === CardActionOpenPR) {
      return (
        <Button
          key={i}
          tone="running"
          emphasis="secondary"
          onClick={() => window.open(a.link, "_blank", "noopener,noreferrer")}
        >
          Open PR
        </Button>
      )
    }
    if (a.kind === CardActionCreatePR) {
      return (
        <EpicActionButton
          key={i}
          address={target}
          state={row.state}
          post={createPR}
          label={a.label}
          emphasis={footerActions(row).length > 1 ? "secondary" : undefined}
          pendingLabel="Creating PR…"
          spinner={false}
          onDone={onChanged}
        />
      )
    }
    if (
      a.kind === CardActionQueue ||
      a.kind === CardActionMerge ||
      a.kind === CardActionStashMerge ||
      a.kind === CardActionTryAgain
    ) {
      const isQueue = a.kind === CardActionQueue
      const isStash = a.kind === CardActionStashMerge
      const isTryAgain = a.kind === CardActionTryAgain
      return (
        <EpicActionButton
          key={i}
          address={target}
          state={row.state}
          post={isQueue ? queue : isStash ? stashMerge : isTryAgain ? tryAgain : merge}
          label={a.label}
          emphasis={isStash ? "secondary" : undefined}
          tone={a.kind === CardActionMerge && isRemovedDone(row) ? "done" : undefined}
          pendingLabel={isQueue ? "Queueing…" : isTryAgain ? "Trying again…" : "Merging…"}
          success={isQueue || isStash || isTryAgain ? undefined : (res) => mergeToast(target, res)}
          onDone={onChanged}
        />
      )
    }
    if (a.kind === CardActionRebaseTryAgain || a.kind === CardActionRebaseResume) {
      return (
        <RebaseExit
          key={i}
          action={a}
          address={target}
          state={row.state}
          writers={{
            rebaseTryAgain: thenChanged(rebaseTryAgain),
            rebaseResume: thenChanged(rebaseResume),
          }}
        />
      )
    }
    const followUps = row.card_kind === CardKindFollowUps
    const onClick = {
      [CardActionUnhold]: () => void run(() => unhold(target)),
      [CardActionDesign]: () => startDesign(target),
      [CardActionContinue]: () => startDesign(target),
      [CardActionOpen]: () =>
        navigate(a.link ?? (followUps ? followUpsProjectHref(target) : designHref(target))),
      [CardActionAnswer]: () =>
        navigate(a.link ?? (followUps ? followUpsProjectHref(target) : ticketHref(target))),
      [CardActionOpenTicket]: () => navigate(ticketHref(target)),
      [CardActionOpenEpic]: () => navigate(epicHref(target)),
    }[a.kind]
    const startsAgent = a.kind === CardActionDesign || a.kind === CardActionContinue
    const plain = (blocked: boolean) => (
      <Button
        key={i}
        tone="running"
        emphasis={emphasis}
        disabled={pending || blocked}
        onClick={onClick}
      >
        {pending && startsAgent && <Spinner size="sm" />}
        {a.label}
      </Button>
    )
    if (!startsAgent || followUps) return plain(false)
    return (
      <ClaudeGated key={i} project={row.project} fetchDefaults={writes.fetchDefaults}>
        {plain}
      </ClaudeGated>
    )
  }

  return <>{footerActions(row).map(button)}</>
}

/** Actions the card builds by hand or leaves to its page. */
const LEFT_TO_PAGE = ["open-design-epic", "new-session", "delete-design"]

/** One /v1/epics card row. */
export function EpicCard({
  row,
  now = Date.now(),
  writes = {},
  workspaces = [],
  sessions = [],
  onChanged = () => {},
  select,
}: {
  row: EpicListRow
  /** Every session; a Design card offers Stop when exactly one of its own is live. */
  sessions?: SessionInfo[]
  /** Set while the page is in select mode: the card's corner checkbox. */
  select?: { checked: boolean; onToggle: () => void }
  /** The page clock, in epoch milliseconds. */
  now?: number
  writes?: CardWrites
  /** The ordered workspaces the "..." menu moves between. */
  workspaces?: Workspace[]
  onChanged?: () => void
}) {
  const time = timeLabel(row.time_kind, row.time_start, now)
  const kind = RING_KIND[row.card_kind ?? CardKindImplementation]
  const needsYou = row.section === SectionNeedsYou
  const seconds = useCountdown(row.countdown_ends_at)
  // The countdown wins, then the launch step or cap wait (one line, never both), then the server's reason.
  const reason =
    seconds !== undefined
      ? `Next run starts in ${seconds}s`
      : (launchOrVerdictText(row.launch_step, row.verdict, row.reason) ??
        row.reason ??
        row.step_line ??
        (isReadyForReview(row) ? READY_FOR_REVIEW_REASON : undefined))
  const hasButtons = footerActions(row).length > 0
  const removedDone = isRemovedDone(row)
  const tone = needsYou && !removedDone ? needsYouTone(row) : undefined
  const followUps = row.card_kind === CardKindFollowUps
  const pillTone = followUps && row.state_pill ? followUpsTone(row) : tone
  const held = row.section === SectionOnHold
  const markMerged = row.actions?.find((a) => a.kind === CardActionMarkMerged)
  const markMergedAddress = markMerged?.target ?? row.address
  // The registry's Mark as merged offers itself to every live epic; the server's action list decides here.
  const menuHide = markMerged ? LEFT_TO_PAGE : [...LEFT_TO_PAGE, "mark-merged"]
  const menuWriters = {
    markMerged: async (body: Parameters<PostEpicWrite>[0]) => {
      const res = await (writes.markMerged ?? postEpicMarkMerged)({
        ...body,
        address: markMergedAddress,
      })
      if (!res.refused) onChanged()
      return res
    },
  }
  return (
    <Box
      className="group"
      data-kind={kind}
      data-mock-part="card"
      {...{ [PAGE_ATTR]: row.address }}
      data-focus-ring="inset"
      data-section={row.section}
      data-focus={row.card_kind === CardKindFollowUps ? followUpsFocus(row.project) : undefined}
      opacity={held ? 0.6 : undefined}
      position="relative"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      p="20px"
      display="flex"
      flexDirection="column"
      gap="3"
      style={
        select?.checked
          ? {
              borderColor: "var(--chakra-colors-tone-running-fg)",
              background: "var(--chakra-colors-tone-running-bg)",
            }
          : tone && !row.rebase_state
            ? {
                borderColor: `color-mix(in srgb, var(--chakra-colors-tone-${tone}-fg) 40%, var(--chakra-colors-border))`,
              }
            : undefined
      }
    >
      {select && (
        <Box position="absolute" top="12px" left="12px" zIndex="2" display="flex">
          <SelectBox
            checked={select.checked}
            label={`Select ${row.name}`}
            onToggle={select.onToggle}
            size="20px"
          />
        </Box>
      )}
      <Box display="flex" alignItems="center" gap="4" pl={select ? "26px" : undefined}>
        <ProgressRing
          progress={ringProgress(row)}
          tone={ringTone(row)}
          arc={ringArc(row)}
          kind={kind}
          label={ringLabel(row)}
          live={isLive(row)}
        />
        <Box minW="0">
          <Link
            href={titleHref(row)}
            {...{ [PAGE_OPEN_ATTR]: "" }}
            color="inherit"
            fontFamily="condensed"
            fontSize="24px"
            fontWeight="600"
            lineHeight="1.15"
          >
            {row.name}
          </Link>
          <Text fontSize="15px">
            <Text as="span" color="text.dim">
              {row.project}
            </Text>
            {row.workspace && (
              <>
                {" · "}
                <Text as="span" data-testid="workspace" color="text.dim">
                  {row.workspace}
                </Text>
              </>
            )}
            {" · "}
            {time && (
              <>
                <Text
                  as="span"
                  data-testid="time"
                  color="text.dim"
                  whiteSpace="nowrap"
                  title={new Date(row.time_start ?? "").toLocaleString()}
                >
                  {time}
                </Text>
                {" · "}
              </>
            )}
            <Text
              as="span"
              data-testid="status"
              color={
                row.rebase_state === "failed"
                  ? "tone.paused.fg"
                  : row.rebase_state || isStopping(row)
                    ? "tone.waiting.fg"
                    : isReadyForReview(row)
                      ? "tone.done.fg"
                      : removedDone
                        ? "tone.waiting.fg"
                        : row.pr && !tone
                          ? "kind.design.fg"
                          : isReadyToQueue(row)
                            ? "tone.running.fg"
                            : `kind.${kind}.fg`
              }
            >
              {row.stopping?.length ? stoppingStatus(row.stopping) : row.status_words}
            </Text>
          </Text>
          <BackLinkLine link={row} />
        </Box>
        <Box ml="auto" flex="none">
          <MenuSlot starred={row.starred}>
            <ItemMenu
              item={itemOfAnyCard(row, sessions)}
              workspaces={workspaces}
              writers={menuWriters}
              hide={menuHide}
              state={row.state}
              lead={
                row.card_kind === CardKindOneOff || followUps
                  ? undefined
                  : [
                      {
                        value: "costs",
                        label: "Costs",
                        onSelect: () => goTo(costsHref(row.address)),
                      },
                    ]
              }
              roving
            />
          </MenuSlot>
        </Box>
      </Box>
      {row.queued_slice && (
        <Box
          data-testid="queued-line"
          data-mock-part="queued-line"
          display="flex"
          flexWrap="wrap"
          alignItems="center"
          gap="2"
          fontSize="14px"
          color="text.dim"
        >
          <Chip tone="waiting" fontSize="12px">
            queued
          </Chip>
          <span>
            Next Slice in the queue:{" "}
            <Link href={epicHref(row.queued_slice)} color="tone.running.fg">
              {row.queued_slice.slice(row.queued_slice.indexOf(":") + 1)}
            </Link>
          </span>
        </Box>
      )}
      <PrLine row={row} />
      {!row.rebase_state && ((needsYou && !removedDone) || pillTone || reason) && (
        <Box
          display="flex"
          flexDirection={followUps ? "row" : "column"}
          flexWrap={followUps ? "wrap" : undefined}
          alignItems={followUps ? "center" : "flex-start"}
          gap="2"
        >
          {pillTone && (
            <Box
              data-testid="pill"
              display="inline-flex"
              alignItems="center"
              gap="2"
              h="26px"
              px="3"
              borderRadius="full"
              fontSize="14px"
              color={`tone.${pillTone}.fg`}
              bg={`tone.${pillTone}.bg`}
            >
              <Box w="7px" h="7px" borderRadius="full" bg="currentColor" />
              {row.state_pill}
            </Box>
          )}
          {reason && (
            <Text
              data-testid="reason"
              fontSize="14px"
              color="text.dim"
              // A reason can hold a path with no spaces, which widens a phone page otherwise.
              overflowWrap="anywhere"
              lineClamp={followUps ? undefined : "2"}
            >
              {reason}
            </Text>
          )}
        </Box>
      )}
      {hasButtons && (
        <Box
          data-testid="footer"
          mt="auto"
          display="flex"
          flexWrap="wrap"
          justifyContent="flex-end"
          alignItems="center"
          gap="2"
        >
          <ActionButtons row={row} writes={writes} onChanged={onChanged} />
        </Box>
      )}
    </Box>
  )
}
