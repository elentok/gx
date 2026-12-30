// Package check is `gx check`, a thin wrapper over the check package.
package check

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Deps is what `gx check` reads from its surroundings.
type Deps struct {
	cmdbase.Env
	// LoadAvg reads the 1-minute load average; nil reads the machine.
	LoadAvg func() float64
	// Machine samples the machine for the --full preflight; nil reads it.
	Machine func() check.Machine
}

// New builds the `check` command.
func New(d Deps) *cobra.Command {
	var staged, full, affected, auto, requireQuiet, testsOnRed bool
	var since, kinds, lockStamp string
	cmd := &cobra.Command{
		Use:   "check [--auto | --staged | --since <ref> [--affected] | --full] [--kind <list>] [--tests-on-red-guards]",
		Short: "run the project's format, lint, typecheck and test checks",
		Long: `Run the commands in the checks key of .gx/config.json (or the old
.gx/checks.json, or the checks key of the project's project.json) on the files
changed against HEAD plus untracked files, and print one line per kind plus the
path of the summary and logs.

In a clean ralph-loop ticket worktree the default is --since <merge-base with
the epic branch>, so a run after committing still has files to check.

--staged selects the staged files, --since <ref> the files changed in
<ref>...HEAD, --full runs each kind's full command on every tracked file. They
exclude each other. --kind format,lint runs only the named kinds.

--affected --since <ref> selects files as --since does and prints an "affected:"
line. A test kind with an "affected" command runs it on the --since files under
the shared lock. A test kind without one, or with a custom "changed" command
and none, falls back to its full command on every tracked file and prints the
reason. A Go module at the root and vitest packages have affected defaults;
other languages need an "affected" command or fall back. The other kinds stay
on the --since files. --affected needs --since and excludes --staged and --full.

--auto is the run the project's verify toggle asks for: with affected-verify
"affected" (project.json, else the key of .gx/config.json) it runs
--affected --since <ref>, otherwise --full. On a ralph-loop ticket branch <ref>
is the head of the epic's last passing --auto run, when that head is still an
ancestor of HEAD; otherwise it is the trunk. A plain run never counts. It prints
an "auto:" line naming the choice, the baseline and where it came from. --auto excludes --staged, --since, --affected
and --full.

Every run of the test kind holds the check lock shared, and at most two runs
hold it shared at once; a --full run and a fallback run hold it exclusive and
wait for the others.

format always runs first, then the other kinds in parallel. Changed (the
default) and --since runs also finish guards and lint before they start the rest:
when either fails, test is skipped ("guards failed", or "lint failed" when only
lint is red), typecheck still runs, and the exit code is 1. --staged and --full do
not wait for them. --tests-on-red-guards runs test although guards or lint fail;
the run still exits 1. The ticket finish gate refuses a failed run that skipped
test for either reason.

A built-in "filesize" check fails a run when a file a commit would hold is over
1,000,000 bytes. Every mode sizes the staged files as staged. The changed
(default) run also sizes changed and untracked files (not ignored ones) in the
worktree, and --since the files it selects as committed in HEAD. --staged and
--full size staged files only. --kind skips the check. The "large-files" key
changes it: {"max-bytes": <n>, "allow": ["<glob>"]}.

An entry may set "always": a list of commands that also run in every changed,
staged and --since run (not --full, which covers them). An item is a command
string (runs every time) or {"command", "files"}, which runs only when a changed
file matches one of the globs ("**" crosses directories). A malformed list exits 2.

The test entry may set "limits": {"suite": "4m", "slow": "20s", "hang": "60s"}.
"slow" is one duration or a map by tool ("go", "vitest", "playwright"); a
missing key turns that limit off. A malformed duration or an unknown key exits 2.
"suite" fails a --full run whose test command takes longer. Changed, staged and
--since runs ignore it. When the 1-minute load average per core is above
1.5 (check.HighLoadPerCore) it only warns and the run keeps exit 0.

The test kind re-runs each failing test once, alone (at most 10 failing tests).
A test that then passes is a flake: it prints as a warning, the kind passes and
the record leaves it out of the failed tests. A test that fails again fails the run.

--full first prints the load average, the busiest process and the orphan fixture
process count. Above the load threshold it warns and runs on; with --require-quiet
it exits 2 without running any kind. --require-quiet acts on a full run (--full, or
a --affected run that fell back); without either it exits 2.

Exit 0 pass, 1 fail, 2 gx could not run, 3 no applicable checks. gx cannot run
when it cannot resolve the repo's project (a config that does not load, an unset
ticket store path, an unreadable project file): no check runs and nothing is
recorded. A repo that is not registered is not such a failure.

` + selfbuild.Help,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runCheck(c, d, check.Options{TestsOnRedGuards: testsOnRed, OnLockWait: check.LockStamp(lockStamp)}, staged, full, affected, auto, requireQuiet, since, kinds)
		},
	}
	cmd.Flags().StringVar(&lockStamp, "lock-stamp", "", "write the check lock wait state to this file (used by the scheduler)")
	_ = cmd.Flags().MarkHidden("lock-stamp")
	cmd.Flags().BoolVar(&staged, "staged", false, "check the staged files")
	cmd.Flags().StringVar(&since, "since", "", "check the files changed in <ref>...HEAD")
	cmd.Flags().BoolVar(&full, "full", false, "run the full command on every tracked file")
	cmd.Flags().BoolVar(&affected, "affected", false, "with --since, test the affected packages (falls back to the full test command)")
	cmd.Flags().BoolVar(&auto, "auto", false, "run what the project's affected-verify toggle asks for: --affected --since <last passing auto run of the epic, else trunk>, else --full")
	cmd.Flags().BoolVar(&requireQuiet, "require-quiet", false, "with --full or a full --affected run, exit 2 before running when the machine is loaded")
	cmd.Flags().StringVar(&kinds, "kind", "", "comma-separated kinds to run (default: all)")
	cmd.Flags().BoolVar(&testsOnRed, "tests-on-red-guards", false, "run test although guards or lint fail")
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return checkUsageError(c, err.Error())
	})
	return cmd
}

