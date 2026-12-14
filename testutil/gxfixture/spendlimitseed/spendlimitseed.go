// Package spendlimitseed wires gxfixture's spend-limit scenario: a machine
// behind a gateway, where `claude -p /usage` prints a Spend limit line and no
// usage report. It holds the shapes, the gateway texts, the control file and
// the gx spend ledger, apart from package main to keep that under its size
// limit.
package spendlimitseed

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/readfake"
)

// Shapes are the --shape values of the spend-limit scenario; the first is the
// default.
var Shapes = append([]string{"low", "hold", "past-reset", "no-period", "no-limit", RefusedShape, HistoryShape}, GatewayShapes...)

// RefusedShape is the shape with a refused Claude session; see RefusedPostStart.
const RefusedShape = "refused"

// GxSpendToday is the gx spend every shape starts with.
const GxSpendToday = 4.82

// resetLayout is the gateway's form. It always carries the year: a past reset
// without one could be read as next year.
const resetLayout = "Jan 2, 2006 at 3pm (UTC)"

// Text is the gateway's answer for a shape. The reset is computed from now,
// truncated to the hour, and printed in UTC.
func Text(shape string, now time.Time) string {
	if g, ok := gateways[shape]; ok {
		return g.text(now)
	}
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
	if err := seedHistory(stateDir, shape, now); err != nil {
		return nil, nil, err
	}
	if err := seedRecords(stateDir, root, shape, now); err != nil {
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
	env = append(env, readfake.ControlEnv+"="+out.ControlFile, readfake.LaunchLogEnv+"="+out.LaunchLog)
	if shape == RefusedShape {
		out.PromptLog, out.RefuseFile = filepath.Join(root, "prompts.jsonl"), filepath.Join(root, "refuse")
		env = append(env, agentfake.TUIPromptLogEnv+"="+out.PromptLog, agentfake.TUIRefuseFileEnv+"="+out.RefuseFile)
	}
	return env, out, nil
}

// RefusedPostStart seeds the refused shape: a reading below the limit, both
// epics queued so the first session is refused and the second waits on the
// hold, then a reading at the limit. "More room" is measured against the
// numbers stored when the hold began, so the order matters.
func RefusedPostStart(e output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	control := filepath.Join(e.Root, "readfake-control.json")
	write := func(shape string) error {
		c := readfake.Control{Claude: readfake.Provider{Mode: readfake.ModeGateway, Text: Text(shape, time.Now())}}
		if err := readfake.WriteControl(control, c); err != nil {
			return err
		}
		if out, err := e.Gx(e.Repo, "usage", "refresh"); err != nil {
			return fmt.Errorf("usage refresh: %w: %s", err, out)
		}
		return nil
	}
	if err := write("low"); err != nil {
		return nil, err
	}
	for _, epic := range []string{"demo:limited-epic", "demo:waiting-epic"} {
		if out, err := e.Gx(e.Repo, "server", "queue", "add", epic); err != nil {
			return nil, fmt.Errorf("queue add %s: %w: %s", epic, err, out)
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		out, _ := e.Gx(e.Repo, "server", "tickets", "explain", "demo:waiting-epic/01")
		if strings.Contains(string(out), "rate-limited") {
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("demo:waiting-epic/01 never showed rate-limited:\n%s", out)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, write("hold")
}
