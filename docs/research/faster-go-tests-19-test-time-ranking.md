# Go test time ranking (faster-go-tests/19)

Answered from the kept `gx brief` index on 2026-12-15. No test suite was run. Repo HEAD read against: `60f0587e6e25f164c57b12011af73308ef359324` (branch `faster-go-tests-design`). Companion to `docs/research/faster-go-tests-01-timing-data.md` (branch `research/faster-go-tests-timing-data`), which describes the index fields.

## Summary

- Median per-test time of the Go suite: **1,100 leaf tests of 1 s or more, 2,706.8 s in total** (after dropping the 30 tests cut by `1a3c2f0af`).
- Runs: **4 low-load passing full runs** are the base (all four at or below 18.0 load, which is 1.5 per core on `hw.ncpu` = 12). A fifth to ninth passing run (5 more, all above 18.0 load at start or end) is used only for 47 tests that the 4 low-load runs never saw. So 9 passing runs are read, 4 are at low load.
- Packages at **100 s or more** of tests of 1 s or more, in order (primary table):

| # | Package | Sum s | Tests >= 1 s | Note |
| ---: | --- | ---: | ---: | --- |
| 1 | testutil/gxfixture/webflows | 307.2 | 65 | solid (4 low-load runs) |
| 2 | testutil/gxfixture/designflows | 276.3 | 59 | solid; after the 30-test cut |
| 3 | testutil/gxfixture/limitsflows | 206.9 | 71 | **soft**: 98.8 s from low-load runs plus 108.1 s from 28 tests seen only in loaded runs |
| 4 | server/sessions/prompt/promptflows | 199.9 | 96 | solid |
| 5 | server/sched/loginflows | 199.3 | 98 | solid |
| 6 | server/merge | 157.1 | 94 | solid |
| 7 | testutil/gxfixture | 130.3 | 44 | solid |
| 8 | testutil/gxfixture/loginflows | 116.7 | 17 | solid |

- Near the line: `server/merge/mergeflows` 95.3 s (105.1 s if the 5 loaded runs count), `server/sched/launchtest` 88.3 s, `server/sessions/askflows` 85.5 s.
- `limitsflows` is the only package whose side of the 100 s line depends on the choice of runs. With low-load runs only it is 98.8 s (just under); with the loaded-only tests added it is 206.9 s. The 28 loaded-only tests are the new `TestSpendGateway_*` shape tests (about 3.1 to 4.6 s each, one run, at load 44 to 49). Their true cost at low load is unknown until a low-load run after Dec 13 exists.
- Same sums using only the 4 low-load runs: 1,053 tests, 2,531.2 s; 7 packages at 100 s or more (the list above without `limitsflows`). Using all 9 passing runs: 1,177 tests, 3,009.1 s; the 8 packages above plus `server/merge/mergeflows` (105.1 s).
- Runs used (leaf tests per run are `go` plus `server` step merged; load is the 1-minute load average at start and end, `go` step / `server` step):

| Run (index `time` minute, local UTC+2) | Branch | `check_run` | Leaf tests | Load go start/end | Load server start/end | Low load |
| --- | --- | --- | ---: | --- | --- | --- |
| 2026-12-08T12:14 | main | none | 17,527 | 13.16 / 11.97 | 13.16 / 11.61 | yes |
| 2026-12-08T19:41 | HEAD | none | 17,568 | 11.60 / 13.02 | 11.60 / 12.21 | yes |
| 2026-12-10T17:57 | HEAD | none | 17,806 | 8.25 / 11.95 | 8.25 / 10.17 | yes |
| 2026-12-13T13:45 | main | none | 17,934 | 9.30 / 5.62 | 9.30 / 6.97 | yes |
| 2026-12-12T21:56 | spend-stats-hourly-spend-impl-1-item-17g2 | 20261212T195552 | 17,930 | 16.56 / 19.76 | 16.56 / 16.92 | no (19.76 end) |
| 2026-12-13T09:33 | spend-stats-hourly-spend-impl-2-item-16g7 | 20261213T073240 | 17,932 | 15.90 / 20.26 | 15.90 / 18.47 | no (20.26 end) |
| 2026-12-13T17:56 | spend-stats-stats-sections-impl-item-14 | 20261213T155539 | 17,970 | 14.41 / 39.24 | 14.41 / 33.02 | no |
| 2026-12-14T15:09 | scheduled-full-test-runs-impl-1-item-16 | 20261214T130934 | 18,093 | 11.36 / 44.19 | 11.36 / 41.52 | no |
| 2026-12-14T16:01 | spend-stats-gateway-period-impl-item-19 | 20261214T140126 | 18,112 | 29.45 / 48.99 | 29.45 / 51.43 | no |

## Per-test list (tests of 1 s or more)

Sorted by median seconds, descending. Package is relative to `github.com/elentok/gx`; `.` would be the root package (none reaches 1 s). "Runs" is the number of runs the median covers. A trailing `*` in Runs means the test was missing from all 4 low-load runs, so the median is over loaded passing runs only (47 tests, 175.6 s in total). Without `*`, the median is over the low-load runs where the test appears. Subtests appear as `Test/sub`; parents of subtests are not in the index, so a parent test's own time is not listed (see Method and caveats).

