import { Box, chakra, Popover, Portal, Text } from "@chakra-ui/react"
import { withKeys } from "../uniqueKeys"
import { GxMenu, menuGroups } from "../ui/menu/Menu"
import { MoreActionsButton } from "../ui/menu/MoreActionsButton"
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react"
import { Navigate, useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import type { OpenDesign } from "../design/open"
import { StartDesignButton } from "../page/design/SessionControls"
import { slugOf } from "../slug"
import { useWide } from "../useWide"
import { verdictText } from "../page/verdict/verdict"
import { hasDesignSession, liveSessions } from "../design/view"
import {
  ActionMerge,
  ActionStashMerge,
  CardActionMarkMerged,
  HoldQueuedText,
  SectionOnHold,
  type EpicListRow,
} from "../generated/server"
import { viewDiffOf, type Entity } from "../actions/entity"
import { unarchiveOne } from "../actions/useActions"
import { useEntityActions } from "../page/workspaces/itemActions"
import { useWorkspaces } from "../workspaces/useActiveWorkspace"
import { BlockedBy } from "./BlockedBy"
import { EpicRing } from "../page/epic/EpicRing"
import { MergeButton, StashMergeButton } from "../epics/MergeButton"
import { archiveHref, designHref, epicHref, EPICS_HREF, routePath } from "../hrefs"
import { mainHeading } from "../shell/focusMainHeading"
import { ViewDiffLink } from "../page/diff/ViewDiffLink"
import { CostsLink } from "../epiccosts/CostsLink"
import { formatDate } from "../formatDate"
import { QueueButton } from "../epics/QueueButton"
import { EpicActionButton } from "../page/epics/EpicActionButton"
import {
  postEpicMarkMerged,
  postEpicMarkSeen,
  postEpicRebasePushAgain,
  postEpicRebaseResume,
  postEpicRebaseTryAgain,
  postQueueRemove,
  type PostEpicWrite,
} from "../epics/queue"
import { useEpicList, type EpicList, type FetchEpicList } from "../epics/list"
import { Markdown } from "../page/markdown/Markdown"
import { DetailPage } from "../page/DetailPage"
import { FileLinkProvider, NoFileLinks } from "../files/FileLinkContext"
import { BackLinkLine } from "../page/initiatives/BackLinkLine"
import { PageHeader } from "../page/PageHeader"
import { StarMark } from "../ui/Star"
import { StateHeader } from "../page/StateHeader"
import { PageIcon } from "../page/PageIcon"
import { Badge } from "../ui/badge/Badge"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useDetailReady } from "../useReady"
import { useEpicDetail, type EpicDetail, type FetchEpicDetail } from "./detail"
import type { FixAgent } from "./fixAgent"
import { MoreStats } from "./MoreStats"
import { action, PrActions, PrCard, PrNotice, PrNoticeButtons, PrStage } from "./PrFlow"
import { RetroButton } from "./RetroButton"
import { FollowUpLines } from "./FollowUpLines"
import { TicketCard } from "./TicketCard"
import { stoppingNote } from "./waiting"
import { RebasePanel } from "./RebasePanel"
import {
  cardMeta,
  designStatParts,
  isNotStarted,
  loopStatParts,
  rowContext,
  failedRebase,
  runningRebase,
} from "./rows"
import { FoldRow } from "./FoldRow"
import { foldRows, toggleFold } from "./folds"
import { NotStartedLine } from "./NotStartedLine"
import { SliceLine } from "./SliceLine"
import { MockReviewStrip } from "./MockReviewStrip"
import { sliceOpenButtons } from "./sliceButtons"

