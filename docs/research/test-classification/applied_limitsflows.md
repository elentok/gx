# Applied: testutil/gxfixture/limitsflows

Changes are uncommitted in the test-suite-prune worktree.

## Deleted (ACCEPT, 14 tests, 103.91 s)

All tests and all named covers were verified to exist before deletion.

- TestSpendLimitHistory_SameDaysAfterARestart (16.66 s)
- TestSpendLimitHistory_NoLimitHasNoSpendData (15.69 s)
- TestSpendLimitRefused_ReleasedByRoom (12.79 s)
- TestSpendPageCodex_EarlyRolloutIsOtherThenMoves (12.57 s)
- TestSpendLimit_ControlFileSteersTheNextReading (11.65 s)
- TestSpendLimitHistory_StatsCarryDaysSamplesAndForecast (7.65 s)
- TestSpendLimitHistory_SummaryHasChipAndForecast (6.76 s)
- TestCacheGate_CleanNowWaitsForARegisteredBuild (4.26 s)
- TestCacheGate_ACustomCleanupCommandWaitsToo (3.52 s)
- TestCacheGate_TheAutomaticCleanWaitsForARegisteredBuild (2.85 s)
- TestLimitsTimed_ControlFileSteersTheNextReading (2.79 s)
- TestSpendPageFill_OldFileIsRemovedAndRestartAddsNothing (2.7 s)
- TestLimitsTimed_IntervalFlagReadsAtStart (2.1 s)
- TestSpendPageFill_DeletedTranscriptKeepsItsRecords (1.92 s)

## Merges (ACCEPT-MERGE, 3 tests, 37.98 s)

- TestSpendGateway_CodexDoesNotCount (29.51 s) into TestSpendGateway_ShapeReadsWhatItsNamePromises:
  each subtest stores `w.GxTotal` in a mutex map; a `t.Cleanup` on the parent
  (runs after all parallel subtests) checks `g > 0 && near(g, c)` for gateway-groups vs gateway-codex.
  Used Cleanup instead of a group `t.Run`, so subtest names stay the same.
- TestSpendGateway_MonthlyToWeeklyKeepsBothPeriods (7.44 s) into the same test: new table field
  `weekThenMonth` on `gateway-monthly-to-weekly` (current period is 7 d; older period is monthly,
  1440-minute bars, at least 28 d, ends before the current start).
- TestSpendPageHistory_ClaudeWeeklyHasOneOlderWindow (1.03 s) into
  TestSpendPageHistory_Claude5hStepsBackThroughTheCutWindow: appended the weekly step-back checks
  (first older window total > 0 and HasNext; oldest has no previous and NoReading), same shape and server.

## Skipped

None. Every test and cover existed. WEAK, REJECT and fixture-only rows were not touched.

## Removed helpers and imports

- `(*running).waitFree` in cachegate_test.go (only the deleted automatic-clean test used it).
- Import `strings` in spendlimit_test.go and spendpagefill_test.go.

## Kept on purpose

- Scenario `cache-gate-custom` (testutil/gxfixture/catalog/scenarios.go, cachegate.go): no test in this
  package uses it now, but it lives in another package and may be listed in docs. Candidate for removal by the fixture owner.
- `--limits-read-interval` fixture flag: still documented in webui/e2e/CATALOG.md and skills/gx-ui-check/FIXTURE.md.

## Verification

- `gofmt -l` on the package: clean.
- `go vet ./testutil/gxfixture/limitsflows`: clean.
- `gx brief go-test ./testutil/gxfixture/limitsflows`: PASS, 125 tests in 1 package, 4m55s.