| Package | Test | Median s | Runs |
| --- | --- | ---: | ---: |
| testutil/gxfixture/loginflows | TestClaudeLogin_AgentFailFailsOnlyTheAgentsTurns | 22.86 | 4 |
| testutil/gxfixture | TestBgProgress_NoEnd | 17.43 | 4 |
| testutil/gxfixture/webflows | TestChatTicketsScenario_EveryProducibleKindLandsInTheCaptureFile | 16.23 | 4 |
| testutil/gxfixture/webflows | TestQuestionScenarios_OptionPreviewWideLongShapeHasAPreviewToScroll | 16.07 | 4 |
| testutil/gxfixture/webflows | TestQuestionScenarios_OptionPreviewMultiShapeMixesPreviewAndPlainQuestions | 16.05 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_TurnUnderALogoutEndsOnALoginError | 15.94 | 4 |
| testutil/gxfixture/webflows | TestChatBatchScenario_MessagesQueuedInOneTickArriveInOnePost | 15.29 | 4 |
| testutil/gxfixture/designflows | TestLaunchUndecidedScenario_NothingIsRetypedTwoLaunchesFailAndTheTicketPauses | 14.89 | 4 |
| testutil/gxfixture/designflows | TestLateRegistryScenario_TheLaunchPromptIsNudgedUntilATurnStarts | 13.46 | 4 |
| testutil/gxfixture/webflows | TestJudgeRun_EachDirectiveSavesItsResult | 12.73 | 4 |
| testutil/gxfixture/webflows | TestChatTicketsRepairScenario_StallPauseLandsInTheCaptureFile | 12.14 | 4 |
| testutil/gxfixture/designflows | TestStallVimScenario_AToggleToVimGetsTheNudgeWithNoStrayCharacter | 12.05 | 4 |
| testutil/gxfixture/designflows | TestKeepWorktreeScenario_TheAskedFileSurvivesTheAnswerAndASecondTicketRuns | 12.04 | 4 |
| testutil/gxfixture/designflows | TestStallLeavesIScenario_TheNudgeRetrySucceedsAndTheTicketIsNotPaused | 11.96 | 4 |
| testutil/agentfake/tuiclaude | TestTUIClaude_APIStateEndsTurnsWithItsErrorLine | 11.95 | 4 |
| testutil/gxfixture/designflows | TestCommandsScenario_SlowStartsAndFlagIsChecked | 11.93 | 4 |
| testutil/gxfixture/designflows | TestStallVimScenario_NormalSettingsGetTheNudgeWithNoStrayCharacter | 11.80 | 4 |
| testutil/gxfixture/webflows | TestDeliverScenario_FirstPromptExits/deliver-launch-never-started | 11.63 | 4 |
| testutil/gxfixture/designflows | TestChartingHandoffScenario_ContinueRestartsOnWorkerOrFailsOnStaleSlug | 11.34 | 4 |
| testutil/gxfixture/designflows | TestRunningTicketTickScenario | 11.22 | 4 |
| testutil/gxfixture/designflows | TestKeepAgentScenario_TheUnmodifiedPtyFixtureKeepsTheAskedWorktree | 11.21 | 4 |
| testutil/gxfixture/webflows | TestJudgeShapes_TheSeededJudgeStaysDoneAfterAFollowUpIsJudged | 10.91 | 4 |
| testutil/gxfixture/tuiflows | TestTUI_NotSentRowIsYellowWithNoActionAndCopyKey | 10.33 | 4 |
| testutil/gxfixture/designflows | TestLaunchRejectedScenario_ThreeLaunchesARefreshAndThePauseWithRetypesOnlyOnUnknownCommand | 9.68 | 4 |
| testutil/gxfixture/webflows | TestJudgeSource_AFollowUpWaitsForItsEpicToBeMergedOrCancelled | 9.53 | 4 |
| testutil/gxfixture/webflows | TestDeliverScenario_UndecidedLaunchSlashPromptLeavesNoCard | 8.57 | 4 |
| server/sessions/prompt | TestRetry/a_draft_that_will_not_clear_raises_the_blocking_card_again | 8.40 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_TurnUnderAPIOKFinishesTheTicket | 8.19 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_MergeConflictAgentStartsAndTicketEndsDone/codex | 8.18 | 2* |
| testutil/gxfixture/webflows | TestDeliverCards/sends/send-failed | 8.17 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_MergeConflictAgentStartsAndTicketEndsDone/claude | 8.16 | 2* |
| server/sched/launchtest | TestVimLaunch_PersistentFooterWithAHangEndsPromptStalledAndRetryWorks | 7.97 | 4 |
| testutil/gxfixture/designflows | TestNoUserRecordScenario_TheStallNudgeCarriesTheOriginalSkillPrompt | 7.83 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Undecided/FirstPromptRaisesNoCard | 7.80 | 4 |
| server/sessions/prompt | TestFirstPromptVim/FooterOnBothLaunchesLogsTwiceAndEndsInTheExistingActionable | 7.63 | 4 |
| server/sched/launchtest | TestLaunch_HungPaneTwicePausesPromptStalledWithTheTwiceWording/claude | 7.62 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_StopsAfterFiveSendsWithNoInput | 7.54 | 4 |
| testutil/gxfixture | TestDeadMany | 7.29 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_QueuedTicketRuns | 7.05 | 4 |
| server/sched/launchtest | TestLaunch_HungPaneTwicePausesPromptStalledWithTheTwiceWording/codex | 7.00 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixtureLive | 6.89 | 4 |
| server/sessions/prompt/promptflows | TestFirstPromptDeliver/UndecidedSlashFirstPromptRaisesNoMaybeSentCardAndTheProofDecides | 6.79 | 4 |
| testutil/gxfixture/webflows | TestAnswerFinishedScenario_AnsweringAFinishedAgentIsAdopted | 6.73 | 4 |
| server/sched/launchtest | TestLaunch_CodexDroppedPromptRelaunchesOnceThenPauses/implement | 6.67 | 4 |
| testutil/gxfixture/webflows | TestAnswerQueuedScenario_AnsweringTheGoneAgentQueuesTheTicket | 6.66 | 4 |
| server/sched/launchtest | TestLaunch_CodexDroppedPromptRelaunchesOnceThenPauses/merge | 6.65 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_SettingsShowsBothSeededLists | 6.64 | 2* |
| testutil/spendspeed | TestSmallSeed_PrintsAMedianForEachMeasure | 6.63 | 1 |
| testutil/gxfixture/limitsflows | TestSpendPageHistory_Claude5hStepsBackThroughTheCutWindow | 6.60 | 3* |
| testutil/gxfixture/loginflows | TestClaudeLogin_TurnOnAChatSession | 6.59 | 4 |
| testutil/gxfixture/webflows | TestChatServerScenario_ProjectAndTrunkNoticesLandInTheCaptureFile | 6.57 | 4 |
| testutil/gxfixture/webflows | TestDeliverScenario_FirstPromptExits/deliver-launch-dropped | 6.54 | 4 |
| testutil/gxfixture/designflows | TestAgentsScenario_EightSessionsInThreeProjectsAndAWorktree | 6.53 | 4 |
| testutil/gxfixture/webflows | TestWorktreeDiffScenario | 6.53 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_FollowUpJudgeLeavesARecord/claude | 6.51 | 2* |
| testutil/gxfixture/envflows | TestEnvVars_FollowUpJudgeLeavesARecord/codex | 6.47 | 2* |
| cmd/brief | TestBrief_SortFailureWithoutAVerdict | 6.46 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_RestartedServerRunsHeadlessWithTheOverride | 6.44 | 2* |
| testutil/gxfixture/loginflows | TestClaudeLoginFixtureSignInModes | 6.38 | 4 |
| testutil/gxfixture/limitsflows | TestStatsPageFixture_ClaudeUsageCoverageAndBoundary | 6.35 | 1 |
| testutil/gxfixture/designflows | TestKeepCleanupScenario_MergingTheEpicRemovesALeftoverIterationWorktree | 6.26 | 4 |
| testutil/gxfixture/webflows | TestContextWindowFixture_SessionsShowTheirContextCount | 6.25 | 4 |
| server/sessions/banners | TestSessionLoginAlert_WaitsForTheTestRequest | 6.23 | 4 |
| testutil/gxfixture/webflows | TestAgentsImages_ClaudeAndCodexChatsListSavedImages | 6.12 | 4 |
| server/sessions/watchflows | TestSessionWatch_BlockedStartDoesNotDelayAnotherClient | 6.04 | 4 |
| testutil/gxfixture/designflows | TestLaunchHeldScenario_TheTicketStaysClaimedAtInstallUntilTheHoldIsReleased | 6.02 | 4 |
| testutil/gxfixture/webflows | TestDevBuildScenario_CancelAndAMissingMake | 6.00 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_QueueTicketAndChatEachLeaveARecord/claude | 5.99 | 2* |
| testutil/gxfixture/designflows | TestAgentsFailuresScenario_OneSessionPerFailureKind | 5.99 | 4 |
| testutil/gxfixture/designflows | TestKeepCleanupScenario_CancellingThePausedTicketRemovesItsWorktree | 5.83 | 4 |
| server/designs | TestDesignsOpenNew_RescanNeverDropsTheFreshWorkspaceMember | 5.79 | 4 |
| server/sessions/askflows | TestUnreadableBlock_ShortBlocksAndAnsweredOnesFileNothing/a_block_shorter_than_the_delay | 5.71 | 4 |
| testutil/gxfixture/webflows | TestQuestionScenarios_PermissionBlocksAnAskedAgent | 5.70 | 4 |
| testutil/gxfixture/designflows | TestRejectedFirstPromptScenario_TheSessionShowsAnUnknownCommandFailure | 5.62 | 4 |
| server/stats | TestStatsPins_ConcurrentWritesBothStick | 5.61 | 4 |
| testutil/gxfixture/webflows | TestDeliverScenario_FirstPromptExits/deliver-launch-rejected | 5.54 | 4 |
| server/sessions/prompt/promptflows | TestSessionAction_ReplayPastesEachImageThenTheText | 5.53 | 4 |
| server/sched/launchtest | TestFinishBlock_CapPausesIterationErrorAndRetryResetsTheCount | 5.53 | 4 |
| scripts | TestSoak_CountsRoundsPerFailingTest | 5.51 | 4 |
| server/archive | TestArchiveDesign_OnTrunkPairWithLiveDesignSessionLosesItsDesignWorktreeAndBranch | 5.50 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLoginFixtureSignInRestart | 5.46 | 4 |
| scripts | TestSoak_DefaultsToTwentyRounds | 5.37 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_BlockedShapesHoldClaudeWork/logged-out | 5.28 | 4 |
| testutil/gxfixture/designflows | TestFinishingScenario_LastTicketFinishesAndMerges | 5.28 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldPausesTheParentOfAMergeConflictAgentAfterThreeFailedTries | 5.26 | 4 |
| server/sched | TestRateLimitHold_StopsNewClaimsOfThatHarnessOnly | 5.25 | 4 |
| testutil/gxfixture | TestSettingsScenario_CodexOnPathUnlessHidden | 5.18 | 4 |
| testutil/gxfixture/designflows | TestLongVerifyNoteScenario_TheSkillRunsAsACommandNotAPaste | 5.15 | 4 |
| testutil/gxfixture/webflows | TestJudgeBatch_FollowUpsJoinATicketAndNoBatchMixesHarnesses | 5.14 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLoginFixtureCLIRestartKeepsTheFakes | 5.14 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_ControlActionsChangeTheRunningServer | 4.93 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/UnknownCommand/CodexLaunchPromptRetypesForTheWindowThenEndsInTheCard | 4.93 | 4 |
| testutil/gxfixture/webflows | TestChatEpicsScenario_EachEpicOutcomeLandsInTheCaptureFile | 4.92 | 4 |
| server/sched | TestJudgeSchedule_UsageLimitHoldsJudges | 4.82 | 4 |
| testutil/gxfixture/envflows | TestEnvVars_QueueTicketAndChatEachLeaveARecord/codex | 4.79 | 2* |
| server/sched/loginflows | TestClaudeLoginBlockedStartsACodexMergeConflictAgent | 4.75 | 4 |
| testutil/gxfixture/designflows | TestRefusedAskScenario_RefusedFinishThenAskPausesSelfReported | 4.75 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_TurnOnADesignSessionRaisesContinue | 4.74 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_OkShapeSeedsALoggedInFixture | 4.71 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimitRefused_RefusedAgainAfterOverride | 4.71 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLoginFixtureSignInTimeLimits | 4.70 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_BlockedShapesHoldClaudeWork/locked | 4.67 | 4 |
| testutil/gxfixture/limitsflows | TestSpendPageCodex_SecondPassChangesNothing | 4.64 | 1 |
| testutil/gxfixture/webflows | TestJudgeUpgrade_HeldJudgesStartOldestFirstAndTheOldRecordsSurvive | 4.63 | 4 |
| server/sessions/askflows | TestAskAnswer_AnswersKeyedByQuestionTextWithNotes | 4.62 | 4 |
| server/sessions/askflows | TestAskAnswer_ReturnsPreviewsUnchangedWithNotes | 4.62 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly | 4.62 | 1* |
| testutil/gxfixture/webflows | TestPRFlowScenarios_CardsShowTheScriptedPR/pr-flow-fixing | 4.60 | 4 |
| testutil/gxfixture/webflows | TestPRFlowScenarios_CardsShowTheScriptedPR/pr-flow-ready | 4.58 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Exits/DraftWillNotClear | 4.57 | 4 |
| testutil/gxfixture/webflows | TestPRFlowScenarios_CardsShowTheScriptedPR/pr-flow-draft-ci-running | 4.55 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-past-reset-no-reading | 4.55 | 1* |
| testutil/gxfixture/webflows | TestChatSessionsScenario_EachSessionStateAlertLandsInTheCaptureFile | 4.51 | 4 |
| server/sessions/prompt/promptflows | TestSessionAction_FailedSendKeepsItsImages | 4.50 | 4 |
| server/sessions/prompt | TestSessionPrompt_DesignSlashCommandStopsTheCountdown | 4.50 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_DieKillsTheTicketAgent | 4.45 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-used-zero | 4.44 | 1* |
| testutil/gxfixture/webflows | TestJudgeRun_HookedJudgeHoldsAndAFailureRetries | 4.44 | 4 |
| testutil/agentfake/codex | TestCodexHooks_RealGuardBashReadsTheFakesPayload | 4.38 | 4 |
| testutil/gxfixture | TestRestartSessions_OptInResumesEachSessionOnce/old_resume-on-start_alias | 4.38 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-weekly | 4.38 | 1* |
| cmd/check | TestCheck_SlowTestRerunUnderHighLoad/stays_slow:_exits_1_and_names_the_test | 4.37 | 4 |
| server/claudelogin | TestClaudeLoginUnclearStateDeclaresAfterTheWindow | 4.35 | 4 |
| server/sched | TestSchedulingPort_CodeReviewTicketCreatesSubtickets | 4.35 | 4 |
| testutil/gxfixture/designflows | TestDesignModelTiersScenario_TierPerMapAndLaunchArgs | 4.35 | 4 |
| server/sessions/prompt | TestSessionRename_DraftThatWillNotClearRaisesTheCard | 4.34 | 4 |
| server/sched/launchtest | TestLaunch_HungPaneOnceIsStoppedAndRelaunchedOnce/claude | 4.34 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-mixed-symbol | 4.32 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-gap | 4.30 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-past | 4.28 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_NoCardShapes/gateway-reset-no-period | 4.27 | 1* |
| server/sched/loginflows | TestClaudeLoginRestartStopsAHeldMergeConflictAgentThatRunsOutOfRetries | 4.26 | 4 |
| server/sessions/prompt/promptflows | TestClaudeLogin_AdvanceIsNotDelayed/codex_while_logged_out | 4.25 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_TurnRefusesABadSessionTarget | 4.25 | 4 |
| testutil/gxfixture | TestDraftHistoryScenario_StartsWithPagesAndIdleSessions | 4.24 | 4 |
| server/sched/launchtest | TestLaunch_RetryAndStartOverRewriteTheNoteFile | 4.21 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_EndingShapeWarnsBeforeTheEnd | 4.19 | 4 |
| server/merge/mergeflows | TestMergeFork_TrunkMovingTwiceForksAThirdThenPausesAtTheCap | 4.18 | 4 |
| testutil/gxfixture/loginflows | TestClaudeLogin_NoSubscriptionShapeShowsNoLogin | 4.18 | 4 |
| testutil/gxfixture | TestRestartSessions_OptInResumesEachSessionOnce/restore-sessions-on-start | 4.17 | 4 |
| testutil/gxfixture | TestScenarios_StartAnswerAndStop/model-switch | 4.16 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_NoCardShapes/no-period | 4.14 | 1* |
| testutil/gxfixture/designflows | TestDesignScripts_FakeAgentPlaysTheTurns/design-guard | 4.12 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_NoCardShapes/gateway-no-limit | 4.12 | 1* |
| server/merge | TestTrunkConflict_AnotherEpicsLandWaitsUnpausedUntilTheTicketIsDone | 4.10 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_NoCardShapes/gateway-period-no-reset | 4.08 | 1* |
| testutil/gxfixture | TestModelSwitchScenario_SeedsTheSessionsAndNamesTheFakeFiles | 4.08 | 4 |
| ralphloop/deps | TestInstallDependencies_TwoDirectories_ShareOneBudget | 4.04 | 4 |
| testutil/gxfixture/designflows | TestForkScenarios_SourceHoldsAChatACodexChatAndADesignInForkWs | 3.98 | 4 |
| server/prflow | TestMarkMerged_NoPRNumberStampsTheReflogRangeByTheSameRuleInBothDeliveryModes | 3.93 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-groups | 3.93 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-early-reset | 3.91 | 1* |
| testutil/gxfixture | TestBgProgress_ExitedThenResumed | 3.90 | 4 |
| server/sched/launchtest | TestLaunch_HungPaneOnceIsStoppedAndRelaunchedOnce/codex | 3.87 | 4 |
| testutil/gxfixture | TestPages_DraftScenariosNameTheirDraftAndSessionPages | 3.85 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-limit-raised | 3.84 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-codex | 3.79 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-daily | 3.78 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-euro | 3.78 | 1* |
| testutil/gxfixture/limitsflows | TestSpendPageCodex_ChatAndQueueSubagentGroups | 3.76 | 1 |
| testutil/gxfixture/webflows | TestJudgeScenario_BoardHoldsEveryState | 3.73 | 4 |
| testutil/gxfixture/webflows | TestOneOffsPageScenario_FullShapeHoldsEveryRow | 3.71 | 4 |
| cmd/check | TestCheck_SlowTestRerunUnderHighLoad/passes_alone:_warns,_exits_0,_record_keeps_the_warning | 3.70 | 4 |
| server/sched/loginflows | TestClaudeLoginRetryAfterAStoppedWaitMergesWithANewConflictAgent | 3.69 | 4 |
| cmd/check | TestCheck_SlowTestRerunUnderHighLoad/slow_and_failed:_the_warning_says_the_failure_counts | 3.69 | 4 |
| server/sessions/prompt | TestRunAction_StepThatNeverWorksStopsTheRest | 3.69 | 4 |
| testutil/gxfixture/webflows | TestAgentsInterrupted_EachChatHoldsOneSeparator | 3.65 | 4 |
| testutil/gxfixture/webflows | TestChatServerScenario_BudgetAndLongTicketNoticesLandInTheCaptureFile | 3.62 | 4 |
| server/sched/loginflows | TestSlotRelease_LoginHoldFreesTheSlotAndTakesItBack | 3.60 | 4 |
| server/sched/judgetest | TestJudgePlay_NeverReadyFailsTheLaunch/exit | 3.60 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Undecided/RenameRaisesTheCard | 3.56 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Undecided/ActionStepRaisesTheCardAndDropsLaterSteps | 3.54 | 4 |
| server/sched/launchtest | TestColdStoreWave_SixTicketsOfOneEpicInstallOneAtATime | 3.52 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Undecided/ChatRaisesTheCard | 3.52 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-last-sample-before-reset | 3.52 | 1* |
| cmd/brief | TestBrief_SortFailureVerdicts/base_too | 3.48 | 4 |
| testutil/gxfixture | TestRestartSessions_OptInOffResumesNothing | 3.48 | 4 |
| testutil/gxfixture/designflows | TestCodexErrorScenario_ModelErrorLeavesTheAgentBlocked | 3.48 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-dst-month | 3.45 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-moved-reset-late-sample | 3.45 | 1* |
| testutil/gxfixture/designflows | TestCodexV1Scenario_SeedsDesignsThatTheV1ModelRefuses | 3.44 | 4 |
| testutil/gxfixture | TestDeadRunEmptyReopens | 3.43 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsTheHoldOfALiveAgent | 3.42 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-before-first-sample | 3.41 | 1* |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-reset-31st | 3.40 | 1* |
| server/sched | TestSchedulingPort_TicketCreatesSubticketsAndTheRootWaitsForThem | 3.38 | 4 |
| server/sessions/prompt/answerflows | TestSessionKeys_StopTheNudges | 3.38 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-cut-short | 3.36 | 1* |
| testutil/gxfixture/webflows | TestFakeCodexFlag_InstallsCodexOnTheFixturePath | 3.35 | 4 |
| cmd/check | TestCheck_SuiteLimitWarnsUnderHighLoadAndRecordsLoad | 3.34 | 4 |
| server/sessions/prompt/promptflows | TestActionDeliver/UndecidedSlashStepRaisesTheCardAndDropsTheRest | 3.33 | 4 |
| cmd/ticketsdraft | TestCallerFinder_FirstGoplsCallHasItsOwnBudget | 3.31 | 2 |
| server/sched | TestSchedulingPort_ABlocksBAndCAndTheyMergeInOrder | 3.31 | 4 |
| testutil/agentfake/tuiclaude | TestLoginTurns_ErrorLineUntilTheTurnsStopFailingThenContinueFinishes/agent_fail | 3.31 | 4 |
| testutil/agentfake/tuiclaude | TestLoginTurns_ErrorLineUntilTheTurnsStopFailingThenContinueFinishes/logged_out | 3.31 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_SwitchingOnOverARaisedContinueStartsTheCountdown | 3.28 | 4 |
| cmd/check | TestCheck_SuiteLimitIgnoredOnChangedRun | 3.27 | 4 |
| testutil/gxfixture | TestSessionStormExitsTheSessionAndPausesNoTicket | 3.26 | 4 |
| server/merge/mergeflows | TestEpicMerge_ManualMergeOfAnEpicBehindTrunkGivesTheAgentOneCommit | 3.25 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldPausesAQueueAgentAfterThreeFailedTries | 3.25 | 4 |
| cmd/check | TestCheck_SuiteLimitFailsFullRun | 3.24 | 4 |
| testutil/gxfixture/designflows | TestCodexDesignScenario_SessionOnCodexLinkedToTheMapWithTheScriptedRound | 3.24 | 4 |
| server/sched/loginflows | TestSlotRelease_LoginHoldStopsAtTheReleaseCap | 3.23 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-partial-days | 3.20 | 1* |
| testutil/gxfixture | TestProcessStormPausesTheTicketAndLeavesNoTree | 3.19 | 4 |
| server/merge/mergeflows | TestEpicMerge_AMergeTicketLaunchedDuringARebaseSquashesNothing | 3.18 | 4 |
| server/claudelogin | TestClaudeLoginWarnStopsWhileBlockedAndSendsOneOverdue | 3.17 | 4 |
| server/limits | TestUsageGate_LiftsAtResetWithNoNewSample | 3.15 | 4 |
| testutil/gxfixture/limitsflows | TestSpendGateway_ShapeReadsWhatItsNamePromises/gateway-monthly-to-weekly | 3.12 | 1* |
| testutil/gxfixture/designflows | TestPromoteScenario_Codex | 3.09 | 4 |
| server/merge/mergeflows | TestEpicMerge_AMergeTicketAPersonAddedGivesItsAgentOneCommit | 3.08 | 4 |
| testutil/gxfixture/limitsflows | TestStatsPageFixture_ClaudeUsageCollectedAfterRebuildSurvivesRestart | 3.08 | 1 |
| server/merge | TestTrunkConflict_MarkersLeftPauseTheTicketAndKeepTheBackup | 3.08 | 4 |
| testutil/gxfixture/designflows | TestCodexBlockedScenario_PermissionRequestShowsAPendingCard | 3.06 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldInAFinishCheckShowsInTheRegistry | 3.05 | 4 |
| server/sched/loginflows | TestClaudeLoginMergeConflictAgentLoginErrorStartsOneTest | 3.05 | 4 |
| testutil/gxfixture/limitsflows | TestStatsPageFixture_ClaudeOverlapSurvivesRebuildCollectRestartAndPrune | 3.05 | 1 |
| testutil/gxfixture | TestHealth_TheProcessTableNamesTheAgentByItsTicket | 3.02 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsAMergeConflictAgentUntilTheLoginWorks | 3.02 | 4 |
| testutil/gxfixture/webflows | TestDefaultHarnessScenario_SessionsProjectsAndAWaitingTicket | 3.02 | 4 |
| codexdoctor | TestTurnSession_ErrorsWhenTheTurnNeverCompletes | 3.02 | 4 |
| ralphloop/notify | TestSlackEventSink_FailingServer_NeverErrorsOrBlocks | 3.02 | 4 |
| ralphloop/notify | TestSlackEventSink_LogsNotificationFailedToRunLog | 3.01 | 4 |
| ralphloop/notify | TestSlackEventSink_LogsNotificationFailedToRunLog_RedactsWebhookSecret | 3.01 | 4 |
| ralphloop/notify | TestSlackEventSink_UnreachableServer_NeverErrorsOrBlocks | 3.01 | 4 |
| ralphloop/notify | TestTelegramEventSink_FailingServer_NeverErrorsOrBlocks | 3.01 | 4 |
| ralphloop/notify | TestTelegramEventSink_LogsNotificationFailedToRunLog | 3.01 | 4 |
| ralphloop/notify | TestTelegramEventSink_LogsNotificationFailedToRunLog_RedactsBotToken | 3.01 | 4 |
| ralphloop/notify | TestTelegramEventSink_UnreachableServer_NeverErrorsOrBlocks | 3.01 | 4 |
| ralphloop/notify | TestChatEventSink_RequeueRetryCycle_DoesNotDoubleChargeGateBudget | 3.00 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_HangEndsAtTheShortTimeout | 3.00 | 4 |
| cmd/check | TestCheck_SlowLimit/scalar_full | 2.98 | 4 |
| server/merge/mergeflows | TestEpicMerge_RetryTicketFinishingLastAfterTheManualOneStillMerges | 2.96 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptImages_RetypePastesTheImagesAgain | 2.96 | 4 |
| server/sched/launchtest | TestBlockRelease_ClaimedAgainOnceTheBlockerLands | 2.94 | 4 |
| testutil/gxfixture/designflows | TestPausedScenario_WebRecoveryClearsEachPause | 2.94 | 4 |
| server/limits/spendlimit | TestRelease_RefusedAgainIsHeldWithNewNumbers | 2.94 | 4 |
| testutil/gxfixture/designflows | TestPromoteScenario_NoAgent | 2.94 | 4 |
| server/health | TestStorm_SessionSpikeUnderTheStreakLimitSurvives | 2.92 | 4 |
| server/claudelogin | TestClaudeLoginSchedule | 2.88 | 4 |
| server/sessions/askflows | TestChatQuestionPush_LateDialogCardSendsOnePush | 2.87 | 4 |
| server/sessions/prompt | TestFirstPromptLaunch_LateRegistryIsDeliveredAfterResends | 2.86 | 4 |
| server/harness | TestDesignSession_StartsOnTheDefaultAtStartTime | 2.84 | 4 |
| server/sessions/banners | TestSessionLoginAlert_OnePerErrorLine/success | 2.83 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/branch_only | 2.82 | 4 |
| cmd/check | TestCheck_HangLimitKillsHungTestAndNamesIt | 2.81 | 4 |
| server/sessions/banners | TestSessionLoginAlert_OnePerErrorLine/unclear | 2.80 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadMergeConflictAgent/headless/resume_fails | 2.76 | 4 |
| testutil/gxfixture | TestHerdrLeftoverEmptyReopensOnPty | 2.75 | 4 |
| server/merge/mergeflows | TestMergeFork_NonFFForksAMergeTicketWhoseFinishMergesTheEpic | 2.75 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/headless/live | 2.75 | 4 |
| server/limits/spendlimit | TestRelease_NumbersAreThoseOfTheHoldStart | 2.74 | 4 |
| testutil/gxfixture/designflows | TestOtherScenariosReportNoMissingChecks | 2.73 | 4 |
| server/sessions/prompt/promptflows | TestDeliveryCards/UndecidedSlashSendIsMaybeSentWithNoResend | 2.73 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/new_test | 2.71 | 4 |
| server/queue | TestRunner_OneOffsEpicUsesTheOneOffCapNotThePerRootCap | 2.70 | 4 |
| testutil/gxfixture/designflows | TestClaimCardsScenario_RoundHoldsOneQuestionPerWrongClaim/codex | 2.69 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/pty/live | 2.68 | 4 |
| cmd/agent | TestClaudeStartRefusal_AgentsCreateAndFixPrintTheTitle | 2.67 | 4 |
| server/merge | TestDirtyLand_SquashesTheBranchAndKeepsTheUncommittedFile | 2.67 | 4 |
| cmd/brief | TestBrief_GoTestHangKillsAndNamesTest | 2.67 | 4 |
| server/sessions/prompt | TestFirstPromptLaunch_AlwaysUnknownSlashPromptEndsInAVisibleFailure | 2.65 | 4 |
| testutil/gxfixture/webflows | TestEpicWaitingScenario_Release | 2.65 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/headless/dead_after_a_crash | 2.65 | 4 |
| testutil/gxfixture | TestModelSwitchScenario_SwitchesAndRollsBackEachKind/claude | 2.65 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/UnknownCommand/LaunchPromptRetypesForTheWindowThenEndsInTheCard | 2.64 | 4 |
| server/limits/spendlimit | TestRelease_HeldCases/refused_override | 2.63 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadMergeConflictAgent/headless/resumed | 2.63 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldIsShownByTheLoginState | 2.62 | 4 |
| testutil/gxfixture | TestBgProgress_Shapes/codex | 2.62 | 4 |
| server/merge/mergeflows | TestMergeFork_AnEpicWithAPRKeepsItsCommitsThroughItsMergeTicket | 2.62 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartAfterAMergeConflictTurnEndedOnTheLoginError/pty | 2.61 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadlessMergeConflictAgentLoginErrorStartsOneTest | 2.60 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/pty/live | 2.60 | 4 |
| testutil/gxfixture | TestOutsideStormTreeIsLeftAlive | 2.60 | 4 |
| server/limits/spendlimit | TestRelease_HeldCases/same_numbers | 2.60 | 4 |
| server/merge | TestTrunkConflict_StartOverRestoresTheBackupMarksDoneAndLandsTheEpic | 2.60 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/flake_on_base | 2.59 | 4 |
| testutil/gxfixture/designflows | TestRecoveryScenarios_EachStartsAndPrintsItsJSON/live-task-gate-codex | 2.59 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixtureLive_CodexTokensSpend | 2.59 | 3* |
| server/merge/mergeflows | TestMergeFork_StackedEpicStampsTheBlockersTipBeforeAndAfterItsMergeTicket | 2.58 | 4 |
| server/limits/spendlimit | TestRelease_OverrideOfAReachedLimitContinuesTheRun | 2.58 | 4 |
| server/devbuild | TestCancel_StopsTheWholeGroup/make_exits_at_once | 2.57 | 4 |
| server/devbuild | TestCancel_StopsTheWholeGroup/make_ignores_SIGTERM | 2.57 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartAfterAMergeConflictTurnEndedOnTheLoginError/headless | 2.56 | 4 |
| server/merge | TestTrunkLock_TwoEpicsFinishingTogetherMergeOneAndPauseTheOtherAsNonFF | 2.56 | 4 |
| server/devbuild | TestCancel_StopsTheWholeGroup/make_exits_0_after_a_cancel | 2.55 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/headless/dead | 2.55 | 4 |
| server/sessions/askflows | TestUnreadableBlock_FilesOneDraftPerTitleAndCountsRepeats | 2.55 | 4 |
| server/limits/spendlimit | TestRelease_HeldCases/failed_reading | 2.54 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_OnePerRoundWithEpicStepRoundQuestionAndLink | 2.54 | 4 |
| codexdoctor | TestImageSlashSession_RecordsANoteAndNeverErrors | 2.54 | 4 |
| server/limits/spendlimit | TestRelease_HeldCases/never_had_a_limit | 2.54 | 4 |
| server/limits/spendlimit | TestRelease_CodexRunIsNeverReleasedByAReading | 2.53 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/headless/dead,_login_back | 2.52 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/pty/live,_login_back | 2.52 | 4 |
| testutil/gxfixture | TestHealth_TheControlFilesSteerTheMeters | 2.52 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-null-role | 2.52 | 4 |
| scripts | TestTiming_InterleavesRunsAndPrintsMedians | 2.51 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadMergeConflictAgent/pty/resume_fails | 2.51 | 4 |
| server/budget | TestHardLimitGrace_DesktopSwitchHidesTheBannerNotTheCountdown/switch_off | 2.50 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsAQueueAgentUntilTheLoginWorks/blocking | 2.49 | 4 |
| testutil/gxfixture | TestSettingsScenario | 2.49 | 4 |
| server/claudelogin | TestClaudeLoginWarnFirstThenEveryDay | 2.48 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-nested | 2.48 | 4 |
| server/devbuild | TestClose_WaitsForAnEndedBuildsGroup | 2.48 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/headless/live | 2.48 | 4 |
| server/merge | TestMergeError_DefaultPathFinishClearsTheStoredBlock | 2.48 | 4 |
| testutil/gxfixture/tuiflows | TestTUI_ServerModeShownAndDroppedOnStop | 2.48 | 4 |
| testutil/gxfixture/limitsflows | TestCacheGate_AGoProcessHoldsTheClean | 2.47 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/headless/dead | 2.46 | 4 |
| server/sessions/prompt | TestRunAction_SendsEachPromptAfterWorkingThenIdle | 2.46 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-child | 2.46 | 4 |
| cmd/serverapi | TestClaudeStartRefusal_CleanupAgentPrintsTheTitle | 2.45 | 4 |
| server/merge | TestTrunkConflict_NoMarkersLeftMakesTheTicketDoneDeletesTheBackupAndLandsTheEpic | 2.44 | 4 |
| server/sessions/convflows | TestClaudeStartRefusalFlows_DraftsAndDesigns/logged_out | 2.44 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/headless/live,_login_back | 2.44 | 4 |
| server/sched | TestRunner_BackfillsTheNextQueuedRootWhenASlotFrees | 2.42 | 4 |
| server/merge | TestTrunkConflict_TheAgentRunsInTheTargetCheckoutAndTheEpicLands | 2.42 | 4 |
| testutil/gxfixture/designflows | TestDesignScenario_SeededMapAndScriptedChat | 2.42 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-running-call | 2.40 | 4 |
| testutil/gxfixture/designflows | TestBacklogScenario_StartDesignChatReprintsOnceThenMovesTheTickets | 2.40 | 4 |
| testutil/gxfixture/designflows | TestForkScenarios_ChatDraftHoldsThreeDraftsInForkWs | 2.40 | 4 |
| server/merge | TestWeb_EpicMergeSquashesTheBranch | 2.39 | 4 |
| server/recovery | TestRecovery_ZeroCommitPauseMatchesOnItsTranscriptText/R2 | 2.38 | 4 |
| cmd/brief | TestBrief_BaseRepeatUsesOneWorktree | 2.37 | 4 |
| server/merge | TestMergeRoot_OpenCodeReviewTicketHoldsTheMergeUntilItIsDone | 2.37 | 4 |
| server/merge/mergeflows | TestMergeFork_DirtyTrunkAfterAMergeTicketPausesWithoutAnother | 2.37 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadMergeConflictAgent/pty/resumed | 2.37 | 4 |
| server/sessions | TestCodexTitleBlink_BlockedSessionSendsNoUpdate | 2.37 | 4 |
| testutil/gxfixture | TestBgProgress_Shapes/old-codex | 2.37 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/#00 | 2.37 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/past-reset | 2.36 | 4 |
| server/merge/mergeflows | TestEpicMerge_NonFFForksAManualTicketWhoseFinishMergesTheEpic | 2.35 | 4 |
| server/sched/judgetest | TestJudgePlay_NeverReadyFailsTheLaunch/never_ready | 2.34 | 4 |
| testutil/gxfixture | TestTicketWriters_Codex | 2.33 | 4 |
| deliverguard | TestScan_ImportedConstant | 2.32 | 4 |
| server/sessions/askflows | TestAskKeys_AFrameDrawnInTwoPartsIsAnswered/preview_note | 2.31 | 4 |
| server/sessions/prompt/promptflows | TestSwitch_AnAcceptedSwitchStopsTheAutoQueueCountdown | 2.31 | 4 |
| testutil/gxfixture/designflows | TestRecoveryScenarios_EachStartsAndPrintsItsJSON/hung-pane-twice-codex | 2.31 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-starting | 2.31 | 4 |
| server/prflow | TestMarkMerged_SendsNoMergedNoticeButAWatcherDetectedMergeDoes | 2.31 | 4 |
| testutil/gxfixture | TestSubagents_CodexShapes/codex-compressed | 2.31 | 4 |
| testutil/gxfixture/webflows | TestBulkActions_SeedsADraftAndAnEmptyDraft | 2.31 | 4 |
| server/recovery | TestClaudeLoginHoldsTheRemedyUntilUnblocked | 2.30 | 4 |
| server/sched/launchtest | TestClaimNext_PerRootCapHoldsWhileLaunchesRun | 2.30 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadQueueAgent/headless/resumed | 2.29 | 4 |
| testutil/gxfixture | TestDeadRunWithWorkPauses | 2.29 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/hold | 2.29 | 4 |
| cmd/brief | TestBrief_AgainstZeroTestsIsNoVerdict | 2.28 | 4 |
| server/merge/mergeflows | TestEpicMerge_TrunkMovingDuringTheMergeForksANormalTicket | 2.28 | 4 |
| testutil/gxfixture/webflows | TestBulkActions_SeedsCardsAgentsWorkspacesAndArchivedEpics | 2.28 | 4 |
| testutil/gxfixture/webflows | TestEpicDiffScenario_Backfill | 2.28 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/PermissionDialog | 2.27 | 4 |
| server/merge | TestTrunkConflict_PruneKeepsAnOldRefOfAnOpenTicket | 2.27 | 4 |
| server/merge/mergeflows | TestMergeFork_AnEpicWithAPRKeepsItsCommits | 2.27 | 4 |
| server/sessions/askflows | TestTrustDialog_TrustAnswersItAndTypesThePromptOnce | 2.27 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_StopsTheCountdown/PaneInput | 2.27 | 4 |
| testutil/gxfixture/webflows | TestEpicDiffScenario_PR | 2.27 | 4 |
| cmd/check | TestCheck_SlowTestRerunUnderHighLoad/low_load:_exits_1_with_no_re-run | 2.26 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/pty/dead_after_a_crash | 2.26 | 4 |
| server/sessions/prompt/promptflows | TestSwitch_AnAcceptedSwitchStopsTheAutoAdvanceCountdownWithOneNotice | 2.26 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/low | 2.26 | 4 |
| server/recovery | TestClaudeLoginDoesNotHoldACodexRemedy | 2.25 | 4 |
| server/merge | TestLateFinish_ResumeAndRelaunchAdoptFirst/resume/pty | 2.25 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadlessRestartKeepsTheHold | 2.25 | 4 |
| server/sessions/prompt | TestSessionPrompt_DesignSlashCommandStopsTheCountdown//compact | 2.25 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_StopsTheCountdown/Cancel | 2.25 | 4 |
| testutil/gxfixture/webflows | TestDeliverCards/sends/maybe-sent | 2.25 | 4 |
| server/sessions/prompt | TestSessionPrompt_DesignSlashCommandStopsTheCountdown//clear | 2.25 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_TurnSeenOnlyMidFlightStartsNoCountdown | 2.25 | 4 |
| server/merge/mergeflows | TestEpicMerge_ManualTicketResetsTheCapAndResumesTheRoot | 2.24 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_EndingsThatNeverAdvance/grilling | 2.24 | 4 |
| cmd/check | TestCheck_SlowLimit/no_brief | 2.23 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_EndingsThatNeverAdvance/no_run-end | 2.23 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_StopsTheCountdown/PageNote | 2.23 | 4 |
| server/harness | TestHarnessSwitch_RunningSessionKeepsItsKind/turn_settle | 2.23 | 4 |
| server/sched/launchtest | TestClaimNext_ReservesEveryFreeSlotInOnePass | 2.22 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_SwitchOffOrHeldDesignStartsNoCountdown/switch_off | 2.22 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_EndingsThatNeverAdvance/branch | 2.21 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_RestartDropsTheCountdownAndNeverStartsOne | 2.21 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_SwitchOffOrHeldDesignStartsNoCountdown/held_design | 2.21 | 4 |
| server/merge | TestStashMerge_LeavesMarkersUncommittedAndBacksUpAFileThatClashesAtClickTime | 2.21 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewScreenChangingDuringTheNoteStopsTheKeys | 2.21 | 4 |
| testutil/gxfixture/designflows | TestRecoveryScenarios_EachStartsAndPrintsItsJSON/codex-drops-prompt | 2.21 | 4 |
| git/rangediff | TestFileListTruncatedPastLimit | 2.20 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_ShapesSeedTheHistory/menu | 2.20 | 4 |
| server/merge | TestStashMerge_SquashesACommitAddedAfterThePause | 2.19 | 4 |
| server/sessions/askflows | TestAskKeys_UnreadableReviewScreenIsRefusedWithNoMoreKeys | 2.19 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_SwitchOffDuringTheCountdownStopsTheSend | 2.19 | 4 |
| server/merge | TestLateFinish_ClosesCommitless/pty | 2.18 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldMergeConflictAgent/pty/dead | 2.17 | 4 |
| server/merge/mergeflows | TestMergeFork_DeliverySwitchToPRMidRunFinishesTheTicketAndLeavesTheEpicForAPR | 2.17 | 4 |
| testutil/gxfixture/limitsflows | TestCacheGate_GoCleanCacheWithTheServerStoppedWaitsForARegisteredBuild | 2.17 | 4 |
| server/claudelogin | TestClaudeLoginNotifyOncePerEpisodeAndCause | 2.16 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldStartsAfterAnUnreachableHolder | 2.15 | 4 |
| server/sessions/askflows | TestAskKeys_ScreenChangingBetweenKeysStopsWithAnErrorAndLeavesTheDialogOpen | 2.15 | 4 |
| server/ticketwrite | TestBlockedPause_LiftsWhenAgentLeavesBlocked | 2.15 | 4 |
| cmd/check | TestCheck_SlowLimit/scalar_changed | 2.15 | 4 |
| server/merge/mergeflows | TestEpicMerge_AStackedEpicsForkedTicketNamesTheStartingPoint | 2.15 | 4 |
| testutil/ghfake | TestSimulateRebaseMerge_ReplaysHeadlinesOrRewordsThem | 2.15 | 4 |
| cmd/check | TestCheck_SlowLimit/map_go | 2.13 | 4 |
| server/merge | TestLateFinish_MergesLateCommit/pty | 2.13 | 4 |
| testutil/gxfixture/designflows | TestUnitedScenarioHasACardPerSectionAndReason | 2.13 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/no-limit | 2.12 | 4 |
| server/sched/judgetest | TestJudgePlay_LooksFirstHoldsThenSubmitsEachResultInTurn | 2.12 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent/headless/stop | 2.12 | 4 |
| testutil/gxfixture/designflows | TestForkScenarios_ChatDraftServesCommandLists | 2.12 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimit_ShapesSeedTheSummary/no-period | 2.12 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsAQueueAgentUntilTheLoginWorks/linux | 2.12 | 4 |
| server | TestServer_SecondServerOnSameStateDirIsRefused | 2.11 | 4 |
| server/queue | TestRunner_OldOneOffEpicKeepsThePerRootCap | 2.11 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_StatsShape | 2.11 | 4 |
| server/sessions/askflows | TestAskFallback_ScreenCardListsWhateverLeftTheDialog/timed-out_hook | 2.10 | 4 |
| testutil/gxfixture | TestSubagents_OldCodexCall | 2.10 | 4 |
| server/sessions/askflows | TestAskFallback_PreviewScreenCardListsWhateverLeftTheDialog/timed-out_hook | 2.10 | 4 |
| server/claudelogin | TestClaudeLoginWarnRestSendsTheCurrentOneAtItsEnd | 2.09 | 4 |
| server/sessions/askflows | TestUnreadableBlock_ShortBlocksAndAnsweredOnesFileNothing/a_released_question | 2.09 | 4 |
| server/queue | TestRunner_ProjectOverridesThePerEpicAndOneOffCaps/one-off_cap_lowered | 2.08 | 4 |
| server/sched | TestRunner_APauseSendsOnePrefixedChatMessageNoMatterHowManyClientsWatch | 2.08 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldWaitsOutAnUnreachableHolder/works_meanwhile | 2.08 | 4 |
| server/sessions/askflows | TestChatQuestionPush_PermissionCardPushesOncePerBlock | 2.08 | 4 |
| cmd/check | TestCheck_SlowLimit/map_other_tool | 2.08 | 4 |
| server/sessions/prompt/promptflows | TestClaudeLogin_AdvanceIsNotDelayed/claude_while_unclear | 2.08 | 4 |
| server/limits/spendlimit | TestReloadingTheWarnThresholdFlipsTheMarkAndPublishes | 2.08 | 4 |
| server/merge | TestLateFinish_ResumeAndRelaunchAdoptFirst/relaunch/pty | 2.08 | 4 |
| server/sessions/askflows | TestUnreadableBlock_ShortBlocksAndAnsweredOnesFileNothing/a_block_with_a_card | 2.08 | 4 |
| server/ticketops | TestWebResume_ZeroCommitWithALateFinishIsAdopted | 2.08 | 4 |
| server/claudelogin | TestClaudeLoginStaleBlockedTimerRunsNoCheck | 2.07 | 4 |
| server/sched/launchtest | TestStallNudge_HungPaneTwicePausesPromptStalled | 2.06 | 4 |
| server/sessions/prompt | TestRunAction_BlockedStepStopsTheRest | 2.06 | 4 |
| ui/components | TestCommandRunner_ResultBeforeCompletion | 2.06 | 4 |
| server/prflow | TestPRText_ThreeInvalidTriesStorePRTextFailedAndForkNoFourth | 2.06 | 4 |
| server/sched/loginflows | TestClaudeLoginRestoredWorkingHoldOfAGoneAgentWaitsWhileBlocked/headless | 2.06 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadQueueAgent/headless/resume_fails | 2.04 | 4 |
| server/sessions | TestSessionInterrupt_SendsOneEscToACodexSession | 2.04 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewChatAboutFailedNoteSendRaisesTheDeliveryCard | 2.04 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/pty/dead | 2.03 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_ShapesSeedTheHistory/few-days | 2.03 | 4 |
| server/sched/launchtest | TestEnvVarsReachTheConflictAgent/claude | 2.02 | 2* |
| server/sched/loginflows | TestClaudeLoginContinueWaitsOutAnUnreachableHolder | 2.02 | 4 |
| testutil/gxfixture/limitsflows | TestSpendLimitHistory_NoPeriodHasDaysAndNoForecast | 2.02 | 4 |
| ralphloop/notify | TestTelegramEventSink_MarkdownParseRejection_LogsDegradedAndTogglesToast | 2.02 | 4 |
| testutil/gxfixture/designflows | TestCleanupScenario_EveryCaseIsInGitAndTheScanClassifiesIt | 2.02 | 4 |
| nativerunner/vanishtest | TestPtyLaunch_VanishedHolderIsAnExit/no_exit_code,_holder_running | 2.01 | 4 |
| server/sessions | TestCreateSession_ScratchWorkspaceAnswersTrustDialog | 2.01 | 4 |
| server/budget | TestBudgetEvent_IncreaseAfterIntervalPublishesAgain | 2.00 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_ShapesSeedTheHistory/stale | 1.99 | 4 |
| testutil/gxfixture/webflows | TestHostFiles_NoMainWorktreeShapeChecksOutTrunkNowhere | 1.98 | 4 |
| server/merge | TestLateFinish_ClosesQuestionAsAdopted | 1.97 | 4 |
| server/devbuild | TestOutput_BurstIsRateLimitedAndItsEndAnnounced | 1.97 | 4 |
| server/ticketops | TestAnswer_LateFinishIsAdoptedAndWritesNoAnswer | 1.96 | 4 |
| server/merge | TestStashMerge_RecordsTheBackupOnTheRootAndTheRunLogAndKeepsTheRootUnmerged | 1.96 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartWhileLoggedOutKeepsTheHold/pty/dead,_login_back | 1.96 | 4 |
| server/sessions/askflows | TestUnreadableBlock_FilesForACodexDialogWithNoCard | 1.96 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_ShapesSeedTheHistory/past-reset | 1.96 | 4 |
| server/merge | TestStashMerge_AcceptsTheCardsMergeBlockedState | 1.95 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldRelaunch/hung_pane | 1.95 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent/headless/crash | 1.94 | 4 |
| server/merge | TestLateFinish_ResumeAndRelaunchAdoptFirst/resume/headless | 1.94 | 4 |
| server/merge | TestMergeDecide_RepeatNeedsRebasePauseIsQuiet | 1.93 | 4 |
| server/sched | TestSchedulingPort_PauseThenResumeReusesBranchAndMergesBothCommitsOnce | 1.93 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent/pty/stop | 1.93 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsAQueueAgentUntilTheLoginWorks/unclear | 1.93 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldWaitsOutAnUnreachableHolder/stays_blocked | 1.93 | 4 |
| testutil/gxfixture/webflows | TestDevBuildScenario_ServerScriptStopsStartsRestartsAndKills | 1.93 | 4 |
| server/sessions/prompt/promptflows | TestFirstPromptSignal/PidFileIdleStartsThePromptOnce | 1.92 | 4 |
| server/devbuild | TestStart_StopsTheGroupAfterMakeExits | 1.92 | 4 |
| cmd/check | TestCheck_SlowLimit/under_limit | 1.91 | 4 |
| testutil/gxfixture/limitsflows | TestLimitBurnFixture_ShapesSeedTheHistory/#00 | 1.91 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadQueueAgent/pty/resumed | 1.91 | 4 |
| nativerunner/ptycodex | TestPtyCodex_DroppedLaunchPromptIsTypedOnceThenNotDelivered | 1.90 | 4 |
| server/claudelogin | TestClaudeLoginNotifyRestHidesAProblemThatEndedInIt | 1.90 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewChatAboutSendsTheNoteOnceClaudeIsIdle | 1.90 | 4 |
| server/sessions/prompt | TestSessionPrompt_CodexUnrecognizedSlashCommandRaisesSendFailed | 1.90 | 4 |
| nativerunner/ptycodex | TestPtyCodex_ResumedLaunchOnlyProvesNewUserRecords/ignore_matching_old_prompt | 1.90 | 2 |
| server/sessions/askflows | TestAskFallback_PreviewLogWatchEndsWithTheBlock | 1.90 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsAOneOff | 1.89 | 4 |
| testutil/ghfake | TestSimulateSquashMerge_SubjectCarriesThePRNumberUnlessUnmarked | 1.88 | 4 |
| server/merge | TestLateFinish_ClosesCommitless/headless | 1.88 | 4 |
| testutil/gxfixture/webflows | TestHostFiles_ChatAndTicketHoldTheLinks | 1.88 | 4 |
| testutil/gxfixture/webflows | TestHostFiles_SeedsRepoFilesAndSecondWorktree | 1.88 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartAfterAQueueTurnEndedOnTheLoginError | 1.87 | 4 |
| server/sessions/prompt | TestSessionPrompt_SlashCommandWithASwallowedEnterLandsOnce | 1.87 | 4 |
| server/merge | TestLateFinish_ResumeAndRelaunchAdoptFirst/relaunch/headless | 1.85 | 4 |
| server/sched/loginflows | TestClaudeLoginRestoredWorkingHoldOfAGoneAgentWaitsWhileBlocked/pty | 1.85 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldEndsWhenTheHeldAgentReportsFinished | 1.85 | 4 |
| testutil/gxfixture/webflows | TestHostFiles_MockPageAndSecondOrigin | 1.85 | 4 |
| server/sessions/askflows | TestAskFallback_PreviewLogFillsTheScreenCard | 1.84 | 4 |
| testutil/agentfake/tuiclaude | TestLoginTurns_ResumedSessionKeepsTheBehaviourAndDoesNotCommitAgain | 1.84 | 4 |
| server/merge | TestMissingTrunk_UnreadableProjectFileStopsClaimsUntilFixed | 1.83 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/PasteOver512Bytes | 1.83 | 4 |
| server/recovery | TestWebRecoveryVerbs_OldTokenIsStaleCurrentRuns | 1.81 | 4 |
| server/sessions/askflows | TestUnreadableBlock_ShortBlocksAndAnsweredOnesFileNothing/a_Codex_turn_error | 1.81 | 4 |
| server/sessions/banners | TestSessionLoginAlert_QueueAgentSendsNone | 1.81 | 4 |
| server/merge | TestLateFinish_AgentGoneStillAdopts/commitless/pty | 1.81 | 4 |
| server/sessions/prompt/answerflows | TestSessionAnswer_CodexQuestionDigitsSubmitOnTheLastAndMatchByID | 1.80 | 4 |
| testutil/gxfixture/webflows | TestAgentsNotices_EachSessionCarriesOneKind | 1.80 | 4 |
| server/claudelogin | TestClaudeLoginNotifyRestSendsTheCurrentNoticeAtItsEnd/restore | 1.79 | 4 |
| server/merge | TestLateFinish_MergesLateCommit/headless | 1.79 | 4 |
| server/merge/mergeflows | TestMergeTicket_PauseKeepsTheFeatureWorktreeAndReclaimReusesIt | 1.79 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRelaunchesNoQueueAgent/dead_holder/logged_out | 1.79 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewChatAboutWithoutANoteSendsNoPrompt | 1.79 | 4 |
| server/merge | TestMergeError_DirtyTrunkListsNewDirectoryFilesAndBothRenamePaths | 1.78 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent/pty/crash | 1.78 | 4 |
| codexdoctor | TestTurnSession_RecordsFramesHooksAndRollout | 1.77 | 4 |
| server/merge | TestMergeError_MergeAgainPausesWithAFreshListThenLandsOnceClean | 1.77 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedStartsNoMergeConflictAgent/locked | 1.77 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedStartsNoMergeConflictAgent/logged_out | 1.77 | 4 |
| testutil/gxfixture/designflows | TestRateLimitedScenario_StartsAndQueuesBothTickets | 1.77 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueue_SwitchOnOverANotReadyOrHeldMapStartsNothing/draft | 1.76 | 4 |
| server/sessions/modelflows | TestSwitchSession_CodexV1IsRefusedAndKeepsTheRun/requested_model | 1.76 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldOfAMergeConflictAgentEndsOnAGxStop | 1.75 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueueTrigger_ADesignAtBranchWhenTheServerStartsGetsNoCountdown | 1.75 | 4 |
| server/merge | TestLateFinish_AgentGoneStillAdopts/merge/pty | 1.75 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldRestartsADeadQueueAgent/pty/resume_fails | 1.75 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueueTrigger_SwitchNeverTurnedOnQueuesNothing | 1.75 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueue_SwitchOnOverANotReadyOrHeldMapStartsNothing/held | 1.75 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldKeepsTheCherryPickOnAServerStop | 1.75 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/dirty-trunk/unchecked | 1.74 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/needs-rebase/unchecked | 1.74 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueue_SwitchOnOverANotReadyOrHeldMapStartsNothing/step | 1.73 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Exits/PlainGiveUp | 1.73 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_RefreshVerbExitCodes | 1.73 | 4 |
| testutil/gxfixture/limitsflows | TestMigrateHeld_StaysMigratingUntilTheHoldFileIsRemoved | 1.73 | 4 |
| server/sched | TestRunner_ClaimsAnotherTicketOfARootOnlyBelowThePerRootCap | 1.73 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedClaimsNoForkedFollowOn/logged_out | 1.73 | 4 |
| testutil/gxfixture/designflows | TestLaunchFailScenario_TheTicketPausesWithTheErrorAndNothingReadsLaunching | 1.72 | 4 |
| testutil/gxfixture/limitsflows | TestSpendPageEdge_NotOpenWindowsAndTheNewReading | 1.72 | 1 |
| server/sessions | TestWebFocus_TUIStillSilencesBannerOnly | 1.72 | 4 |
| cmd/brief | TestBrief_RepeatRuns | 1.71 | 4 |
| server/sched/launchtest | TestFinishBlock_VerifyRecordsUncheckedUnitAfterOneBlock | 1.71 | 4 |
| server/sessions | TestWebFocus_VisibleTabSilencesBannerAndAFKChat | 1.71 | 4 |
| server/sessions/prompt/promptflows | TestSessionPrompt_PromoteOnCodexTypesADollarCommand | 1.71 | 4 |
| testutil/gxfixture/designflows | TestReviewBundleScenario_PutsEachTicketsFileInItsOwnRange | 1.71 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/merge-error/unchecked | 1.71 | 4 |
| testutil/gxfixture/webflows | TestDeliverScenario_FirstPromptExits/deliver-launch-pasted | 1.71 | 4 |
| testutil/gxfixture/webflows | TestJudgeShapes_TheLimitedTicketHoldsOtherClaudeClaims | 1.71 | 4 |
| server/recovery | TestRecoveryNotify_EveryEscalationSendsOneMessageNamingTheEntryAndTheReport/guard_rail | 1.70 | 4 |
| server/settings | TestConfigWatch_SavesReloadOnceEach | 1.70 | 4 |
| testutil/gxfixture/webflows | TestChatServerScenario_StartAndDiskNoticesLandInTheCaptureFile | 1.70 | 4 |
| server/recovery | TestRecoveryNotify_OkRemedyThatLeavesTheTicketPausedSendsTheMessage | 1.70 | 4 |
| server/recovery | TestRecoveryNotify_RecognizedPauseStillNotifiesAndIsNotCounted | 1.70 | 4 |
| server/sessions/prompt/answerflows | TestSessionKeysSettle/ReleasesMetaMuWhileSettling | 1.70 | 4 |
| server/recovery | TestRecoveryNotify_EveryEscalationSendsOneMessageNamingTheEntryAndTheReport/failed_held_remedy | 1.69 | 4 |
| server/recovery | TestRecoveryNotify_EveryEscalationSendsOneMessageNamingTheEntryAndTheReport/failed_investigation | 1.69 | 4 |
| server/recovery | TestRecoveryNotify_FailedRemedySendsOneMessageNamingTheEntry | 1.69 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueue_SwitchOnOverANotReadyOrHeldMapStartsNothing/done | 1.69 | 4 |
| server/recovery | TestRecoveryNotify_EveryEscalationSendsOneMessageNamingTheEntryAndTheReport/person_entry | 1.69 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueueTrigger_AnAlreadyQueuedEpicStartsNoCountdown | 1.69 | 4 |
| server/merge | TestMissingTrunk_UnknownBranchStopsClaimsUntilCreated | 1.68 | 4 |
| server/sched/judgetest | TestJudgeRestart_HeldJudgeStaysTheOnlyOneAndSavesItsResult | 1.68 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/passes | 1.67 | 4 |
| server/epics | TestEpicNotice_MergeSendsEpicMerged | 1.67 | 4 |
| testutil/agentfake | TestRunClaude_FailingTurnEndsWithTheAPIError | 1.67 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/base_does_not_build | 1.67 | 4 |
| server/merge | TestStashMerge_RefusesAnEpicWithAPullRequestAndTouchesNothing | 1.67 | 4 |
| git | TestResolveRevFast_MatchesGit | 1.66 | 4 |
| server/recovery | TestRecoveryNotify_RecoveredPauseSendsNothingAndIsCounted | 1.66 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRelaunchesNoQueueAgent/hung_pane/locked | 1.66 | 4 |
| server/ticketops | TestAsk_NonKeepingRunnerKeepsTheWorktreeForTheRelaunch | 1.66 | 4 |
| testutil/gxfixture/designflows | TestPromoteScenario_Claude | 1.66 | 4 |
| testutil/gxfixture/webflows | TestRetroLinksScenario | 1.66 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueueTrigger_ADraftEpicStartsNoCountdown | 1.65 | 4 |
| server/merge | TestDirtyLand_CleanRestoreLandsWithoutAPauseAndKeepsTheLocalContent | 1.65 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRelaunchesNoQueueAgent/hung_pane/logged_out | 1.65 | 4 |
| server/merge/mergeflows | TestLateFinish_TrunkMovedPastTheClaimTipStillClosesDone | 1.64 | 4 |
| server/projects | TestMigrate_LandWriteWaitsForTheMigrationThenLands | 1.64 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Exits/FirstPromptGivesUp | 1.64 | 4 |
| server/claudelogin | TestClaudeLoginWarnFollowsTheEndDate | 1.64 | 4 |
| server/devbuild | TestLeftover_IsStoppedBeforeTheServerAnswers | 1.64 | 4 |
| server/disk | TestDiskHold_RunningAgentFinishesDuringHold | 1.63 | 4 |
| server/merge | TestMergeRoot_StackedEpicStampsTheBlockersTipBeforeAndAfter | 1.63 | 4 |
| server/sessions/askflows | TestChatQuestionPush_FixSessionListsDialogCardAndSendsNoPush | 1.63 | 4 |
| server/settingsapi | TestWriteWithWatcherReloadsOnceWithoutBanner | 1.63 | 4 |
| server/merge | TestDirtyLand_BackupRefHoldsTheFilesAndRefsStashIsUntouched | 1.62 | 4 |
| server/merge/mergeflows | TestLateFinish_MergeUnreportedClosesDoneOnceChecksPass | 1.62 | 4 |
| server/sched | TestJudgePace_RecordSurvivesARestartAndAdoptionIsNoStart | 1.62 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedClaimsNoForkedFollowOn/locked | 1.61 | 4 |
| server/sched/loginflows | TestClaudeLoginPausingRunReportsAndStillPauses | 1.61 | 4 |
| testutil/gxfixture/designflows | TestBlockedMenuScenario_QuestionMenuLeavesTheAgentBlocked | 1.61 | 4 |
| server/merge | TestMergeRoot_NothingToMergeStampsNoRangeWhenTheEntryHoldsAnotherEpicsCommits | 1.60 | 4 |
| server/prflow | TestTrunkVerbs_StashMergeRestoresThePersonsFiles | 1.60 | 4 |
| server/projects | TestMigrate_AgentOutputWriteWaitsForTheMigrationThenLands | 1.60 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewAnswerTypesTheNoteOnOneLineThenEnters/beside_the_panel | 1.60 | 4 |
| server/sessions/askflows | TestChatQuestionPush_DesignSessionsSendNone/design | 1.60 | 4 |
| nativerunner/ptycodex | TestPtyCodex_AnswersEveryStartupDialog | 1.60 | 4 |
| server/devbuild | TestRoutes_ServerStopStopsTheBuild | 1.60 | 4 |
| server/lifecycle | TestMigrationBlock_FailedProjectIsNotClaimedAndOthersAre | 1.60 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/PersonsOwnDraftIsClearedFirst | 1.60 | 4 |
| server/sched | TestExplain_QueuedTicketBehindAFullLimitExplainsTheCapThenOneChangeStreamsWhenTheSlotFrees | 1.59 | 4 |
| server/sessions/askflows | TestChatQuestionPush_NotSentWhileOpenOnScreen | 1.59 | 4 |
| server/sessions/webattach | TestOwner_FollowsTypingTakeOverAndDetach | 1.59 | 4 |
| ui/status | TestStageSearchFiletreeModeAndNavigation | 1.59 | 4 |
| server/prflow | TestPRText_InvalidResolutionCancelsAndForksTheNext/missing_title | 1.59 | 4 |
| cmd/brief | TestBrief_BaseFailuresExitCodes | 1.58 | 4 |
| server/merge | TestMergeError_PauseStoresKindAndReasonUntilALaterMergeClearsThem | 1.58 | 4 |
| server/recovery | TestRecoveryNotify_PauseOfDoneTicketIsRefusedAndLogged | 1.58 | 4 |
| server/recovery | TestRecovery_ZeroCommitPauseMatchesOnItsTranscriptText/R3 | 1.58 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadlessQueueTicketLoginErrorStartsOneTest | 1.58 | 4 |
| server/servertest | TestPty_HoldKeepsTheRunWorkingUntilReleased | 1.58 | 4 |
| server/sessions/modelflows | TestSwitchSession_CodexV1IsRefusedAndKeepsTheRun/worker_model | 1.58 | 4 |
| server/merge | TestMergeDecide_SecondCompleteSendsNoSecondNoticeOrRetro | 1.58 | 4 |
| server/health | TestHealthProcs_SlowPollGetsAFreshReadEachTime | 1.57 | 4 |
| server/lifecycle | TestStop_WaitsForAMergeInFlightAndFlushesTheStoreCommit | 1.57 | 4 |
| server/merge | TestMissingTrunk_EmptiedQueueForgetsTheStateSilently | 1.57 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldsClaudeClaimsUntilItWorks/logged_out | 1.57 | 4 |
| server/sessions/askflows | TestChatQuestionPush_HeldDialogSendsOnePushAndLinksNothingTwice | 1.57 | 4 |
| server/sessions/askflows | TestChatQuestionPush_AMarkedCardIsNeverResent | 1.57 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/SwallowedEnter/CompactWithTheFirstEnterSwallowed | 1.57 | 4 |
| testutil/gxfixture | TestHerdrLeftoverWorkStartOverRestartsOnPty | 1.57 | 4 |
| server/merge | TestMergeRoot_NothingToMergeStampsTheReflogRangeOfAnEpicMergedOutsideGx | 1.56 | 4 |
| server/sessions/askflows | TestAskKeys_PreviewAnswerTypesTheNoteOnOneLineThenEnters/plain | 1.56 | 4 |
| server/merge | TestDirtyLand_PruneDropsAnOldBackupAndKeepsAFreshOne | 1.56 | 4 |
| server/prflow | TestPRText_InvalidResolutionCancelsAndForksTheNext/empty_body | 1.56 | 4 |
| server/sessions/askflows | TestChatQuestionPush_HeldDialogPushesWhenItRegisters | 1.55 | 4 |
| server/devbuild | TestRoutes_CancelAfterTheCheckoutIsRemoved | 1.55 | 4 |
| server/prflow | TestMerged_TheNextSliceIsHeldUntilThePRMergesThenStartsFromTheFetchedTrunk | 1.55 | 4 |
| server/prflow | TestTrunkVerbs_MergeAgainRetriesAFailedTrunkUpdate | 1.55 | 4 |
| server/sessions/webattach | TestWebAttach_TwoClientsHoldSeparateAttaches | 1.55 | 4 |
| server/sched/loginflows | TestClaudeLoginCodexAgentReportsNothing | 1.54 | 4 |
| server/sessions/askflows | TestUnreadableBlock_FilesALaterBlockAfterAReleasedQuestionIsAnswered | 1.54 | 4 |
| server/budget | TestBudget_HardLimitInterruptsRunInParallelInsideGrace | 1.54 | 4 |
| server/prflow | TestTrunkVerbs_MergeAgainKeepsTheBlockWhileDirtyThenStamps | 1.53 | 4 |
| server/devbuild | TestRecord_IsGoneAfterAServerStopDuringABuild | 1.52 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/dirty-trunk/checked | 1.52 | 4 |
| server/merge | TestStashMerge_WebRefusesAStaleTokenAndTouchesNothing | 1.52 | 4 |
| server/sched/loginflows | TestClaudeLoginQueueTicketLoginErrorStartsOneTest | 1.52 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Exits/ActionStepGiveUp | 1.52 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/IdleEmptyWithPlaceholder | 1.52 | 4 |
| server/designs | TestChartingHandoff_V1WorkerModelRefusesBeforeStoppingTheOldAgent | 1.52 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_RestartDoesNotDoubleCount | 1.52 | 1* |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/trunk-missing/unchecked | 1.52 | 4 |
| server/sessions/prompt/promptflows | TestDeliveryCards/PlainGiveUpIsSendFailedWithTheTextToResend | 1.52 | 4 |
| server/claudelogin | TestClaudeLoginAgentErrorDoneWaitsForTheTest | 1.51 | 4 |
| server/sched/loginflows | TestClaudeLoginLockedKeychainHoldsNoHealthyAgent | 1.51 | 4 |
| testutil/gxfixture | TestTicketWriters_Split | 1.51 | 4 |
| testutil/gxfixture/designflows | TestDesignScripts_FakeAgentPlaysTheTurns/design-error | 1.51 | 4 |
| testutil/gxfixture/designflows | TestDesignScripts_FakeAgentPlaysTheTurns/design-plain | 1.51 | 4 |
| ralphloop/notify | TestSendNotification_FailsOnceThenSucceeds_LogsOneSentAndNoFailed | 1.51 | 4 |
| server/servertest | TestPty_TranscriptIsWhatTheServerReadsForTheSession | 1.51 | 4 |
| server/sessions/prompt/promptflows | TestDeliveryCards/PromptThatNeverReachesTheInputIsSendFailedWithResend | 1.51 | 4 |
| ralphloop/notify | TestSendNotification_FailsEveryAttempt_LogsOneFailedAndCallsOnFailed | 1.50 | 4 |
| server/claudelogin | TestClaudeLoginDeclaresALogoutAtOnce/save_refused | 1.50 | 4 |
| server/designs | TestDesignReady_ReachingBranchSendsOneReadyWithEpicCountAndLink | 1.50 | 4 |
| server/devbuild | TestClose_StopsTheRunningBuildAndRefusesStarts | 1.50 | 4 |
| server/merge | TestMergeError_DirtyTrunkPausesTheRootWithACappedFileList | 1.50 | 4 |
| server/sched/loginflows | TestClaudeLoginRestartKeepsAHeldRelaunch/dead_holder | 1.50 | 4 |
| server/servertest | TestPty_HoldReleaseCalledBeforeThePromptStillEndsTheTurn | 1.50 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_RunEndingWithTheSwitchOffPlaysOneBanner | 1.50 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptSlash/HiddenCharacterBeforeSlashLandsWithOneEnter | 1.50 | 4 |
| testutil/gxfixture/designflows | TestPausedScenario_OneTicketPerRecoveryPath | 1.50 | 4 |
| ralphloop/notify | TestChatEventSink_CloseFlush_ConsolidatedSend_RetriesOnceLikeNormalPath | 1.50 | 4 |
| ralphloop/notify | TestChatEventSink_Flush_FailedSend_RequeuesItems | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_FirstAttemptFailsSecondSucceedsDegraded_ReturnsDegradedResult | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_OtherRetryableFailures_KeepFixedBackoffRetryOnce/0 | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_OtherRetryableFailures_KeepFixedBackoffRetryOnce/408 | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_OtherRetryableFailures_KeepFixedBackoffRetryOnce/429 | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_OtherRetryableFailures_KeepFixedBackoffRetryOnce/500 | 1.50 | 4 |
| ralphloop/notify | TestSendWithRetry_OtherRetryableFailures_KeepFixedBackoffRetryOnce/503 | 1.50 | 4 |
| server/sched | TestJudgeSchedule_JudgesStartBeforeQueuedTicketsOldestFirst | 1.50 | 4 |
| server/sessions/askflows | TestAskFallback_PreviewLogDiffersSoNoneIsUsed | 1.50 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/ChatSlashSend | 1.50 | 4 |
| server/claudelogin | TestClaudeLoginDeclaresALogoutAtOnce/401_with_logged_out_read | 1.50 | 4 |
| server/claudelogin | TestClaudeLoginDeclaresALogoutAtOnce/no_status | 1.50 | 4 |
| server/designs | TestCreateSession_V1LeavesAChatAndAClaudeDesignAlone | 1.50 | 4 |
| server/designs | TestDesignReady_ARestartNeverResends | 1.50 | 4 |
| server/merge | TestMergeError_DirtyTrunkNamesOnlyTheClashingFiles | 1.50 | 4 |
| server/prflow | TestMerged_DirtyTrunkBlocksRetriesAndWritesOneEntry | 1.50 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadlessSubagentErrorReportsNothing | 1.50 | 4 |
| server/epics | TestEpicNotice_NeedsRebasePauseSendsNotMerged | 1.49 | 4 |
| server/merge/mergeflows | TestEpicMerge_TrunkMovingDuringTheMergeAtTheCapPauses | 1.49 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/TypedWithSuggestionMenu | 1.49 | 4 |
| server/merge | TestHandMerged_PausedRootMergedByHandIsDequeuedWithEpicMerged | 1.48 | 4 |
| server/merge | TestStashMerge_RefusesAnEpicThatIsNotPausedOnADirtyTrunk | 1.48 | 4 |
| server/recovery | TestClaudeLoginRunsOnlyTheNewestPausesRemedy | 1.48 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRelaunchesNoQueueAgent/dead_holder/locked | 1.48 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/Rename | 1.48 | 4 |
| cmd/brief | TestBrief_GoTestIndexRecordsTestDurations | 1.48 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/UnknownCommand/ChatSlashFailsAtOnceWithoutARetype | 1.48 | 4 |
| testutil/gxfixture/designflows | TestDesignQuestionWaitScenario_ReleasingTheHoldMakesTheSessionWaitOnAGrillingRound | 1.48 | 4 |
| testutil/gxfixture/webflows | TestDevBuildScenario_RunsSucceedsAndFails | 1.47 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/CompactDone | 1.47 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_NotSentWhileOpenOnScreen/a_TUI_open_with_AFK_off | 1.47 | 4 |
| server/claudelogin | TestClaudeLoginAgentErrorIsActedOnOnce | 1.46 | 4 |
| server/lifecycle | TestConfigReload_StoreCommitDebounceApplies | 1.46 | 4 |
| server/merge | TestMergeRoot_NeedsRebasePausesTheRootWithoutRebasing | 1.46 | 4 |
| server/merge | TestDirtyLand_RunLogNamesTheFilesAndTheBackupRef | 1.46 | 4 |
| server/merge/mergeflows | TestEpicMerge_RequeuedRootHasNoAgent | 1.46 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/FirstPrompt/Slash | 1.46 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_NotSentWhileOpenOnScreen/a_TUI_open_with_AFK_on | 1.46 | 4 |
| server/sessions/prompt/promptflows | TestSessionPrompt_CodexPastesImagesBeforeTheText | 1.46 | 4 |
| server/epics | TestEpicNotice_AutoFFMergeOffSendsNotMerged | 1.45 | 4 |
| server/merge | TestDirtyLand_CheckedOutTargetOtherThanTrunkLandsToo | 1.45 | 4 |
| server/sessions/prompt | TestFirstPromptLaunch_AcceptedSlashPromptIsSentOnce | 1.45 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/WrappedMultiRowDraft | 1.45 | 4 |
| server/claudelogin | TestClaudeLoginNotifyRestSendsTheCurrentNoticeAtItsEnd/changed_cause | 1.45 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_AMarkedRoundIsNeverResent | 1.45 | 4 |
| testutil/gxfixture | TestTicketWriters_Published | 1.45 | 4 |
| testutil/gxfixture/limitsflows | TestSpendFixture_AppendedUsageRaisesTodaysTotal | 1.45 | 4 |
| server/merge | TestTrunk_DivergedNewTrunkNeedsRebase | 1.44 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldNotStartedAfterAFinishedReport | 1.44 | 4 |
| server/sessions/banners | TestSessionWebToast_ADoneSessionNeedsSessionAlertChecked/session-alert_unchecked | 1.44 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/SwallowedEnter/HiddenCharacterOutsideGxStripSet | 1.44 | 4 |
| cmd/brief | TestBrief_BaseSweepKeepsRunningCheckout | 1.44 | 4 |
| scripts | TestTestSh_E2EStartsAfterRaceAndOverlapsGoStep | 1.44 | 4 |
| server/claudelogin | TestClaudeLoginAChangedExpiryStartsOneTest | 1.44 | 4 |
| server/merge | TestLateFinish_AgentGoneStillAdopts/commitless/headless | 1.44 | 4 |
| server/merge | TestMergeError_NonOverlappingLocalChangeDoesNotBlockTheMerge | 1.44 | 4 |
| server/merge/mergeflows | TestEpicMerge_DirtyTrunkPausesTheRootAndLeavesItQueued | 1.44 | 4 |
| server/prflow | TestMerged_MergeCommitSurvivesABlockedTrunkUpdateAndItsRetry | 1.44 | 4 |
| server/sched/launchtest | TestLaunchPort_FailureAfterClaimPausesStuck | 1.44 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/SwallowedEnter/ZeroWidthSpace | 1.44 | 4 |
| check | TestAffectedBinaryTestsRunOnAnyGoFileChange | 1.43 | 1* |
| server/claudelogin | TestClaudeLoginUnclearResultsDeclareNothing/hang | 1.43 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/status_changed | 1.43 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_QueuedRootKeepsTheWorktree | 1.43 | 4 |
| server/sessions/prompt | TestFirstPromptFailure_NeverStartedClearsLeftoverText | 1.43 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_ARoundNumberUsedByAnEarlierConversationIsStillSent | 1.43 | 4 |
| testutil/gxfixture/limitsflows | TestDisk_EveryOtherScenarioStartsAt100GWithNoDisk | 1.43 | 4 |
| testutil/gxfixture/limitsflows | TestSpendPageHistory_CodexWeeklyGetsNoExtraWindow | 1.43 | 3* |
| server/merge | TestMergeRecovery_ResolvedPickIsMergedOnceAfterRestart | 1.43 | 4 |
| server/merge | TestMergeRoot_SquashMergingTheBlockerLeavesTheStackedEpicsStampUnchanged | 1.43 | 4 |
| server/merge | TestMergeRoot_NothingToMergeStampsBothRegardlessOfAutoFFMerge/off | 1.42 | 4 |
| server/merge/mergeflows | TestLateFinish_MergeUnreportedStaysPausedWhileChecksFail | 1.42 | 4 |
| server/sched/loginflows | TestClaudeLoginStoppedWaitStartsNoMergeConflictAgent/cancel/stays_blocked | 1.42 | 4 |
| server/sched/loginflows | TestClaudeLoginStoppedWaitStartsNoMergeConflictAgent/cancel/works_at_once | 1.42 | 4 |
| testutil/gxfixture/designflows | TestClaimCardsScenario_RoundHoldsOneQuestionPerWrongClaim/claude | 1.42 | 4 |
| server/devbuild | TestOutput_ResultDoesNotWaitForAChildHoldingTheOutput | 1.42 | 4 |
| server/merge | TestMergeError_DirtyTrunkStoresTheFullFileListAndForksNoInvestigation | 1.42 | 4 |
| server/merge | TestMergeRoot_NothingToMergeStampsBothRegardlessOfAutoFFMerge/on | 1.42 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_ManualMergeRouteRemovesTheWorktree | 1.42 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_NothingToMergeRemovesTheWorktree | 1.42 | 4 |
| server/queue | TestQueueAgentChat_GoneAgentReadsAsUnknownSession | 1.42 | 4 |
| server/sched/launchtest | TestFinish_GxEntryWentWrongNoneRecorded | 1.42 | 4 |
| server/sessions/prompt | TestFirstPrompt_SlashPromptKeepsPressingEnterWhileItSitsUnsent | 1.42 | 4 |
| server/sessions/prompt/promptflows | TestActionDeliver/SwallowedEnterOnAPlainStepIsNudged | 1.42 | 4 |
| server/sessions/webattach | TestWebAttach_OpenStreamKeepsAttachAlive | 1.42 | 4 |
| server/judges | TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult/cancelled_and_archived | 1.41 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_IdlePollReadsNothing | 1.41 | 1* |
| server/limits/tokenpolltests | TestTokenPoll_WaitsForMigrations | 1.41 | 1* |
| server/ticketops | TestRetroHook_MaintainerWithAGxProjectSubmits | 1.41 | 4 |
| server/merge | TestLateFinish_AgentGoneStillAdopts/merge/headless | 1.41 | 4 |
| server/merge | TestMergeRoot_StampsOnlyCompletedAtWhenTheMergePauses | 1.40 | 4 |
| server/merge/mergeflows | TestEpicMerge_StampsSummedTotalsWhenEveryDoneTicketIsStamped | 1.40 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_LiveSessionKeepsTheWorktreeUntilItStops | 1.40 | 4 |
| server/recovery | TestRecovery_R3CommitlessDoneIsProposedAndOnlyApprovalMarksItDone | 1.40 | 4 |
| cmd/brief | TestBrief_BaseNodeToolsInstallAndRunInTheCheckout | 1.40 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_ABlockedSessionInAFKStillGetsItsAlert | 1.40 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_AFKSendsTheQuestionInsteadOfTheAlert | 1.40 | 4 |
| cmd/brief | TestBrief_BaseSweepWithoutLockFileWaitsADay | 1.39 | 4 |
| server/disk | TestDiskClean_NoCleanInNormalUse | 1.39 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/reclaimed | 1.39 | 4 |
| server/sched/loginflows | TestClaudeLoginRecoveryAgentLoginErrorStartsOneTest | 1.39 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/ActionSlashStep | 1.39 | 4 |
| server/sessions/prompt/promptflows | TestDesignQuestion_ClosingTheSessionAfterwardsSendsNothing | 1.39 | 4 |
| testutil/gxfixture | TestHealth_EveryOtherScenarioStartsCalm | 1.39 | 4 |
| testutil/gxfixture/designflows | TestPromoteScenario_Hooks | 1.39 | 4 |
| server/sched | TestJudgeSchedule_JudgeLimitIsLiveAndIgnoresTheOneOffLimit | 1.39 | 4 |
| server/sched/loginflows | TestClaudeLogin403ReportsNothing | 1.39 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedStartsNoAgentForAnAnsweredRestart/logged_out | 1.39 | 4 |
| server/servertest | TestPty_BlockStopsCountsAStopAndHoldsItUntilReleased | 1.38 | 4 |
| server/ticketops | TestTicketAskCard_QueuePermissionCardHidesTheAskAndPublishesTheChat | 1.38 | 4 |
| cmd/brief | TestBrief_BasePrintsOpenFollowUps | 1.38 | 4 |
| server/merge | TestMergeRoot_EpicAutoMergeOverridesTheProject/epic_on_in_an_off_project | 1.38 | 4 |
| server/merge/mergeflows | TestEpicMerge_KeepsAnotherEpicsIterationWorktree | 1.38 | 4 |
| server/sessions/prompt/answerflows | TestSessionAnswer_CodexQuestionMismatchStopsWithTheRightOutcome/header_on_the_screen_names_another_question | 1.38 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptImages_TextCapCountsOnlyTheText | 1.38 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/zero_commits_without_commitless | 1.37 | 4 |
| server/merge/mergeflows | TestEpicMerge_RecreatesARemovedFeatureWorktree | 1.37 | 4 |
| testutil/gxfixture/limitsflows | TestSpendPageFill_SecondRestartRunsNoFill | 1.37 | 1 |
| server/merge | TestMergeError_OtherGitFailurePausesMergeFailed | 1.36 | 4 |
| server/merge | TestMergeRoot_FastForwardMergesOntoTheTarget | 1.36 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/needs-rebase/checked | 1.36 | 4 |
| server/merge/mergeflows | TestEpicMerge_FastForwardMergesDirectlyWithAutoFFMergeOff | 1.36 | 4 |
| server/merge/mergeflows | TestEpicMerge_FrictionIncludesACancelledTicket | 1.36 | 4 |
| server/merge/mergeflows | TestEpicMerge_RemovesLeftoverIterationWorktrees | 1.36 | 4 |
| server/sched/loginflows | TestClaudeLoginRestoredWaitToStartAMergeConflictAgentEndsOnAGxStop/pty | 1.36 | 4 |
| cmd/brief | TestBrief_FailuresRerunLineKeepsTheBaseRef | 1.36 | 4 |
| cmd/check | TestCheck_BriefCalledByConfiguredCommandNamesFailingTests | 1.36 | 4 |
| server/designs | TestDesignReady_ARescanWithNoStepChangeLeavesTheStateFileUntouched | 1.36 | 4 |
| server/sessions/prompt/answerflows | TestCodexQuestion_FixSessionListsNoCodexCard | 1.35 | 4 |
| testutil/gxfixture/designflows | TestPromoteScenario_Web | 1.35 | 4 |
| server/sched/launchtest | TestLaunch_PastedCommandRelaunchesOnceThenPausesAndRetryEndsIt | 1.35 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptImages_PastesEachImageThenTheText | 1.35 | 4 |
| ui/commit | TestNarrowFiletreeSelectionStaysVisible_E2E | 1.35 | 4 |
| server/sched | TestRunner_MergesTheIterationAndClosesTheRoot | 1.34 | 4 |
| server/sched/launchtest | TestStallNudge_HungPaneOnceIsRelaunchedOnce | 1.34 | 4 |
| testutil/gxfixture/designflows | TestDesignJoinedScenario_CardReadsCreatingTicketsAtThatStep | 1.34 | 4 |
| ralphloop/deps | TestInstallDependencies_HungInstall_CancelKillsItPromptly | 1.34 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/finished_before_pause | 1.34 | 4 |
| server/merge | TestTrunk_TopLevelWorkStartsFromAndMergesOnTrunk | 1.34 | 4 |
| server/sched/launchtest | TestHolderReadopt_StartOverStopsTheLiveHolder | 1.34 | 4 |
| server/ticketwrite | TestFinish_ZeroCommitPauseRecordsRun/pty | 1.34 | 4 |
| testutil/gxfixture/webflows | TestDevBuildScenario_HeldChecksAnswerTheirStartContentsInAnyOrder | 1.34 | 4 |
| server/judges | TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult/paused,_from_the_follow-up | 1.33 | 4 |
| server/ticketops | TestRetroHook_SubmitsWhenTheMergeNeedsARebase | 1.33 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/late_commit_without_finished | 1.33 | 4 |
| server/merge | TestMergeRoot_NothingToMergeLeavesAnEpicWithAPRUnmerged | 1.33 | 4 |
| server/sessions/prompt | TestFirstPrompt_SlashPromptIsTypedOnceAndGetsOneEnter | 1.33 | 4 |
| server/judges | TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult/paused | 1.32 | 4 |
| server/recovery | TestClaudeLoginDropsTheRemedyOfATicketAPersonMovedOn | 1.32 | 4 |
| server/recovery | TestClaudeLoginServerStopRunsNoHeldRemedy | 1.32 | 4 |
| server/webauth | TestWebLoginLimits_WaitGrowsPerRoundAndStopsAtAnHour | 1.32 | 4 |
| scripts | TestSoak_WithoutFailFastRunsEveryRound | 1.32 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/merge-error/checked | 1.32 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot | 1.32 | 4 |
| server/judges | TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult/cancelled | 1.31 | 4 |
| server/merge/mergeflows | TestEpicMerge_UnstampedDoneTicketLeavesTokensAndCostOffButKeepsFriction | 1.31 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_ExitedSessionDoesNotKeepTheWorktree | 1.31 | 4 |
| server/sched/loginflows | TestClaudeLoginRestoredWaitToStartAMergeConflictAgentEndsOnAGxStop/headless | 1.31 | 4 |
| testutil/gxfixture | TestDeadDesign | 1.31 | 4 |
| testutil/gxfixture/designflows | TestDesignTwoLiveScenario_TwoSessionsNewestPlaysRoundOne | 1.31 | 4 |
| server/merge | TestTrunkMissingAtMerging_TicketMergesOnItsRootAndTheRootPauses | 1.31 | 4 |
| server/merge | TestTrunk_ExplicitBaseMovesOnlyTheStart | 1.31 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_RunInASiblingWorktreeDoesNotKeepTheWorktree | 1.31 | 4 |
| server/prflow | TestMarkMerged_TheNextSliceStartsFromTheFetchedTrunk | 1.31 | 4 |
| server/sched | TestRunner_ProjectCapHoldsItsProjectAndAnEditAppliesLive | 1.31 | 4 |
| server/judges | TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult/cancelled_and_archived,_from_the_follow-up | 1.30 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedStartsNoAgentForAnAnsweredRestart/locked | 1.30 | 4 |
| server/sessions/askflows | TestSessionPermission_UnreadableDialogsListNoCard/slash_picker | 1.30 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptSlash/CompactIsNudgedAndRunsOnce | 1.30 | 4 |
| server/sessions/watchflows | TestSessionWatch_GrowthSendsOneEventPerClientPerTick | 1.30 | 4 |
| testutil/gxfixture | TestDeadQuestion | 1.30 | 4 |
| testutil/gxfixture/webflows | TestJudgeBatch_ASharedCauseAloneJoinsTheTicket | 1.30 | 4 |
| server/devbuild | TestTarget_Unknown/slow_child | 1.30 | 4 |
| server/merge | TestDirtyLand_ConflictingRestoreStillPausesAndTouchesNothing | 1.30 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/kind_changed | 1.30 | 4 |
| server/merge | TestTrunkLock_AlreadyMergedEpicDoesNoGitWorkAndNotifiesOnce | 1.30 | 4 |
| server/merge/mergeflows | TestEpicMerge_ForkingAManualTicketClearsTheStoredBlock | 1.30 | 4 |
| server/merge/mergeflows | TestMergeFork_AnEpicWithAPRIsNeverMergedLocally | 1.30 | 4 |
| server/recovery | TestRecoveryPush_HeldPauseWaitsAndRecoveredPauseSendsNone/held_then_expired | 1.30 | 4 |
| server/sched/launchtest | TestReclaim_LaunchingWorkingAgentIsALiveRun/pty | 1.30 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadless403ReportsNothing | 1.30 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/IdleBoxWithoutOurText | 1.30 | 4 |
| server/ticketwrite | TestPause_ZeroCommitLogsGxQuestion | 1.30 | 4 |
| server/merge | TestMergeRoot_AutoFFMergeOffLeavesTheBranchAndDequeuesTheRoot | 1.29 | 4 |
| server/sessions/banners | TestSessionLoginAlert_NotApplicableSendsAtOnce | 1.29 | 4 |
| cmd/brief | TestBrief_SortFailurePrintsOpenFollowUps | 1.29 | 4 |
| server/claudelogin | TestClaudeLoginNotifyRestHeldNoticeSurvivesARestart | 1.29 | 4 |
| server/sched/loginflows | TestClaudeLoginOpenHoldKeepsItsRetriesAcrossAReadopt | 1.29 | 4 |
| testutil/gxfixture/webflows | TestQuestionScenarios_OptionPreviewScreenShapeHoldsNoHook | 1.29 | 4 |
| cmd/brief | TestBrief_SortFailureVerdicts/flake | 1.28 | 4 |
| server/sessions/prompt/promptflows | TestClearDraft_UndecidedReadWithoutResizeRaisesTheNotice | 1.28 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Strip/EmojiZWJInsideACommandStays | 1.28 | 4 |
| server/merge | TestTrunk_EditedBetweenClaimAndMergingMergesOnTheNewTrunk | 1.28 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/CompactSend | 1.28 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/CompactWithArgumentsSend | 1.28 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/ModelDialogOpen | 1.28 | 4 |
| testutil/gxfixture/designflows | TestUsageGatedScenario_ServerSeesTheUsageSample | 1.28 | 4 |
| server/sessions/prompt/answerflows | TestSessionKeys_GuardedKeyKeepsTheCountdown | 1.27 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/FirstPrompt/Plain | 1.27 | 4 |
| testutil/gxfixture/webflows | TestDesignImages_ListsTheMapsAttachedImages | 1.27 | 4 |
| server/health | TestHealthProcs_WindowRunsFromTheReadNotTheLastCall | 1.27 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/self-reported_pause | 1.27 | 4 |
| server/merge/mergeflows | TestFrictionStamp_MergedTicketCarriesItsPause | 1.27 | 4 |
| server/prflow | TestConflict_UnknownBehindAndCleanForkNothing | 1.27 | 4 |
| server/recovery | TestRecovery_R10PausesADirtyWorktreeWithCommitsAndKeepsIt/headless | 1.27 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRunsNoAutomaticRecovery/logged_out | 1.27 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/CompactRunning | 1.27 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptImages_SlashCommandPastesImagesThenTypesItOnce | 1.27 | 4 |
| server/merge | TestMergeRoot_EpicAutoMergeOverridesTheProject/epic_off_in_an_on_project | 1.26 | 4 |
| server/merge/mergeflows | TestEpicMerge_StampsLinesAddedAndRemovedFromTrunkBeforeToAfter | 1.26 | 4 |
| server/sched/loginflows | TestClaudeLoginHeadlessPausingRunReportsAndStillPauses | 1.26 | 4 |
| server/sessions/prompt/promptflows | TestFirstPromptDeliver/SwallowedEnterOnASlashFirstPromptLandsWithOneRetypeFreeEnterAndNoCard | 1.26 | 4 |
| server/diff | TestWorktreeTicketPausedWithoutRunDerivesItsBase | 1.26 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_UntrackedFileKeepsTheWorktreeAndLogsWhy | 1.26 | 4 |
| server/prflow | TestMerged_RebaseWithRewordedHeadlinesStampsNoRange | 1.26 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/ChatPlainSend | 1.26 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/ReadScreens/HelpDialogOpen | 1.26 | 4 |
| testutil/gxfixture/limitsflows | TestStatsPageFixture_DataSurvivesWebRestart | 1.26 | 4 |
| server/merge | TestMergeRoot_PRDeliveryNeverAutoMergesEvenWithAutoFFMerge | 1.25 | 4 |
| server/sessions | TestCreateSession_ExistingDirLeavesTrustDialog | 1.25 | 4 |
| server/sessions/askflows | TestAskFallback_ReleasedDialogListsNoFallbackWhileOpen/plain | 1.25 | 4 |
| server/sessions/prompt/promptflows | TestAutoAdvance_RunEndWithBackgroundTaskSendsContinue | 1.25 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Strip/ZWJAtTheEdgeIsDropped | 1.25 | 4 |
| server/ticketops | TestRetroHook_SubmitsWhenAutoFFMergeIsOff | 1.25 | 4 |
| ui/stashlist | TestWheelOverListScrollsListLeavesDetailUnchangedRegardlessOfFocus | 1.25 | 4 |
| server/merge/mergeflows | TestEpicMerge_StampsRangeFromTrunkTipBeforeToAfter | 1.25 | 4 |
| server/sched/launchtest | TestHolderReadopt_RetryStopsTheSilentHolderAndRelaunches | 1.25 | 4 |
| server/sessions/askflows | TestAskFallback_PreviewCardSendsNoKeyAndFollowsTheCursor | 1.25 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_RunWithoutCwdKeepsTheWorktreeOfItsEpic | 1.25 | 4 |
| server/sched/launchtest | TestReclaim_DeadClaimWithOpenQuestionWaitsForTheAnswer/commit/pty | 1.25 | 4 |
| ralphloop/deps | TestInstallDependencies_HungInstall_TimesOut | 1.24 | 4 |
| server/merge | TestLateFinish_FailedConditionStaysPaused/no_finished_report | 1.24 | 4 |
| server/merge/mergeflows | TestEpicMerge_MergeErrorReturnsAMergeErrorPause | 1.24 | 4 |
| server/prflow | TestMerged_CancelsUnfinishedCIFixAndClearsCIFailing | 1.24 | 4 |
| server/sched/launchtest | TestHolderReadopt_NeverAnswersPausesAtTheCap | 1.24 | 4 |
| server/sched/loginflows | TestClaudeLoginStoppedWaitStartsNoMergeConflictAgent/gx_stop/stays_blocked | 1.24 | 4 |
| server/sessions/askflows | TestAskFallback_PickerAndPermissionPromptListNoCard/picker | 1.24 | 4 |
| server/sessions/banners | TestSessionFailure_LoginRowFollowsTheState/no_logout_declared | 1.24 | 4 |
| cmd/brief | TestBrief_BaseNodeToolsMissingFileAndFailures | 1.24 | 4 |
| server/designs | TestDesignsOpenNew_V1KeepsTheMapAndReportsTheModel | 1.24 | 4 |
| server/sched/launchtest | TestFinish_NoAgentSummaryStillFinishesAndGxWritesItsEntry | 1.24 | 4 |
| server/sessions/askflows | TestAskFallback_ReleasedPreviewQuestionListsNoCard | 1.24 | 4 |
| server/merge | TestHandMerged_PlainGitMergeReleasesAnOnMergedDependent | 1.23 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_FastForwardMergeRemovesTheWorktreeAndKeepsTheBranch | 1.23 | 4 |
| server/sessions/askflows | TestSessionPermission_UnreadableDialogsListNoCard/unreadable_permission | 1.23 | 4 |
| server/ticketops | TestConflictAgent_InheritsTheParentRunsModelAndEffort | 1.23 | 4 |
| server/budget | TestHardLimitGrace_ExpiryStopsAgents | 1.23 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_StoppedRunStillRegisteredDoesNotKeepTheWorktree | 1.23 | 4 |
| server/recovery | TestRecovery_R10PausesADirtyWorktreeWithCommitsAndKeepsIt/pty | 1.23 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Codex/PlainIsOneSubmission | 1.23 | 4 |
| server/sessions/watchflows | TestSessionWatch_StartWithNothingRunningSendsNothing | 1.23 | 4 |
| server/sched/launchtest | TestLaunch_NoteFileStaysOutOfTheWorktreeAndGoesWhenTheTicketCloses | 1.22 | 4 |
| server/sessions/askflows | TestAskFallback_UnreadableLayoutListsNoCard | 1.22 | 4 |
| server/sessions/askflows | TestSessionScreen_LiveReturnsHolderRows | 1.22 | 4 |
| server/sessions/prompt | TestSessionPrompt_SwallowedEnterIsNudged | 1.22 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/Codex/SlashIsOneSubmission | 1.22 | 4 |
| server/sessions/watchflows | TestSessionWatch_StartSendsOneEventAndRepeatedReportNone | 1.22 | 4 |
| testutil/gxfixture/limitsflows | TestSpendPageFill_AppendingToOneTranscriptMovesOnlyItsCheckpoint | 1.22 | 1 |
| testutil/gxfixture/limitsflows | TestSpendPageFill_NewTranscriptIsReadAndOthersAreNot | 1.22 | 1 |
| testutil/gxfixture/webflows | TestJudgeBatch_TheWorkLimitKeepsRelatedFollowUpsApart | 1.22 | 4 |
| cmd/check | TestCheck_FullTestRunWaitsForTheLock | 1.22 | 4 |
| server/merge | TestRootPause_MergeBlockedPushesOnlyWithEpicPausedChecked/trunk-missing/checked | 1.22 | 4 |
| testutil/gxfixture/limitsflows | TestDiskLow_TheFreeAndCleanFilesSteerTheDisk | 1.22 | 4 |
| server/merge | TestTrunkLock_TrunkMovedBeforeTheFFPausesNeedsRebaseNotMergeFailed | 1.21 | 4 |
| server/sessions/askflows | TestAskFallback_PickerAndPermissionPromptListNoCard/permission | 1.21 | 4 |
| server/sessions/askflows | TestAskFallback_ReleasedDialogListsNoFallbackWhileOpen/bar_in_the_question | 1.21 | 4 |
| server/claudelogin | TestClaudeLoginAgentErrorStartsOneTest | 1.21 | 4 |
| server/sessions/prompt/promptflows | TestAutoQueue_SwitchOnOverAReadyMapCountsDownThenQueues | 1.21 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptSlash/HiddenCharacterSwallowsTheFirstEnter | 1.21 | 4 |
| server/claudelogin | TestClaudeLoginKillsAHungTestAtTheLimit | 1.20 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_CancelledTicketKeepsItsTokens | 1.20 | 1* |
| server/merge/mergeflows | TestMergeFinish_RebaseInProgressPausesStuck | 1.20 | 4 |
| server/sessions/banners | TestSessionAFK_AlertReadsStatusWordNameAndReason/rate-limited | 1.20 | 4 |
| cmd/brief | TestBrief_RepeatExecutesEveryRunDespiteTheGoTestCache/callers_count_kept | 1.20 | 4 |
| server/health | TestStorm_ReloadingTheThresholdChangesTheBehaviour | 1.20 | 4 |
| server/sched/judgetest | TestJudgeSkipPace_SecondAttemptSkipsAndMaxJudgesStillHolds | 1.20 | 4 |
| server/sessions/prompt/promptflows | TestDeliverTable/EntryPoints/ActionPlainStep | 1.20 | 4 |
| server/health | TestStorm_TreeOverThresholdIsKilledWholeAndTicketPaused | 1.19 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_DeltaGoesToTheDayOfThePoll | 1.19 | 1* |
| server/sched/loginflows | TestClaudeLoginHoldsClaudeClaimsUntilItWorks/keychain_locked | 1.19 | 4 |
| testutil/gxfixture/webflows | TestJudgeBatch_ASharedFolderAloneJoinsTheTicket | 1.19 | 4 |
| server/health | TestStorm_SessionOverTheHardCeilingDiesAtOnce | 1.19 | 4 |
| server/merge/mergeflows | TestMergeFinish_AgentStoppingWithoutAReportPausesStuck | 1.19 | 4 |
| server/ticketops | TestRetroHook_ContributorCreatesTheOutboxProject | 1.19 | 4 |
| cmd/brief | TestBrief_RepeatExecutesEveryRunDespiteTheGoTestCache/no_count | 1.18 | 4 |
| server/prflow | TestMarkMerged_RebaseOfAPREpicIsStampedByHeadlineWithNoMergeCommit | 1.18 | 4 |
| server/prflow | TestMerged_SquashWithoutTheMarkStampsNoRange | 1.18 | 4 |
| server/ticketops | TestRetroHook_SubmitsWhenTheMergeErrors | 1.18 | 4 |
| server/budget | TestBudgetEvent_BurstCoalescesAndSummaryShowsFinalTotal | 1.17 | 4 |
| server/sessions/banners | TestSessionAFK_DoneSendsBannerTextToChatEvenOnScreen | 1.17 | 4 |
| server/merge/mergeflows | TestMergeTicket_RunsInTheFeatureWorktreeAndKeepsItWhenDone | 1.17 | 4 |
| server/prflow | TestMarkMerged_DirtyTrunkKeepsMergedAtEmptyUntilTheTrunkIsClean | 1.17 | 4 |
| server/prflow | TestWatcher_SkipsMergedEpicsAndEpicsWithoutAPR | 1.17 | 4 |
| server/servertest | TestPty_OnTurnCommitsInTheWorktreeAndTheTicketMerges | 1.17 | 4 |
| server/sessions | TestHarnessCleanup_StopsAHolderStillStarting/session | 1.17 | 4 |
| server/sessions/prompt | TestFirstPromptFailure_GxRaisedSurvivesInputAndAgentRaisedDoesNot | 1.17 | 4 |
| cmd/serverapi | TestServerHealth_JSONMatchesTheRoute | 1.16 | 4 |
| server/merge/mergeflows | TestMergeFinish_SelfReportedAskingPausesAsking | 1.16 | 4 |
| server/prflow | TestMerged_RebaseStampsTheCommitBeforeTheRunAndItsLast | 1.16 | 4 |
| server/rest | TestServer_QueueRunsUnderRest | 1.16 | 4 |
| server/sessions/prompt/promptflows | TestFirstPromptMarker_NeverSeenIsReportedAfterTheTyping | 1.16 | 4 |
| testutil/gxfixture | TestTicketWriters_Failed | 1.16 | 4 |
| cmd/serverapi | TestServerHealth_UsesWaitAndPrintsBothLists | 1.16 | 4 |
| server/merge | TestHandMerged_PlainGitMergeOfASliceReleasesTheNextUnderOnDone | 1.16 | 4 |
| server/prflow | TestMerged_SquashStampsItsParentAndItself | 1.16 | 4 |
| server/sched/judgetest | TestJudgeRetry_RateLimitSpendsNoAttempt | 1.16 | 4 |
| cmd/serverapi | TestServerHealth_TextNamesHostCPUMemoryAndEachDisk | 1.15 | 4 |
| server/recovery | TestRecovery_R10KeepsAnIdleAgentsGateHeld | 1.15 | 4 |
| server/sched | TestProgress_RunningTicketGetsAMessagePerInterval | 1.15 | 4 |
| testutil/gxfixture/webflows | TestJudgeBatch_AWindowIsThePlainEstimateTimesThePrintedMedian | 1.15 | 4 |
| server/sched/judgetest | TestJudgeRetry_BlockedTwicePausesRetryExhausted | 1.15 | 4 |
| server/sessions/banners | TestSessionAFK_AlertReadsStatusWordNameAndReason/blocked | 1.15 | 4 |
| server/sessions/prompt | TestSessionPrompt_CompactWithArgumentsIsNudged | 1.15 | 4 |
| server/merge | TestMergeRoot_StampsCompletedAtWhenAutoMergeIsOff | 1.14 | 4 |
| server/sched/loginflows | TestClaudeLoginBlockedRunsNoAutomaticRecovery/locked | 1.14 | 4 |
| testutil/agentfake/tuiclaude | TestTUIClaude_RegistryDelayKnobKnowsTheSkillOnlyAfterTheDelay | 1.14 | 4 |
| testutil/gxfixture | TestCardPages | 1.14 | 4 |
| server/sessions/banners | TestSessionBanner_DesignExit/clean_exit_of_a_Done_Design | 1.14 | 4 |
| server/ticketops | TestTicketAskCard_QueuePermissionCardBeforeThePauseNeedsNoTyping | 1.14 | 4 |
| testutil/gxfixture/designflows | TestPromoteScenario_Milestone | 1.14 | 4 |
| testutil/gxfixture/webflows | TestDeliverCards/sends/unknown-command | 1.14 | 4 |
| server/designs | TestDesignCleanup_RescanWithoutStepChangeDoesNotCheckAgain | 1.13 | 4 |
| server/sched/judgetest | TestJudgeRetry_AttemptCountSurvivesARestart | 1.13 | 4 |
| server/sessions | TestWebFocus_OlderReportIsIgnored | 1.13 | 4 |
| server/sessions/banners | TestFailureBanner_AuthSendsOneBanner | 1.13 | 4 |
| ui/components | TestCommandRunnerStreamsAndWaits | 1.13 | 4 |
| server/claudelogin | TestClaudeLoginSnapshotAndEvents | 1.12 | 4 |
| server/sessions/askflows | TestAskKeys_ThreeQuestionsAnswerOneCardEachAndSubmitTheReview | 1.12 | 4 |
| server/ticketops | TestRetroHook_SubmitsAfterTheEpicMerges | 1.12 | 4 |
| server/merge/mergeflows | TestMergeFinish_EpicLackingTheClaimTipPausesStuck | 1.12 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_OpenTicketKeepsTheWorktree | 1.12 | 4 |
| server/sessions/prompt | TestFirstPrompt_InsertWithoutMarkerGetsTheCleanPrompt | 1.12 | 4 |
| testutil/gxfixture/webflows | TestEpicDiffScenario_Merged | 1.12 | 4 |
| server/sessions/banners | TestFailureBanner_StalledSendsOneBannerWhileWorking | 1.11 | 4 |
| testutil/gxfixture/designflows | TestPausedScenario_EachPauseHasTheRoundOfItsKind | 1.11 | 4 |
| server/designs | TestWebDesignDrafts_CreateRouteJoinsSourceWorkspace | 1.11 | 4 |
| server/sessions/banners | TestSessionPush_FailureOncePerKind | 1.11 | 4 |
| server/ticketops | TestRetroHook_NothingWhenEvolveIsOff | 1.11 | 4 |
| ralphloop/deps | TestInstall_SameKey_RunsOneAfterTheOther | 1.10 | 4 |
| server/sessions/banners | TestFailureBanner_ClickFocusesTheTUIOrCarriesTheLink | 1.10 | 4 |
| server/sessions/banners | TestSessionAFK_NotificationsDisabledSuppressesChat | 1.10 | 4 |
| server/sessions/banners | TestSessionBanner_DesignExit/clean_exit_of_a_Design_in_progress | 1.10 | 4 |
| server/budget | TestBudgetEvent_QuietPollPublishesNothing | 1.10 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_CodexRolloutOutsideGxIsOtherAndCountedOnce | 1.10 | 1* |
| server/limits/tokenpolltests | TestTokenPoll_StartedOverTicketKeepsItsTokens | 1.10 | 1* |
| server/merge/mergeflows | TestWorktreeRemoval_FinishedMergeTicketDoesNotKeepTheWorktree | 1.10 | 4 |
| server/prflow | TestMerged_MergeCommitStampsItsFirstParentAndItself | 1.10 | 4 |
| server/prflow | TestPRText_ValidResolutionLeavesADoneTicketAndLatestTextReturnsIt | 1.10 | 4 |
| server/sched/launchtest | TestReclaim_LaunchingWorkingAgentIsALiveRun/headless | 1.10 | 4 |
| server/sessions | TestWebFocus_HiddenTabSilencesNothing | 1.10 | 4 |
| server/sessions/banners | TestFailureBanner_AFKChatCarriesTheLink | 1.10 | 4 |
| server/sessions/banners | TestSessionBanner_DesignExit/crash_of_a_Done_Design | 1.10 | 4 |
| server/sessions/banners | TestSessionDesktop_SwitchOffGivesNoBannerNoSoundAndKeepsThePush | 1.10 | 4 |
| server/prflow | TestLiveWire_MergedPRCarriesItsActivityNewestFirst | 1.09 | 4 |
| server/prflow | TestMerged_RestartAfterTheEntryRetriesWithoutASecondEntry | 1.09 | 4 |
| server/sessions/convflows | TestClaudeStartRefusal_LiveSessionIsAllowed/keychain_locked | 1.09 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/#00 | 1.09 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/fail-claude | 1.09 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/no-number | 1.09 | 4 |
| testutil/gxfixture/webflows | TestQuestionScenarios_OptionPreviewCardAndAnswer | 1.09 | 4 |
| server/sched/judgetest | TestJudgeRetry_RestartOfALostJudgeSpendsNoAttempt | 1.09 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldDoesNotRestartASessionGxStopped/headless/login_still_failing | 1.09 | 4 |
| server/sessions/banners | TestSessionWebToast_ADesignRoundNeedsDesignQuestionChecked/design-question_unchecked | 1.09 | 4 |
| server/sessions/prompt/promptflows | TestSessionPromptImages_Refusals | 1.09 | 4 |
| server/prflow | TestMerged_DivergedTrunkStoresTrunkUpdateBlock | 1.08 | 4 |
| server/prflow | TestMerged_SquashMergeFastForwardsTrunkThenStamps | 1.08 | 4 |
| server/sessions/askflows | TestAskKeys_BesidePanelCardsListAndAnswersReachTheDialog/several_questions | 1.08 | 4 |
| server/merge/mergeflows | TestWorktreeRemoval_CompletedUnmergedEpicKeepsItsWorktree | 1.08 | 4 |
| server/sessions/prompt | TestFirstPromptFailure_BlockedTimeDoesNotCountAsStarting | 1.08 | 4 |
| server/prflow | TestStashMerge_RefusesWithLocalAheadWhenLocalMainHasCommitsOriginLacks | 1.07 | 4 |
| server/queue | TestQueueAgentRows_RowLeavesWhenTheRunFinishes | 1.07 | 4 |
| server/sched | TestJudgePaceList_AnEventForEachChangeOfTheAnswer | 1.07 | 4 |
| server/sched/launchtest | TestReclaim_DeadClaimWithOpenQuestionWaitsForTheAnswer/edit/pty | 1.07 | 4 |
| server/sched/launchtest | TestReclaim_DeadClaimWithOpenQuestionWaitsForTheAnswer/no_work/pty | 1.07 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/plus | 1.07 | 4 |
| server/merge | TestTrunkMissingAtMerging_AutoMergeOffIsNotPaused | 1.07 | 4 |
| server/merge/mergeflows | TestMergeFinish_FixerCommitOnTheEpicStillFinishesDone | 1.07 | 4 |
| server/sessions/banners | TestSessionAFK_OffSendsNoChat | 1.07 | 4 |
| server/queue | TestSweep_RacingSubmitsNeverLoseTheQueueItem | 1.06 | 4 |
| server/sched | TestRateLimitHold_ServerReleaseContinuesTheRun | 1.06 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldPausesAndMergesNothingOnAServerStop | 1.06 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldPausesNothingOnAServerStopDuringAResume/headless | 1.06 | 4 |
| server/ticketops | TestRetroHook_MaintainerWithoutAGxProjectSubmitsNothing | 1.06 | 4 |
| testutil/agentfake/codex | TestCodexDesign_PlaysTheScriptedTurnsAsAssistantMessages | 1.06 | 4 |
| testutil/gxfixture | TestTicketWriters_Question | 1.06 | 4 |
| testutil/gxfixture | TestTicketWriters_Writing | 1.06 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/high | 1.06 | 4 |
| cmd/gitops | TestExecute_CleanupScan_ReportsAnEpicsPullRequest | 1.05 | 4 |
| server/merge | TestMergeRecovery_LiveResolverKeepsItsPick | 1.05 | 4 |
| server/sched/loginflows | TestClaudeLoginStoppedWaitStartsNoMergeConflictAgent/gx_stop/works_at_once | 1.05 | 4 |
| server/ticketops | TestRetroHook_NothingWhenTheProjectOptedOut | 1.05 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/fail-both | 1.05 | 4 |
| server/budget | TestBudgetEvent_FirstPollPublishesNothing | 1.05 | 4 |
| server/budget | TestHardLimitGrace_ExpiryDuringPollsSendsNoChatNotice | 1.05 | 4 |
| server/claudelogin | TestClaudeLoginNotifyRestThatEndedWhileTheServerWasDown | 1.05 | 4 |
| server/designs/promotetest | TestPromoteWaitsForARunningStatsWrite | 1.05 | 4 |
| testutil/gxfixture | TestTicketWriters_Waiting | 1.05 | 4 |
| testutil/gxfixture/spec/slicepages | TestSlicePagesListScenario | 1.05 | 3 |
| server/claudelogin | TestClaudeLoginALockSkipsAndDropsTheTest | 1.04 | 4 |
| server/diff | TestWorktreeQueueAgentMatchesItsTicket | 1.04 | 4 |
| server/merge/mergeflows | TestMergeFinish_TrunkMovedPastTheClaimTipStillFinishesDone | 1.04 | 4 |
| server/recovery | TestRecoveryRunner_LiveCheckAgreesAcrossShapes | 1.04 | 4 |
| testutil/agentfake/tuiclaude | TestTUIClaude_RateLimitWorkerRefusesAgainWhileTheRefuseFileExists | 1.04 | 4 |
| codexdoctor | TestImagePasteSession_AttachesThePixelUnderADataDirWithASpace | 1.04 | 4 |
| nativerunner/ptycodex | TestPtyCodex_DroppedArgPromptWaitsTheTurnStartTimeoutWithoutAResend | 1.04 | 4 |
| server/epics | TestMapDone_MergingAnotherEpicLeavesTheMapAlone | 1.04 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldLetsAPersonRetry | 1.04 | 4 |
| server/sched/loginflows | TestClaudeLoginRestoredHoldOfAGoneAgentEndsOnAStop/headless/working | 1.04 | 4 |
| server/servertest | TestPty_RestartBuildsFreshRunnersAndReclaimsTheLiveRun | 1.04 | 4 |
| testutil/gxfixture/limitsflows | TestMigrateBroken_BrokenKeepsASavedFailureAndDemoRuns | 1.04 | 4 |
| scripts | TestTestSh_BurstStartsAfterEveryOtherStepEnded | 1.03 | 4 |
| server/prflow | TestMarkMerged_OpenPRStopsWatchingCancelsFixesAndStampsAfterTheFastForward | 1.03 | 4 |
| server/sched/judgetest | TestJudgeRetry_BudgetStopReopensWithoutAnAttempt | 1.03 | 4 |
| testutil/gxfixture/limitsflows | TestRestartFake_GxFileNamesTheBuildTheRestartRuns | 1.03 | 4 |
| codexdoctor | TestCommitSession_CommitsFromLinkedWorktreeAndCleansUp | 1.03 | 4 |
| server/limits | TestRunCodexReading/a_hung_run_is_stopped_with_its_group | 1.03 | 4 |
| server/sessions/banners | TestFailureBanner_CarriesTheDesignLinkOnlyWithTheWebListener | 1.03 | 4 |
| testutil/gxfixture/limitsflows | TestLimitsTimed_ShapesSeedTheSummary/hang | 1.03 | 4 |
| testutil/gxfixture/webflows | TestEpicDiffScenario_Running | 1.03 | 4 |
| testutil/gxfixture/webflows | TestOneSliceFixturesHoldTheirList/retro-links | 1.03 | 4 |
| server/limits | TestRunClaudeReading/a_hung_run_is_stopped_with_its_group | 1.02 | 4 |
| server/recovery | TestRecovery_SecondCompactionTimeoutLeavesThePauseToAPerson | 1.02 | 4 |
| server/sessions/watchflows | TestSessionChatChanged_StartingSubagentWatchEndsWhenItsCallEndsWithNoFile | 1.02 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_StoppedTicketKeepsItsTokens | 1.02 | 1* |
| testutil/gxfixture/webflows | TestJudgeRun_ResearchAndSplitDirectivesSaveTheirTickets | 1.02 | 4 |
| scripts | TestTestSh_FailingE2EFailsRun | 1.01 | 4 |
| server/health | TestStorm_DesktopSwitchHidesTheBannerNotTheKill/switch_off | 1.01 | 4 |
| server/sched/loginflows | TestClaudeLoginHoldDoesNotRestartASessionGxStopped/headless/login_works_at_once | 1.01 | 4 |
| ralphloop/notify | TestNotificationState_LockTimeout_FailsOpen | 1.01 | 4 |
| server/ticketops | TestRetroHook_NothingWhenTheEpicWasAlreadyEvolved | 1.01 | 4 |
| ralphloop/notify | TestNotificationState_MarkOnce_LockedReturnsErrorAndRecordsNothing | 1.00 | 4 |
| server/health | TestStorm_DesktopSwitchHidesTheBannerNotTheKill/switch_on_with_an_empty_list | 1.00 | 4 |
| testutil/ghfake | TestSimulateMergeCommit_IsATwoParentMergeAndMarksThePRMerged | 1.00 | 4 |
| ralphloop/deps | TestInstallDependencies_Setup_ReportsInstallAndSetupDurations | 1.00 | 4 |
| ralphloop/notify | TestSendWithRetry_429WithRetryAfterUnderCap_HonorsRetryAfterAsDelay | 1.00 | 4 |
| server/limits/tokenpolltests | TestTokenPoll_FirstSeenAddsNothingThenDelta | 1.00 | 1* |
| server/merge/mergeflows | TestCIFixTicket_UnfixableFinishRunsInTheFeatureWorktreeWithoutACommit | 1.00 | 4 |
| server/sched/judgetest | TestJudgeRetry_SecondFailurePausesRetryExhausted/turn_with_no_result | 1.00 | 4 |
| server/sched/loginflows | TestClaudeLoginHeldRelaunchStoppedByGxStartsNoAgent/hung_pane/stays_blocked | 1.00 | 4 |
| server/sched/loginflows | TestClaudeLoginOneOffLoginErrorStartsOneTest | 1.00 | 4 |
| server/sessions/convflows | TestClaudeStartRefusal_LiveSessionIsAllowed/logged_out | 1.00 | 4 |
| server/sessions/prompt | TestRunAction_SwallowedEnterOnSlashStepGetsOneEnter | 1.00 | 4 |
| server/sessions/prompt | TestSessionRename_RateLimitedAndExitedChangeTheNameAndTypeNothing/exited | 1.00 | 4 |
| server/ticketops | TestTicketAskCard_QueueAgentListsOnlyTheCardAndAnswersItThroughTheTicketAnswer | 1.00 | 4 |
| server/ticketops | TestUnreadableBlock_QueueAgentPromptWithNoCardIsFiled | 1.00 | 4 |
| testutil/gxfixture | TestScenarios_StartAnswerAndStop/check-lock | 1.00 | 4 |
| testutil/gxfixture | TestShutdownStopsHolderAndChild | 1.00 | 4 |

