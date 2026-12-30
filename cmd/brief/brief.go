// Package brief is the `gx brief` command, a thin wrapper over the brief
// package's tools.
package brief

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/cleancache"
	"github.com/elentok/gx/brief/conflicts"
	"github.com/elentok/gx/brief/machine"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/selfbuild"
)

// Deps is what `gx brief` reads from its surroundings.
type Deps struct {
	cmdbase.Env
	// CacheGate holds the hooks of `brief go-clean-cache`; the zero value is
	// production (tests shorten the cap).
	CacheGate gocachegate.Deps
	// Sample reads load and process count for the index line; nil is the real
	// machine.
	Sample machine.SampleFunc
	// Signals delivers the signals that interrupt a --base run, until the
	// returned func is called; nil listens to the process's own.
	Signals func() (<-chan os.Signal, func())
	// SlowLimit is the go-test slow limit of the repo at dir, 0 for none; nil
	// reads the project's gx check config.
	SlowLimit func(dir string) time.Duration
}

// DefaultDeps is the production wiring: the zero value of every hook.
func DefaultDeps() Deps { return Deps{} }

const goCleanCache = "go-clean-cache"

// baseUsage names the tools that take --base.
func baseUsage() string {
	var names []string
	for _, name := range brief.ToolNames() {
		if tool, _ := brief.ToolByName(name); isBaseRunner(tool) {
			names = append(names, name)
		}
	}
	// playwright stays last: the order the message has always had.
	slices.SortStableFunc(names, func(a, b string) int {
		return cmp.Compare(strings.Count(a, "playwright"), strings.Count(b, "playwright"))
	})
	last := len(names) - 1
	return "--base works only with " + strings.Join(names[:last], ", ") + " and " + names[last]
}

func isBaseRunner(tool brief.Tool) bool {
	_, ok := tool.(brief.BaseRunner)
	return ok
}

// resolveDir turns the -C value into the directory a tool runs in: cwd when
// empty, otherwise the value made absolute.
func resolveDir(d Deps, dir string) (string, error) {
	cwd, err := d.Getwd()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return cwd, nil
	}
	if !filepath.IsAbs(dir) {
		return resolveRelativeC(cwd, dir)
	}
	return dir, nil
}

