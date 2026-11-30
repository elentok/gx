package brief

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/basetree"
	"github.com/elentok/gx/tickets"
)

// maxListedTests keeps the line of copied test files short on a large branch.
const maxListedTests = 10

// runOnBase runs the tool in a throwaway checkout of the commit the branch left
// ref at, and names the open follow-ups that already cover its tests. With
// o.Against the checkout also holds the caller's changed tests.
func runOnBase(d Deps, tool brief.Tool, o brief.Options, ref string, rep repeatOpts) int {
	// Listening starts before the checkout exists, so no signal can kill this
	// process while there is something to remove.
	stop, release := stopOnSignal(d.Signals)
	defer release()

	base, err := basetree.AddBase(o.Dir, ref, o.Against)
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
	names := runNames(tool, o.Args)
	printKnownFollowUps(out, d, callerDir, names)

	o.Dir, o.BaseRef, o.Stop = base.Dir, ref, stop
	// Without a name in the args the hits are known only after the run, and
	// still go first: the log path stays the last line.
	var held bytes.Buffer
	if len(names) == 0 {
		o.Out = &held
	}
	fmt.Fprintf(o.Out, "base run: %s (merge-base of %s and HEAD)\n", base.Commit, ref)
	if o.Against {
		fmt.Fprintln(o.Out, copiedTestsLine(base.Tests))
	}
	code, failures := runInCheckout(tool, o, callerDir, rep)
	if len(names) == 0 {
		printKnownFollowUps(out, d, callerDir, failedNames(tool, failures))
		_, _ = io.Copy(out, &held)
	}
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
func runInCheckout(tool brief.Tool, o brief.Options, callerDir string, rep repeatOpts) (int, []brief.Unit) {
	missing, allMissing := brief.MissingOnBase(tool, callerDir, o.Dir, o.Args)
	for _, file := range missing {
		fmt.Fprintf(o.Out, "%s: %s\n", brief.NotOnBaseMessage, file)
	}
	if allMissing {
		return brief.ExitFail, nil
	}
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

// runNames returns what the caller's args name: go test names, or the test files
// and title filters of a node tool.
func runNames(tool brief.Tool, args []string) []string {
	switch t := tool.(type) {
	case brief.Vitest:
		files := baseNames(brief.TestFileArgs(args, ".test.", ".spec."))
		return append(files, titleNames(flagValues(args, "-t", "--testNamePattern"))...)
	case brief.Playwright:
		files := baseNames(brief.TestFileArgs(args, ".e2e."))
		return append(files, titleNames(flagValues(args, "-g", "--grep"))...)
	case brief.RunFilterer:
		return testNames(t.RunFilter(args))
	}
	return nil
}

// baseNames shortens paths to file names, which a follow-up that spells out the
// path contains too.
func baseNames(paths []string) []string {
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	return names
}

// flagValues returns the values of the named flags, written `name value` or
// `name=value`.
func flagValues(args []string, names ...string) []string {
	var values []string
	for i, a := range args {
		name, value, joined := strings.Cut(a, "=")
		if !slices.Contains(names, name) {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		values = append(values, value)
	}
	return values
}

// minTitleName keeps a pattern such as `2\.` from matching every follow-up.
const minTitleName = 4

// titleNames reads the plain titles of title patterns: each alternative without
// its anchors, groups and escapes.
func titleNames(patterns []string) []string {
	var names []string
	for _, p := range patterns {
		for _, alt := range strings.Split(p, "|") {
			if name := strings.ReplaceAll(strings.Trim(alt, "^$()"), `\`, ""); len(name) >= minTitleName {
				names = append(names, name)
			}
		}
	}
	return names
}

func failedNames(tool brief.Tool, failures []brief.Unit) []string {
	var names []string
	for _, u := range failures {
		if _, isGo := tool.(brief.RunFilterer); isGo {
			_, test := tool.SplitTestName(u.String())
			names = append(names, testNames(test)...)
			continue
		}
		names = append(names, filepath.Base(u.Location))
		if u.Kind == brief.KindTest {
			names = append(names, u.Name)
		}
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
	project := tickets.ProjectName(root)
	for _, t := range tickets.LoadEpic(root, tickets.FollowUpsEpic).Tickets {
		if t.MentionsAny(names...) {
			a := tickets.Address{Project: project, Epic: tickets.FollowUpsEpic, ID: t.Identifier}
			fmt.Fprintf(w, "known follow-up: %s  %s\n", a, t.Title)
		}
	}
}
