package devbuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/server/wire/ops"
)

// defaultTargetTimeout is long because an empty module cache can make `go list`
// download modules.
const defaultTargetTimeout = 30 * time.Second

// Target is where a Dev build writes, held against what a restart starts. A
// build that writes anywhere else changes nothing a restart picks up, so it is
// refused.
type Target struct {
	// InstallTarget and RestartBinary are unresolved; empty when unknown.
	InstallTarget string
	RestartBinary string
	// Off is zero when Build is allowed.
	Off OffError
}

// OffError is Start's refusal for the install target.
type OffError struct {
	// Code is one of the ops target reasons.
	Code   string
	Reason string
}

func (e *OffError) Error() string { return "devbuild: " + e.Reason }

// Target is the check a read shows: the one of the running build's start, else a
// new one, shared by the reads that arrive while it runs. It is zero without a
// Dev checkout.
func (b *Builder) Target() Target {
	b.mu.Lock()
	running, atStart := b.snap.State == StateRunning, b.target
	b.mu.Unlock()
	if running {
		return atStart
	}
	checkout := b.cfg.Checkout()
	if checkout == "" {
		return Target{}
	}
	v, _, _ := b.checks.Do(checkout, func() (any, error) { return b.checkTarget(checkout), nil })
	return v.(Target)
}

func (b *Builder) checkTarget(checkout string) Target {
	t := Target{RestartBinary: b.cfg.RestartBinary()}
	var err error
	t.InstallTarget, err = b.installTarget(checkout)
	switch {
	case err != nil:
		t.Off = unknownTarget("gx cannot find where make install writes: " + err.Error())
	case t.RestartBinary == "":
		t.Off = unknownTarget("gx cannot find the binary a restart starts.")
	case resolved(t.InstallTarget) != resolved(t.RestartBinary):
		t.Off = OffError{Code: ops.ReasonDevBuildTargetMismatch, Reason: fmt.Sprintf(
			"Build is off. make install writes to %s, but a restart starts %s.", t.InstallTarget, t.RestartBinary)}
	}
	return t
}

func unknownTarget(detail string) OffError {
	return OffError{Code: ops.ReasonDevBuildTargetUnknown, Reason: "Build is off. " + detail}
}

// installTarget asks `go` where an install of checkout writes. Its context is
// the Builder's, not a request's: several reads share one run.
func (b *Builder) installTarget(checkout string) (string, error) {
	path, err := brief.LookPath(b.cfg.Env, "go")
	if err != nil {
		return "", errors.New("go not found")
	}
	ctx, cancel := context.WithTimeout(b.ctx, b.cfg.TargetTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "list", "-find", "-f", "{{.Target}}", ".")
	cmd.Dir = checkout
	cmd.Env = b.cfg.Env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = outputDelay
	fail := func(what string) (string, error) {
		if said := strings.TrimSpace(stderr.String()); said != "" {
			what += ": " + said
		}
		return "", errors.New(what)
	}
	// ErrWaitDelay means go succeeded and a child of it held the pipes.
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fail(fmt.Sprintf("go list took longer than %s", b.cfg.TargetTimeout))
		}
		return fail("go list failed (" + err.Error() + ")")
	}
	switch target := strings.TrimSpace(stdout.String()); {
	case target == "":
		return fail("go list printed no install target")
	case !filepath.IsAbs(target):
		return fail("go list printed a relative path, " + target)
	default:
		return target, nil
	}
}

// resolved is path with its symlinks followed as far as it exists, so a target
// that is not built yet still compares by its folder.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolved(dir), filepath.Base(path))
}