// New builds the `brief` command.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "brief [-C dir] <tool> [args...]",
		Short: "run a dev tool and print a short report plus the path of the full log",
		Long: `Run a dev tool and print one result line and the log path (always the last
line). Exit 0 means pass, 1 fail, 2 brief could not run the tool.

Tools: go-test, go-build, go-vet, vitest, tsc, biome, playwright, web-build,
conflicts, go-clean-cache (the node
tools run from the node_modules/.bin found walking up to the git root).
go-build and go-vet print one line when clean and group errors by file.
A heavy go-test run waits for the check lock as a gx check test run does, so at
most two heavy test runs happen at once on the machine, none next to gx check
--full or the disk cleaner. Heavy is a run without -run that names a ...
pattern, or a package in server/ or testutil/gxfixture/ (from the repo root, in
every repository; with no package, the run's directory). A run with -run never
waits, nor do the other tools. With --repeat, --base or --against each run takes
its own turn. A check or go-test started by a check or a heavy run does not wait.
go-test shows a failed test's t.Error and t.Fatal messages. Its -v also prints
what each test logged (t.Log, passing tests too), capped, and the slowest 5
tests, also on a pass.
web-build runs make web-build at the git root and takes no arguments: one line
on a pass, only the errors on a failure.
playwright needs -C webui:
it adds -c e2e/playwright.config.ts and uses the line reporter. brief builds a
missing webui/dist (make web-build), and the e2e global setup rebuilds a stale
one. Bare numbers after the test file select flows (playwright disk.e2e.ts 76
77), file.e2e.ts:148 runs that location and -g is passed through. Other bare
text, such as a flow title, is refused: use -g. A failed run prints the command
that re-runs only the failed flows.

conflicts names the commit an in-progress merge or rebase stopped on, lists the
unmerged files and prints each conflict hunk (ours, base, theirs) with line
numbers and the line count of each side, so no extra Read is needed to see both
sides (exit 1 while any remain, 0 when none). The base part shows when git's
conflict style is diff3 or zdiff3.
conflicts --check lists the conflict marker lines left in tracked files,
committed ones included, one line per file (exit 1 while any remain).

failures [log [test]] prints every failing test of a brief log with its full
text, untrimmed. Without a log path it reads the latest failed run (exit 1
while the log holds failures, 0 when none). With a test name it prints only
that failure and the command that re-runs it. Use it instead of rg over the
log.
failures --by-file [log] prints one "count file" line per file, largest first
(a biome log: findings per file, so you see what is left). failures --runs [N]
lists the last N gx check runs of the project (default 10), oldest first: time,
scope, branch, PASS, FAIL or SKIP (no applicable checks). A failed run lists
each failed kind with its check log and failing tests; "(slow)" marks a test
that only broke the slow limit.

log --grep <text> [log] decodes a go-test log, a vitest log or a gx check
test.log into plain lines and prints those that contain the text, each with its
test name, up to 50. The text is literal, not a regex: add -E (--regexp) to read
it as a Go RE2 regular expression, and an invalid one exits 2. A vitest log gives the lines of its failures only. Without
a log path it reads the latest failed go-test run. Exit 0 with matches, 1 with
none, 2 when the log cannot be read.

health [--limit N] [--all-runs] prints the first-attempt pass rate of full
trunk gx check runs and the current streak, the tests that failed then passed
on one tree, and p50/p95 per test. It always exits 0 (2 when the data cannot
be read).

sort-failure <test> [package] reruns one failing Go test on the branch and on
the merge-base and prints the verdict; see gx brief sort-failure --help.

go-test and vitest take --repeat N [--parallel M]: N runs of the tool, one
process and one log per run, under the proc-cap protection. It prints
"N runs: P passed, F failed", then up to 5 "slowest tests:" lines (x<runs>,
max <seconds>s  <name>, the max over all runs) when the tool times its tests.
When a run failed, the report of the first failing run follows, as a single run prints it, with its log path last.
Exit 0 when all pass, 1 on any failure, 2 if a run could not execute.
--parallel (default 1, at most 4) is read only together with --repeat; alone
it is go test's own -parallel flag.

go-test, vitest and playwright take --base <ref> (the target branch, such as
main): the run happens at git merge-base <ref> HEAD, in a temp worktree outside
the repo that is removed afterwards. Uncommitted changes are not in it. The
report starts with the base commit, and exit codes are the same as without it.
Open follow-ups naming a test of the args (go-test -run; a vitest file or -t; a
playwright file or -g), or with no name there a failed test, are printed, and
the run happens anyway. It combines with --repeat: one worktree, N runs.
vitest and playwright first run the frozen install of the nearest lockfile in
that worktree, and playwright builds the web UI from its sources; either failing
exits 2. A named test file the base lacks is reported, and exits 1 when the base
lacks all of them. A go-test package the base lacks (./pkg, ./pkg/... or an
import path of the module) is left out of the run and reported as new on the
branch; the rest run, and it exits 1 when every named package is new. --against
copies changed test files first, so a new package with such a file runs.

A go-test report also lists the skipped tests with their skip message, one
"skipped:" line per package and message.

go-test takes --against <ref>, to see new tests fail on the old code: a --base
run whose checkout also gets your changed *_test.go and testdata files,
uncommitted ones too (a deleted one is deleted). All other files are the base's,
so use the target branch, or HEAD while the change is uncommitted. Exit 1 is the
red run, and a compile failure counts. When no test ran (-run matched nothing, or
every test skipped) there is no verdict: exit 2.

go-clean-cache waits until no Go build runs, then runs go clean -cache. Use it
instead of calling go clean -cache, which breaks running builds.

-C <dir> runs the tool in that directory. It must come before the tool name;
everything after the tool name goes to the tool unchanged. A relative <dir> is
looked up in the current directory, then at the git root. When tsc or vitest
is not installed there but is in a package below, brief exits 2 and prints the
command with that package's -C.

` + selfbuild.Help + ` conflicts never builds.`,
		// Flag parsing is off so tool flags such as -run pass through; -C is
		// read by hand because it is only valid before the tool name.
		DisableFlagParsing: true,
		// The tools are arguments, not subcommands: listing them lets shell
		// completion and lint-claims know them.
		ValidArgs: append(brief.ToolNames(), "conflicts", goCleanCache),
		RunE: func(c *cobra.Command, args []string) error {
			return runBrief(c, d, args)
		},
	}
	cmd.AddCommand(newHealth(d), newFailures(d), newLog(d), newSortFailure(d))
	return cmd
}