// checkUsageError prints one line and exits 2, so exit 1 keeps meaning "a
// check failed".
func checkUsageError(c *cobra.Command, msg string) error {
	fmt.Fprintf(c.OutOrStdout(), "check: %s\n", msg)
	return &cmdbase.ExitError{Code: check.ExitCantRun}
}

func runCheck(c *cobra.Command, d Deps, opts check.Options, staged, full, affected, auto, requireQuiet bool, since, kinds string) error {
	if auto {
		if staged || full || affected || since != "" {
			return checkUsageError(c, "--auto, --staged, --since, --affected and --full exclude each other")
		}
		dir, err := d.Getwd()
		if err != nil {
			return err
		}
		pick, err := autoPick(d, dir)
		if err != nil {
			return checkUsageError(c, err.Error())
		}
		fmt.Fprintf(c.OutOrStdout(), "auto: %s\n", pick.line)
		full, affected, since = pick.full, pick.affected, pick.since
		opts.Auto = true
	}
	if affected && (staged || full) {
		return checkUsageError(c, "--affected, --staged and --full exclude each other")
	}
	if affected && since == "" {
		return checkUsageError(c, "--affected needs --since <ref>")
	}
	opts.Affected = affected
	modes := 0
	if staged {
		opts.Mode = check.ModeStaged
		modes++
	}
	if since != "" {
		opts.Mode, opts.Since = check.ModeSince, since
		modes++
	}
	if full {
		opts.Mode = check.ModeFull
		modes++
	}
	if modes > 1 {
		return checkUsageError(c, "--staged, --since and --full exclude each other")
	}
	if requireQuiet && !full && !affected {
		return checkUsageError(c, "--require-quiet needs --full or --affected")
	}
	if kinds != "" {
		opts.Kinds = strings.Split(kinds, ",")
	}
	dir, err := d.Getwd()
	if err != nil {
		return err
	}
	opts.Dir = dir
	// Resolved before anything runs: a record filed under a guessed name is one
	// the finish gate never reads.
	project, err := check.ResolveProject(d.Dirs(), dir)
	if err != nil {
		return checkUsageError(c, err.Error())
	}
	opts.ProjectFor = func(string) string { return project }
	if modes == 0 {
		opts.Mode, opts.Since = ticketBaseDefault(dir)
	}
	opts.Env = d.Env.Env
	opts.Wait = c.ErrOrStderr()
	opts.Progress = c.OutOrStdout()
	opts.LoadAvg = d.LoadAvg
	if opts.DataDir, err = d.Dirs().DataDir(); err != nil {
		return err
	}
	if opts.StateDir, err = d.Dirs().StateDir(); err != nil {
		return err
	}
	opts.ProjectChecks = func() (json.RawMessage, error) { return ProjectChecks(d.Dirs(), dir) }
	if cfg, err := d.Dirs().Load(); err == nil {
		opts.TicketStore = cfg.TicketStore.Path
	}

	preflight := func() string {
		sample := d.Machine
		if sample == nil {
			sample = func() check.Machine {
				var tmp string
				if d.Getenv != nil {
					tmp = d.Getenv("TMPDIR")
				}
				return check.SampleMachine(tmp, d.Env.Env)
			}
		}
		return check.Preflight(c.OutOrStdout(), sample(), requireQuiet)
	}
	if full {
		if msg := preflight(); msg != "" {
			return checkUsageError(c, msg)
		}
	}
	// A fallback run is known full only inside Run, so it calls this itself.
	if affected {
		opts.OnFull = preflight
	}
	if d.Getenv != nil {
		check.SweepOrphansNow(c.OutOrStdout(), d.Getenv("TMPDIR"), d.Env.Env)
	}
	res, err := check.Run(opts)
	if err != nil {
		return checkUsageError(c, err.Error())
	}
	fmt.Fprint(c.OutOrStdout(), res.Render())
	if res.Exit != check.ExitPass {
		return &cmdbase.ExitError{Code: res.Exit}
	}
	return nil
}

