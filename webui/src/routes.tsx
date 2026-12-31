import { EpicCostsPage } from "./epiccosts/EpicCostsPage"
import type { FetchEpicCosts } from "./epiccosts/fetch"
import type {
  FetchMockReview,
  FinishMockReview,
  SaveMockAnswer,
  SaveMockMark,
} from "./mock-review/fetch"
import { RestKindBedtime, RestKindBreak } from "./generated/server"
import { RestDemoPage } from "./RestDemoPage"
import { lazy, type ComponentProps } from "react"
import {
  createHashRouter,
  Navigate,
  replace,
  useLocation,
  useParams,
  type RouteObject,
} from "react-router"
import type { AuthState } from "./auth/authState"
import { noteCatchAll } from "./routeSpans"
import { AppShell } from "./shell/AppShell"
import type { FetchLogins, FetchLoginsPage } from "./settings/logins"
import type { FetchSettings } from "./settings/settingsApi"
import { sectionPath } from "./settings/SettingsShell"
import type { PostSubagentWatch } from "./agents/subagentWatch"
import type { FetchSubagentChat } from "./agents/useSubagentChat"
import type { FetchChat } from "./design/chat"
import type { DeleteDesign, OpenDesign, ResumeSession, StopSession } from "./design/open"
import type { PostFocus } from "./design/focus"
import type { PostAnswer, PostPrompt } from "./design/prompt"
import type { PostSliceOrder } from "./design/sliceOrder"
import type { FetchScreen } from "./design/screen"
import type { FetchMapImages } from "./design/mapImages"
import { MapPage } from "./map/MapPage"
import type { FetchEpicDetail } from "./epic/detail"
import type { FixAgent } from "./epic/fixAgent"
import type { SaveChecks } from "./checks/setup"
import type { FetchChecksStatus } from "./checks/status"
import type { FetchArchived } from "./archive/archive"
import type {
  FetchScheduleShow,
  FetchSchedules,
  PostCreate,
  PostDelete,
  PostEdit,
  PostRunNow,
  PostSwitch,
} from "./schedules/schedules"
import type { FetchBacklog, PostFinishMove, PostStartDesign } from "./backlog/backlog"
import type { PostFollowUp } from "./followups/followUpWrites"
import type { FetchFollowUps } from "./followups/followups"
import type { FetchClosedChats } from "./closedchats/closedchats"
import type { FetchOneOffs } from "./oneoffs/oneoffs"
import type { FetchPresentation, FetchPresentations } from "./presentations/presentations"
import type { FetchProjects } from "./projects/projects"
import type { FetchInitiative, FetchInitiatives } from "./initiatives/initiatives"
import { EpicsPage } from "./epics/EpicsPage"
import type { FetchEpicList } from "./epics/list"
import type { FetchCleanup, PostClean, PostCleanup, StartCleanupScan } from "./cleanup/cleanup"
import type { FetchTips } from "./tips/tips"
import type { FetchSessions, FetchSpend } from "./stats/spend"
import type { FetchStats } from "./stats/stats"
import type { FetchStatsPins, PostStatsPin } from "./stats/statsPins"
import type { FetchDetail } from "./ticket/detail"
import type {
  FetchDiffCommitPatches,
  FetchDiffWorktree,
  FetchDiffCommits,
  FetchDiffFiles,
  FetchDiffPatch,
} from "./diff/api"
import type { AddDiffComment, FetchDiffComments } from "./diff/commentsApi"
import type { FetchFileResolve } from "./files/FileViewerPage"
import type { FetchFileText } from "./files/rawText"