// holdTests is the hold a heavy run takes: a test run's share of the check lock.
// dir is the caller's, which a waiting file names.
func holdTests(stateDir, dir string, wait io.Writer) func(<-chan struct{}) (func(), error) {
	wait = checklock.OneLine(wait)
	return func(stop <-chan struct{}) (func(), error) {
		root, err := brief.GitRoot(dir)
		if err != nil {
			root = dir
		}
		lock, err := checklock.AcquireSharedLock(stateDir, root, wait, stop)
		if err != nil {
			return nil, err
		}
		return lock.Release, nil
	}
}

// runOptions are the options of a tool run in dir, before its args are set.
func runOptions(d Deps, dir, cDir string, out, wait io.Writer) (brief.Options, error) {
	stateDir, err := d.Dirs().StateDir()
	if err != nil {
		return brief.Options{}, err
	}
	dataDir, err := d.Dirs().DataDir()
	if err != nil {
		return brief.Options{}, err
	}
	return brief.Options{Dir: dir, CDir: cDir, DataDir: dataDir, StateDir: stateDir, Out: out,
		HoldTests: holdTests(stateDir, dir, wait),
		Env:       d.Env.Env, CheckRun: d.Dirs().Getenv(brief.EnvCheckRun), CheckKind: d.Dirs().Getenv(brief.EnvCheckKind), Sample: d.Sample}, nil
}

// briefUsageError prints one line and exits 2, so exit 1 keeps meaning "the
// tool failed".
func briefUsageError(c *cobra.Command, msg string) error {
	fmt.Fprintf(c.OutOrStdout(), "brief: %s\n", msg)
	return &cmdbase.ExitError{Code: brief.ExitCantRun}
}

// resolveRelativeC joins a relative -C value onto cwd, or onto the git root
// when cwd has no such directory.
func resolveRelativeC(cwd, dir string) (string, error) {
	bases := []string{cwd}
	if root, err := brief.GitRoot(cwd); err == nil {
		bases = append(bases, root)
	}
	for _, base := range bases {
		joined := filepath.Join(base, dir)
		if st, err := os.Stat(joined); err == nil && st.IsDir() {
			return joined, nil
		}
	}
	return "", fmt.Errorf("-C %s: no such directory (looked in the current directory and the git root)", dir)
}

type repeatOpts struct{ n, parallel int }

// splitRepeat takes --repeat N and --parallel M out of the tool's args.
// --parallel is read only together with --repeat: alone it is go test's own
// flag and stays in the args.
func splitRepeat(args []string) ([]string, repeatOpts, error) {
	rest, v, found := extractFlag(args, "--repeat")
	if !found {
		return args, repeatOpts{}, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return nil, repeatOpts{}, errors.New("--repeat needs a positive number")
	}
	rep := repeatOpts{n: n, parallel: 1}
	rest, v, found = extractFlag(rest, "--parallel")
	if found {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > brief.MaxRepeatParallel {
			return nil, repeatOpts{}, fmt.Errorf("--parallel with --repeat takes 1 to %d, at most %d", brief.MaxRepeatParallel, brief.MaxRepeatParallel)
		}
		rep.parallel = p
	}
	return rest, rep, nil
}

// extractFlag removes `name value` or `name=value` from args. A name with no
// value after it yields "".
func extractFlag(args []string, name string) (rest []string, val string, found bool) {
	for i := range args {
		if v, ok := strings.CutPrefix(args[i], name+"="); ok {
			return slices.Concat(args[:i], args[i+1:]), v, true
		}
		if args[i] == name {
			if i+1 < len(args) {
				val = args[i+1]
			}
			return slices.Concat(args[:i], args[min(i+2, len(args)):]), val, true
		}
	}
	return args, "", false
}