## Per-package sums

Sum of the medians of the tests of 1 s or more in each package (list above). Packages with no test of 1 s or more are not listed. Three columns: the primary table (low-load medians, loaded-only tests added), the same with the 4 low-load runs only, and medians over all 9 passing runs. Packages sorted by the primary sum.

| Package | Tests >= 1 s | Sum s (primary) | Sum s (low-load runs only) | Sum s (all 9 runs) |
| --- | ---: | ---: | ---: | ---: |
| testutil/gxfixture/webflows | 65 | 307.2 | 307.2 | 333.6 |
| testutil/gxfixture/designflows | 59 | 276.3 | 276.3 | 306.1 |
| testutil/gxfixture/limitsflows | 71 | 206.9 | 98.8 | 234.6 |
| server/sessions/prompt/promptflows | 96 | 199.9 | 199.9 | 211.0 |
| server/sched/loginflows | 98 | 199.3 | 199.3 | 232.4 |
| server/merge | 94 | 157.1 | 157.1 | 170.0 |
| testutil/gxfixture | 44 | 130.3 | 130.3 | 154.3 |
| testutil/gxfixture/loginflows | 17 | 116.7 | 116.7 | 137.7 |
| server/merge/mergeflows | 57 | 95.3 | 95.3 | 105.1 |
| server/sched/launchtest | 30 | 88.3 | 86.2 | 99.4 |
| server/sessions/askflows | 44 | 85.5 | 85.5 | 92.1 |
| server/sessions/prompt | 24 | 60.2 | 60.2 | 64.9 |
| testutil/gxfixture/envflows | 8 | 53.2 | 0.0 | 53.2 |
| ralphloop/notify | 23 | 47.1 | 47.1 | 47.1 |
| cmd/brief | 23 | 46.6 | 46.6 | 45.7 |
| server/claudelogin | 24 | 43.2 | 43.2 | 44.4 |
| cmd/check | 16 | 42.7 | 42.7 | 41.4 |
| server/prflow | 29 | 41.4 | 41.4 | 51.1 |
| server/sched | 18 | 41.3 | 41.3 | 49.8 |
| server/recovery | 24 | 38.0 | 38.0 | 45.3 |
| server/sessions/banners | 23 | 35.5 | 35.5 | 43.0 |
| server/devbuild | 13 | 24.6 | 24.6 | 24.7 |
| server/limits/spendlimit | 9 | 23.2 | 23.2 | 23.3 |
| server/ticketops | 18 | 23.2 | 23.2 | 30.1 |
| testutil/agentfake/tuiclaude | 6 | 22.6 | 22.6 | 23.0 |
| scripts | 7 | 18.2 | 18.2 | 19.8 |
| server/sched/judgetest | 11 | 17.5 | 17.5 | 22.6 |
| server/designs | 9 | 16.6 | 16.6 | 15.6 |
| server/sessions | 9 | 14.5 | 14.5 | 16.8 |
| testutil/gxfixture/tuiflows | 2 | 12.8 | 12.8 | 13.2 |
| server/budget | 8 | 11.6 | 11.6 | 11.8 |
| server/health | 8 | 11.3 | 11.3 | 12.3 |
| server/limits/tokenpolltests | 9 | 10.9 | 0.0 | 10.9 |
| server/sessions/prompt/answerflows | 6 | 10.9 | 10.9 | 12.3 |
| server/sessions/watchflows | 5 | 10.8 | 10.8 | 12.0 |
| server/queue | 6 | 10.4 | 10.4 | 12.2 |
| codexdoctor | 5 | 9.4 | 9.4 | 9.4 |
| ralphloop/deps | 5 | 8.7 | 8.7 | 7.7 |
| server/servertest | 6 | 8.2 | 8.2 | 13.8 |
| server/judges | 5 | 6.7 | 6.7 | 6.9 |
| testutil/spendspeed | 1 | 6.6 | 6.6 | 14.7 |
| nativerunner/ptycodex | 4 | 6.4 | 6.4 | 6.5 |
| cmd/serverapi | 4 | 5.9 | 5.9 | 6.2 |
| server/epics | 4 | 5.7 | 5.7 | 5.5 |
| server/stats | 1 | 5.6 | 5.6 | 5.7 |
| server/archive | 1 | 5.5 | 5.5 | 5.5 |
| testutil/agentfake/codex | 2 | 5.4 | 5.4 | 6.0 |
| server/limits | 3 | 5.2 | 5.2 | 5.2 |
| server/harness | 2 | 5.1 | 5.1 | 5.4 |
| testutil/ghfake | 3 | 5.0 | 5.0 | 5.1 |
| server/ticketwrite | 3 | 4.8 | 4.8 | 6.4 |
| server/lifecycle | 3 | 4.6 | 4.6 | 4.7 |
| server/sessions/webattach | 3 | 4.6 | 4.6 | 8.0 |
| server/sessions/convflows | 3 | 4.5 | 4.5 | 8.4 |
| server/sessions/modelflows | 2 | 3.3 | 3.3 | 4.6 |
| cmd/ticketsdraft | 1 | 3.3 | 3.3 | 3.3 |
| server/projects | 2 | 3.2 | 3.2 | 3.3 |
| ui/components | 2 | 3.2 | 3.2 | 3.2 |
| server/disk | 2 | 3.0 | 3.0 | 4.1 |
| cmd/agent | 1 | 2.7 | 2.7 | 2.9 |
| deliverguard | 1 | 2.3 | 2.3 | 2.2 |
| server/diff | 2 | 2.3 | 2.3 | 3.7 |
| git/rangediff | 1 | 2.2 | 2.2 | 2.2 |
| server | 1 | 2.1 | 2.1 | 2.1 |
| nativerunner/vanishtest | 1 | 2.0 | 2.0 | 2.0 |
| server/settings | 1 | 1.7 | 1.7 | 1.7 |
| testutil/agentfake | 1 | 1.7 | 1.7 | 2.1 |
| git | 1 | 1.7 | 1.7 | 1.8 |
| server/settingsapi | 1 | 1.6 | 1.6 | 1.6 |
| ui/status | 1 | 1.6 | 1.6 | 1.6 |
| check | 1 | 1.4 | 0.0 | 1.4 |
| ui/commit | 1 | 1.4 | 1.4 | 2.2 |
| server/webauth | 1 | 1.3 | 1.3 | 1.4 |
| ui/stashlist | 1 | 1.3 | 1.3 | 1.6 |
| server/rest | 1 | 1.2 | 1.2 | 1.3 |
| cmd/gitops | 1 | 1.1 | 1.1 | 1.1 |
| server/designs/promotetest | 1 | 1.1 | 1.1 | 1.1 |
| testutil/gxfixture/spec/slicepages | 1 | 1.1 | 1.1 | 1.3 |