const AgentsPage = lazy(() =>
  import("./agents/AgentsPage").then(({ AgentsPage }) => ({ default: AgentsPage })),
)
const ArchivePage = lazy(() =>
  import("./archive/ArchivePage").then(({ ArchivePage }) => ({ default: ArchivePage })),
)
const CleanupPage = lazy(() =>
  import("./cleanup/CleanupPage").then(({ CleanupPage }) => ({ default: CleanupPage })),
)
const DesignPage = lazy(() =>
  import("./design/DesignPage").then(({ DesignPage }) => ({ default: DesignPage })),
)
const DiffPage = lazy(() =>
  import("./diff/DiffPage").then(({ DiffPage }) => ({ default: DiffPage })),
)
const EpicPage = lazy(() =>
  import("./epic/EpicPage").then(({ EpicPage }) => ({ default: EpicPage })),
)
const FileViewerPage = lazy(() =>
  import("./files/FileViewerPage").then(({ FileViewerPage }) => ({ default: FileViewerPage })),
)
const BacklogPage = lazy(() =>
  import("./backlog/BacklogPage").then(({ BacklogPage }) => ({ default: BacklogPage })),
)
const MockReviewPage = lazy(() =>
  import("./mock-review/MockReviewPage").then(({ MockReviewPage }) => ({
    default: MockReviewPage,
  })),
)
const PresentationPage = lazy(() =>
  import("./presentations/PresentationPage").then(({ PresentationPage }) => ({
    default: PresentationPage,
  })),
)
const PresentationsPage = lazy(() =>
  import("./presentations/PresentationsPage").then(({ PresentationsPage }) => ({
    default: PresentationsPage,
  })),
)
const OneOffsPage = lazy(() =>
  import("./oneoffs/OneOffsPage").then(({ OneOffsPage }) => ({ default: OneOffsPage })),
)
const ClosedChatPage = lazy(() =>
  import("./closedchats/ClosedChatPage").then(({ ClosedChatPage }) => ({
    default: ClosedChatPage,
  })),
)
const ClosedChatsPage = lazy(() =>
  import("./closedchats/ClosedChatsPage").then(({ ClosedChatsPage }) => ({
    default: ClosedChatsPage,
  })),
)
const FollowUpsPage = lazy(() =>
  import("./followups/FollowUpsPage").then(({ FollowUpsPage }) => ({ default: FollowUpsPage })),
)
const InitiativesPage = lazy(() =>
  import("./initiatives/InitiativesPage").then(({ InitiativesPage }) => ({
    default: InitiativesPage,
  })),
)
const ProjectsPage = lazy(() =>
  import("./projects/ProjectsPage").then(({ ProjectsPage }) => ({ default: ProjectsPage })),
)
const InitiativePage = lazy(() =>
  import("./initiatives/InitiativePage").then(({ InitiativePage }) => ({
    default: InitiativePage,
  })),
)
const SchedulePage = lazy(() =>
  import("./schedules/SchedulePage").then(({ SchedulePage }) => ({ default: SchedulePage })),
)
const SchedulesPage = lazy(() =>
  import("./schedules/SchedulesPage").then(({ SchedulesPage }) => ({ default: SchedulesPage })),
)
const StatsPage = lazy(() =>
  import("./stats/StatsPage").then(({ StatsPage }) => ({ default: StatsPage })),
)
const AnswerPage = lazy(() =>
  import("./ticket/AnswerPage").then(({ AnswerPage }) => ({ default: AnswerPage })),
)
const TicketPage = lazy(() =>
  import("./ticket/TicketPage").then(({ TicketPage }) => ({ default: TicketPage })),
)
const TipsPage = lazy(() =>
  import("./tips/TipsPage").then(({ TipsPage }) => ({ default: TipsPage })),
)

const DraftPage = lazy(() =>
  import("./design/DraftPage").then(({ DraftPage }) => ({ default: DraftPage })),
)

const ChatDraftPage = lazy(() =>
  import("./design/ChatDraftPage").then(({ ChatDraftPage }) => ({ default: ChatDraftPage })),
)

const accountPagesModule = () => import("./settings/AccountPages")
const AuthenticatorPage = lazy(() =>
  accountPagesModule().then(({ AuthenticatorPage }) => ({ default: AuthenticatorPage })),
)
const ChangePasswordPage = lazy(() =>
  accountPagesModule().then(({ ChangePasswordPage }) => ({ default: ChangePasswordPage })),
)

