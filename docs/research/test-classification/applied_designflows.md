# Applied: testutil/gxfixture/designflows

All 13 accepted rows were present with the same intent, and all named covers still exist. Changes are uncommitted.

## Deleted (11, ACCEPT, 123.74 s in the table)

| Test | Seconds |
|---|---|
| TestCommandsScenario_FailedProbesAreDegraded | 29.79 |
| TestCommandsScenario_ListsSessionsAndFeatureSkill | 23.7 |
| TestCodexQueueScenario_TwoRunningThreeWaitingWithTheirNotes | 12.96 |
| TestToolsScenario_ChatListsTheCallsInFlight | 10.97 |
| TestVimLaunchScenario_TheServerLogShowsTheVimCheckAndTheTicketStillFinishes | 10.25 |
| TestDesignStatsScenario_StatsReturnTheSeededTotals | 8.82 |
| TestKeepCleanupScenario_ACommitlessAskKeepsItsWorktree | 8.37 |
| TestCodexRateLimitedScenario_ServerSeesTheCodexSampleAndGatesOnlyCodex | 7.53 |
| TestQueueAgentsScenario_ListsAQueueAgentAndADesignAgent | 3.86 |
| TestDesignBranchReadyScenario | 5.85 |
| TestGrillingStatsScenario_StatsReturnTheSeededTotals | 1.64 |

## Merges (2, ACCEPT-MERGE, 14.02 s)

- TestUnitedScenario_HasADraftImplEpic: the `publishing-epic-impl` draft check moved into TestUnitedScenarioHasACardPerSectionAndReason, then deleted.
- TestUnitedScenario_CarriesTheCardTimeStamps: the stamp checks (nine stamps, the deadlock claimed_at, the created_at age) moved into the target, then deleted.
- Target is in united_test.go. It now reads ticket files after its poll loop and ends with `r.Stop(t)`.

## Skipped

None. Every WEAK, REJECT and fixture-only row was left alone.

## Helpers removed

- designstats_test.go was deleted whole. It held only the deleted test and the `marshal` helper, which nothing else used.
- Removed the `transcript` import from launchstate_test.go. It was used only by the deleted Tools test.
- Constants `vimLaunchTicket` and `vimCheckLogFragment` were removed from launchstate_test.go.
- Kept: `commandNames` (the fork test uses it), `epicRow` (progressscenario_test.go), `leanSessionCount` (Slow test), `issueFiles`, `worktreeListed`, `spec.DesignBranchReadyImplTickets` (used by the scenario itself).

## Scenarios kept (when in doubt keep)

- `vim-launch` (catalog/scenarios.go:304, spec/vimlaunch.go) is now used by no test or e2e flow. This is a candidate for removal if you want it.
- `queue-agents` is referenced only by docs/specs, not by e2e or Go tests.
- `agents-commands-failed` is referenced only by docs/specs.
- `agents-tools`, `codex-queue`, `codex-rate-limited`, `design-stats`, `agents-commands`, `keep-cleanup` are still used by e2e flows or other tests.
- Unused after this change but kept: `design-branch-ready` and `grilling-stats` (referenced in the catalog and comments).

## Results

- `gofmt -l` prints nothing. `go vet ./testutil/gxfixture/designflows` is clean.
- `gx brief go-test ./testutil/gxfixture/designflows`: 1 failed in 5m07s. The failure is TestCodexV1Scenario_SeedsDesignsThatTheV1ModelRefuses (codexv1_test.go:31): live map was "working", want idle.
- That test was not touched. It passes alone (39.1 s), so it is a timing flake under load, not caused by this change.
