// Package costpersession builds the cost-per-session scenarios: 30 days of
// average cost per session by Agent group, as real spend records.
package costpersession

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/spendpage"
)

// data is the prototype's daily averages and session counts. Its last day is the
// fixture's today; its "days" are not read.
//
//go:embed data.json
var data []byte

const (
	days = 30
	// partialDay indexes the day gx saw only part of.
	partialDay = 8
)

type series struct {
	Group string `json:"group"`
	// Values are nil on a day without sessions.
	Values []*float64 `json:"values"`
	Counts []int      `json:"counts"`
	// Jump indexes the day of the group's warning.
	Jump *int `json:"jump"`
}

// Scenario is spend-page plus the cost data with its two jumps.
func Scenario() spec.Scenario { return seeded("jump") }

// Calm is Scenario with no jump.
func Calm() spec.Scenario { return seeded("calm") }

// Empty keeps a project and no spend records.
func Empty() spec.Scenario { return spec.Scenario{Projects: []string{limitseed.Project}} }

// seeded seeds once the server is up: spend-page's own records reach the store
// only then, and each day's average has to count them.
func seeded(set string) spec.Scenario {
	sc := spendpage.Scenario()
	sc.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		if err := waitForImport(env.StateDir); err != nil {
			return nil, err
		}
		now := time.Now()
		if err := seedUnreadableRollout(filepath.Join(env.Root, "home", ".codex"), now); err != nil {
			return nil, err
		}
		return nil, seed(env.StateDir, set, now)
	}
	return sc
}

// seedUnreadableRollout keeps the Codex partial day partial: each Codex fill
// writes its own state over every day, and marks partial only the days an
// unreadable rollout touches, from its name to its last write.
func seedUnreadableRollout(codexHome string, now time.Time) error {
	at := spread(now, partialDay, 0, 1)
	dir := filepath.Join(codexHome, "sessions", at.Format("2006/01/02"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "rollout-"+at.Format("2006-01-02T15-04-05")+"-unreadable.jsonl")
	if err := os.WriteFile(path, []byte("not a rollout\n"), 0o600); err != nil {
		return err
	}
	return os.Chtimes(path, at, at)
}

// waitForImport waits for the marker the spend import writes when it is done.
func waitForImport(stateDir string) error {
	marker := filepath.Join(stateDir, "spend-import-done")
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, err := os.Stat(marker)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("wait for the spend import: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func seed(stateDir, set string, now time.Time) error {
	var sets map[string]json.RawMessage
	if err := json.Unmarshal(data, &sets); err != nil {
		return err
	}
	var harnesses map[string][]series
	if err := json.Unmarshal(sets[set], &harnesses); err != nil {
		return err
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()

	day := func(i int) string { return now.AddDate(0, 0, i+1-days).Format(time.DateOnly) }
	var records []spendstore.Record
	var warnings []sessioncost.Warning
	for _, h := range []struct{ name, key, model string }{
		{"Claude", spendstore.HarnessClaude, "claude-sonnet-4-5"},
		{"Codex", spendstore.HarnessCodex, "gpt-5.1-codex"},
	} {
		sessions, err := st.SessionsByStart(h.key, day(0), day(days-1))
		if err != nil {
			return err
		}
		have := map[[2]string][]float64{}
		for _, s := range sessions {
			have[[2]string{s.Day, s.Group}] = append(have[[2]string{s.Day, s.Group}], s.Dollars)
		}
		for _, s := range harnesses[h.name] {
			for i := range days {
				if s.Values[i] == nil {
					continue
				}
				n, dollars := topUp(have[[2]string{day(i), s.Group}], *s.Values[i], s.Counts[i])
				for k := range n {
					id := fmt.Sprintf("cost-%s-%d", h.key, len(records))
					records = append(records, spendstore.Record{
						ID: id, Harness: h.key, At: spread(now, i, k, n), Day: day(i), Root: id,
						Project: limitseed.Project, Group: s.Group, Model: h.model, Step: spendstore.StepNone,
						Input: 1_000, Output: 100, Dollars: dollars,
					})
				}
			}
			if j := s.Jump; j != nil {
				warnings = append(warnings, sessioncost.Warning{
					Harness: h.key, Group: s.Group, Day: day(*j), Sent: true,
					RecentMean: s.mean(*j-1, *j), BaseMean: s.mean(*j-8, *j-2),
				})
			}
		}
		// A state spend-page's import stored stays. A day with none is observed, or
		// Codex would read as unavailable before its first rollout.
		stored, err := st.Coverages(h.key, day(0), day(days-1))
		if err != nil {
			return err
		}
		for i := range days {
			state := cmp.Or(stored[day(i)], spendstore.CoverageObserved)
			if i == partialDay {
				state = spendstore.CoveragePartial
			}
			if err := st.SetCoverage(h.key, day(i), state); err != nil {
				return err
			}
		}
	}
	if err := st.InsertAll(records); err != nil {
		return err
	}
	return sessioncost.SaveWarnings(stateDir, warnings)
}

// topUp is how many sessions of what cost each bring the ones a day already has
// to the wanted average over the wanted count. The count grows when the existing
// sessions leave no room for that average.
func topUp(have []float64, average float64, count int) (n int, dollars float64) {
	var sum float64
	for _, d := range have {
		sum += d
	}
	if count <= len(have) || average*float64(count) <= sum {
		count = max(len(have)+1, int(sum/average)+1)
	}
	n = count - len(have)
	return n, (average*float64(count) - sum) / float64(n)
}

// spread places session k of n inside day i, no later than now.
func spread(now time.Time, i, k, n int) time.Time {
	y, m, d := now.Date()
	start := time.Date(y, m, d+i+1-days, 0, 0, 0, 0, now.Location())
	span := 24 * time.Hour
	if i == days-1 {
		span = now.Sub(start)
	}
	return start.Add(span * time.Duration(2*k+1) / time.Duration(2*n))
}

// mean is the session-weighted average over the days from..to.
func (s series) mean(from, to int) float64 {
	var sum float64
	var n int
	for i := from; i <= to; i++ {
		if s.Values[i] != nil {
			sum += *s.Values[i] * float64(s.Counts[i])
			n += s.Counts[i]
		}
	}
	return sum / float64(n)
}
