// Package statschecks is the wire shape of the stats Checks section.
package statschecks

// StatsCheckPoint holds the check run numbers of one day or of the whole range.
// RunMS is the median run time, absent when no run has one. TestsRun is the
// median number of tests a run ran and SharePct the median share of all tests
// that is, in whole percent; only the Auto group has them, and each is absent
// when no run has one.
type StatsCheckPoint struct {
	RunMS       *int64 `json:"run_ms,omitempty"`
	Passed      int    `json:"passed"`
	Failed      int    `json:"failed"`
	FailedTests int    `json:"failed_tests"`
	TestsRun    *int64 `json:"tests_run,omitempty"`
	SharePct    *int   `json:"share_pct,omitempty"`
}

// StatsCheckGroup is one group of runs: one Days point per entry of
// Stats.Days, and Range taken over the runs themselves.
type StatsCheckGroup struct {
	Days  []StatsCheckPoint `json:"days"`
	Range StatsCheckPoint   `json:"range"`
}

// StatsChecks is the Checks section. OldestRun is the record time of the oldest
// shown run and OldestTimedRun that of the oldest shown run with a run time,
// both in the server's local zone and absent when there is no such run.
type StatsChecks struct {
	Changed        StatsCheckGroup `json:"changed"`
	Auto           StatsCheckGroup `json:"auto"`
	Full           StatsCheckGroup `json:"full"`
	OldestRun      string          `json:"oldest_run,omitempty"`
	OldestTimedRun string          `json:"oldest_timed_run,omitempty"`
}
