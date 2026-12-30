package disk

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/dustin/go-humanize"

	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/wire"
)

const (
	// NoticeDiskClean is the notify kind for the end of an automatic clean.
	NoticeDiskClean = "disk-clean"

	// defaultCleanTimeout is a constant, not a setting: the spec does not make it one.
	defaultCleanTimeout = 10 * time.Minute
)

// cleanCmd is one cleanup command of a disk and the directory it runs in.
type cleanCmd struct {
	argv []string
	dir  string
}

func (c cleanCmd) String() string { return strings.Join(c.argv, " ") }

// cleanEnd describes how a clean ended. failed names the first
// failed command; empty means every command succeeded. noWork means there was
// no command to run. stopped means the server stopped first: the clean ends
// with no notice and no outcome.
type cleanEnd struct {
	failed  string
	noWork  bool
	stopped bool
}

// workEnd is how a clean ended once runCleanWork returned failed.
func (s *Disk) workEnd(failed string, noWork bool) cleanEnd {
	if s.stop.Err() != nil {
		return cleanEnd{stopped: true}
	}
	return cleanEnd{failed: failed, noWork: noWork}
}

// cleanWork is the distinct (argv, repo) pairs of every project that watches
// the disk and has a cleanup command, in a stable order. It reads the settings
// and project files now, so a reload applies to the next clean.
func (s *Disk) cleanWork(projects []string) []cleanCmd {
	base := config.Config{DiskSpace: s.settings.Load().DiskSpace}
	var work []cleanCmd
	seen := map[string]bool{}
	for _, name := range projects {
		dir, err := s.projects.Dir(name)
		if err != nil {
			continue
		}
		pf, err := config.ReadProjectFile(dir)
		if err != nil || pf.Repo == nil {
			continue
		}
		argv := base.WithProject(pf).DiskSpace.CleanupCommand
		if len(argv) == 0 {
			continue
		}
		c := cleanCmd{argv: slices.Clone(argv), dir: *pf.Repo}
		if key := c.dir + "\x00" + strings.Join(c.argv, "\x00"); !seen[key] {
			seen[key] = true
			work = append(work, c)
		}
	}
	slices.SortFunc(work, func(a, b cleanCmd) int {
		return strings.Compare(a.dir+"\x00"+a.String(), b.dir+"\x00"+b.String())
	})
	return work
}

// startClean runs the disk's cleanup work in the background. The caller has
// marked the clean spent and running. A disk with no work ends at once with a
// notice that says so.
func (s *Disk) startClean(id, probe string, projects []string) {
	work := s.cleanWork(projects)
	if len(work) == 0 {
		s.sweepLeftovers()
		s.endClean(id, probe, cleanEnd{noWork: true})
		return
	}
	s.guards.GoSettle(func() {
		s.endClean(id, probe, s.workEnd(s.runCleanWork(s.stop, id, work, noWait), false))
	})
}

// noWait is the onWait of a clean whose caller does not track the Check lock wait.
func noWait(bool) {}

// runCleanWork runs every command, each under its own time limit, and returns
// the first failed command ("" when none failed).
// onWait gets true when the Check lock wait starts and false when it ends.
// runCtx and the server's stop end the Check lock wait, the gate wait and the
// commands. A clean cut short by the stop returns "" and logs no failure.
func (s *Disk) runCleanWork(runCtx context.Context, id string, work []cleanCmd, onWait func(waiting bool)) (failed string) {
	runCtx, cancelRun := context.WithCancel(runCtx)
	defer cancelRun()
	defer context.AfterFunc(s.stop, cancelRun)()
	limit := s.cfg.CleanupTimeout
	if limit <= 0 {
		limit = defaultCleanTimeout
	}
	run := s.cfg.CleanupRunner
	if run == nil {
		run = RunCleanupCommand
	}
	if slices.ContainsFunc(work, cleanCmd.cleansGoCache) {
		// Check lock first, then the gate: a full run that holds the lock still
		// needs a second Go build, which only the gate would block.
		defer s.waitForCheckLock(s.stop, id, onWait)()
		if s.stop.Err() != nil {
			return ""
		}
	}
	if len(work) > 0 {
		// The gate wraps whatever the commands are, so a custom command waits too.
		gate := gocachegate.Deps{Cap: s.cfg.CacheGateCap, Scan: s.cfg.CacheGateScan, Logf: func(format string, args ...any) {
			s.log.Info(fmt.Sprintf(format, args...))
		}}
		release, capPassed, err := gate.WaitExclusive(runCtx, s.cfg.StateDir)
		defer release()
		if s.stop.Err() != nil {
			return ""
		}
		if err != nil {
			s.log.Warn("disk clean runs ungated", "err", err)
		}
		if capPassed {
			s.log.Warn("disk clean went ahead after the build wait cap")
		}
	}
	s.sweepLeftovers()
	for _, c := range work {
		ctx, cancel := context.WithTimeout(runCtx, limit)
		out, err := run(ctx, c.argv, c.dir)
		timedOut := ctx.Err() != nil
		cancel()
		if err == nil {
			continue
		}
		if s.stop.Err() != nil {
			return ""
		}
		code := "timed out"
		if !timedOut {
			code = "error: " + err.Error()
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = fmt.Sprintf("exit code %d", exit.ExitCode())
			}
		}
		s.log.Warn("disk cleanup command failed", "command", c.String(), "dir", c.dir, "result", code,
			"output", deps.OutputTail(out))
		if failed == "" {
			failed = c.String()
		}
	}
	return failed
}