## Packages at 100 s or more

In order of summed seconds (primary table).

| # | Package | Sum s | Tests >= 1 s | Low-load-only sum s | All-9-runs sum s |
| ---: | --- | ---: | ---: | ---: | ---: |
| 1 | testutil/gxfixture/webflows | 307.2 | 65 | 307.2 | 333.6 |
| 2 | testutil/gxfixture/designflows | 276.3 | 59 | 276.3 | 306.1 |
| 3 | testutil/gxfixture/limitsflows | 206.9 | 71 | 98.8 | 234.6 |
| 4 | server/sessions/prompt/promptflows | 199.9 | 96 | 199.9 | 211.0 |
| 5 | server/sched/loginflows | 199.3 | 98 | 199.3 | 232.4 |
| 6 | server/merge | 157.1 | 94 | 157.1 | 170.0 |
| 7 | testutil/gxfixture | 130.3 | 44 | 130.3 | 154.3 |
| 8 | testutil/gxfixture/loginflows | 116.7 | 17 | 116.7 | 137.7 |

Eight packages together hold 1,593.7 s of the 2,706.8 s (59 %). `limitsflows` is the only one that moves across the line between the three run sets; `server/merge/mergeflows` joins at 105.1 s only in the all-9 set.

## Other packages grouped by parent directory

