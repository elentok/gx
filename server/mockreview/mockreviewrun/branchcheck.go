package mockreviewrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/elentok/gx/brief/childproc"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"
)

// Branch checks a gx checkout with the gx built from it: the branch under review
// may change the checker, which the installed gx does not have yet.
type Branch struct {
	// Delegation builds the checkout; nil always checks in process.
	Delegation *selfbuild.Delegation
	StateDir   string
	Log        *slog.Logger
	// InProcess checks every other project, and a checkout whose build cannot.
	InProcess CheckFunc
}

// Check is a CheckFunc.
func (b Branch) Check(
	ctx context.Context, e tickets.Epic, browser mockcapture.Browser, out io.Writer, deps mockrun.Deps,
) mockreview.Result {
	result, err := b.built(ctx, e.Path, browser)
	// A stop is no reason to check again.
	if ctx.Err() != nil {
		return mockreview.Result{Outcome: mockreview.CannotRun, Cause: ctx.Err()}
	}
	if result != nil {
		return *result
	}
	if err != nil {
		b.Log.Warn("mock review: the branch's gx cannot check, using this gx", "epic", e.Path, "err", err)
	}
	return b.InProcess(ctx, e, browser, out, deps)
}

// built is the answer of the checkout's build. Both are nil when there is no
// build to ask.
func (b Branch) built(ctx context.Context, epicPath string, browser mockcapture.Browser) (*mockreview.Result, error) {
	if b.Delegation == nil {
		return nil, nil
	}
	delegation := *b.Delegation
	if delegation.Build == nil {
		delegation.Build = selfbuild.GoBuildContext(ctx, browser.Env)
	}
	build := delegation.Prepare(browser.Dir, b.StateDir, browser.Env)
	defer build.Close()
	if build.Binary == "" {
		return nil, build.Err
	}
	dir, err := os.MkdirTemp("", "gx-mock-review-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	// A file, not a pipe: a process the check leaves behind cannot hold the wait.
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		return nil, err
	}
	defer stderr.Close()
	resultFile := filepath.Join(dir, "result.json")
	cmd := exec.Command(build.Binary, mockreview.ChildArgs(epicPath, browser.Dir, resultFile)...)
	cmd.Dir, cmd.Env, cmd.Stderr = browser.Dir, build.Env, stderr
	runErr := childproc.RunForwardingSignals(cmd, ctx.Done())
	result, err := mockreview.ReadResult(resultFile)
	if err == nil {
		return &result, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		err = errors.New("no result")
	}
	said, _ := os.ReadFile(stderr.Name())
	return nil, fmt.Errorf("%w (%v): %s", err, runErr, selfbuild.OneLine(string(said[max(0, len(said)-2000):])))
}