function EpicBody({
  detail,
  now,
  designLive,
  fixAgent,
  plain,
  refetch,
}: {
  detail: EpicDetail
  now: number
  designLive: boolean
  fixAgent?: FixAgent
  plain?: boolean
  refetch: () => void
}) {
  const navigate = useNavigate()
  // A ticket stays while it has a follow-up other than the one that left; with none left the epic goes.
  const afterLeave = (left: string) => {
    const stays = detail.rows.some((r) => r.follow_ups?.some((f) => f.address !== left))
    if (stays) refetch()
    else navigate(routePath(EPICS_HREF))
  }
  const ctx = rowContext(detail, now, designLive)
  const pending = useConnectionState(useConnectionContext()).snapshot?.pending
  // Page state only: a reload or another epic starts with every fold closed.
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set<string>())
  const items = foldRows(detail.rows, revealed)
  // The mock names its follow-up lists members-01, members-02 ... in page order.
  const withLines = detail.rows.filter((r) => r.follow_ups?.length).map((r) => r.address)
  // Indent 0 means no parent among the rows, so an unstarted fork of a started ticket stays above the line.
  const lineAt = items.findIndex(
    (item) => item.kind === "row" && item.indent === 0 && isNotStarted(item.row),
  )
  return (
    <Box data-mock-part="list" mt="28px" display="flex" flexDirection="column" gap="8px">
      {items.map((item, i) => {
        if (item.kind === "fold")
          return (
            <FoldRow
              key={`fold:${item.key}`}
              fold={item}
              onToggle={() => setRevealed(toggleFold(revealed, item))}
            />
          )
        const r = item.row
        return (
          <Fragment key={r.address}>
            {i === lineAt && <NotStartedLine />}
            <TicketCard
              row={r}
              meta={cardMeta(r, ctx)}
              indent={item.indent}
              mockPart={i === 0 ? "first-row" : undefined}
              plain={plain}
              fixAgent={fixAgent}
              verdict={
                r.holder_unreachable
                  ? "holder unreachable, retrying"
                  : verdictText(pending, r.address, r.launch_step)
              }
            />
            {!!r.follow_ups?.length && (
              <FollowUpLines
                followUps={r.follow_ups}
                actions={!!detail.follow_up_actions}
                onDone={afterLeave}
                mockPart={`members-0${withLines.indexOf(r.address) + 1}`}
              />
            )}
          </Fragment>
        )
      })}
    </Box>
  )
}

// Start while the Design has no session, Open after; neither on a Done Design. Open makes no call.
function DesignSessionButton({ detail, open }: { detail: EpicDetail; open?: OpenDesign }) {
  const navigate = useNavigate()
  const sessions = useConnectionState(useConnectionContext()).snapshot?.sessions ?? []
  if (detail.steps?.find((s) => s.step === "done")?.state === "done") return null
  const goToDesign = () => navigate(designHref(detail.address).slice(1))
  return hasDesignSession(detail.address, sessions) ? (
    <Button tone="running" onClick={goToDesign}>
      Open design session
    </Button>
  ) : (
    <StartDesignButton address={detail.address} open={open} onStarted={goToDesign} />
  )
}

const QUEUE_LOCKED = "Queue unlocks once all tickets are published"

// The stats line stacks under the title in the header.
function StatsLine({
  detail,
  now,
  designLive,
}: {
  detail: EpicDetail
  now: number
  designLive: boolean
}) {
  // The server's wall clock is as of the fetch, so a running epic adds the time since then.
  // A new detail object is the trigger to take a new fetch time.
  const stamp = useRef({ detail, at: Date.now() })
  if (stamp.current.detail !== detail) stamp.current = { detail, at: Date.now() }
  const fetchedAt = stamp.current.at
  const wallClock =
    detail.state === "running" && detail.wall_clock !== undefined
      ? detail.wall_clock + Math.max(0, (now - fetchedAt) / 1000)
      : detail.wall_clock
  const parts =
    detail.kind === "map"
      ? designStatParts(detail, designLive, now)
      : loopStatParts({ ...detail, wall_clock: wallClock })
  return (
    <Text
      data-testid="stats-line"
      fontSize="inherit"
      lineHeight="normal"
      color="text.dim"
      overflow="hidden"
      textOverflow="ellipsis"
    >
      {withKeys(parts, (p) => p.text).map(({ item: p, index: i, key }) => (
        <Fragment key={key}>
          {i > 0 && " · "}
          {p.tone || p.bright ? (
            <Text
              as="span"
              data-mock-part={i === 0 && p.tone ? "status" : undefined}
              color={p.tone ? `tone.${p.tone}.fg` : "text.muted"}
            >
              {p.text}
            </Text>
          ) : (
            p.text
          )}
        </Fragment>
      ))}
    </Text>
  )
}

