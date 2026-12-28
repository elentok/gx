package limitsflows

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
)

// The live shape seeds Codex spend in spend.db (limitseed.CodexStatsSeed): the
// Tokens and Spend (est.) cards read it as tokens_spend.
//
// Large: the live server could read Codex spend from spend.db differently than the seed wrote it, which only a started fixture shows.
func TestLimitBurnFixtureLive_CodexTokensSpend(t *testing.T) {
	r := startWith(t, "limit-burn", nil, "--shape", "live")
	defer r.Stop(t)
	c := apiclient.New(r.Socket).Reads
	all, err := c.Stats(context.Background(), 30, "", false)
	if err != nil {
		t.Fatal(err)
	}
	ts := all.TokensSpend
	days := limitseed.CodexStatsDaysAt(time.Now())
	at := func(ago int) statspage.StatsTokenSpendDay { return ts.Days[len(ts.Days)-1-ago] }

	if d := at(days.NoBar); !d.NoBar {
		t.Errorf("no-bar day = %+v, want no bar", d)
	}
	if d := at(days.Partial); d.NoBar || !slices.Contains(d.Incomplete, "codex") {
		t.Errorf("partial Codex day = %+v, want incomplete codex", d)
	}
	if d := at(days.NoProject); d.Codex != "observed" || d.NoBar {
		t.Errorf("no-project day = %+v, want Codex observed", d)
	}
	codex := func(group string, ago int) float64 {
		for _, g := range ts.Groups {
			if g.Group == group {
				return g.Harness[len(ts.Days)-1-ago]["codex"].Dollars
			}
		}
		return 0
	}
	if got := codex("Chat", days.NoProject); got != 1.25 {
		t.Errorf("no-project Codex Chat spend = %v, want 1.25", got)
	}
	if got := codex("Queue", days.Checkout); got != 1.25 {
		t.Errorf("checkout and worktree Codex Queue spend = %v, want 1.25", got)
	}

	// One project: the picked project's records only, and Unassigned holds the
	// records with no project (the Codex session, and Claude's unassigned usage).
	one, err := c.Stats(context.Background(), 30, limitseed.Project, false)
	if err != nil {
		t.Fatal(err)
	}
	if all.TokensSpend.Unassigned != nil {
		t.Errorf("all projects has Unassigned %+v", all.TokensSpend.Unassigned)
	}
	u := one.TokensSpend.Unassigned
	if u == nil || u.Dollars < 1.25 {
		t.Errorf("Unassigned = %+v, want at least the no-project Codex session's 1.25", u)
	}
}
