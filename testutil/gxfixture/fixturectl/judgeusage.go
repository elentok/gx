package fixturectl

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/usageseed"
)

// JudgeUsage is the `judge-usage` subcommand: it rewrites the named usage
// sources of a running fixture.
func JudgeUsage(target string, raw []string) error {
	// Before the lookup, so a bad value fails without waiting for a fixture.
	if _, err := usageseed.Parse(raw); err != nil {
		return err
	}
	return withFixture("seed judge usage in", target, func(info output.Output) error {
		return setJudgeUsage(info, raw, time.Now(), os.Stdout)
	})
}

func setJudgeUsage(info output.Output, raw []string, now time.Time, w io.Writer) error {
	values, err := usageseed.Parse(raw)
	if err != nil {
		return err
	}
	if err := usageseed.Write(info.StateDir, values, now); err != nil {
		return err
	}
	restart := "only a fixture started with --shape run has a script that does it"
	if info.MigrateDir != "" {
		restart = fmt.Sprintf("%[1]s/server kill && %[1]s/server start", info.MigrateDir)
	}
	_, err = fmt.Fprintf(w, "written; the server reads these files at start only, so restart it: %s\n", restart)
	return err
}