/** The header's button row, right-aligned. On phones the buttons wrap to their own row at a touch-friendly height. */
export function ActionRow({ wide, children }: { wide: boolean; children: ReactNode }) {
  return (
    <Box
      data-mock-part="actions"
      display="flex"
      flexWrap="wrap"
      alignItems="center"
      justifyContent="flex-end"
      gap="3"
    >
      <Box
        display="flex"
        flexWrap="wrap"
        alignItems="center"
        gap="2"
        w={wide ? undefined : "full"}
        css={
          wide
            ? undefined
            : {
                "& button": { height: "44px", flex: "1", whiteSpace: "nowrap" },
                // Stretched, its label sits at the left edge.
                "& button[data-mock-part='open-design']": { flex: "none" },
                "& a": { height: "44px" },
              }
        }
      >
        {children}
      </Box>
    </Box>
  )
}

interface PageAction {
  disabled: boolean
  run: (anchor?: HTMLElement) => void
}

const thenRefetch =
  (post: PostEpicWrite, onChanged: () => void): PostEpicWrite =>
  async (body) => {
    const res = await post(body)
    if (!res.refused) onChanged()
    return res
  }

// One bar under a hairline holding the buttons. A merge-blocked epic's notice sits under the bar, and it has no Merge.
function EpicBar({
  address,
  detail,
  wide,
  partner,
  openDesign,
  onChanged,
  onAttached,
  onMarkMerged,
  rebaseExits,
}: {
  address: string
  detail: EpicDetail
  wide: boolean
  partner?: string
  openDesign?: OpenDesign
  onChanged: () => void
  onAttached: () => void
  onMarkMerged: PageAction
  rebaseExits: { tryAgain: PageAction; resume: PageAction; pushAgain: PageAction }
}) {
  const navigate = useNavigate()
  // The epic whose PR open was just stopped: its Create PR takes the focus the Stop button had.
  const [stopped, setStopped] = useState<string>()
  const rebase = runningRebase(detail)
  const rebasePanel = detail.rebase_panel
  const isImpl = !!detail.slice_of
  const queueAfter = detail.slice_place?.queue_after
  const removeAfter = detail.slice_place?.remove_after
  // An archived Design has no live epic page.
  const partnerHref = isImpl && detail.map?.archived ? archiveHref : epicHref
  const costs = <CostsLink address={detail.map?.address ?? address} />
  // While a rebase rewrites the branches, or has failed, the row offers nothing but the costs.
  const actions =
    rebase || failedRebase(detail) ? (
      costs
    ) : (
      <>
        <RetroButton retro={detail.retro} />
        {partner && (
          <Button
            tone="muted"
            emphasis="secondary"
            data-mock-part={isImpl ? "open-design" : undefined}
            onClick={() => navigate(routePath(partnerHref(partner)))}
          >
            {isImpl ? "Open design" : "Open implementation epic"}
          </Button>
        )}
        {detail.draft && isImpl && (
          <Box as="span" title={QUEUE_LOCKED} display="flex" css={wide ? undefined : { flex: "1" }}>
            <Button tone="running" disabled>
              Queue
            </Button>
          </Box>
        )}
        {detail.shows_view_diff && (
          <ViewDiffLink epic={address} base={detail.diff_base} tip={detail.diff_tip} />
        )}
        {costs}
        {detail.kind === "map" && <DesignSessionButton detail={detail} open={openDesign} />}
        {detail.queueable &&
          (queueAfter ? (
            <Box as="span" display="flex" css={wide ? undefined : { flex: "1" }}>
              <Button tone="running" disabled>
                Queue
              </Button>
            </Box>
          ) : (
            <QueueButton address={address} state={detail.state ?? ""} onQueued={onChanged} />
          ))}
        {detail.queued && (
          <Box as="span" display="flex" css={wide ? undefined : { flex: "1" }}>
            {removeAfter ? (
              <Button tone="muted" emphasis="secondary" disabled>
                Remove from queue
              </Button>
            ) : (
              <EpicActionButton
                address={address}
                state={detail.state ?? ""}
                post={postQueueRemove}
                label="Remove from queue"
                pendingLabel="Removing…"
                tone="muted"
                emphasis="secondary"
                onDone={onChanged}
              />
            )}
          </Box>
        )}
        {detail.state === "awaiting-merge" && (
          <MergeButton address={address} state={detail.state} onMerged={onChanged} />
        )}
        <PrActions
          detail={detail}
          onChanged={onChanged}
          onMarkMerged={onMarkMerged}
          onAttached={onAttached}
          focusCreate={stopped === detail.address}
          onCreateFocused={() => setStopped(undefined)}
        />
      </>
    )
  return (
    <>
      <ActionRow wide={wide}>{actions}</ActionRow>
      {rebasePanel && (
        <RebasePanel
          panel={rebasePanel}
          buttons={
            rebasePanel.push_again ? (
              <Button
                tone="running"
                emphasis="secondary"
                data-mock-sample="true"
                disabled={rebaseExits.pushAgain.disabled}
                onClick={(e) => rebaseExits.pushAgain.run(e.currentTarget)}
              >
                Push again
              </Button>
            ) : (
              <>
                <Button
                  tone="running"
                  disabled={rebaseExits.tryAgain.disabled}
                  onClick={(e) => rebaseExits.tryAgain.run(e.currentTarget)}
                >
                  Try again
                </Button>
                <Button
                  tone="running"
                  emphasis="secondary"
                  disabled={rebaseExits.resume.disabled}
                  onClick={(e) => rebaseExits.resume.run(e.currentTarget)}
                >
                  Resume without rebasing
                </Button>
              </>
            )
          }
        />
      )}
      {detail.queueable && queueAfter && (
        <Text
          data-testid="queue-reason"
          data-mock-part="reason"
          mt="2"
          fontSize="14px"
          color="text.dim"
          textAlign="right"
        >
          {`Queue ${slugOf(queueAfter)} first`}
        </Text>
      )}
      {detail.queued && removeAfter && (
        <Text
          data-testid="remove-reason"
          data-mock-part="reason"
          mt="2"
          fontSize="14px"
          color="text.dim"
          textAlign="right"
        >
          {`Remove ${slugOf(removeAfter)} first`}
        </Text>
      )}
      {detail.pr_reason && !detail.pr_notice && (
        <Text data-testid="pr-reason" mt="2" fontSize="14px" color="text.dim" textAlign="right">
          {detail.pr_reason}
        </Text>
      )}
      <PrStage detail={detail} />
      {!detail.pr && (
        <PrNotice detail={detail}>
          <PrNoticeButtons
            detail={detail}
            wide={wide}
            onChanged={onChanged}
            onStopped={() => setStopped(detail.address)}
          />
        </PrNotice>
      )}
      {mergeBlocked(detail) && (
        <MergeBlockNotice address={address} detail={detail} wide={wide} onChanged={onChanged} />
      )}
    </>
  )
}

