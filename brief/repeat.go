package brief

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
)

const MaxRepeatParallel = 4

// Repeat runs the tool n times, parallel at a time, with one process and one
// log per run. It prints one summary line, then the report of the first failing
// run (by number), so its log path is the last line. Exit: 0 all passed, 1 any
// failed, 2 any run could not execute. It also returns every run's failures.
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
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			ro := o
			r := &results[i]
			ro.Out = &r.report
			r.exit, r.outcome = RunOutcome(tool, ro)
		}()
	}
	wg.Wait()

	var passed, failed, notRun int
	firstReport, firstLog, firstErr := "", "", ""
	var failures []Unit
	for i := range results {
		r := &results[i]
		failures = append(failures, r.outcome.Failures...)
		switch r.exit {
		case ExitPass:
			passed++
		case ExitFail:
			failed++
			if firstLog == "" {
				firstLog = r.outcome.LogPath
				// The report ends with the log path, which is printed last below.
				firstReport = strings.TrimSuffix(r.report.String(), firstLog+"\n")
			}
		default:
			notRun++
			if firstErr == "" {
				firstErr = r.outcome.Err
			}
		}
	}
	line := fmt.Sprintf("%d runs: %d passed, %d failed", n, passed, failed)
	if notRun > 0 {
		line += fmt.Sprintf(", %d could not run", notRun)
	}
	fmt.Fprintln(o.Out, line)
	if firstErr != "" {
		fmt.Fprintln(o.Out, cantRunLine(firstErr))
	}
	if firstLog != "" {
		fmt.Fprint(o.Out, firstReport)
		fmt.Fprintln(o.Out, firstLog)
	}
	switch {
	case notRun > 0:
		return ExitCantRun, failures
	case failed > 0:
		return ExitFail, failures
	}
	return ExitPass, failures
}
