import { Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { useLocation, useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { useEpicDetail, type EpicDetail, type FetchEpicDetail } from "../epic/detail"
import type { DetailState } from "../ticket/detail"
import { useDetailReady } from "../useReady"
import { BackLinkLine } from "../page/initiatives/BackLinkLine"
import { EpicRing } from "../page/epic/EpicRing"
import { useEpicList, type EpicList, type FetchEpicList } from "../epics/list"
import { PageIcon } from "../page/PageIcon"
import { DetailPage } from "../page/DetailPage"
import { StateHeader } from "../page/StateHeader"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import type { FetchChat } from "./chat"
import type { PostFocus } from "./focus"
import {
  postOpenDesign,
  type DeleteDesign,
  type OpenDesign,
  type ResumeSession,
  type StopSession,
  type DesignStartOptions,
} from "./open"
import type { PostAnswer, PostPrompt } from "./prompt"
import { ImplLink, Tickets, implLinkAddress, retroStep } from "./Progress"
import { awaitsPlan, designModel, writingOf } from "../stepped/model"
import { SteppedPage } from "../stepped/SteppedPage"
import { StarMark } from "../ui/Star"
import type { FetchScreen } from "./screen"
import { SliceList } from "./SliceList"
import { postSliceOrder, type PostSliceOrder } from "./sliceOrder"
import { SectionOnHold, type EpicListRow } from "../generated/server"
import type { CodexRefusal } from "../shell/modelPickerOpen"
import { slugOf } from "../slug"
import { useWide } from "../useWide"
import { agentPath, designHref, initiativeHref, routePath } from "../hrefs"
import { DesignPageMenu } from "../page/design/DesignPageMenu"
import { useRefetchOnLive, useRefetchOnTick, useRefetchOnWriting } from "./useRefetchOnLive"
import { designSession, liveSessions } from "./view"
import { CountLine, PlanningStatus, WriterStatus } from "./WriterStatus"

/** The injected fetchers and actions the Design page talks to the server through. */
export interface DesignDeps {
  fetchDetail?: FetchEpicDetail
  fetchChat?: FetchChat
  post?: PostPrompt
  answer?: PostAnswer
  open?: OpenDesign
  remove?: DeleteDesign
  stop?: StopSession
  resume?: ResumeSession
  fetchScreen?: FetchScreen
  focus?: PostFocus
  reorder?: PostSliceOrder
}

const FAILED_START = ["startFailure", "startRefused", "startOptions"]
const STARTING = ["startingSession"]

// The draft page leaves the start's outcome in the history entry. Once stale it is dropped, or it
// would return on back, reload or after the session exits.
function useForgetState(stale: boolean, keys: string[]) {
  const navigate = useNavigate()
  const location = useLocation()
  useEffect(() => {
    if (!stale) return
    const rest = { ...(location.state as Record<string, unknown>) }
    for (const key of keys) delete rest[key]
    navigate(location, { replace: true, state: rest })
  }, [stale, keys, location, navigate])
}

// True from a draft's start until the snapshot lists its session, for 30 seconds at most.
function useStartingSession(id: string | undefined, sessions: { id: string }[]) {
  const [expired, setExpired] = useState<string>()
  const seen = sessions.some((s) => s.id === id)
  useEffect(() => {
    if (!id || seen) return
    const timer = setTimeout(() => setExpired(id), 30_000)
    return () => clearTimeout(timer)
  }, [id, seen])
  const starting = !!id && !seen && expired !== id
  useForgetState(!!id && !starting, STARTING)
  return starting
}

// A promoted Design's address names its Initiative. A page that was open while the promote ran goes
// to the new session; a later visit goes to the Initiative. Only network answers count.
function usePromoteMove(
  address: string,
  { detail, notFound, source }: Pick<DetailState<EpicDetail>, "detail" | "notFound" | "source">,
) {
  const navigate = useNavigate()
  // The address this page saw as something other than an ended promote.
  const openFor = useRef("")
  useEffect(() => {
    if (source !== "network" || (!detail && !notFound)) return
    if (!detail?.names_initiative) {
      openFor.current = address
      return
    }
    const session = openFor.current === address ? detail.promote_session : undefined
    navigate(session ? agentPath(session) : routePath(initiativeHref(address)), { replace: true })
  }, [address, detail, notFound, source, navigate])
}

// One Design in the shared stepped frame. Progress reads the Design's epic detail.
function DesignBody({
  address,
  wide,
  deps,
  epics,
  startFailure,
  startRefused,
  startOptions,
  startingSession,
}: {
  address: string
  wide: boolean
  deps: DesignDeps
  epics: EpicListRow[]
  startFailure?: string
  startRefused?: CodexRefusal
  startOptions?: DesignStartOptions
  startingSession?: string
}) {
  const conn = useConnectionContext()
  // The card speaks for this page only while its active (first) address is this Design.
  const card = epics.find((e) => e.addresses?.[0] === address)
  const answer = useEpicDetail(address, conn, deps.fetchDetail, {
    archived: false,
    listedSlices: card?.slices,
  })
  const { source, refetch } = answer
  usePromoteMove(address, answer)
  // The Initiative at this address answers as a loop epic, which is not the Design's Progress.
  const detail = answer.detail?.kind === "loop" ? null : answer.detail
  const implAddress = detail && implLinkAddress(detail)
  // Not-found keeps the loader here, so it is not an empty outcome.
  useDetailReady({ detail: answer.detail, notFound: false, source })
  const { snapshot, tick } = useConnectionState(conn)
  const sessions = snapshot?.sessions ?? []
  const name = slugOf(address)
  const live = liveSessions(address, sessions)
  // The Design is half removed, so a session started on it would only be lost.
  const unfinished = !!snapshot?.unfinished_promotes?.some((p) => p.address === address)
  useForgetState(live.length > 0 && !!(startFailure || startRefused), FAILED_START)
  const starting = useStartingSession(startingSession, sessions)
  const planning = !!detail && awaitsPlan(detail) && live.length > 0 && !card?.countdown_ends_at
  const model = detail ? designModel(detail, planning) : undefined
  useRefetchOnLive(live, refetch)
  const current = designSession(address, sessions)
  useRefetchOnWriting(detail?.ticket_writing ? current?.id : undefined, conn, refetch)
  const origin = routePath(designHref(address))
  const writing = detail && writingOf(detail)
  useRefetchOnTick(!!writing?.writers.some((w) => w.state === "running"), tick, refetch)
  return (
    <SteppedPage
      address={address}
      origin={origin}
      status={
        planning ? (
          <PlanningStatus />
        ) : (
          writing && <WriterStatus writing={writing} origin={origin} wide={wide} />
        )
      }
      countLine={writing && <CountLine writing={writing} />}
      title={name}
      titleMark={card?.starred ? <StarMark /> : undefined}
      icon={<PageIcon kind="design" />}
      wide={wide}
      model={model}
      ring={
        detail
          ? (size) => <EpicRing detail={detail} card={card} sessions={sessions} size={size} />
          : undefined
      }
      live={live}
      current={current}
      actions={{ ...deps, open: deps.open ?? postOpenDesign }}
      startLabel="Start design session"
      startFailure={startFailure}
      startRefused={startRefused}
      startOptions={startOptions}
      starting={starting}
      resumable={!live.length && !!current && model?.current?.step === "create-tickets"}
      noSessionStart={unfinished}
      working={(session) => {
        // The busy row follows what the agent reported; Progress and Continue keep following the map.
        const running =
          detail?.steps?.find((s) => s.step === session?.reported_step) ?? model?.current
        // Without the map detail there is no step to name, so the row reads a bare "Working".
        return {
          step: running?.label,
          title:
            running?.step === "resolve-tickets"
              ? session?.reported_title || detail?.rows.find((r) => r.current)?.title
              : undefined,
        }
      }}
      subtitleSuffix={
        <>
          {card?.section === SectionOnHold && " · On hold"}
          {detail && <BackLinkLine link={detail} />}
        </>
      }
      chatTop={({ questions }) => (
        <>
          {/* Not startFailure: that one hides while a session is live. */}
          {detail?.promote_error && (
            <Text fontSize="sm" color="tone.deadlocked.fg">
              Promote to Initiative failed: {detail.promote_error}
            </Text>
          )}
          {!questions && implAddress && detail.slices!.length < 2 && (
            <ImplLink address={implAddress} />
          )}
        </>
      )}
      slices={
        implAddress && detail.slices!.length >= 2
          ? {
              count: detail.slices!.length,
              content: (
                <SliceList
                  design={address}
                  slices={detail.slices!}
                  wide={wide}
                  reorder={deps.reorder ?? postSliceOrder}
                  onMoved={refetch}
                />
              ),
            }
          : undefined
      }
      ticketRows={model && <Tickets rows={model.tickets} />}
      extraStep={detail ? retroStep(detail) : undefined}
      designMenu={(ctx) => (
        <DesignPageMenu
          address={address}
          name={name}
          card={card}
          // The snapshot can name the unfinished promote before the detail drops its flag.
          deletable={!unfinished && detail?.deletable}
          writers={deps}
          {...ctx}
        />
      )}
    />
  )
}

type DesignPageProps = {
  address: string
  fetchList?: FetchEpicList
  deps?: DesignDeps
  /** Why the session did not start, when the New Design modal created the map but the start failed. */
  startFailure?: string
  /** That failure as a refusal, when a Codex v1 model caused it. */
  startRefused?: CodexRefusal
  startOptions?: DesignStartOptions
  /** The id of the session a draft's Start just made. */
  startingSession?: string
}

// The body reads `useWide`, so it renders inside DetailPage's page mode. The list loads out here
// because the top bar counts its Needs-you cards.
export function DesignPage(props: DesignPageProps) {
  const { list, failed } = useEpicList(props.fetchList, useConnectionContext())
  return (
    <DetailPage fill title={{ kind: "Design", name: slugOf(props.address) }}>
      <DesignPageBody {...props} list={list} failed={failed} />
    </DetailPage>
  )
}

function DesignPageBody({
  address,
  deps = {},
  startFailure,
  startRefused,
  startOptions,
  startingSession,
  list,
  failed,
}: DesignPageProps & { list: EpicList | null; failed: boolean }) {
  const wide = useWide()

  return (
    <>
      {failed ? (
        <>
          <StateHeader title={slugOf(address)} />
          <Text color="text.muted">Could not load Designs</Text>
        </>
      ) : !list ? (
        <>
          <StateHeader title={slugOf(address)} />
          <FullScreenLoader label="Loading Designs" />
        </>
      ) : (
        <DesignBody
          address={address}
          wide={wide}
          deps={deps}
          epics={list.epics ?? []}
          startFailure={startFailure}
          startRefused={startRefused}
          startOptions={startOptions}
          startingSession={startingSession}
        />
      )}
    </>
  )
}
