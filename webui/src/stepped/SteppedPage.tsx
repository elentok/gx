import { Box, chakra } from "@chakra-ui/react"
import { useCallback, useEffect, useState, type ReactNode } from "react"
import { currentConfirm, useConfirmRequest } from "../actions/confirmRequest"
import { useConnectionContext, useConnectionState } from "../connection"
import { DesignChat } from "../design/ChatLog"
import { hasChat, roundKeyOf, roundOf, useSessionChat, type FetchChat } from "../design/chat"
import { type RoundDraft, useRoundDraft } from "../design/roundDraft"
import { tailCard } from "../design/DeliveryCard"
import { visibleFailure } from "../design/FailureBanner"
import { useFocusReport, type PostFocus } from "../design/focus"
import type { OpenFlow, ResumeSession, StopSession } from "../design/open"
import type { PostAnswer, PostPrompt } from "../design/prompt"
import type { FetchScreen } from "../design/screen"
import { Failure, StartDesignButton } from "../design/SessionControls"
import { FailureKindRateLimit, type SessionInfo } from "../generated/server"
import type { CodexRefusal } from "../shell/modelPickerOpen"
import { SubagentOriginContext } from "../subagentOrigin"
import { PageHeader } from "../page/PageHeader"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { isAnswered } from "../ui/question-sheet/round"
import { useDevice } from "../useWide"
import type { SteppedModel } from "./model"
import { Progress, StepLine, StepsSheet, summaryLine, type ExtraStep } from "./Progress"
import { ViewSwitch, type ChatView } from "./ViewSwitch"

/** The injected actions the frame talks to the server through. */
export interface SteppedActions {
  fetchChat?: FetchChat
  post?: PostPrompt
  answer?: PostAnswer
  /** Required, so no flow opens its session on another flow's route. */
  open: OpenFlow
  /** Off drops New session from the ⋯ menu and the failure banner. */
  newSession?: boolean
  stop?: StopSession
  resume?: ResumeSession
  fetchScreen?: FetchScreen
  focus?: PostFocus
}

/** The Design page's own ⋯ menu (registry actions). */
export type DesignMenu = (ctx: {
  shown?: SessionInfo
  live: SessionInfo[]
  onSelect: (id: string) => void
  onOpenChange: (open: boolean) => void
  noSessionStart?: boolean
}) => ReactNode

export interface SteppedPageProps {
  /** The flow's key: a Design's map address. */
  address: string
  /** This page's router path, which its subagent links lead back to. */
  origin?: string
  title: string
  icon: ReactNode
  wide: boolean
  /** Absent until the flow's data has loaded. */
  model?: SteppedModel
  /** The progress ring at a size; absent until the flow's data has loaded. */
  ring?: (size: "header" | "headerSm" | "compact") => ReactNode
  /** Live sessions, newest first, and the one shown unless the reader picks another. */
  live: SessionInfo[]
  current?: SessionInfo
  actions: SteppedActions
  startLabel: string
  startFailure?: string
  startRefused?: CodexRefusal
  /** The shown session is over but the flow can go on: the header offers Continue. */
  resumable?: boolean
  /** Drops every control that starts or resumes a session; `designMenu` gets it for the ⋯ menu's. */
  noSessionStart?: boolean
  /** What the busy row names: the step the agent reported and, for a ticket step, its title. */
  working: (session?: SessionInfo) => { step?: string; title?: string }
  // Optional parts, each rendered only when given.
  subtitleSuffix?: ReactNode
  chatTop?: (ctx: { questions: boolean }) => ReactNode
  /** A view that takes the chat's place until the reader picks Chat on the switch it adds. */
  status?: ReactNode
  /** Above an open round's questions. */
  countLine?: ReactNode
  ticketRows?: ReactNode
  /** A step after the flow's own (Retro). */
  extraStep?: ExtraStep
  designMenu: DesignMenu
}

// A rate limit leaves the person nothing to press.
function needsPerson(session: SessionInfo, done?: boolean) {
  const failure = visibleFailure(session.failure, done)
  return (!!failure && failure.kind !== FailureKindRateLimit) || tailCard(session) !== null
}

// The right of the title row, left of the menu: the failed-start message and the Start or Continue button.
function SessionStrip({
  address,
  session,
  actions,
  startFailure,
  startRefused,
  startLabel,
  resumable,
}: Pick<
  SteppedPageProps,
  "address" | "actions" | "startFailure" | "startRefused" | "startLabel" | "resumable"
> & {
  session?: SessionInfo
}) {
  // The reason is for the failed start only: a live session means a retry worked.
  const reason = !session || session.status.state === "exited" ? startFailure : undefined
  return (
    <Box display="flex" alignItems="center" justifyContent="flex-end" gap="3">
      <Failure>{reason ?? ""}</Failure>
      {(!session || resumable) && (
        <StartDesignButton
          address={address}
          open={actions.open}
          label={resumable ? "Continue" : startLabel}
          refused={startRefused}
        />
      )}
    </Box>
  )
}