// ticketBaseDefault makes a bare `gx check` in a clean ticket worktree check
// the files changed since the epic branch, so a run after committing still
// has files. Anywhere else it returns the zero mode (the changed-files default).
func ticketBaseDefault(dir string) (check.Mode, string) {
	branch, err := git.CurrentBranch(dir)
	if err != nil {
		return 0, ""
	}
	epic, _, ok := ticketgit.ParseIterationBranch(branch)
	if !ok {
		return 0, ""
	}
	if dirty, err := git.UncommittedPaths(dir); err != nil || len(dirty) > 0 {
		return 0, ""
	}
	base, err := git.MergeBase(dir, "HEAD", epic)
	if err != nil {
		return 0, ""
	}
	return check.ModeSince, base
}

// ProjectChecks is the checks key of the ticket store's project.json for the
// repo at dir. An unregistered repo has none.
func ProjectChecks(dirs config.Dirs, dir string) (json.RawMessage, error) {
	projectDir, err := tickets.RootForDirs(dirs, dir)
	if errors.Is(err, tickets.ErrNoProject) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil {
		return nil, err
	}
	return pf.Checks, nil
}

type autoChoice struct {
	full, affected bool
	since          string
	line           string
}

// autoPick reads the affected-verify toggle for the repo at dir (project.json,
// else the repo's .gx/config.json, else full) and turns it into a run.
func autoPick(d Deps, dir string) (autoChoice, error) {
	repo, err := git.FindRepo(dir)
	if err != nil {
		return autoChoice{}, fmt.Errorf("--auto: not inside a git repo: %w", err)
	}
	var pf config.ProjectFile
	source := ""
	if projectDir, err := tickets.RootForDirs(d.Dirs(), repo.Root); err == nil {
		pf, err = config.ReadProjectFile(projectDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return autoChoice{}, err
		}
		if pf.AffectedVerify != nil {
			source = "project.json"
		}
	} else if !errors.Is(err, tickets.ErrNoProject) {
		return autoChoice{}, err
	}
	toggle, err := check.EffectiveAffectedVerify(repo.Root, pf)
	if err != nil {
		return autoChoice{}, err
	}
	if source == "" {
		source = check.MainConfigPath
		if v, _ := check.AffectedVerifyAt(repo.Root); v == "" {
			source = "default"
		}
	}
	if toggle != "affected" {
		return autoChoice{full: true, line: "full (" + source + ")"}, nil
	}
	cfg, err := d.Dirs().Load()
	if err != nil {
		return autoChoice{}, err
	}
	trunk, err := ticketgit.TrunkIn(cfg.TicketStore.Path, dir)
	if err != nil {
		return autoChoice{}, fmt.Errorf("--auto: %w", err)
	}
	if _, _, ok := ticketgit.ParseIterationBranch(currentBranch(dir)); !ok {
		return autoChoice{affected: true, since: trunk, line: fmt.Sprintf("affected since %s (%s)", trunk, source)}, nil
	}
	if head := lastAutoBaseline(d, dir); head != "" {
		return autoChoice{affected: true, since: head, line: fmt.Sprintf("affected since %s (last passing auto run; %s)", head, source)}, nil
	}
	return autoChoice{affected: true, since: trunk, line: fmt.Sprintf("affected since %s (no earlier passing auto run; %s)", trunk, source)}, nil
}

func currentBranch(dir string) string {
	b, _ := git.CurrentBranch(dir)
	return b
}

// lastAutoBaseline is the Head of the newest passing --auto run of the epic of
// dir's branch whose head is an ancestor of HEAD; empty when there is none. A
// record file that cannot be read counts as none: it must not fail the run.
func lastAutoBaseline(d Deps, dir string) string {
	epic, _, ok := ticketgit.ParseIterationBranch(currentBranch(dir))
	if !ok {
		return ""
	}
	data, err := d.Dirs().DataDir()
	if err != nil {
		return ""
	}
	recs, err := check.ReadRecords(data, check.ProjectForDirs(d.Dirs(), dir))
	if err != nil {
		return ""
	}
	for _, r := range check.LastPassingAuto(recs, epic) {
		if anc, err := git.IsAncestor(dir, r.Head, "HEAD"); err == nil && anc {
			return r.Head
		}
	}
	return ""
}
