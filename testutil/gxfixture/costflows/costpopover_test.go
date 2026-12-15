package costflows

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func start(t *testing.T, scenario string) *fixturetest.Running { return fixturetest.Start(t, scenario) }

func TestMain(m *testing.M) { os.Exit(fixturetest.Run(m, nil)) }

func listCostSessions(t *testing.T, r *fixturetest.Running) (priced []*wire.SessionUsage, unpriced int) {
	t.Helper()
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	for _, si := range list {
		if si.Usage != nil && si.Usage.EstimatedCost != nil {
			priced = append(priced, si.Usage)
			continue
		}
		if si.Usage != nil && si.Usage.Cost != nil {
			t.Errorf("session %s has a cost breakdown without an estimated cost", si.ID)
		}
		unpriced++
	}
	return priced, unpriced
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCostPopoverFixture_PricedSessionsCarryTheirBreakdown(t *testing.T) {
	r := start(t, "cost-popover")
	defer r.Stop(t)

	priced, unpriced := listCostSessions(t, r)
	if len(priced) != 3 || unpriced < 2 {
		raw, _ := json.Marshal(priced)
		t.Fatalf("want three priced sessions and the unpriced rest, got %d priced and %d unpriced: %s", len(priced), unpriced, raw)
	}
	var oneModel, threeModels, codex int
	for _, u := range priced {
		b := u.Cost
		if b == nil {
			t.Fatalf("a priced session has no cost breakdown: %+v", u)
		}
		total := *u.EstimatedCost
		kinds := b.Input.Dollars + b.CacheRead.Dollars + b.CacheWrite.Dollars + b.Output.Dollars
		var models float64
		for _, m := range b.Models {
			models += m.Dollars
		}
		if !near(kinds, total) || !near(models, total) {
			t.Errorf("kinds %v and models %v must sum to the total %v", kinds, models, total)
		}
		switch {
		case b.ReasoningTokens != nil && *b.ReasoningTokens > 0:
			codex++
		case len(b.Models) == 1:
			oneModel++
			if b.Write1hTokens != 0 || b.SubagentDollars != 0 {
				t.Errorf("the one-model session has one-hour writes or subagent dollars: %+v", b)
			}
		case len(b.Models) == 3:
			threeModels++
			if b.Write1hTokens == 0 || b.SubagentDollars == 0 || !near(b.MainDollars+b.SubagentDollars, total) {
				t.Errorf("the three-model session: one-hour writes %d, main %v + subagent %v vs total %v", b.Write1hTokens, b.MainDollars, b.SubagentDollars, total)
			}
			var fallback int
			for i, m := range b.Models {
				if m.FallbackRow != "" {
					fallback++
				}
				if i > 0 && m.Dollars >= b.Models[i-1].Dollars {
					t.Errorf("models are not biggest first with no ties: %+v", b.Models)
				}
			}
			if fallback != 1 {
				t.Errorf("want one fallback row, got %d: %+v", fallback, b.Models)
			}
		}
		if b.ReasoningTokens != nil && len(b.Models) != 1 {
			t.Errorf("reasoning tokens on a session with %d models", len(b.Models))
		}
	}
	if oneModel != 1 || threeModels != 1 || codex != 1 {
		t.Errorf("want one one-model, one three-model and one Codex session, got %d, %d, %d", oneModel, threeModels, codex)
	}
}

func TestCostPopoverFixture_AppendedUsageRaisesTheTotal(t *testing.T) {
	r := start(t, "cost-popover")
	defer r.Stop(t)

	path := r.Transcripts["claude-one-model"]
	if path == "" {
		t.Fatalf("no claude-one-model transcript: %v", r.Transcripts)
	}
	totals := func() (sum float64) {
		priced, _ := listCostSessions(t, r)
		for _, u := range priced {
			sum += *u.EstimatedCost
		}
		return sum
	}
	was := totals()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","timestamp":"2099-01-01T00:00:00Z","message":{"id":"msg_more","role":"assistant","model":"claude-opus-5-5",` +
		`"content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":500000,"output_tokens":1,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}` + "\n"
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var now float64
	if !testutil.Poll(10*time.Second, 300*time.Millisecond, func() bool { now = totals(); return now > was }) {
		t.Errorf("total did not rise after the appended line: %v then %v", was, now)
	}
}
