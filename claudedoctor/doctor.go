// Package claudedoctor holds the one table of named checks that verifies the
// claude features gx's native runners rely on. `gx claude doctor` runs it
// against a real claude; CI runs it against the recorded fixtures in
// testdata/, so the two cannot drift apart.
package claudedoctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
)

type Status string

const (
	Pass Status = "PASS"
	Fail Status = "FAIL"
	Skip Status = "SKIP"
)

// Mode says where a check can run. A Fixture check only reads a recorded
// session, so CI runs it too; a Live check needs a real claude
// process (e.g. process survival) and is skipped against fixtures.
type Mode string

const (
	Fixture Mode = "fixture"
	Live    Mode = "live"
)

type Check struct {
	Runner agentrunner.Choice // headless or pty
	Name   string
	Mode   Mode
	// Session names the canned session whose recording Run reads; "" for none.
	Session   string
	DependsOn []string
	// SkipReason, when set, always skips the check with this detail: a row
	// gx knows it cannot verify yet, kept in the table so it stays visible.
	SkipReason string
	// SkipIf, when it returns a non-empty detail, skips the check with it: a
	// reason known only at run time.
	SkipIf func() string
	Run    func(Input) (detail string, ok bool)
}

// Recording is what one canned session produced: headless stream-json
// events, PTY screen frames, status-file snapshots, each in order, and the
// PTY's raw output bytes.
type Recording struct {
	Events    []json.RawMessage
	Frames    []string
	Snapshots []json.RawMessage
	Raw       []byte
}

type Input struct {
	// Live is set when the recording comes from a real claude run.
	Live          bool
	ClaudeVersion string
	// Env is the KEY=VALUE env the live checks give their children and read
	// HOME from. Empty means no home, not the process env.
	Env []string
	Recording
}

type Result struct {
	Runner agentrunner.Choice `json:"runner"`
	Name   string             `json:"name"`
	Mode   Mode               `json:"mode"`
	Status Status             `json:"status"`
	Detail string             `json:"detail"`
	// Screen is the last non-blank screen of a failed check's session.
	Screen string `json:"screen,omitempty"`
}

// Source supplies what the checks read: recorded fixtures, or a real claude
// when Live is set.
type Source struct {
	Live          bool
	ClaudeVersion string
	Env           []string
	Session       func(name string) (Recording, error)
}

// explicitEnv turns a nil env into an empty one, so harness lookups read no
// home instead of the process env.
func explicitEnv(env []string) []string {
	if env == nil {
		return []string{}
	}
	return env
}

// ErrNoLiveSession is what a live Source returns for a canned session it
// cannot drive against a real claude yet; the check is skipped, not failed.
var ErrNoLiveSession = errors.New("no live driver for this session")

// Table is the doctor's check list, in run order.
var Table = append([]Check{
	{Runner: agentrunner.ChoiceHeadless, Name: "claude-version", Mode: Fixture, Run: checkClaudeVersion},
}, append(headlessChecks, ptyChecks...)...)

// Run runs runner's checks from table in order. A check whose dependency did
// not pass is skipped rather than run.
func Run(table []Check, runner agentrunner.Choice, src Source) []Result {
	var results []Result
	status := map[string]Status{}
	sessions := map[string]Recording{}
	for _, c := range table {
		if c.Runner != runner {
			continue
		}
		r := runCheck(c, src, status, sessions)
		status[c.Name] = r.Status
		results = append(results, r)
	}
	return results
}

func runCheck(c Check, src Source, status map[string]Status, sessions map[string]Recording) Result {
	r := Result{Runner: c.Runner, Name: c.Name, Mode: c.Mode}
	if c.SkipReason != "" {
		r.Status, r.Detail = Skip, c.SkipReason
		return r
	}
	for _, dep := range c.DependsOn {
		if status[dep] != Pass {
			r.Status, r.Detail = Skip, "needs "+dep
			return r
		}
	}
	if c.Mode == Live && !src.Live {
		r.Status, r.Detail = Skip, "live only"
		return r
	}
	if c.SkipIf != nil {
		if why := c.SkipIf(); why != "" {
			r.Status, r.Detail = Skip, why
			return r
		}
	}

	in := Input{ClaudeVersion: src.ClaudeVersion, Env: src.Env, Live: src.Live}
	if c.Session != "" {
		rec, ok := sessions[c.Session]
		if !ok {
			var err error
			if src.Session == nil {
				err = fmt.Errorf("no session source")
			} else {
				rec, err = src.Session(c.Session)
			}
			if errors.Is(err, ErrNoLiveSession) {
				r.Status, r.Detail = Skip, err.Error()
				return r
			}
			if err != nil {
				r.Status, r.Detail = Fail, fmt.Sprintf("session %s: %v", c.Session, err)
				r.Screen = lastScreen(rec.Frames)
				return r
			}
			sessions[c.Session] = rec
		}
		in.Recording = rec
	}

	detail, ok := c.Run(in)
	r.Status, r.Detail = Fail, detail
	if ok {
		r.Status = Pass
	} else {
		r.Screen = lastScreen(in.Frames)
	}
	return r
}

func lastScreen(frames []string) string {
	for _, f := range slices.Backward(frames) {
		if strings.TrimSpace(f) != "" {
			return f
		}
	}
	return ""
}

func checkClaudeVersion(in Input) (string, bool) {
	if in.ClaudeVersion == "" {
		return "could not read claude --version", false
	}
	if nativerunner.CompareVersions(in.ClaudeVersion, nativerunner.MinClaudeVersion) < 0 {
		return fmt.Sprintf("%s is older than %s", in.ClaudeVersion, nativerunner.MinClaudeVersion), false
	}
	return fmt.Sprintf("%s >= %s", in.ClaudeVersion, nativerunner.MinClaudeVersion), true
}

// ParseVersion extracts the version from `claude --version` output.
func ParseVersion(out string) string {
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// NewerThanFixtures reports whether installed claude is newer than the
// claude that recorded the fixtures, i.e. the fixtures may be stale.
func NewerThanFixtures(installed, fixtures string) bool {
	return installed != "" && fixtures != "" && nativerunner.CompareVersions(installed, fixtures) > 0
}
