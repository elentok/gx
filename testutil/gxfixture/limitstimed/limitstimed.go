// Package limitstimed wires gxfixture's limits-timed scenario: the reading fakes,
// the seeded numbers and the server env. It is apart from package main to keep
// that package under its size limit.
package limitstimed

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/readfake"
)

// BuildFakes builds the reading fakes into root and returns the binaries to
// install as claude and codex. An empty codex keeps it off PATH.
func BuildFakes(root, shape string, build func(given, out, pkg string) (string, error)) (claude, codex string, err error) {
	const cmd = "github.com/elentok/gx/testutil/readfake/cmd/"
	if claude, err = build("", filepath.Join(root, "readfake-claude"), cmd+"claude"); err != nil || shape == "no-codex" {
		return claude, "", err
	}
	codex, err = build("", filepath.Join(root, "readfake-codex"), cmd+"codex")
	return claude, codex, err
}

// Seed writes the shape's stored numbers and the fakes' control file, and
// returns env with the server's part added and the paths to print.
func Seed(stateDir, root, shape string, env []string, now time.Time) ([]string, *output.LimitsTimedOutput, error) {
	timed := limitseed.NewTimed(shape, now)
	if !timed.ReadAt.IsZero() {
		if err := limits.SeedState(stateDir, timed.Claude); err != nil {
			return nil, nil, err
		}
		if err := limits.SeedHistory(stateDir, timed.Codex); err != nil {
			return nil, nil, err
		}
		at := timed.ReadAt.Unix()
		if err := limits.SeedReadState(stateDir, limits.ReadState{LastAttempt: at, ClaudeReadAt: at, CodexReadAt: at}); err != nil {
			return nil, nil, err
		}
	}
	out := &output.LimitsTimedOutput{
		ControlFile: filepath.Join(root, "readfake-control.json"),
		LaunchLog:   filepath.Join(root, "readfake-launches.jsonl"),
	}
	if err := readfake.WriteControl(out.ControlFile, timed.Control); err != nil {
		return nil, nil, err
	}
	return append(env,
		readfake.ControlEnv+"="+out.ControlFile,
		readfake.LaunchLogEnv+"="+out.LaunchLog,
		// Short, so the hang shape ends while a flow waits.
		"GX_LIMITS_READ_TIMEOUT=2s",
	), out, nil
}

// AddInterval turns the reading timer on in env: from the flag in any scenario,
// and by default in limits-timed.
func AddInterval(env []string, flag string, timed bool, shape string) ([]string, error) {
	interval := flag
	switch {
	case flag != "":
		if _, err := time.ParseDuration(flag); err != nil {
			return nil, fmt.Errorf("--limits-read-interval: %w", err)
		}
	case !timed:
		return env, nil
	// With no saved attempt a reading is due at once, which would fill the
	// shape that has no number.
	case shape == "no-number":
		interval = "-1s"
	default:
		interval = "30m"
	}
	return append(env, "GX_LIMITS_READ_INTERVAL="+interval), nil
}