Packages under 100 s, grouped by the parent directory of the package path (`.` = the repo root; a package directly in the repo root such as `scripts` has parent `.`, and so does the `server` package itself). Group sums use the primary table. Parent `server/sessions/prompt` holds only `answerflows` (the package `server/sessions/prompt` itself is in the `server/sessions` group, which also holds `askflows`, `banners` and others).

| Parent directory | Packages | Tests >= 1 s | Group sum s | Packages (sum s) |
| --- | ---: | ---: | ---: | --- |
| server | 27 | 204 | 341.9 | claudelogin 43.2, prflow 41.4, sched 41.3, recovery 38.0, devbuild 24.6, ticketops 23.2, designs 16.6, sessions 14.5, budget 11.6, health 11.3, queue 10.4, servertest 8.2, judges 6.7, epics 5.7, stats 5.6, archive 5.5, limits 5.2, harness 5.1, ticketwrite 4.8, lifecycle 4.6, projects 3.2, disk 3.0, diff 2.3, settings 1.7, settingsapi 1.6, webauth 1.3, rest 1.2 |
| server/sessions | 7 | 104 | 204.5 | askflows 85.5, prompt 60.2, banners 35.5, watchflows 10.8, webattach 4.6, convflows 4.5, modelflows 3.3 |
| server/sched | 2 | 41 | 105.8 | launchtest 88.3, judgetest 17.5 |
| cmd | 6 | 46 | 102.3 | brief 46.6, check 42.7, serverapi 5.9, ticketsdraft 3.3, agent 2.7, gitops 1.1 |
| server/merge | 1 | 57 | 95.3 | mergeflows 95.3 |
| testutil/gxfixture | 2 | 10 | 66.0 | envflows 53.2, tuiflows 12.8 |
| ralphloop | 2 | 28 | 55.9 | notify 47.1, deps 8.7 |
| . (repo root) | 6 | 16 | 35.1 | scripts 18.2, codexdoctor 9.4, deliverguard 2.3, server 2.1, git 1.7, check 1.4 |
| server/limits | 2 | 18 | 34.1 | spendlimit 23.2, tokenpolltests 10.9 |
| testutil/agentfake | 2 | 8 | 28.0 | tuiclaude 22.6, codex 5.4 |
| testutil | 3 | 5 | 13.3 | spendspeed 6.6, ghfake 5.0, agentfake 1.7 |
| server/sessions/prompt | 1 | 6 | 10.9 | answerflows 10.9 |
| nativerunner | 2 | 5 | 8.4 | ptycodex 6.4, vanishtest 2.0 |
| ui | 4 | 5 | 7.4 | components 3.2, status 1.6, commit 1.4, stashlist 1.3 |
| git | 1 | 1 | 2.2 | rangediff 2.2 |
| server/designs | 1 | 1 | 1.1 | promotetest 1.1 |
| testutil/gxfixture/spec | 1 | 1 | 1.1 | slicepages 1.1 |