const settingsPagesModule = () => import("./settings/SettingsPage")
const CertificatePage = lazy(() =>
  settingsPagesModule().then(({ CertificatePage }) => ({ default: CertificatePage })),
)
const ClaudeSettingsPage = lazy(() =>
  settingsPagesModule().then(({ ClaudeSettingsPage }) => ({ default: ClaudeSettingsPage })),
)
const SettingsPage = lazy(() =>
  settingsPagesModule().then(({ SettingsPage }) => ({ default: SettingsPage })),
)
const UnknownSettingsPage = lazy(() =>
  settingsPagesModule().then(({ UnknownSettingsPage }) => ({ default: UnknownSettingsPage })),
)
const WebLoginPage = lazy(() =>
  settingsPagesModule().then(({ WebLoginPage }) => ({ default: WebLoginPage })),
)
const WebLoginsPage = lazy(() =>
  settingsPagesModule().then(({ WebLoginsPage }) => ({ default: WebLoginsPage })),
)

function TicketRoute({
  fetchDetail,
  fetchScreen,
}: {
  fetchDetail?: FetchDetail
  fetchScreen?: FetchScreen
}) {
  // An address holds a slash (project:epic/NN), so it arrives as the splat.
  const address = useParams()["*"] ?? ""
  return <TicketPage address={address} fetchDetail={fetchDetail} fetchScreen={fetchScreen} />
}

function AnswerRoute({ fetchDetail }: { fetchDetail?: FetchDetail }) {
  const address = useParams()["*"] ?? ""
  return <AnswerPage address={address} fetchDetail={fetchDetail} />
}

function EpicRoute({
  fetchDetail,
  fetchList,
  openDesign,
  fixAgent,
  readOnly,
  fetchArchived,
}: {
  fetchDetail?: FetchEpicDetail
  fetchList?: FetchEpicList
  openDesign?: OpenDesign
  fixAgent?: FixAgent
  readOnly?: boolean
  fetchArchived?: FetchEpicDetail
}) {
  return (
    <EpicPage
      readOnly={readOnly}
      fetchArchived={fetchArchived}
      address={useParams()["*"] ?? ""}
      fetchDetail={fetchDetail}
      fetchList={fetchList}
      openDesign={openDesign}
      fixAgent={fixAgent}
    />
  )
}

function CostsRoute({ fetchers }: { fetchers: RouteFetchers }) {
  const address = useParams()["*"] ?? ""
  return <EpicCostsPage key={address} address={address} fetchCosts={fetchers.epicCosts} />
}

function MapRoute({ fetchers, archived }: { fetchers: RouteFetchers; archived: boolean }) {
  const address = useParams()["*"] ?? ""
  return (
    <MapPage
      key={`${archived}/${address}`}
      address={address}
      archived={archived}
      fetchDetail={archived ? fetchers.archivedEpic : fetchers.epic}
      fetchOtherDetail={archived ? fetchers.epic : fetchers.archivedEpic}
      fetchImages={fetchers.mapImages}
      fetchList={fetchers.epicList}
    />
  )
}

function ScheduleRoute({ fetchers }: { fetchers: RouteFetchers }) {
  const address = useParams()["*"]
  return (
    <SchedulePage
      key={address}
      address={address && address !== "new" ? address : undefined}
      fetchList={fetchers.schedules}
      fetchShow={fetchers.scheduleShow}
      create={fetchers.createSchedule}
      edit={fetchers.editSchedule}
      runNow={fetchers.runNowSchedule}
      switchTo={fetchers.switchSchedule}
      remove={fetchers.deleteSchedule}
    />
  )
}

