package brief

import (
	"bytes"
	"cmp"
	"fmt"
	"sync"
)

const MaxRepeatParallel = 4

// Repeat runs the tool n times, parallel at a time, with one process and one
// log per run. It prints one summary line, the slowest tests (max over runs),
// then the first failing run's report, so its log path is last. Exit: 0 all
// passed, 1 any failed, 2 any run could not execute. Returns every run's failures.
func Repeat(tool Tool, o Options, n, parallel int) (int, []Unit) {
	type result struct {
		exit    int
		outcome Outcome
		report  bytes.Buffer
	}
	if f, ok := tool.(FreshRunner); ok {
		o.Args = f.FreshArgs(o.Args)
	}
	results := make([]result, n)
	sem := make(chan struct{}, max(parallel, 1))
	var wg sync.WaitGroup
	for i := range results {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			r := &results[i]
			ro := o
			ro.Out = &r.report
			r.exit, r.outcome = RunOutcome(tool, ro)
		})
	}
	wg.Wait()

	var passed, failed, notRun int
	var firstReport, firstLog, firstErr string
	var failures []Unit
	slowest := Outcome{TestDurations: map[string]int64{}, TestRuns: map[string]int{}}
	for i := range results {
		r := &results[i]
		failures = append(failures, r.outcome.Failures...)
		for name, ms := range r.outcome.TestDurations {
			slowest.TestDurations[name] = max(slowest.TestDurations[name], ms)
			slowest.TestRuns[name]++
		}
		switch r.exit {
		case ExitPass:
			passed++
		case ExitFail:
			failed++
			if firstLog == "" {
				firstLog, firstReport = r.outcome.LogPath, r.report.String() // ends with the log path
			}
		default:
			notRun++
			firstErr = cmp.Or(firstErr, r.outcome.Err)
		}
	}
	line := fmt.Sprintf("%d runs: %d passed, %d failed", n, passed, failed)
	if notRun > 0 {
		line += fmt.Sprintf(", %d could not run", notRun)
	}
	fmt.Fprintln(o.Out, line)
	renderSlowest(nil, o.Out, slowest, nil, false)
	if firstErr != "" {
		fmt.Fprintln(o.Out, cantRunLine(firstErr))
	}
	if firstLog != "" {
		fmt.Fprint(o.Out, firstReport)
	}
	switch {
	case notRun > 0:
		return ExitCantRun, failures
	case failed > 0:
		return ExitFail, failures
	}
	return ExitPass, failures
}