Notes on the groups:

- Grouping by parent is mechanical. A reader who thinks of `server/merge` plus `server/merge/mergeflows` as one family gets 252.4 s (primary); `server/sched` plus `launchtest` and `judgetest` is 147.1 s with the `loginflows` package left out (it is a separate package, listed above at 199.3 s).
- In the `.` group, `server` is the package `github.com/elentok/gx/server` (one test, 2.1 s), `check` is `github.com/elentok/gx/check` (1.4 s, loaded-only).

## Method and caveats

**Data layout (sources).** The index is `~/.local/share/gx/brief/index/<YYYY-MM-DD>.jsonl`; this machine holds 2026-12-07 to 2026-12-15 (`ls` of the directory, 2026-12-15). Each `gx brief go-test` run appends one line. Fields (`time`, `tool`, `args`, `exit`, `check_run`, `check_kind`, `load_start`, `load_end`, `test_durations`) are as described in `docs/research/faster-go-tests-01-timing-data.md` lines 43-56 (branch `research/faster-go-tests-timing-data`), citing `brief/brief.go:236-265` and `brief/gotest.go:227-246`. `test_durations` keys are `<package import path>.<Test[/sub]>`, values are milliseconds. Parents of subtests are deleted from the map (baseline note lines 49-50, `brief/gotest.go:244-246`), so the map holds leaf tests.

