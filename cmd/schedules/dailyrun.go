package schedules

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdbase"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
)

// newDailyRun is the verb a Daily full check Schedule runs. The scheduler
// starts it in the project checkout, with the Schedule's project and slug.
func newDailyRun(d Deps) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "daily-run <project> <slug>",
		Short: "full check of the trunk tip in a throwaway worktree (run by a Daily full check Schedule)",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			dir, err := d.Getwd()
			if err != nil {
				return err
			}
			stateDir, err := d.Dirs().StateDir()
			if err != nil {
				return err
			}
			self, err := os.Executable()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(ctx(c), os.Interrupt, syscall.SIGTERM)
			defer stop()
			out := c.OutOrStdout()
			code, err := dailyrun.Run(ctx, dailyrun.Options{
				Dir: dir, StateDir: stateDir, Project: args[0], Slug: args[1], OutputLink: output,
				Out: out, Env: d.Env.Env, Now: time.Now,
				OnRed: onRed(d, dir, args[0], args[1], output, time.Now),
				Setup: func(tree string) ([]string, error) {
					return check.LoadSetup(tree, func() (json.RawMessage, error) { return nil, nil })
				},
				Check: func(ctx context.Context, tree string) (int, error) {
					chk := exec.CommandContext(ctx, self, checkArgs(output)...)
					chk.Dir, chk.Env, chk.Stdout, chk.Stderr = tree, d.Env.Env, out, out
					chk.Cancel = func() error { return chk.Process.Signal(syscall.SIGTERM) }
					chk.WaitDelay = 30 * time.Second
					return exitCodeOf(chk.Run())
				},
			})
			if err != nil {
				return err
			}
			if code != 0 {
				return &cmdbase.ExitError{Code: code}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", "", "link to this run's output, stored with a green run")
	return cmd
}

// checkArgs is the child's `gx check` argv. The lock stamp sits beside the
// run's output, where the scheduler reads it to leave the lock wait out of the
// run limit.
func checkArgs(output string) []string {
	args := []string{"check", "--full"}
	if output != "" {
		args = append(args, "--lock-stamp", output+".lock")
	}
	return args
}

// exitCodeOf turns a finished command's error into its exit code; an error
// that is not an exit status stays an error.
func exitCodeOf(err error) (int, error) {
	if code, ok := schedrec.ExitCodeOf(err); ok {
		return code, nil
	}
	return 0, err
}
