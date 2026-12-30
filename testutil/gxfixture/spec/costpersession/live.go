package costpersession

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tokenledger"
)

// Live is the shape in which the server itself finds the jumps and sends their
// messages. It seeds before the server starts, as the first check runs at start.
func Live() spec.Scenario {
	return spec.Scenario{
		Projects:    []string{limitseed.Project},
		ChatCapture: true,
		// The first check waits for the first token poll, 30s without this.
		ClaudePoll: true,
		// Lets a flow restart the server without ending the fixture.
		ServerControl: true,
		StoreSeed: func(_, stateDir string) error {
			return seedLive(stateDir, time.Now())
		},
	}
}

// seedLive gives each group five $1 sessions three days ago and five $3
// sessions today, which meets the jump rule. Chat and Other never warn.
func seedLive(stateDir string, now time.Time) error {
	const sessions, oldDay = 5, days - 4
	// No server has made it yet.
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()

	var records []spendstore.Record
	for _, g := range []struct{ harness, group, model string }{
		{spendstore.HarnessClaude, "Evolve", "claude-sonnet-4-5"},
		{spendstore.HarnessCodex, "Queue verify", "gpt-5.1-codex"},
		{spendstore.HarnessClaude, tokenledger.GroupChat, "claude-sonnet-4-5"},
		{spendstore.HarnessCodex, tokenledger.GroupOther, "gpt-5.1-codex"},
	} {
		for _, side := range []struct {
			day     int
			dollars float64
		}{{oldDay, 1}, {days - 1, 3}} {
			date := now.AddDate(0, 0, side.day+1-days).Format(time.DateOnly)
			if err := st.SetCoverage(g.harness, date, spendstore.CoverageObserved); err != nil {
				return err
			}
			for k := range sessions {
				id := fmt.Sprintf("cost-live-%d", len(records))
				records = append(records, spendstore.Record{
					ID: id, Harness: g.harness, At: spread(now, side.day, k, sessions), Day: date, Root: id,
					Project: limitseed.Project, Group: g.group, Model: g.model, Step: spendstore.StepNone,
					Input: 1_000, Output: 100, Dollars: side.dollars,
				})
			}
		}
	}
	return st.InsertAll(records)
}
