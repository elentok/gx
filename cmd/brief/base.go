package brief

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/tickets"
)

// runOnBase runs the tool in a throwaway checkout of the commit the branch left
// ref at, and names the open follow-ups that already cover its tests.
func runOnBase(d Deps, tool brief.Tool, o brief.Options, ref string, rep repeatOpts) int {
	// Listening starts before the checkout exists, so no signal can kill this
	// process while there is something to remove.
	stop, release := stopOnSignal(d.Signals)
	defer release()

	base, err := brief.AddBase(o.Dir, ref)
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
	var names []string
	if rf, ok := tool.(brief.RunFilterer); ok {
		names = testNames(rf.RunFilter(o.Args))
	}
	printKnownFollowUps(out, d, callerDir, names)

	o.Dir, o.BaseRef, o.Stop = base.Dir, ref, stop
	// Without a name in -run the hits are known only after the run, and still
	// go first: the log path stays the last line.
	var held bytes.Buffer
	if len(names) == 0 {
		o.Out = &held
	}
	fmt.Fprintf(o.Out, "base run: %s (merge-base of %s and HEAD)\n", base.Commit, ref)
	var code int
	var failures []brief.Unit
	if rep.n > 0 {
		code, failures = brief.Repeat(tool, o, rep.n, rep.parallel)
	} else {
		var outcome brief.Outcome
		code, outcome = brief.RunOutcome(tool, o)
		failures = outcome.Failures
	}
	if len(names) == 0 {
		printKnownFollowUps(out, d, callerDir, failedNames(tool, failures))
		_, _ = io.Copy(out, &held)
	}
	return code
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

var testNameRe = regexp.MustCompile(`^(Test|Fuzz|Example)\w+$`)

// testNames reads the top-level test names a -run pattern spells out, such as
// TestX in `^TestX$` or both names in `^(TestX|TestY)$`.
func testNames(pattern string) []string {
	var names []string
	for _, alt := range strings.Split(pattern, "|") {
		top, _, _ := strings.Cut(alt, "/")
		if name := strings.Trim(top, "^$()"); testNameRe.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

func failedNames(tool brief.Tool, failures []brief.Unit) []string {
	var names []string
	for _, u := range failures {
		_, test := tool.SplitTestName(u.String())
		names = append(names, testNames(test)...)
	}
	return names
}

// printKnownFollowUps prints one line per open follow-up of dir's project that
// mentions one of names. It is a hint: no project or an unreadable store prints
// nothing.
func printKnownFollowUps(w io.Writer, d Deps, dir string, names []string) {
	if len(names) == 0 {
		return
	}
	root, err := tickets.RootForDirs(d.Dirs(), dir)
	if err != nil {
		return
	}
	project, query := tickets.ProjectName(root), strings.Join(names, " ")
	for _, t := range tickets.LoadEpic(root, tickets.FollowUpsEpic).Tickets {
		if t.MentionsAny(query) {
			a := tickets.Address{Project: project, Epic: tickets.FollowUpsEpic, ID: t.Identifier}
			fmt.Fprintf(w, "known follow-up: %s  %s\n", a, t.Title)
		}
	}
}
