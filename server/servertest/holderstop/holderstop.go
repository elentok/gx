// Package holderstop stops the test holders of a sessions root, found in the
// process table.
package holderstop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
)

// StartDelayEnv is a duration (such as "1s") the test holder sleeps for before
// it runs, so a test can end while its holder is still starting.
const StartDelayEnv = "GX_SERVERTEST_HOLDER_START_DELAY"

// Wait bounds how long Stop waits for holder processes to go; past it the rest
// are killed.
const Wait = 10 * time.Second

// Stop stops every test holder (a process run with holderArg) whose --dir is
// under dir and returns once those processes are gone. A holder that is still
// starting does not listen yet, so it is found in the process table, not by its
// socket, and retried until it answers. Only processes serving dir count: tests
// run in parallel.
func Stop(dir, holderArg string) {
	deadline := time.Now().Add(Wait)
	for {
		holders := under(dir, holderArg)
		if len(holders) == 0 {
			return
		}
		if time.Now().After(deadline) {
			for _, h := range holders {
				fmt.Fprintf(os.Stderr, "servertest: killing holder %d that outlived its test cleanup (%s)\n", h.pid, h.dir)
				_ = syscall.Kill(h.pid, syscall.SIGKILL)
			}
			return
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if c, err := holder.DialHolder(filepath.Join(dir, e.Name())); err == nil {
				_ = c.Stop()
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type running struct {
	pid int
	dir string
}

// under lists the live test holders whose --dir is under dir.
func under(dir, holderArg string) []running {
	ps := exec.Command("ps", "-axo", "pid=,stat=,command=")
	ps.Env = os.Environ()
	out, err := ps.Output()
	if err != nil {
		return nil
	}
	flagPrefix := " --dir " + dir + string(filepath.Separator)
	var found []running
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.HasPrefix(fields[1], "Z") {
			continue
		}
		cmd := strings.Join(fields[2:], " ")
		_, after, ok := strings.Cut(cmd, flagPrefix)
		if !ok || !strings.Contains(cmd, " "+holderArg+" ") {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid == os.Getpid() {
			continue
		}
		served, _, _ := strings.Cut(after, " ")
		found = append(found, running{pid: pid, dir: filepath.Join(dir, served)})
	}
	return found
}