// The one owner of a round's draft: the tab's count and the chat's sheet read the same copy. The draft hook
// reads storage on mount only, so the caller keys this by session and round.
function RoundDraftOwner({
  sessionId,
  roundKey,
  children,
}: {
  sessionId: string
  roundKey: string
  children: (draft: RoundDraft) => ReactNode
}) {
  return children(useRoundDraft(sessionId, roundKey))
}

/** The title row and the Chat and Progress columns every stepped flow shares. */
export function SteppedPage({
  address,
  origin,
  title,
  icon,
  wide,
  model,
  ring,
  live,
  current,
  actions,
  startLabel,
  startFailure,
  startRefused,
  resumable,
  noSessionStart,
  working,
  subtitleSuffix,
  chatTop,
  status,
  countLine,
  ticketRows,
  extraStep,
  designMenu,
}: SteppedPageProps) {
  const conn = useConnectionContext()
  const connState = useConnectionState(conn)
  const [selected, setSelected] = useState<string>()
  const [pick, setPick] = useState<{ key: string; view: ChatView; overNeed: boolean }>()
  const [stepsOpen, setStepsOpen] = useState(false)
  // Below desktop the chat takes the full width: the footer's Add, Note, Auto, countdown and Send need it on one line.
  // The steps then open from the header like on a phone.
  const sideColumn = useDevice() === "desktop"
  const keyboardOpen = useKeyboardOpen()
  // Opening the tabs-row menu moves focus off the field and closes the keyboard; the layout stays until the menu closes.
  const [menuHeld, setMenuHeld] = useState(false)
  // A confirm a menu pick opened is anchored on the tabs-row ⋯, which the layout must keep until it closes.
  const [confirmHeld, setConfirmHeld] = useState(false)
  const confirming = useConfirmRequest()
  useEffect(() => {
    if (!confirming) setConfirmHeld(false)
  }, [confirming])
  const holdMenu = (open: boolean) => {
    setMenuHeld(open)
    if (!open && currentConfirm()) setConfirmHeld(true)
  }
  const compact = !sideColumn && (keyboardOpen || menuHeld || confirmHeld)
  const stepsInline = wide && sideColumn
  // Switching shows an older live session; once it is gone the newest drives the page again.
  const session = live.find((s) => s.id === selected) ?? current
  // Off a wide screen the Start button and failure text would push the ⋯ onto a second row, so they sit in the meta bar.
  const strip = !noSessionStart && (
    <SessionStrip
      address={address}
      session={session}
      actions={actions}
      startFailure={startFailure}
      startRefused={startRefused}
      startLabel={startLabel}
      resumable={resumable}
    />
  )
  const chatty = hasChat(session?.harness)
  const { detail: chat, refetch: refetchChat } = useSessionChat(
    session && chatty ? session.id : undefined,
    conn,
    actions.fetchChat,
  )
  // Derived, not stored, so it cannot go stale: a round opens in Questions, and the reader's pick holds for
  // that session and round only. The message list and the impl link both read it.
  const viewKey = `${session?.id}|${roundKeyOf(chat)}`
  const round = chatty ? roundOf(chat) : []
  const hasRound = round.length > 0
  const hasStatus = !!status
  // Status hides the chat's notices and cards, so a session that needs the person is not shown there
  // unless the reader picks it during that need. The pick loses that right when the need ends.
  const need = !!session && chatty && needsPerson(session, model?.done)
  if (!need && pick?.overNeed && pick.key.startsWith(`${session?.id}|`)) {
    setPick({ ...pick, overNeed: false })
  }
  const stored = pick?.key === viewKey ? pick : undefined
  const picked = need && stored?.view === "status" && !stored.overNeed ? undefined : stored?.view
  const gone = (picked === "status" && !hasStatus) || (picked === "questions" && !hasRound)
  const view: ChatView =
    picked && !gone ? picked : hasRound ? "questions" : hasStatus && !need ? "status" : "chat"
  const onView = useCallback(
    (next: ChatView) => setPick({ key: viewKey, view: next, overNeed: need }),
    [viewKey, need],
  )
  // Leaving the questions (a send, Escape) goes to Status where the page has one.
  const onQuestions = useCallback(
    (on: boolean) => onView(on ? "questions" : hasStatus ? "status" : "chat"),
    [onView, hasStatus],
  )
  // Above the keyed draft owner: a round landing remounts the chat and must not close the Auto popover.
  const [autoMenuSession, setAutoMenuSession] = useState<string>()
  // The Status view counts too: its writer cards update from the same subagent watch as the chat.
  useFocusReport(conn, session?.id, connState.streams, !!session && chatty, actions.focus)
  const menu = (onOpenChange: (open: boolean) => void = () => {}) =>
    designMenu({ shown: session, live, onSelect: setSelected, onOpenChange, noSessionStart })
  // The impl link, the view switch and the chat. The draft is absent until a chat has loaded.
  const column = (roundDraft?: RoundDraft) => (
    <>
      {view !== "status" && chatTop?.({ questions: view === "questions" })}
      {/* Without a round it hides with the title row: the question needs the height the keyboard leaves. */}
      {(hasRound || (hasStatus && !compact)) && (
        <ViewSwitch
          view={view}
          onView={onView}
          withStatus={hasStatus}
          round={
            hasRound
              ? {
                  answered: round.filter((c) => isAnswered(roundDraft?.draft.answers[c.label]))
                    .length,
                  total: round.length,
                }
              : undefined
          }
          menu={compact && hasRound ? menu(holdMenu) : undefined}
        />
      )}
      {view !== "status" && (
        <SubagentOriginContext.Provider value={origin}>
          <DesignChat
            session={session}
            chat={chat}
            refetch={refetchChat}
            post={actions.post}
            answer={actions.answer}
            done={model?.done}
            nextTitle={model?.nextTitle}
            working={working(session)}
            questions={view === "questions"}
            onQuestions={onQuestions}
            roundDraft={roundDraft}
            autoMenu={{
              open: !!session && autoMenuSession === session.id,
              setOpen: (open) => setAutoMenuSession(open ? session?.id : undefined),
            }}
            countLine={countLine}
            actions={{
              address,
              open: actions.open,
              newSession: actions.newSession,
              restore: !noSessionStart,
              resume: actions.resume,
              fetchScreen: actions.fetchScreen,
            }}
          />
        </SubagentOriginContext.Provider>
      )}
    </>
  )
  return (
    <Box data-mock-part="page" display="flex" flexDirection="column" flex="1" minH="0">
      {stepsOpen && model && (
        <StepsSheet
          model={model}
          rows={ticketRows}
          extraStep={extraStep}
          ring={ring?.("compact")}
          onClose={() => setStepsOpen(false)}
        />
      )}
      {/* With the keyboard up the header would take most of the visible height; the question needs it. */}
      <Box mb="3" flex="none" display={compact ? "none" : undefined}>
        <PageHeader
          title={title}
          icon={icon}
          subtitle={
            model && (
              <>
                {stepsInline ? (
                  summaryLine(model)
                ) : (
                  <StepLine model={model} onOpen={() => setStepsOpen(true)} />
                )}
                {subtitleSuffix}
              </>
            )
          }
          meta={
            <Box
              display="flex"
              flexWrap="wrap"
              alignItems="center"
              columnGap="3"
              rowGap="1"
              fontSize="12px"
            >
              {!wide && strip}
            </Box>
          }
          actions={
            <>
              {ring &&
                (stepsInline ? (
                  ring("header")
                ) : (
                  <chakra.button
                    type="button"
                    aria-label="Show progress steps"
                    aria-haspopup="dialog"
                    cursor="pointer"
                    onClick={() => setStepsOpen(true)}
                  >
                    {ring("headerSm")}
                  </chakra.button>
                ))}
              {wide && strip}
              {!compact && menu()}
            </>
          }
        />
      </Box>
      <Box
        display="grid"
        gridTemplateColumns={sideColumn ? "minmax(0, 1fr) 300px" : "1fr"}
        gridTemplateRows={"minmax(0, 1fr)"}
        gap="4"
        flex="1"
        minH="0"
      >
        <Box
          aria-label={view === "status" ? "Writer status" : "Chat"}
          role="region"
          minW="0"
          minH="0"
          // The question card keeps a floor height (QuestionSheet); on a very short viewport the region scrolls.
          overflowY="auto"
          display="flex"
          flexDirection="column"
          gap="3"
          gridRow={1}
          gridColumn={1}
        >
          {session && chatty && chat ? (
            <RoundDraftOwner key={viewKey} sessionId={session.id} roundKey={roundKeyOf(chat)}>
              {column}
            </RoundDraftOwner>
          ) : (
            column()
          )}
          {/* Outside the keyed owner, so a round that arrives or goes does not remount it. */}
          {view === "status" && status}
        </Box>
        {stepsInline && (
          <Box
            aria-label="Progress"
            role="region"
            gridRow={1}
            gridColumn={2}
            minH="0"
            overflowY="auto"
          >
            {model && <Progress model={model} rows={ticketRows} extraStep={extraStep} />}
          </Box>
        )}
      </Box>
    </Box>
  )
}