// The archived page's bar: the stamp, the Retros, the links between a Design and its Slices, and Unarchive. No other action.
function ArchivedBar({
  address,
  detail,
  unarchive,
}: {
  address: string
  detail: EpicDetail
  unarchive: { disabled: boolean; run: () => void }
}) {
  const navigate = useNavigate()
  const slices = (detail.kind === "map" && detail.slices) || []
  const split = slices.length > 1
  const link = (label: string, href: string) => (
    <Button
      key={label}
      tone="muted"
      emphasis="secondary"
      size="sm"
      onClick={() => navigate(routePath(href))}
    >
      {label}
    </Button>
  )
  return (
    <Box display="flex" flexWrap="wrap" alignItems="center" justifyContent="flex-end" gap="3">
      {detail.archived_at && (
        <Badge data-testid="archived-stamp">{`Archived ${formatDate(detail.archived_at)}`}</Badge>
      )}
      <RetroButton label={detail.kind === "map" ? "Design retro" : "Retro"} retro={detail.retro} />
      {slices.map((s) => (
        <RetroButton
          key={s.address}
          label={split ? `${slugOf(s.address)} retro` : "Implementation retro"}
          retro={s.retro}
        />
      ))}
      {sliceOpenButtons(slices).map((b) => link(b.label, archiveHref(b.address)))}
      {detail.slice_of &&
        link("Open design", (detail.map?.archived ? archiveHref : epicHref)(detail.slice_of))}
      {detail.shows_view_diff && (
        <ViewDiffLink epic={address} base={detail.diff_base} tip={detail.diff_tip} />
      )}
      <Button tone="running" disabled={unarchive.disabled} onClick={() => unarchive.run()}>
        Unarchive
      </Button>
    </Box>
  )
}

