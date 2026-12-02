package brief

import (
	"fmt"
	"io"
	"sync"
)

// MaxRepeatParallel is the most runs `--repeat` starts at once.
const MaxRepeatParallel = 4

// Repeat runs the tool n times, parallel at a time, one tool process per run
// and one log per run. It prints one summary line, then the log path of the
// first failing run. Exit: 0 all passed, 1 any failed, 2 any run could not
// execute. It also returns the failures of every run.
func Repeat(tool Tool, o Options, n, parallel int) (int, []Unit) {
	type result struct {
		exit    int
		outcome Outcome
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
			ro.Out = io.Discard
			exit, outcome := RunOutcome(tool, ro)
			results[i] = result{exit, outcome}
		}()
	}
	wg.Wait()

	var passed, failed, notRun int
	firstLog, firstErr := "", ""
	var failures []Unit
	noMatch := false
	for _, r := range results {
		failures = append(failures, r.outcome.Failures...)
		noMatch = noMatch || r.outcome.NoMatch
		switch r.exit {
		case ExitPass:
			passed++
		case ExitFail:
			failed++
			if firstLog == "" {
				firstLog = r.outcome.LogPath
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
	if noMatch && o.baseOnly() {
		fmt.Fprintln(o.Out, NotOnBaseMessage)
	}
	if firstLog != "" {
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
