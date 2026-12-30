// Package childproc runs a child process that receives this process's interrupts.
package childproc

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// RunForwardingSignals runs cmd, passing interrupts sent to this process on to
// the child and waiting for it, so the caller can still report on the run.
// Closing stop (may be nil) interrupts the child the same way. `go test` does
// not pass an interrupt on to its test binary, so a stoppable child gets its
// own process group and every signal goes to the whole group.
func RunForwardingSignals(cmd *exec.Cmd, stop <-chan struct{}) error {
	return RunStoppable(cmd, stop, nil)
}

// RunStoppable is RunForwardingSignals with a second way to stop the child:
// closing quit (may be nil) sends it SIGQUIT, which makes a Go binary dump its
// goroutines before it ends.
func RunStoppable(cmd *exec.Cmd, stop, quit <-chan struct{}) error {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)

	grouped := stop != nil || quit != nil
	if grouped {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	send := func(s os.Signal) {
		if sig, ok := s.(syscall.Signal); ok && grouped {
			_ = syscall.Kill(-cmd.Process.Pid, sig)
			return
		}
		_ = cmd.Process.Signal(s)
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				send(s)
			case <-stop:
				send(os.Interrupt)
				stop = nil
			case <-quit:
				send(syscall.SIGQUIT)
				quit = nil
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(done)
	return err
}

// RunQuiet runs cmd without showing its output. On failure the error includes
// the last lines from stdout and stderr.
func RunQuiet(cmd *exec.Cmd, name string, stop <-chan struct{}) error {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := RunForwardingSignals(cmd, stop); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("%s failed: %v\n%s", name, err, strings.Join(lines[max(0, len(lines)-10):], "\n"))
	}
	return nil
}
