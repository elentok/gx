// Package dailyrun is the verb a Daily full check Schedule runs: a full check
// of the trunk tip in a throwaway worktree, skipped while the tip is the last
// green commit.
package dailyrun

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/elentok/gx/git"
)

const (
	// ExitGreen and ExitRed are the verb's exit codes for a finished check.
	ExitGreen = 0
	ExitRed   = 1
	// SkipExitCode means the trunk has not changed since the last green run.
	// The scheduler turns it into a Skipped row for a Daily full check only.
	SkipExitCode = 10
)

// Options is one verb run.
type Options struct {
	// Dir is the project checkout; Ref is the trunk ref (empty: the default branch).
	Dir, Ref string
	// StateDir holds the record and the worktree.
	StateDir string
	Project  string
	Slug     string
	// OutputLink is stored with a green run.
	OutputLink string
	Out        io.Writer
	// Env is the environment of the setup commands.
	Env []string
	Now func() time.Time
	// Setup lists the check config's setup commands for the worktree.
	Setup func(dir string) ([]string, error)
	// Check runs the full check in dir, which takes the Check lock exclusive,
	// and returns its exit code.
	Check func(ctx context.Context, dir string) (int, error)
	// OnRed runs after a red check is stored, while the worktree still exists:
	// it reruns the failing tests there and files the ticket.
	// prev is the Schedule's record from before this run.
	OnRed func(ctx context.Context, tip string, prev Record) error
}

// Run does the steps of the verb and returns the exit code to use. An error
// means the run neither passed nor failed (a timeout, an interrupt, a git
// failure); it stores nothing.
func Run(ctx context.Context, o Options) (int, error) {
	top, tip, same, err := trunkTip(o.Dir, o.Ref, o.StateDir, o.Project, o.Slug)
	if err != nil {
		return ExitRed, err
	}
	rec, err := ReadRecord(o.StateDir, o.Project, o.Slug)
	if err != nil {
		return ExitRed, err
	}
	if same {
		short, err := git.ShortHash(top, tip)
		if err != nil {
			return ExitRed, err
		}
		fmt.Fprintf(o.Out, "Trunk has not changed since the last green run (%s).\n", short)
		return SkipExitCode, nil
	}

	tree := treePath(o.StateDir, o.Project, o.Slug)
	removeTree(top, tree) // a killed earlier run may have left it
	if err := os.MkdirAll(filepath.Dir(tree), 0o700); err != nil {
		return ExitRed, err
	}
	if err := git.AddScratchWorktree(top, tree, tip); err != nil {
		return ExitRed, err
	}
	defer removeTree(top, tree)

	green, err := o.runIn(ctx, tree)
	if err != nil {
		return ExitRed, err
	}
	now := o.Now()
	prev := rec
	if green {
		rec.LastGreenCommit, rec.LastGreenAt, rec.OutputLink = tip, now, o.OutputLink
	} else {
		rec.LastRedAt = now
	}
	if err := WriteRecord(o.StateDir, o.Project, o.Slug, rec); err != nil {
		return ExitRed, err
	}
	if green {
		return ExitGreen, nil
	}
	if o.OnRed != nil {
		if err := o.OnRed(ctx, tip, prev); err != nil {
			fmt.Fprintf(o.Out, "could not file the red-run ticket: %v\n", err)
		}
	}
	return ExitRed, nil
}

// runIn runs the setup commands, then the full check. A cancelled context is
// an error, never a red run.
func (o Options) runIn(ctx context.Context, tree string) (bool, error) {
	setup, err := o.Setup(tree)
	if err != nil {
		return false, err
	}
	for _, command := range setup {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = tree, o.Env, o.Out, o.Out
		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			fmt.Fprintf(o.Out, "setup command failed: %s: %v\n", command, err)
			return false, nil
		}
	}
	code, err := o.Check(ctx, tree)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return code == 0, err
}

// removeTree deletes the worktree and its git entry, whatever state it is in.
func removeTree(top, tree string) {
	_ = git.RemoveWorktree(git.Repo{Root: top}, tree, true)
	_ = os.RemoveAll(tree)
	_, _, _ = git.Run(top, nil, "worktree", "prune")
}
