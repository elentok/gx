package mockrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/elentok/gx/brief"
)

// Logged is Real for a command: install and build output goes to a new log in
// the `gx brief` log folder under dataDir, and out gets the log's path and, for
// a failed step, its error lines.
func Logged(env []string, dataDir string, out io.Writer) Deps {
	d := Real(env, io.Discard)
	d.Prepare = func(ctx context.Context, root string) error {
		dir, now := filepath.Join(dataDir, "brief"), time.Now()
		log, path, err := brief.CreateLog(dir, now.UTC().Format("20060102T150405.000000000")+"-mock-web-build")
		if err != nil {
			return fmt.Errorf("cannot create the web build log: %w", err)
		}
		defer log.Close()
		brief.Sweep(dir, now)
		fmt.Fprintf(out, "web build log: %s\n", path)
		err = Real(env, log).Prepare(ctx, root)
		if step := (stepError{}); errors.As(err, &step) {
			brief.WebBuild{}.Report(out, step.output, path)
		}
		return err
	}
	return d
}
