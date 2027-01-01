import type { FetchEpicCosts } from "./epiccosts/fetch"
import type {
  FetchMockReview,
  FinishMockReview,
  SaveMockAnswer,
  SaveMockMark,
} from "./mock-review/fetch"
import { RestKindBedtime, RestKindBreak } from "./generated/server"
import { RestDemoPage } from "./RestDemoPage"
import { createHashRouter, type RouteObject } from "react-router"
import type { AuthState } from "./auth/authState"
import { agentsRoutes } from "./agents/agentsRoutes"
import { archiveRoutes } from "./archive/archiveRoutes"
import { backlogRoutes } from "./backlog/backlogRoutes"
import { cleanupRoutes } from "./cleanup/cleanupRoutes"
import { closedchatsRoutes } from "./closedchats/closedchatsRoutes"
import { designRoutes } from "./design/designRoutes"
import { diffRoutes } from "./diff/diffRoutes"
import { epicRoutes } from "./epic/epicRoutes"
import { epiccostsRoutes } from "./epiccosts/epiccostsRoutes"
import { epicsRoutes } from "./epics/epicsRoutes"
import { filesRoutes } from "./files/filesRoutes"
import { followupsRoutes } from "./followups/followupsRoutes"
import { initiativesRoutes } from "./initiatives/initiativesRoutes"
import { mapRoutes } from "./map/mapRoutes"
import { mockReviewRoutes } from "./mock-review/mockReviewRoutes"
import { oneoffsRoutes } from "./oneoffs/oneoffsRoutes"
import { presentationsRoutes } from "./presentations/presentationsRoutes"
import { projectsRoutes } from "./projects/projectsRoutes"
import { schedulesRoutes } from "./schedules/schedulesRoutes"
import { settingsRoutes } from "./settings/settingsRoutes"
import { catchAllRoute, shellRoutes } from "./shell/shellRoutes"
import { statsRoutes } from "./stats/statsRoutes"
import { ticketRoutes } from "./ticket/ticketRoutes"
import { tipsRoutes } from "./tips/tipsRoutes"
import type { FetchLogins, FetchLoginsPage } from "./settings/logins"
import type { FetchSettings } from "./settings/settingsApi"
import type { PostSubagentWatch } from "./agents/subagentWatch"
import type { FetchSubagentChat } from "./agents/useSubagentChat"
import type { FetchChat } from "./design/chat"
import type { DeleteDesign, OpenDesign, ResumeSession, StopSession } from "./design/open"
import type { PostFocus } from "./design/focus"
import type { PostAnswer, PostPrompt } from "./design/prompt"
import type { PostSliceOrder } from "./design/sliceOrder"
import type { FetchScreen } from "./design/screen"
import type { FetchMapImages } from "./design/mapImages"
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

export { catchAllRoute }

export function appRoutes(fetchers: RouteFetchers = {}): RouteObject[] {
  return shellRoutes(fetchers, pageRoutes)
}

/** Every page route pattern, so a test can check each one has a normalized name. */
export const pageRoutePatterns = (): string[] =>
  pageRoutes({}).flatMap((r) => (r.path ? [r.path] : []))

function pageRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    ...epicsRoutes(fetchers),
    ...archiveRoutes(fetchers),
    ...epiccostsRoutes(fetchers),
    ...mapRoutes(fetchers),
    ...agentsRoutes(fetchers),
    ...filesRoutes(fetchers),
    ...statsRoutes(fetchers),
    ...cleanupRoutes(fetchers),
    ...backlogRoutes(fetchers),
    ...oneoffsRoutes(fetchers),
    ...closedchatsRoutes(fetchers),
    ...presentationsRoutes(fetchers),
    ...followupsRoutes(fetchers),
    ...projectsRoutes(fetchers),
    ...initiativesRoutes(fetchers),
    ...schedulesRoutes(fetchers),
    { path: "/rest/break", element: <RestDemoPage kind={RestKindBreak} /> },
    { path: "/rest/bedtime", element: <RestDemoPage kind={RestKindBedtime} /> },
    ...tipsRoutes(fetchers),
    ...settingsRoutes(fetchers),
    ...designRoutes(fetchers),
    ...ticketRoutes(fetchers),
    ...diffRoutes(fetchers),
    ...mockReviewRoutes(fetchers),
    ...epicRoutes(fetchers),
  ]
}

export const createAppRouter = (fetchDetail?: FetchDetail) =>
  createHashRouter(appRoutes({ ticket: fetchDetail }))