function DesignRoute({ fetchers }: { fetchers: RouteFetchers }) {
  // A Design's address holds a colon (project:epic), so it arrives as the splat.
  const address = useParams()["*"]
  const state = useLocation().state as Pick<
    ComponentProps<typeof DesignPage>,
    "startFailure" | "startRefused" | "startOptions" | "startingSession"
  > | null
  if (!address) return <Navigate to="/epics" replace />
  return (
    <DesignPage
      address={address}
      startFailure={state?.startFailure}
      startRefused={state?.startRefused}
      startOptions={state?.startOptions}
      startingSession={state?.startingSession}
      fetchList={fetchers.epicList}
      deps={{
        fetchDetail: fetchers.epic,
        fetchChat: fetchers.chat,
        post: fetchers.prompt,
        answer: fetchers.answer,
        open: fetchers.openDesign,
        remove: fetchers.deleteDesign,
        stop: fetchers.stop,
        resume: fetchers.resume,
        fetchScreen: fetchers.screen,
        focus: fetchers.focus,
        reorder: fetchers.reorderSlices,
      }}
    />
  )
}

export interface RouteFetchers {
  reorderSlices?: PostSliceOrder
  openDesign?: OpenDesign
  deleteDesign?: DeleteDesign
  stop?: StopSession
  resume?: ResumeSession
  screen?: FetchScreen
  mapImages?: FetchMapImages
  ticketScreen?: FetchScreen
  ticket?: FetchDetail
  epic?: FetchEpicDetail
  epicList?: FetchEpicList
  diffFiles?: FetchDiffFiles
  diffPatch?: FetchDiffPatch
  diffCommits?: FetchDiffCommits
  diffCommitPatches?: FetchDiffCommitPatches
  diffWorktree?: FetchDiffWorktree
  diffAddComment?: AddDiffComment
  diffComments?: FetchDiffComments
  archived?: FetchArchived
  backlog?: FetchBacklog
  oneOffs?: FetchOneOffs
  closedChats?: FetchClosedChats
  presentation?: FetchPresentation
  presentations?: FetchPresentations
  followUps?: FetchFollowUps
  answerFollowUp?: PostFollowUp
  retryFollowUp?: PostFollowUp
  reopenFollowUp?: PostFollowUp
  projects?: FetchProjects
  initiatives?: FetchInitiatives
  initiative?: FetchInitiative
  startDesign?: PostStartDesign
  finishMove?: PostFinishMove
  schedules?: FetchSchedules
  switchSchedule?: PostSwitch
  scheduleShow?: FetchScheduleShow
  createSchedule?: PostCreate
  editSchedule?: PostEdit
  runNowSchedule?: PostRunNow
  deleteSchedule?: PostDelete
  archivedEpic?: FetchEpicDetail
  epicCosts?: FetchEpicCosts
  mockReview?: FetchMockReview
  mockAnswer?: SaveMockAnswer
  mockFinish?: FinishMockReview
  mockMark?: SaveMockMark
  checksStatus?: FetchChecksStatus
  saveChecks?: SaveChecks
  stats?: FetchStats
  spend?: FetchSpend
  spendSessions?: FetchSessions
  statsPins?: FetchStatsPins
  postStatsPin?: PostStatsPin
  cleanup?: FetchCleanup
  cleanupWrite?: PostCleanup
  cleanupClean?: PostClean
  cleanupScan?: StartCleanupScan
  tips?: FetchTips
  chat?: FetchChat
  subagentChat?: FetchSubagentChat
  subagentWatch?: PostSubagentWatch
  prompt?: PostPrompt
  answer?: PostAnswer
  focus?: PostFocus
  fixAgent?: FixAgent
  authState?: () => Promise<AuthState>
  logins?: FetchLogins
  loginsPage?: FetchLoginsPage
  settings?: FetchSettings
  signOut?: () => void | Promise<void>
  fileResolve?: FetchFileResolve
  fileText?: FetchFileText
}

// An unknown path lands on /epics, which reports no span.
export const catchAllRoute: RouteObject = {
  path: "*",
  loader: () => {
    noteCatchAll()
    return replace("/epics")
  },
}

export function appRoutes(fetchers: RouteFetchers = {}): RouteObject[] {
  return [
    {
      element: <AppShell fetchEpicList={fetchers.epicList} fetchFollowUps={fetchers.followUps} />,
      children: pageRoutes(fetchers),
    },
    catchAllRoute,
  ]
}

