// Package spendlimitseed wires gxfixture's spend-limit scenario: a machine
// behind a gateway, where `claude -p /usage` prints a Spend limit line and no
// usage report. It holds the shapes, the gateway texts, the control file and
// the gx spend ledger, apart from package main to keep that under its size
// limit.
package spendlimitseed

import (
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/readfake"
)

// Shapes are the --shape values of the spend-limit scenario; the first is the
// default.
var Shapes = []string{"low", "hold", "past-reset", "no-period", "no-limit"}

// GxSpendToday is the gx spend every shape starts with.
const GxSpendToday = 4.82

// resetLayout is the gateway's form. It always carries the year: a past reset
// without one could be read as next year.
const resetLayout = "Jan 2, 2006 at 3pm (UTC)"

// Text is the gateway's answer for a shape. The reset is computed from now,
// truncated to the hour, and printed in UTC.
func Text(shape string, now time.Time) string {
	reset := func(days int) string {
		return now.AddDate(0, 0, days).Truncate(time.Hour).UTC().Format(resetLayout)
	}
	switch shape {
	case "hold":
		return "Spend limit: $250.00 / $250.00 spent this month (100%) · resets " + reset(12)
	case "past-reset":
		return "Spend limit: $215.13 / $250.00 spent this month (86%) · resets " + reset(-1)
	case "no-period":
		return "Spend limit: $215.13 / $250.00 spent (86%)"
	case "no-limit":
		return "Spend (UTC): $4.82 today · $20.00 this week · $60.00 this month"
	default:
		return "Spend limit: $215.13 / $250.00 spent this month (86%) · resets " + reset(12)
	}
}

// BuildFakes builds the scripted claude straight to root/bin/claude and returns
// its path. No codex is built: it stays off PATH.
func BuildFakes(root string, build func(given, out, pkg string) (string, error)) (string, error) {
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		return "", err
	}
	return build("", filepath.Join(root, "bin", "claude"), "github.com/elentok/gx/testutil/gxfixture/spendlimitseed/cmd/claude")
}

// Seed writes the control file and the gx spend ledger, and returns env with
// the fakes' part added and the paths to print.
func Seed(stateDir, root, shape string, env []string) ([]string, *output.LimitsTimedOutput, error) {
	now := time.Now()
	if err := budget.SeedLedger(stateDir, map[string]float64{now.Format(time.DateOnly): GxSpendToday}); err != nil {
		return nil, nil, err
	}
	out := &output.LimitsTimedOutput{
		ControlFile: filepath.Join(root, "readfake-control.json"),
		LaunchLog:   filepath.Join(root, "readfake-launches.jsonl"),
	}
	control := readfake.Control{Claude: readfake.Provider{Mode: readfake.ModeGateway, Text: Text(shape, now)}}
	if err := readfake.WriteControl(out.ControlFile, control); err != nil {
		return nil, nil, err
	}
	return append(env, readfake.ControlEnv+"="+out.ControlFile, readfake.LaunchLogEnv+"="+out.LaunchLog), out, nil
}
