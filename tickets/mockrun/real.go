package mockrun

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/elentok/gx/brief/pathenv"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/procgroup"
)

// Real is the Deps of a real run; log takes the install and build output.
func Real(env []string, log io.Writer) Deps {
	return Deps{
		Prepare: func(ctx context.Context, root string) error {
			web := filepath.Join(root, "webui")
			if err := pnpm(ctx, env, web, log, "install", "--frozen-lockfile"); err != nil {
				return err
			}
			// After the install: the preflight wants the dependencies in place.
			if err := mockcapture.Preflight(env, root); err != nil {
				return err
			}
			return pnpm(ctx, env, web, log, "run", "build")
		},
		Start:   mockcapture.StartGxFixture,
		Compare: mockcapture.CompareState,
	}
}

func pnpm(ctx context.Context, env []string, dir string, log io.Writer, args ...string) error {
	path, err := pathenv.LookPath(env, "pnpm")
	if err != nil {
		return fmt.Errorf("pnpm not found on PATH: %w", err)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, log, log
	// pnpm's scripts are its children: stop the whole group.
	procgroup.Configure(cmd)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pnpm %v in %s: %w", args, dir, err)
	}
	return nil
}
