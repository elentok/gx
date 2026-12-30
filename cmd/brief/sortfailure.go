package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/basetree"
	"github.com/elentok/gx/check"
	checkcmd "github.com/elentok/gx/cmd/check"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/ticketgit"
)

// sortRuns is how often the test runs on each side.
const sortRuns = 3

func newSortFailure(d Deps) *cobra.Command {
	var base, cDir string
	cmd := &cobra.Command{
		Use:   "sort-failure [-C dir] [--base ref] <test> [package]",
		Short: "tell whether a failing Go test is a flake, a branch fault or also fails on the base",
		Long: `Run one Go test 3 times on the branch (uncommitted changes included). When
all 3 fail, run it 3 times at git merge-base <base> HEAD, in a temp worktree that
is removed afterwards. <test> is a test or subtest name (TestX or TestX/sub),
the package defaults to ".", and --base to the repo's trunk.

Prints the open follow-ups and the open test-health tickets that name the test, one verdict line, then a log path:
  flake                  a branch run passed
  slow                   no branch run failed, but the test took longer than the
                         go-test slow limit of the gx check config (base not run)
  fails on branch only   every base run passed
  fails on base too      every base run failed
  flake on base          the base runs both passed and failed
  not on base            the base never ran the test: it, its package or its
                         directory is new, the base does not build, or it skips

[package] is passed to go test as it is, relative to the run directory (so -C
changes it): "./sub" works, and so does a full import path.

Exit 0 with a verdict, 1 when zero tests ran on the branch, 2 when a run could
not execute. The zero-run line gives the likely reason: the package matched
nothing, did not build, the test only skipped, or no test matched the name.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return briefUsageError(c, "sort-failure takes a test name and at most one package")
			}
			dir, err := resolveDir(d, cDir)
			if err != nil {
				return briefUsageError(c, err.Error())
			}
			pkg := "."
			if len(args) == 2 {
				pkg = args[1]
			}
			o, err := runOptions(d, dir, cDir, io.Discard, io.Discard)
			if err != nil {
				return err
			}
			o.Args = sortArgs(pkg, args[0])
			if code := sortFailure(d, o, pkg, args[0], base, c.OutOrStdout()); code != brief.ExitPass {
				return &cmdbase.ExitError{Code: code}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&base, "base", "", "target branch of the base run (default: the repo's trunk)")
	cmd.Flags().StringVarP(&cDir, "dir", "C", "", "directory to run in (default: the current one)")
	return cmd
}

// tally is what the runs of the test on one side did.
type tally struct {
	passed, ran int
	// slowest is the longest elapsed time of the test over the runs.
	slowest time.Duration
	// failLog is the log of the first run that did not pass, else of the first run.
	failLog string
	// zero says why the test never ran, from the last run that did not run it.
	zero string
}

// sortArgs are the go test args of a run of test in pkg.
func sortArgs(pkg, test string) []string {
	return brief.GoTest{}.NarrowArgs([]string{"-count=1", pkg}, test)
}

// zeroRun is why a run did not run the test.
type zeroRun int

const (
	zeroUnknown zeroRun = iota
	zeroNoPackage
	zeroNotBuilt
	zeroSkipped
	zeroNoMatch
)

// classifyZeroRun tests for a missing package first: go test reports a missing
// directory as a failed build too.
func classifyZeroRun(log string, outcome brief.Outcome, test string) zeroRun {
	has := func(subs ...string) bool {
		return slices.ContainsFunc(subs, func(s string) bool { return strings.Contains(log, s) })
	}
	switch {
	case has("directory not found", "matched no packages", "no Go files", "[no test files]", "cannot find package", "no required module provides"):
		return zeroNoPackage
	case slices.ContainsFunc(outcome.Failures, func(u brief.Unit) bool { return u.Kind == brief.KindBuildFailed }):
		return zeroNotBuilt
	case outcome.Skipped > 0:
		return zeroSkipped
	case has("no tests to run") || parentRan(outcome, test):
		return zeroNoMatch
	}
	return zeroUnknown
}

// zeroReason says why a run did not run the test, from the run's log.
func zeroReason(outcome brief.Outcome, pkg, test string) string {
	reason := zeroUnknown
	if data, err := os.ReadFile(outcome.LogPath); err == nil {
		reason = classifyZeroRun(string(data), outcome, test)
	}
	switch reason {
	case zeroNoPackage:
		return fmt.Sprintf("package %q matched no package with test files; it is passed to go test relative to the run directory, so -C changes it", pkg)
	case zeroNotBuilt:
		return fmt.Sprintf("package %q did not build; read the log", pkg)
	case zeroSkipped:
		return fmt.Sprintf("%s only skipped", test)
	case zeroNoMatch:
		return fmt.Sprintf("no test matched the name %q; use a test or subtest name such as TestX or TestX/sub, without a package prefix", test)
	}
	return fmt.Sprintf("check the package argument %q (passed to go test relative to the run directory, so -C changes it) "+
		"and the test name (a test or subtest name such as TestX or TestX/sub, no package prefix)", pkg)
}

// parentRan reports whether test is a subtest name whose top-level test ran.
func parentRan(outcome brief.Outcome, test string) bool {
	parent, _, ok := strings.Cut(test, "/")
	return ok && testRan(outcome, parent)
}

// runTally runs the test sortRuns times. An error means there is no verdict.
func runTally(o brief.Options, pkg, test string) (tally, error) {
	var t tally
	failed := false
	for range sortRuns {
		exit, outcome := brief.RunOutcome(brief.GoTest{}, o)
		select {
		case <-o.Stop:
			// A killed run looks like a failed one.
			return t, errors.New("interrupted")
		default:
		}
		if exit == brief.ExitCantRun {
			return t, errors.New(outcome.Err)
		}
		ran := testRan(outcome, test)
		if ran {
			t.ran++
		} else {
			t.zero = zeroReason(outcome, pkg, test)
		}
		for name, ms := range outcome.TestDurations {
			if strings.HasSuffix(name, "."+test) {
				t.slowest = max(t.slowest, time.Duration(ms)*time.Millisecond)
			}
		}
		passed := ran && exit == brief.ExitPass
		if passed {
			t.passed++
		}
		if t.failLog == "" || !passed && !failed {
			t.failLog = outcome.LogPath
		}
		failed = failed || !passed
	}
	return t, nil
}

// testRan reports whether the named test itself passed or failed: a skip, a
// build failure and a -run that matched only its parent do not count.
func testRan(outcome brief.Outcome, test string) bool {
	return slices.ContainsFunc(outcome.Tests, func(n string) bool { return strings.HasSuffix(n, "."+test) }) ||
		slices.ContainsFunc(outcome.Failures, func(u brief.Unit) bool {
			return u.Kind == brief.KindTest && (u.Name == test || strings.HasPrefix(u.Name, test+"/"))
		})
}

// slowLimit is the go-test slow limit `gx check` enforces for the repo at dir,
// 0 when there is none or the config cannot be read.
func slowLimit(d Deps, dir string) time.Duration {
	if d.SlowLimit != nil {
		return d.SlowLimit(dir)
	}
	repo, err := git.FindRepo(dir)
	if err != nil {
		return 0
	}
	cfg, err := check.LoadConfig(repo.Root, func() (json.RawMessage, error) { return checkcmd.ProjectChecks(d.Dirs(), dir) })
	if err != nil {
		return 0
	}
	return cfg["test"].Limits.Slow["go-test"]
}

// sortFailure runs the test described by o and prints the verdict to out.
func sortFailure(d Deps, o brief.Options, pkg, test, ref string, out io.Writer) int {
	stop, release := stopOnSignal(d.Signals)
	defer release()
	o.Stop = stop

	cantRun := func(err error) int {
		fmt.Fprintf(out, "brief: %v\n", err)
		return brief.ExitCantRun
	}
	printKnownFollowUps(out, d, o.Dir, brief.TestNames(test))
	branch, err := runTally(o, pkg, test)
	if err != nil {
		return cantRun(err)
	}
	if branch.ran == 0 {
		fmt.Fprintf(out, "brief: %s: zero tests ran on the branch: %s\n%s\n", test, branch.zero, branch.failLog)
		return brief.ExitFail
	}
	verdict := func(name, log string, base ...tally) int {
		counts := fmt.Sprintf("branch %d/%d passed", branch.passed, sortRuns)
		if len(base) > 0 {
			counts += fmt.Sprintf(", base %d/%d passed", base[0].passed, sortRuns)
		}
		fmt.Fprintf(out, "%s: %s (%s)\n%s\n", name, test, counts, log)
		return brief.ExitPass
	}
	if branch.passed > 0 {
		if limit := slowLimit(d, o.Dir); branch.passed == sortRuns && limit > 0 && branch.slowest > limit {
			fmt.Fprintf(out, "slow: %s (branch %d/%d passed, slowest %.1fs, over the %s limit)\n%s\n",
				test, branch.passed, sortRuns, branch.slowest.Seconds(), limit, branch.failLog)
			return brief.ExitPass
		}
		return verdict("flake", branch.failLog)
	}

	if ref == "" {
		repo, err := ticketgit.OpenRepoDirs(d.Dirs(), o.Dir)
		if err != nil {
			return cantRun(fmt.Errorf("%v; name the target branch with --base", err))
		}
		ref = repo.Trunk
	}
	checkout, err := basetree.AddBase(o.Dir, ref, false, out)
	if errors.Is(err, basetree.ErrDirNotOnBase) {
		return verdict("not on base", branch.failLog)
	}
	if err != nil {
		return cantRun(err)
	}
	defer func() {
		if err := checkout.Remove(); err != nil {
			fmt.Fprintf(out, "brief: cannot remove the base checkout %s: %v\n", checkout.Dir, err)
		}
	}()
	o.Dir, o.BaseRef = checkout.Dir, ref
	base, err := runTally(o, pkg, test)
	switch {
	case err != nil:
		return cantRun(err)
	case base.ran == 0:
		// The base log says why.
		return verdict("not on base", base.failLog)
	case base.passed == sortRuns:
		return verdict("fails on branch only", branch.failLog, base)
	case base.passed == 0:
		return verdict("fails on base too", branch.failLog, base)
	}
	return verdict("flake on base", branch.failLog, base)
}