// SplitCDir takes the leading -C value off `gx brief`'s args. A -C with no
// value stays in rest.
func SplitCDir(args []string) (dir string, rest []string) {
	if len(args) >= 2 && args[0] == "-C" {
		return args[1], args[2:]
	}
	if len(args) >= 1 && strings.HasPrefix(args[0], "-C") && len(args[0]) > 2 {
		return args[0][2:], args[1:]
	}
	return "", args
}

func runBrief(c *cobra.Command, d Deps, args []string) error {
	dir, args := SplitCDir(args)
	cFlag := dir
	if len(args) == 0 && cFlag != "" || len(args) == 1 && args[0] == "-C" {
		return briefUsageError(c, "missing tool name after -C")
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return c.Help()
	}
	if sub := subcommand(c, args[0]); sub != nil {
		return runSub(sub, cFlag, args[1:])
	}
	tool, ok := brief.ToolByName(args[0])
	if !ok && args[0] != "conflicts" && args[0] != goCleanCache {
		// conflicts and go-clean-cache are not brief.Tools: they keep no log.
		return briefUsageError(c, fmt.Sprintf("unknown tool %q", args[0]))
	}
	if slices.Contains(args[1:], "-C") {
		return briefUsageError(c, "put -C before the tool: gx brief -C <dir> "+args[0])
	}
	toolArgs, baseRef, onBase := extractFlag(args[1:], "--base")
	runner, canBase := tool.(brief.BaseRunner)
	if onBase && !canBase {
		return briefUsageError(c, baseUsage())
	}
	if onBase && baseRef == "" {
		return briefUsageError(c, "--base needs a ref")
	}
	toolArgs, againstRef, against := extractFlag(toolArgs, "--against")
	switch {
	case against && args[0] != "go-test":
		return briefUsageError(c, "--against works only with go-test")
	case against && againstRef == "":
		return briefUsageError(c, "--against needs a ref")
	case against && onBase:
		return briefUsageError(c, "use --base or --against, not both")
	}
	dir, err := resolveDir(d, dir)
	if err != nil {
		return briefUsageError(c, err.Error())
	}
	if args[0] == "conflicts" {
		run := conflicts.Conflicts
		switch {
		case slices.Equal(toolArgs, []string{"--check"}):
			run = conflicts.CheckConflictMarkers
		case len(toolArgs) > 0:
			return briefUsageError(c, "conflicts takes only --check")
		}
		if code := run(dir, c.OutOrStdout()); code != brief.ExitPass {
			return &cmdbase.ExitError{Code: code}
		}
		return nil
	}
	if args[0] == goCleanCache {
		stateDir, err := d.Dirs().StateDir()
		if err != nil {
			return err
		}
		if code := cleancache.Run(dir, stateDir, d.Env.Env, d.CacheGate, c.OutOrStdout()); code != brief.ExitPass {
			return &cmdbase.ExitError{Code: code}
		}
		return nil
	}
	o, err := runOptions(d, dir, cFlag, c.OutOrStdout(), c.ErrOrStderr())
	if err != nil {
		return err
	}
	toolArgs, rep, err := splitRepeat(toolArgs)
	if err != nil {
		return briefUsageError(c, err.Error())
	}
	if rep.n > 0 && args[0] != "go-test" && args[0] != "vitest" {
		return briefUsageError(c, "--repeat works only with go-test and vitest")
	}
	o.Args = toolArgs
	var code int
	switch {
	case against:
		o.Against = true
		code = runOnBase(d, runner, o, againstRef, rep)
	case onBase:
		code = runOnBase(d, runner, o, baseRef, rep)
	case rep.n > 0:
		code, _ = brief.Repeat(tool, o, rep.n, rep.parallel)
	default:
		code = brief.Run(tool, o)
	}
	if code != brief.ExitPass {
		return &cmdbase.ExitError{Code: code}
	}
	return nil
}