/** Every page route pattern, so a test can check each one has a normalized name. */
export const pageRoutePatterns = (): string[] =>
  pageRoutes({}).flatMap((r) => (r.path ? [r.path] : []))

function pageRoutes(fetchers: RouteFetchers): RouteObject[] {
  const settingsPage = (
    <SettingsPage
      fetchAuth={fetchers.authState}
      fetchList={fetchers.logins}
      fetchSettings={fetchers.settings}
      fetchEpics={fetchers.epicList}
      signOut={fetchers.signOut}
    />
  )
  return [
    {
      path: "/epics",
      element: (
        <EpicsPage
          fetchList={fetchers.epicList}
          fetchChecks={fetchers.checksStatus}
          saveChecks={fetchers.saveChecks}
        />
      ),
    },
    { path: "/archive", element: <ArchivePage fetchList={fetchers.archived} /> },
    {
      path: "/archive/*",
      element: (
        <EpicRoute readOnly fetchDetail={fetchers.archivedEpic} fetchList={fetchers.epicList} />
      ),
    },
    { path: "/costs/*", element: <CostsRoute fetchers={fetchers} /> },
    { path: "/map/*", element: <MapRoute fetchers={fetchers} archived={false} /> },
    { path: "/archive-map/*", element: <MapRoute fetchers={fetchers} archived /> },
    // "/agents/*" also matches "/agents"; the splat is the session label.
    {
      path: "/agents/*",
      element: (
        <AgentsPage
          fetchChat={fetchers.chat}
          fetchScreen={fetchers.screen}
          fetchSubagentChat={fetchers.subagentChat}
          postSubagentWatch={fetchers.subagentWatch}
        />
      ),
    },
    // The splat is the absolute path of the file, without its leading slash.
    {
      path: "/files/*",
      element: <FileViewerPage fetchResolve={fetchers.fileResolve} fetchText={fetchers.fileText} />,
    },
    {
      path: "/stats/:section?",
      element: (
        <StatsPage
          fetchSpend={fetchers.spend}
          fetchSessions={fetchers.spendSessions}
          fetchStats={fetchers.stats}
          fetchEpics={fetchers.epicList}
          fetchPins={fetchers.statsPins}
          postPin={fetchers.postStatsPin}
        />
      ),
    },
    {
      path: "/cleanup",
      element: (
        <CleanupPage
          fetchCleanup={fetchers.cleanup}
          postCleanup={fetchers.cleanupWrite}
          postClean={fetchers.cleanupClean}
          startScan={fetchers.cleanupScan}
        />
      ),
    },
    {
      path: "/backlog",
      element: (
        <BacklogPage
          fetchList={fetchers.backlog}
          start={fetchers.startDesign}
          finish={fetchers.finishMove}
        />
      ),
    },
    { path: "/one-offs", element: <OneOffsPage fetchList={fetchers.oneOffs} /> },
    { path: "/closed-chats", element: <ClosedChatsPage fetchList={fetchers.closedChats} /> },
    { path: "/closed-chats/:chat", element: <ClosedChatPage resume={fetchers.resume} /> },
    {
      path: "/presentations",
      element: <PresentationsPage fetchList={fetchers.presentations} />,
    },
    {
      path: "/presentations/:address",
      element: (
        <PresentationPage
          fetchPresentation={fetchers.presentation}
          fetchChat={fetchers.chat}
          fetchScreen={fetchers.screen}
        />
      ),
    },
    {
      path: "/follow-ups",
      element: (
        <FollowUpsPage
          fetchList={fetchers.followUps}
          writes={{
            answer: fetchers.answerFollowUp,
            retry: fetchers.retryFollowUp,
            reopen: fetchers.reopenFollowUp,
          }}
        />
      ),
    },
    {
      path: "/projects",
      element: (
        <ProjectsPage
          fetchList={fetchers.projects}
          fetchChecks={fetchers.checksStatus}
          saveChecks={fetchers.saveChecks}
        />
      ),
    },
    { path: "/initiatives", element: <InitiativesPage fetchList={fetchers.initiatives} /> },
    // An Initiative's address holds a colon (project:slug), so it arrives as the splat.
    { path: "/initiatives/*", element: <InitiativePage fetchDetail={fetchers.initiative} /> },
    {
      path: "/schedules",
      element: <SchedulesPage fetchList={fetchers.schedules} post={fetchers.switchSchedule} />,
    },
    { path: "/schedules/new", element: <ScheduleRoute fetchers={fetchers} /> },
    // A Schedule's address holds a colon (project:slug), so it arrives as the splat.
    { path: "/schedules/*", element: <ScheduleRoute fetchers={fetchers} /> },
    { path: "/rest/break", element: <RestDemoPage kind={RestKindBreak} /> },
    { path: "/rest/bedtime", element: <RestDemoPage kind={RestKindBedtime} /> },
    { path: "/tips", element: <TipsPage fetchTips={fetchers.tips} /> },
    { path: "/settings", element: settingsPage },
    { path: "/settings/s/:section", element: settingsPage },
    { path: "/settings/p/:project", element: settingsPage },
    { path: "/settings/p/:project/s/:section", element: settingsPage },
    { path: "/settings/logins", element: <WebLoginsPage fetchPage={fetchers.loginsPage} /> },
    {
      path: "/settings/logins/:id",
      element: <WebLoginPage fetchList={fetchers.logins} signOut={fetchers.signOut} />,
    },
    {
      path: "/settings/password",
      element: <ChangePasswordPage fetchAuth={fetchers.authState} fetchList={fetchers.logins} />,
    },
    {
      path: "/settings/authenticator",
      element: <AuthenticatorPage fetchAuth={fetchers.authState} fetchList={fetchers.logins} />,
    },
    { path: "/settings/certificate", element: <CertificatePage fetchAuth={fetchers.authState} /> },
    { path: "/settings/claude", element: <ClaudeSettingsPage /> },
    { path: "/settings/agents", element: <Navigate to={sectionPath("agents")} replace /> },
    { path: "/settings/*", element: <UnknownSettingsPage /> },
    { path: "/d/*", element: <DesignRoute fetchers={fetchers} /> },
    { path: "/drafts/:id", element: <DraftPage /> },
    { path: "/chat-drafts/:id", element: <ChatDraftPage /> },
    {
      path: "/t/*",
      element: <TicketRoute fetchDetail={fetchers.ticket} fetchScreen={fetchers.ticketScreen} />,
    },
    { path: "/answer/*", element: <AnswerRoute fetchDetail={fetchers.ticket} /> },
    {
      path: "/diff",
      element: (
        <DiffPage
          fetchFiles={fetchers.diffFiles}
          fetchPatch={fetchers.diffPatch}
          fetchCommits={fetchers.diffCommits}
          fetchWorktree={fetchers.diffWorktree}
          fetchCommitPatches={fetchers.diffCommitPatches}
          fetchEpic={fetchers.epic}
          fetchArchivedEpic={fetchers.archivedEpic}
          addComment={fetchers.diffAddComment}
          fetchComments={fetchers.diffComments}
        />
      ),
    },
    {
      path: "/e/:address/mock-review",
      element: (
        <MockReviewPage
          fetchReview={fetchers.mockReview}
          saveAnswer={fetchers.mockAnswer}
          finishReview={fetchers.mockFinish}
          saveMark={fetchers.mockMark}
        />
      ),
    },
    {
      path: "/e/*",
      element: (
        <EpicRoute
          fetchDetail={fetchers.epic}
          fetchArchived={fetchers.archivedEpic}
          fetchList={fetchers.epicList}
          openDesign={fetchers.openDesign}
          fixAgent={fetchers.fixAgent}
        />
      ),
    },
  ]
}

export const createAppRouter = (fetchDetail?: FetchDetail) =>
  createHashRouter(appRoutes({ ticket: fetchDetail }))