// The line under the title: the summary on one truncated line. It is a button that opens the full text.
function DescriptionLine({ summary }: { summary: string }) {
  return (
    <Popover.Root lazyMount unmountOnExit positioning={{ placement: "bottom-start", gutter: 8 }}>
      <Popover.Trigger asChild>
        <chakra.button
          type="button"
          aria-label="Show full description"
          display="block"
          maxW="full"
          textAlign="left"
          cursor="pointer"
          overflow="hidden"
          textOverflow="ellipsis"
          whiteSpace="nowrap"
          color="inherit"
        >
          <NoFileLinks>
            <Markdown inline>{summary}</Markdown>
          </NoFileLinks>
        </chakra.button>
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            aria-label="Epic description"
            data-testid="description-popover"
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="min(560px, calc(100vw - 32px))"
            maxH="min(70vh, 480px)"
            overflowY="auto"
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            <Markdown px="4" py="3" fontSize="15px" lineHeight="1.5">
              {summary}
            </Markdown>
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}

// The page's registry actions: the ⋯ menu, plus the footer buttons that run the same actions.
// The card's own verbs (Move, Hold, Archive) need the active card in a workspace; the detail
// alone gives Open PR, Mark as merged (when the server offers it) and Copy ID.
export function useEpicActions(
  address: string,
  detail: EpicDetail | null | undefined,
  card: EpicListRow | undefined,
  onChanged: () => void,
  /** Registry ids the calling page never lists. */
  pageHidden: string[] = [],
  /** The joined card this page is the second address of: only its star (and the workspace Unstar needs) is read. */
  joinedCard?: EpicListRow,
) {
  const { workspaces } = useWorkspaces(useConnectionContext())
  const navigate = useNavigate()
  const wrap = useRef<HTMLSpanElement>(null)
  const markMerged = detail ? action(detail, CardActionMarkMerged) : undefined
  const prLink = detail?.pr?.url
  const entity: Entity | undefined = !detail
    ? undefined
    : {
        kind: "epic",
        key: address,
        name: slugOf(address),
        surface: "page",
        // Unstar is offered to a workspace member only, so a starred joined card lends its workspace.
        workspace: card ? card.workspace : joinedCard?.starred ? joinedCard.workspace : undefined,
        held: card?.section === SectionOnHold,
        starred: (card ?? joinedCard)?.starred,
        holdRefusal: card ? card.hold_refusal : detail.queued ? HoldQueuedText : undefined,
        rebaseOffer: detail.rebase_offer,
        prUrl: prLink,
        archived: !!detail.archived_at,
        map: detail.map,
        viewDiff: viewDiffOf(address, detail),
      }
  const hide = [...pageHidden, ...(markMerged ? [] : ["mark-merged"])]
  const { groups, get } = useEntityActions(
    entity,
    workspaces,
    {
      hide,
      anchor: () => wrap.current?.querySelector("button"),
    },
    {
      state: detail?.state ?? "",
      writers: {
        markMerged: async (body) => {
          const res = await postEpicMarkMerged({
            ...body,
            address: markMerged?.target ?? body.address,
          })
          if (!res.refused) {
            onChanged()
            mainHeading()?.focus()
          }
          return res
        },
        rebaseTryAgain: thenRefetch(postEpicRebaseTryAgain, onChanged),
        rebaseResume: thenRefetch(postEpicRebaseResume, onChanged),
        rebasePushAgain: thenRefetch(postEpicRebasePushAgain, onChanged),
        unarchive: async (a) => {
          const res = await unarchiveOne(a)
          if (!res.refused) navigate(epicHref(res.new_address ?? a).slice(1))
          return res
        },
      },
    },
  )
  const fromFooter = (id: string) => (anchor?: HTMLElement) => get(id)?.run(anchor ?? null)
  const footer = (id: string): PageAction => ({
    disabled: get(id)?.disabled ?? true,
    run: fromFooter(id),
  })
  const menu = (
    <span ref={wrap} style={{ display: "contents" }}>
      <GxMenu trigger={<MoreActionsButton />} items={menuGroups(groups)} />
    </span>
  )
  return {
    menu,
    markMerged: footer("mark-merged"),
    unarchive: footer("unarchive"),
    rebaseExits: {
      tryAgain: footer("rebase-try-again"),
      resume: footer("rebase-resume-without"),
      pushAgain: footer("rebase-push-again"),
    },
  }
}

const mergeBlocked = (detail: EpicDetail) => detail.state === "paused" && !!detail.land_block_reason

const DIRTY_TRUNK = "dirty-trunk"

// The merge block's reason with its fix buttons. A dirty trunk says it short and lists every clashing file.
function MergeBlockNotice({
  address,
  detail,
  wide,
  onChanged,
}: {
  address: string
  detail: EpicDetail
  wide: boolean
  onChanged: () => void
}) {
  const state = detail.state ?? ""
  const dirty = detail.land_block_kind === DIRTY_TRUNK
  const reason = dirty ? "Trunk has local changes" : detail.land_block_reason
  const info = (action: string) => ({
    label: detail.action_info?.[action]?.label,
    tooltip: detail.action_info?.[action]?.tooltip,
  })
  // Only the verbs the epic address can run. Start over needs a ticket id, so it is left out.
  const runnable = [ActionStashMerge, ActionMerge].filter((a) => detail.actions?.includes(a))
  return (
    <Box
      role="region"
      aria-label="Merge blocked"
      data-testid="merge-block-notice"
      mt="14px"
      display="flex"
      alignItems="flex-start"
      gap="10px"
      bg="rgba(255,112,102,0.10)"
      borderRadius="box"
      px="14px"
      py="10px"
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        width="16"
        height="16"
        fill="none"
        stroke="var(--chakra-colors-tone-paused-fg)"
        strokeWidth="1.5"
        style={{ flexShrink: 0, marginTop: 3 }}
      >
        <circle cx="8" cy="8" r="6.5" />
        <path d="M8 7.2v4M8 4.8v.1" strokeLinecap="round" />
      </svg>
      <Box flex="1" fontSize="14px" lineHeight="1.5" color="tone.paused.text">
        <Text data-reason>{`Can't merge: ${reason}`}</Text>
        {dirty && (detail.land_block_files?.length ?? 0) > 0 && (
          <Box as="ul" data-testid="merge-block-files" pl="5" fontFamily="mono">
            {detail.land_block_files?.map((f) => (
              <li key={f}>{f}</li>
            ))}
          </Box>
        )}
        {runnable.length > 0 && (
          <Box
            mt="2"
            display="flex"
            flexWrap="wrap"
            gap="2"
            css={wide ? undefined : { "& button": { height: "44px" } }}
          >
            {runnable.map((a) => {
              const Btn = a === ActionStashMerge ? StashMergeButton : MergeButton
              return (
                <Btn key={a} address={address} state={state} onMerged={onChanged} {...info(a)} />
              )
            })}
          </Box>
        )}
      </Box>
    </Box>
  )
}

type EpicPageProps = {
  address: string
  fetchDetail?: FetchEpicDetail
  openDesign?: OpenDesign
  fetchList?: FetchEpicList
  fixAgent?: FixAgent
  /** The archived epic: read from the archive, one Unarchive action, ticket rows as plain text. */
  readOnly?: boolean
  /** Asked when the active epic is not found, to send the page to the archive. */
  fetchArchived?: FetchEpicDetail
}

// The body reads `useWide`, so it renders inside DetailPage's page mode.
export function EpicPage(props: EpicPageProps) {
  return (
    <DetailPage title={{ kind: "Epic", name: slugOf(props.address) }} mockPart="page">
      {props.readOnly ? <EpicPageBody {...props} list={null} /> : <ActiveEpicPageBody {...props} />}
    </DetailPage>
  )
}

// Only the active page reads the epic list: an archived address can equal an active one.
function ActiveEpicPageBody(props: EpicPageProps) {
  const { list } = useEpicList(props.fetchList, useConnectionContext())
  return <EpicPageBody {...props} list={list} />
}

function EpicNotFound({ address }: { address: string }) {
  return (
    <>
      <StateHeader title={slugOf(address)} />
      <EmptyState title="Epic not found">{address} does not exist.</EmptyState>
    </>
  )
}

function EpicLoading({ address }: { address: string }) {
  return (
    <>
      <StateHeader title={slugOf(address)} />
      <FullScreenLoader label="Loading epic" />
    </>
  )
}

/** No active epic has this address, so it may have been archived. */
function ArchivedFallback({
  address,
  fetchDetail,
}: {
  address: string
  fetchDetail?: FetchEpicDetail
}) {
  const conn = useConnectionContext()
  const { detail, notFound, source } = useEpicDetail(address, conn, fetchDetail, { archived: true })
  // A cached answer may name an epic that has since left the archive.
  if (detail && source === "network")
    return <Navigate to={routePath(archiveHref(address))} replace />
  return notFound ? <EpicNotFound address={address} /> : <EpicLoading address={address} />
}

function EpicPageBody({
  address,
  fetchDetail,
  openDesign,
  fixAgent,
  list,
  readOnly,
  fetchArchived,
}: EpicPageProps & { list: EpicList | null }) {
  const conn = useConnectionContext()
  // Subscribing re-renders the page every tick, which keeps the running clocks counting.
  const sessions = useConnectionState(conn).snapshot?.sessions ?? []
  const wide = useWide()
  const now = Date.now()
  const designLive = liveSessions(address, sessions).length > 0
  // A joined card lists both of its epics; the other one is the Design or its Slice.
  const joinedCard = list?.epics?.find((e) => e.addresses?.includes(address))
  const { detail, notFound, source, refetch } = useEpicDetail(address, conn, fetchDetail, {
    archived: readOnly,
    listedSlices: joinedCard?.slices,
  })
  useDetailReady({ detail, notFound, source })
  // The payload has no name field: the epic name is the address after the project.
  const name = slugOf(address)
  // A split Design's card also lists other Slices, so a Slice takes its Design from the detail.
  const partner = detail?.slice_of ?? joinedCard?.addresses?.find((a) => a !== address)
  // The card speaks for this page only while its active (first) address is this epic.
  const card = joinedCard?.addresses?.[0] === address ? joinedCard : undefined
  // Opening an unread epic marks it seen. A later change to Needs you or Merged raises it again.
  const unread = !readOnly && !!card?.unread
  useEffect(() => {
    if (unread) void postEpicMarkSeen(address).catch(() => {})
  }, [unread, address])
  // A Starred Design's star lives on the Design key, so its Slice page reads only the star from the joined card.
  const starred = (card ?? joinedCard)?.starred
  const page = useEpicActions(address, detail, card, refetch, [], joinedCard)
  // The epic whose PR was just attached: its PR button takes the focus Attach PR had.
  const [attached, setAttached] = useState<string>()

  return (
    <FileLinkProvider base={{ project: address.split(":")[0] }}>
      {notFound ? (
        readOnly ? (
          <EpicNotFound address={address} />
        ) : (
          <ArchivedFallback address={address} fetchDetail={fetchArchived} />
        )
      ) : detail ? (
        <>
          <PageHeader
            title={name}
            icon={<PageIcon kind="epic" />}
            inline={!readOnly && starred ? <StarMark /> : undefined}
            subtitle={
              <>
                <StatsLine detail={detail} now={now} designLive={designLive} />
                <SliceLine detail={detail} />
                <BackLinkLine link={detail} />
                {detail.summary ? <DescriptionLine summary={detail.summary} /> : null}
              </>
            }
            actions={
              <>
                <EpicRing
                  detail={detail}
                  card={card}
                  sessions={sessions}
                  size={wide ? "header" : "headerSm"}
                />
                {page.menu}
              </>
            }
            meta={
              readOnly ? (
                <ArchivedBar address={address} detail={detail} unarchive={page.unarchive} />
              ) : (
                <EpicBar
                  address={address}
                  detail={detail}
                  wide={wide}
                  partner={partner}
                  openDesign={openDesign}
                  onChanged={refetch}
                  onAttached={() => setAttached(address)}
                  onMarkMerged={page.markMerged}
                  rebaseExits={page.rebaseExits}
                />
              )
            }
          />
          <BlockedBy
            detail={detail}
            address={address}
            list={list}
            refetch={refetch}
            readOnly={readOnly}
          />
          {!readOnly && <MockReviewStrip detail={detail} />}
          <PrCard
            detail={detail}
            wide={wide}
            onChanged={refetch}
            focusButton={attached === address}
            onButtonFocused={() => setAttached(undefined)}
          />
          {!!detail.stopping?.length && (
            <Text
              data-testid="stopping-note"
              data-mock-part="note"
              mt="10px"
              fontSize="14px"
              color="text.dim"
            >
              {stoppingNote(detail.stopping)}
            </Text>
          )}
          {detail.total === 0 ? (
            <Text mt="4" color="text.muted">
              No tickets yet
            </Text>
          ) : (
            <EpicBody
              key={address}
              detail={detail}
              now={now}
              designLive={designLive}
              fixAgent={fixAgent}
              plain={readOnly}
              refetch={refetch}
            />
          )}
          <MoreStats detail={detail} />
        </>
      ) : (
        <EpicLoading address={address} />
      )}
    </FileLinkProvider>
  )
}
