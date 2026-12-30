// Package runexec runs a tool's command and watches it for a hang.
package runexec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/elentok/gx/brief/childproc"
	"github.com/elentok/gx/brief/hangwatch"
)

// ExitFail is the exit code of a failed or killed run.
const ExitFail = 1

// EnvOrEmpty returns env as a non-nil slice: a nil Cmd.Env would inherit the
// process's environment, and brief's children get only what the caller gave.
func EnvOrEmpty(env []string) []string {
	return append([]string{}, env...)
}

// Execute runs the command and returns its combined output and exit code. The
// output also goes to logFile as it arrives, so a killed run keeps its partial
// log. A positive hang watches the `go test -json` stream and kills the run
// with SIGQUIT when a test runs longer, so that its goroutines are dumped, and
// appends the hung test as a failed one. Closing interrupt (may be nil)
// interrupts the run.
func Execute(exe string, argv []string, dir string, env []string, logFile io.Writer, hang time.Duration, interrupt <-chan struct{}) (out []byte, exit int, err error) {
	var buf bytes.Buffer
	w := io.MultiWriter(&buf, logFile)
	env = EnvOrEmpty(env)
	var quit <-chan struct{}
	var watcher *hangwatch.Watcher
	if hang > 0 {
		watcher = hangwatch.New(hang)
		done := make(chan struct{})
		defer close(done)
		go watcher.Watch(done)
		quit = watcher.Stop()
		w = io.MultiWriter(w, watcher)
		// The dump has to hold every goroutine, and the last value wins.
		env = append(env, "GOTRACEBACK=all")
	}
	cmd := exec.Command(exe, argv...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = w
	cmd.Stderr = w
	if watcher != nil {
		defer func() {
			if extra := watcher.KilledLines(); extra != nil {
				buf.Write(extra)
				logFile.Write(extra)
				out, exit = buf.Bytes(), ExitFail
			}
		}()
	}
	if err := childproc.RunStoppable(cmd, interrupt, quit); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return nil, 0, fmt.Errorf("cannot run %s: %v", exe, err)
		}
		exit = ee.ExitCode()
		if exit < 0 { // killed by a signal
			exit = ExitFail
		}
	}
	return buf.Bytes(), exit, nil
}