**Which runs.**

- Full-run entries: more than 5,000 test durations, `tool` `go-test`, `check_kind` not `test-rerun`, args without `race` or `burst`. The `server` step has args exactly `-timeout=10m -count=1 ./server/...`; every other full entry is the `go` step (baseline note lines 31-35).
- Passing rule: a run counts only when **both** its `go` and its `server` entry have `exit` 0. Failed runs are not used at all, even though a failure is often one flaky test: the failing test's time and the machine state of a failed run are less trustworthy, and enough passing runs exist. 9 passing pairs exist from Dec 8 to Dec 14 (Dec 15 has no passing pair: every Dec 15 full entry has exit 1 except the `server` entry of `20261215T093434`, whose `go` partner failed).
- Index lines without `check_run` (`null`): all 4 low-load runs are of this kind. They are `gx brief` runs started outside `gx check` (branch `main` or `HEAD`). Pairing for those uses the minute of `time` (`time[0:16]`) because the `go` and `server` entries of one run end within the same minute (checked in the step 1 output: the `go` and `server` lines of each of the 4 runs have the same `time` second, the same `load_start` and the same `branch`). For the 5 loaded runs, which have `check_run`, the minute pairing gives the same pairs as `check_run`.
- Low load: `hw.ncpu` = 12, so 1.5 per core = 18.0. A run is at low load when `load_start` and `load_end` of both its `go` and `server` entries are at most 18.0. 4 of the 9 passing runs are at low load. The 5 others failed the test by a small margin (12-12 21:56 and 12-13 09:33, end load 19.76 and 20.26) or a large one (12-13 17:56 and 12-14 15:09 and 16:01, end load 33 to 51). Load figures are the 1-minute load average sampled at the start and end of the step, not a mean over the step.
- The 4 low-load runs are from Dec 8 to Dec 13. Their test sets are 17,527 to 17,934 leaf tests, smaller than the latest run (18,112). Tests added after Dec 13 13:45 are therefore missing from all 4.