// cleansGoCache reports whether the command runs `go clean -cache`.
func (c cleanCmd) cleansGoCache() bool {
	s := c.String()
	return strings.Contains(s, "go clean") && strings.Contains(s, "-cache")
}

// waitForCheckLock takes the intent lock and then the exclusive Check lock,
// with no limit. Dispatch is not held while it waits. One notice goes out when
// the wait passes the threshold. ctx ends the wait; no lock is held then. The
// returned func releases the lock.
func (s *Disk) waitForCheckLock(ctx context.Context, id string, onWait func(waiting bool)) (release func()) {
	after := s.cfg.CheckLockNoticeAfter
	if after <= 0 {
		after = 30 * time.Minute
	}
	onWait(true)
	s.setLockWait(id, true)
	timer := time.AfterFunc(after, func() {
		s.chat.Notice(notify.ServerNotice{Kind: NoticeDiskClean, Emoji: "🧹", Title: "disk clean is waiting for a test run",
			Detail: "The clean waits for the Check lock for over " + after.String() + "; it runs when the test run ends."})
	})
	// The flock call cannot be cancelled, so it runs on: whoever gets the lock
	// after the wait was given up releases it at once.
	type acquired struct {
		lock *checklock.FullLock
		err  error
	}
	got := make(chan acquired, 1)
	go func() {
		lock, err := checklock.AcquireFullLock(s.cfg.StateDir, "", checklock.LockExclusive, nil)
		got <- acquired{lock, err}
	}()
	var a acquired
	select {
	case a = <-got:
	case <-ctx.Done():
		go func() {
			if late := <-got; late.err == nil {
				late.lock.Release()
			}
		}()
		a.err = ctx.Err()
	}
	timer.Stop()
	s.setLockWait(id, false)
	onWait(false)
	switch {
	case ctx.Err() != nil && a.lock == nil:
		return func() {}
	case a.err != nil:
		s.log.Warn("disk clean runs without the check lock", "err", a.err)
		return func() {}
	}
	return a.lock.Release
}

// setLockWait marks whether the disk's clean waits for the Check lock.
func (s *Disk) setLockWait(id string, on bool) {
	d := &s.disks
	d.mu.Lock()
	if st := d.disks[id]; st != nil {
		st.lockWait = on
	}
	d.mu.Unlock()
	s.events.Publish(wire.EventDiskWarnChanged, "")
}

// RunCleanupCommand is the default CleanupRunner. It is exported so a test
// whose harness fakes the runner can opt back in to the real one.
func RunCleanupCommand(ctx context.Context, argv []string, dir string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// A killed command's children can keep the output pipe open; don't wait on them.
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

// endClean ends every clean: it reads the disk again and lets observe set the
// hold from that reading. It returns that reading and whether the disk is held.
func (s *Disk) endClean(id, probe string, end cleanEnd) (wire.DiskReading, bool) {
	r, err := s.freeSpace(probe)
	if err != nil {
		s.log.Warn("read free space", "path", probe, "err", err)
		d := &s.disks
		d.mu.Lock()
		r = d.disks[id].reading
		d.mu.Unlock()
	}
	return r, s.observeCleanEnd(r, probe, end)
}

// sendCleanNotice sends the one notice of a clean.
func (s *Disk) sendCleanNotice(disk, outcome string, free uint64, held bool) {
	state := "Dispatch is not held."
	if held {
		state = "Dispatch is held."
	}
	title := "disk clean finished on " + disk
	if strings.HasPrefix(outcome, "failed") {
		title = "disk clean failed on " + disk
	}
	s.chat.Notice(notify.ServerNotice{Kind: NoticeDiskClean, Emoji: "🧹", Title: title,
		Detail: strings.ToUpper(outcome[:min(1, len(outcome))]) + outcome[min(1, len(outcome)):] + "; " + humanize.Bytes(free) + " free now. " + state})
}
