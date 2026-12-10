package fakebin

import (
	"fmt"
	"io"
	"os/exec"

	"github.com/elentok/gx/brief/childproc"
)

// BuildWeb builds the bundle before gx embeds it.
func BuildWeb(dir string, status io.Writer, stop <-chan struct{}) error {
	// Run the target directly because the installed gx can be stale and brief.Run writes to real state.
	cmd := exec.Command("make", "web-build")
	cmd.Dir = dir
	cmd.Env = cmd.Environ()
	if err := childproc.RunQuiet(cmd, "make web-build", stop); err != nil {
		return err
	}
	_, err := fmt.Fprintln(status, "web UI built")
	return err
}