**Median rule.**

- For each leaf test, median of its elapsed ms over the **low-load** passing runs in which it appears (runs column: 1 to 4). A test missing from some runs (added later, or renamed) uses the runs where it appears; the Runs column shows how many. Tests with Runs 1 or 2 are less certain.
- For a test seen in none of the 4 low-load runs (248 leaf tests, 47 of them at 1 s or more), the median is over the loaded passing runs where it appears (Runs with `*`). These values come from machines at load 20 to 50, so they are probably high (the `TestSpendGateway_*` shape tests show 3.1 to 4.6 s each in one run at load 44 to 49; their cost at low load is unmeasured). This is why `limitsflows` is flagged soft above, and why `envflows` (53.2 s, all from loaded runs) and `tokenpolltests` (10.9 s) are not in the "low-load only" column.
- The median does not remove load noise as such. It limits the effect of a single slow run when 3 or 4 runs exist; with 1 or 2 runs it does nothing. Median over 4 values is the mean of the two middle values.
- Alternatives given for comparison: median over only the 4 low-load runs (tests unseen there are absent), and median over all 9 passing runs (load noise included). The all-9 sums are 5 to 20 % higher, which is the load effect.
- Dropped tests: the 30 top-level tests removed by commit `1a3c2f0af` (`git show 1a3c2f0af`: 30 `-func Test...` lines in `testutil/gxfixture/designflows` and `testutil/gxfixture/limitsflows`, none re-added). The match is by package suffix (`/designflows` or `/limitsflows`) and test name before the first `/`. In the index the 30 names are 30 leaf keys (none of the 30 has subtests); each is present in 1 to 9 of the 9 runs depending on when it was added (checked); all 30 were removed before computing medians. The commit also modified surviving tests in `united_test.go`, `spendgateway_test.go` and `spendpagehistory_test.go`; those keep their names and still appear.
- Tests deleted or renamed after Dec 8 other than these 30 would still appear with their old times. One check was made against the latest run (Dec 14 16:01): all but one test of 1 s or more is present there (`check TestAffectedBinaryTestsRunOnAnyGoFileChange`, loaded-only). Nothing was checked against the HEAD source tree.

**Leaf versus top-level.** The index holds leaf tests. The baseline note (`docs/research/test-suite-baseline-2026-12-14.md`, per the 01 findings) and the 01 findings' example for run `20261214T140126` use top-level tests from the raw logs (435 tests of 1 s or more, 8,290 top-level tests in the `go` step). Here a test with subtests is represented by its subtests, whose times add up to about the parent's time minus the parent's own set-up. So the count (1,100 tests of 1 s or more) is higher than the top-level count, and a table-driven test with 20 subtests of 1 s appears as 20 rows. A parent's own time that exceeds its subtests (set-up before the first subtest) is not in the index. Package sums from this table will therefore not match top-level sums exactly. The sum of all tests of 1 s or more here (2,706.8 s) leaves out every test under 1 s, which in the baseline run were most of the 12,965 tests, so it is not the suite's total test time.

**Other caveats.**

- Test time here is wall time per test while tests of one package run in parallel (`t.Parallel`) and several packages run at once. A test's elapsed time is not its CPU cost, and a package's sum of test times is not its wall time. The sums rank where the test seconds sit, they do not predict how much wall time a cut gains.
- The `// Large:` check and the cleanup split can read the table as it stands. For borderline cases (`limitsflows`, `mergeflows`, `launchtest`, `askflows`) re-measure after the next full run at low load.
- Failed-run data from Dec 12 to 15 was not used; `go` entries on Dec 14 evening and Dec 15 ran at load 54 to 120 and are not usable for ranking.
- Rounding: medians are rounded to 0.01 s in the per-test table and to 0.1 s in the sums; sums add the unrounded medians.
- No gx fault was found: the index and the check records agreed (same-minute entries share `load_start` and branch; `check_run` and branch agree with the Dec 14 table of the 01 findings).

## Probe commands

Setup variables first. Everything is read-only against `~/.local/share/gx`; scratch files go in `$S`. Nothing in the repo is changed.

```sh
S=<scratchpad dir>/r19            # any writable temp dir
mkdir -p $S/work
B=$HOME/.local/share/gx/brief/index
REPO=<path of a checkout of branch faster-go-tests-design>   # for git show only
sysctl -n hw.ncpu                 # 12 on the machine used; low load = 1.5 x 12 = 18.0
```

Step 1: list the full-run entries with exit, load, step class and pairing keys (used to choose the runs; the table above was built from this output).

```sh
cd $B && jq -c 'select(.tool=="go-test" and (.test_durations|length)>5000) | [.time, .exit, .check_run, .check_kind, (.duration_ms/1000|floor), (.test_durations|length), (.args|length), (.args|join(" ")|if test("^-timeout=10m -count=1 \\./server/\\.\\.\\.$") then "server" elif test("race") then "race" else "go" end), .load_start, .load_end, .branch]' *.jsonl
```

Choose pairs where both the `go` and the `server` line have exit 0 and the same `time[0:16]` minute. Low load = all four load values at most 18.0. The minutes used: low-load `2026-12-08T12:14`, `2026-12-08T19:41`, `2026-12-10T17:57`, `2026-12-13T13:45`; loaded `2026-12-12T21:56`, `2026-12-13T09:33`, `2026-12-13T17:56`, `2026-12-14T15:09`, `2026-12-14T16:01`.

Step 2: the 30 tests cut by `1a3c2f0af`.

```sh
git -C $REPO show 1a3c2f0af | rg -o '^-func (Test\w+)' -r '$1' > $S/work/cut_names.txt
wc -l $S/work/cut_names.txt        # 30
```

Step 3: `$S/extract.sh` (write this text to a file in `$S`, then `bash $S/extract.sh`). It writes one TSV line per leaf test per step per run: run minute, step, key, ms.

```sh
set -eu
S=<scratchpad dir>/r19
B=$HOME/.local/share/gx/brief/index
jq -r '
  select(.tool=="go-test" and .exit==0 and (.test_durations|length)>5000 and .check_kind!="test-rerun")
  | (.args|join(" ")) as $a
  | select(($a|test("race|burst")|not))
  | (if $a=="-timeout=10m -count=1 ./server/..." then "server" else "go" end) as $step
  | .time[0:16] as $t
  | select($t|IN("2026-12-08T12:14","2026-12-08T19:41","2026-12-10T17:57","2026-12-12T21:56","2026-12-13T09:33","2026-12-13T13:45","2026-12-13T17:56","2026-12-14T15:09","2026-12-14T16:01"))
  | .test_durations | to_entries[] | [$t, $step, .key, .value] | @tsv
' $B/2026-12-08.jsonl $B/2026-12-10.jsonl $B/2026-12-12.jsonl $B/2026-12-13.jsonl $B/2026-12-14.jsonl > $S/work/durations.tsv
wc -l $S/work/durations.tsv        # 161111 lines on 2026-12-15
```

Step 4: `$S/analyse.py` (write this text to a file in `$S`; run `python3 -I $S/analyse.py $S/work`). It prints the headline numbers as JSON and writes `per_test.md`, `per_pkg.md` and `groups.md` into `$S/work`; those files are the tables above (the per-test table appends `*` to Runs for loaded-only tests).

```python
import collections, json, re, statistics, sys

S = sys.argv[1]  # work dir
LOW = {"2026-12-08T12:14", "2026-12-08T19:41", "2026-12-10T17:57", "2026-12-13T13:45"}
PREFIX = "github.com/elentok/gx"
cut = [l.strip() for l in open(S + "/cut_names.txt") if l.strip()]
KEY = re.compile(r"^(?P<pkg>.*?)\.(?P<test>(Test|Fuzz|Example)\w*(/.*)?)$")

def is_cut(pkg, test):
    if not (pkg.endswith("/designflows") or pkg.endswith("/limitsflows")):
        return False
    top = test.split("/")[0]
    return top in cut

runs = collections.defaultdict(dict)   # (run) -> {(pkg,test): ms}; go and server merged
dropped = set()
bad = 0
for line in open(S + "/durations.tsv"):
    run, step, key, ms = line.rstrip("\n").split("\t")
    m = KEY.match(key)
    if not m:
        bad += 1
        continue
    pkg, test = m["pkg"], m["test"]
    if is_cut(pkg, test):
        dropped.add((pkg, test))
        continue
    runs[run][(pkg, test)] = int(ms)

def med(vals):
    return statistics.median(vals) / 1000.0

def collect(run_set):
    per = collections.defaultdict(list)
    for r in run_set:
        for k, v in runs[r].items():
            per[k].append(v)
    return per

low = collect([r for r in runs if r in LOW])
allr = collect(list(runs))
table = {}
for k, v in allr.items():
    if k in low:
        table[k] = (med(low[k]), len(low[k]), "low")
    else:
        table[k] = (med(v), len(v), "loaded-only")
table_all = {k: (med(v), len(v)) for k, v in allr.items()}
table_low = {k: (med(v), len(v)) for k, v in low.items()}

def short(p):
    return "." if p == PREFIX else p[len(PREFIX) + 1:]

def sums(tbl):
    s = collections.defaultdict(lambda: [0.0, 0])
    for (p, t), val in tbl.items():
        if val[0] >= 1.0:
            s[short(p)][0] += val[0]
            s[short(p)][1] += 1
    return s

out = {"bad_keys": bad, "dropped_cut_leaf_keys": len(dropped),
       "runs": {r: len(runs[r]) for r in sorted(runs)},
       "n_tests_primary": len(table), "n_tests_low_only": len(table_low),
       "n_loaded_only": sum(1 for v in table.values() if v[2] == "loaded-only")}
for name, tbl in (("primary", table), ("low_only", table_low), ("all9", table_all)):
    big = [(k, v) for k, v in tbl.items() if v[0] >= 1.0]
    out[name] = {"n_ge1": len(big), "sum_ge1": round(sum(v[0] for _, v in big), 1),
                 "pkg_ge100": sorted(((p, round(s[0], 1), s[1]) for p, s in sums(tbl).items() if s[0] >= 100), key=lambda x: -x[1])}
json.dump(out, sys.stdout, indent=1)
print()

# markdown tables for the primary table
with open(S + "/per_test.md", "w") as f:
    f.write("| Package | Test | Median s | Runs |\n| --- | --- | ---: | ---: |\n")
    big = sorted(((k, v) for k, v in table.items() if v[0] >= 1.0), key=lambda kv: (-kv[1][0], kv[0]))
    for (p, t), (m, n, src) in big:
        mark = "*" if src == "loaded-only" else ""
        f.write(f"| {short(p)} | {t} | {m:.2f} | {n}{mark} |\n")
ps = sums(table)
sa = sums(table_all)
sl = sums(table_low)
with open(S + "/per_pkg.md", "w") as f:
    f.write("| Package | Tests >= 1 s | Sum s (primary) | Sum s (low-load runs only) | Sum s (all 9 runs) |\n| --- | ---: | ---: | ---: | ---: |\n")
    for p, (s, n) in sorted(ps.items(), key=lambda kv: -kv[1][0]):
        f.write(f"| {p} | {n} | {s:.1f} | {sl[p][0]:.1f} | {sa[p][0]:.1f} |\n")
# groups by parent directory for packages under 100 s
groups = collections.defaultdict(lambda: [0.0, 0, []])
for p, (s, n) in ps.items():
    if s >= 100:
        continue
    parent = p.rsplit("/", 1)[0] if "/" in p else "."
    g = groups[parent]
    g[0] += s
    g[1] += n
    g[2].append((p, s))
with open(S + "/groups.md", "w") as f:
    f.write("| Parent directory | Packages | Tests >= 1 s | Group sum s | Packages (sum s) |\n| --- | ---: | ---: | ---: | --- |\n")
    for parent, (s, n, pk) in sorted(groups.items(), key=lambda kv: -kv[1][0]):
        lst = ", ".join(f"{p.rsplit('/', 1)[-1]} {x:.1f}" for p, x in sorted(pk, key=lambda z: -z[1]))
        f.write(f"| {parent} | {len(pk)} | {n} | {s:.1f} | {lst} |\n")
```

Expected headline output on 2026-12-15 data: `dropped_cut_leaf_keys` 30; `primary` `n_ge1` 1100, `sum_ge1` 2706.8; `low_only` 1053 / 2531.2; `all9` 1177 / 3009.1.

Step 5: check that only one test of 1 s or more in the table is missing from the newest run (stale-test check; run after step 4).

```sh
python3 -I -c "
import collections
runs=collections.defaultdict(set)
for l in open('$S/work/durations.tsv'):
    r,s,k,ms=l.rstrip('\n').split('\t'); runs[r].add(k)
last=runs['2026-12-14T16:01']
rows=[l.split('|') for l in open('$S/work/per_test.md').read().splitlines()[2:]]
miss=[]
for c in rows:
    p=c[1].strip(); t=c[2].strip()
    full=('github.com/elentok/gx' if p=='.' else 'github.com/elentok/gx/'+p)+'.'+t
    if full not in last: miss.append((p,t,c[3].strip(),c[4].strip()))
print(len(miss)); print(miss)
"
```
