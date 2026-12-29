package brief

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/basetree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupmatch"
)

// maxListedTests keeps the line of copied test files short on a large branch.
const maxListedTests = 10

// runOnBase runs the tool in a throwaway checkout of the commit the branch left
// ref at, and names the open follow-ups that already cover its tests. With
// o.Against the checkout also holds the caller's changed tests.
func runOnBase(d Deps, tool brief.BaseRunner, o brief.Options, ref string, rep repeatOpts) int {
	// Listening starts before the checkout exists, so no signal can kill this
	// process while there is something to remove.
	stop, release := stopOnSignal(d.Signals)
	defer release()

	base, err := basetree.AddBase(o.Dir, ref, o.Against, o.Out)
	if err != nil {
		fmt.Fprintf(o.Out, "brief: %v\n", err)
		return brief.ExitCantRun
	}
	out := o.Out
	defer func() {
		if err := base.Remove(); err != nil {
			fmt.Fprintf(out, "brief: cannot remove the base checkout %s: %v\n", base.Dir, err)
		}
	}()

	// The follow-ups are those of the caller's project, not of the checkout.
	callerDir := o.Dir
	names := tool.ArgNames(o.Args)

	o.Dir, o.BaseRef, o.Stop = base.Dir, ref, stop
	// The failed tests are known only after the run, and the hits still go
	// first: the log path stays the last line.
	var held bytes.Buffer
	o.Out = &held
	fmt.Fprintf(o.Out, "base run: %s (merge-base of %s and HEAD)\n", base.Commit, ref)
	if o.Against {
		fmt.Fprintln(o.Out, copiedTestsLine(base.Tests))
	}
	code, failures := runInCheckout(tool, o, callerDir, rep)
	printKnownFollowUps(out, d, callerDir, append(names, tool.FailedNames(failures)...))
	_, _ = io.Copy(out, &held)
	return code
}

func copiedTestsLine(tests []string) string {
	if len(tests) == 0 {
		return "no changed test files to copy: these are the base's own tests"
	}
	listed := strings.Join(tests[:min(len(tests), maxListedTests)], ", ")
	if more := len(tests) - maxListedTests; more > 0 {
		listed += fmt.Sprintf(" and %d more", more)
	}
	return "changed test files from your tree: " + listed
}

// runInCheckout prepares the base checkout o.Dir is in and runs the tool there.
func runInCheckout(tool brief.BaseRunner, o brief.Options, callerDir string, rep repeatOpts) (int, []brief.Unit) {
	absent := tool.MissingOnBase(callerDir, o.Dir, o.Args)
	for _, name := range absent.Names {
		fmt.Fprintf(o.Out, "%s: %s\n", absent.Message, name)
	}
	// With all missing nothing runs below: go test with no package would test
	// the current directory.
	if absent.All {
		return brief.ExitFail, nil
	}
	o.Args = absent.Args
	if err := brief.PrepareBase(tool, o); err != nil {
		fmt.Fprintf(o.Out, "brief: %v\n", err)
		return brief.ExitCantRun, nil
	}
	if rep.n > 0 {
		return brief.Repeat(tool, o, rep.n, rep.parallel)
	}
	code, outcome := brief.RunOutcome(tool, o)
	return code, outcome.Failures
}

// stopOnSignal returns a channel closed by the first interrupting signal.
// release stops listening; nil listen means the process's own signals.
func stopOnSignal(listen func() (<-chan os.Signal, func())) (stop <-chan struct{}, release func()) {
	if listen == nil {
		listen = func() (<-chan os.Signal, func()) {
			ch := make(chan os.Signal, 1)
			signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			return ch, func() { signal.Stop(ch) }
		}
	}
	signals, stopListening := listen()
	stopped, done := make(chan struct{}), make(chan struct{})
	go func() {
		select {
		case <-signals:
			close(stopped)
		case <-done:
		}
	}()
	return stopped, func() {
		close(done)
		stopListening()
	}
}

// testHealthEpic holds a project's tracked flaky and failing tests.
const testHealthEpic = "test-health"

// printKnownFollowUps prints one line per open follow-up, and per test-health
// ticket that is not done or cancelled, of dir's project that mentions one of
// names, as followupmatch reads them. A ticket reached by two sources prints once. It is a hint: no project
// or an unreadable store prints nothing.
func printKnownFollowUps(w io.Writer, d Deps, dir string, names []string) {
	if len(names) == 0 {
		return
	}
	root, err := tickets.RootForDirs(d.Dirs(), dir)
	if err != nil {
		return
	}
	project := tickets.ProjectName(root)
	seen := map[string]bool{}
	print := func(a fmt.Stringer, title string) {
		if !seen[a.String()] {
			seen[a.String()] = true
			fmt.Fprintf(w, "known follow-up: %s  %s\n", a, title)
		}
	}
	for _, t := range tickets.LoadEpic(root, tickets.FollowUpsEpic).Tickets {
		if followupmatch.MentionsAny(t, names...) {
			print(tickets.Address{Project: project, Epic: tickets.FollowUpsEpic, ID: t.Identifier}, t.Title)
		}
	}
	// A promoted follow-up is closed: its unbuilt ticket carries the known failure.
	for _, m := range candidates.MadeIn(root) {
		if followupmatch.NamesAny(m.FollowUp, names...) || followupmatch.MadeMentionsAny(m.Ticket, names...) {
			print(m.Address, m.Ticket.Title)
		}
	}
	for _, t := range tickets.LoadEpic(root, testHealthEpic).Tickets {
		if !t.IsDone() && !t.IsCancelled() && followupmatch.MentionsAny(t, names...) {
			print(tickets.Address{Project: project, Epic: testHealthEpic, ID: t.Identifier}, t.Title)
		}
	}
}
