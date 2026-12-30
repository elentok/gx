package main

import (
	"log/slog"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/costpersession"
)

var costGroups = map[string][]string{
	"Claude": {"Evolve", "Judge", "Initiative", "Investigate", "Design", "Chat", "Other", "Queue verify", "Code review", "Queue CI fix", "One-off", "Queue implement", "Merge", "Triage", "Scheduled skill", "Queue PR text"},
	"Codex":  {"Chat", "Queue verify", "Other", "Queue implement"},
}

// costRead is the Spend read's cost per session, after a jump check of now.
func costRead(t *testing.T, scenario string) []statsspend.SessionCost {
	t.Helper()
	r := start(t, scenario)
	if err := costpersession.CollectCodex(r.Home(), r.StateDir); err != nil {
		t.Fatal(err)
	}
	if err := sessioncost.NewChecker(r.StateDir, nil, nil, slog.Default()).CheckAt(time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := apiclient.New(r.Socket).Reads.StatsSpend(t.Context(), apiclient.SpendQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CostPerSession) != 2 {
		t.Fatalf("cost per session = %d harnesses, want 2", len(got.CostPerSession))
	}
	return got.CostPerSession
}

func costDay(daysAgo int) string {
	return time.Now().AddDate(0, 0, -daysAgo).Format(time.DateOnly)
}

func costGroup(t *testing.T, cost statsspend.SessionCost, name string) statsspend.SessionCostGroup {
	t.Helper()
	i := slices.IndexFunc(cost.Groups, func(g statsspend.SessionCostGroup) bool { return g.Group == name })
	if i < 0 {
		t.Fatalf("%s: no group %q", cost.Harness, name)
	}
	return cost.Groups[i]
}

// checkCostGroups fails unless every group has its sessions within 30 days.
func checkCostGroups(t *testing.T, costs []statsspend.SessionCost) {
	t.Helper()
	for _, cost := range costs {
		if len(cost.Days) != 30 {
			t.Errorf("%s: days = %d, want 30", cost.Harness, len(cost.Days))
		}
		// Other days can be partial too: spend-page's own transcripts make some.
		if !costpersession.ShowsPartialDay(cost) {
			t.Errorf("%s: the seeded day is not partial: %v", cost.Harness, cost.Days)
		}
		for _, name := range costGroups[cost.Harness] {
			if len(costGroup(t, cost, name).Days) == 0 {
				t.Errorf("%s %s: no days", cost.Harness, name)
			}
		}
	}
}

type costSample struct {
	harness, group string
	daysAgo        int
	average        float64
	sessions       int
}

func checkCostSamples(t *testing.T, costs []statsspend.SessionCost, samples []costSample) {
	t.Helper()
	for _, want := range samples {
		cost := costs[0]
		if want.harness == "Codex" {
			cost = costs[1]
		}
		g := costGroup(t, cost, want.group)
		i := slices.IndexFunc(g.Days, func(d statsspend.SessionCostDay) bool { return d.Day == costDay(want.daysAgo) })
		if i < 0 {
			t.Errorf("%s %s: no day %d days ago", want.harness, want.group, want.daysAgo)
			continue
		}
		if got := g.Days[i]; math.Abs(got.Average-want.average) > 1e-9 || got.Sessions != want.sessions {
			t.Errorf("%s %s %d days ago = $%v over %d, want $%v over %d", want.harness, want.group, want.daysAgo, got.Average, got.Sessions, want.average, want.sessions)
		}
	}
}

func TestCostPerSession(t *testing.T) {
	t.Parallel()
	costs := costRead(t, "cost-per-session")
	checkCostGroups(t, costs)
	checkCostSamples(t, costs, []costSample{
		{"Claude", "Evolve", 29, 1.68, 9},
		{"Claude", "Evolve", 6, 3.03, 7},
		{"Claude", "Evolve", 5, 3.01, 5},
		{"Claude", "Evolve", 0, 2.99, 3},
		{"Claude", "Judge", 29, 0.28, 9},
		{"Claude", "Judge", 12, 0.47, 17},
		{"Claude", "Judge", 0, 0.48, 8},
	})

	want := map[string][]string{"Evolve": {costDay(5)}, "Judge": {costDay(12)}}
	for _, cost := range costs {
		for _, g := range cost.Groups {
			var days []string
			for _, w := range g.Warnings {
				days = append(days, w.Day)
			}
			wantDays := want[g.Group]
			if cost.Harness != "Claude" {
				wantDays = nil
			}
			if !slices.Equal(days, wantDays) {
				t.Errorf("%s %s: warning days = %v, want %v", cost.Harness, g.Group, days, wantDays)
			}
		}
	}
}

// The server's own check sends the messages, so this test runs none.
func TestCostPerSessionLive(t *testing.T) {
	t.Parallel()
	r := startWith(t, "cost-per-session", nil, "--shape", "live")
	claude := r.WebURL + "/#/stats/spend?jump=claude:Evolve"
	codex := r.WebURL + "/#/stats/spend?jump=codex:Queue+verify"
	var sent string
	if !testutil.Poll(r.BudgetLeft(), 50*time.Millisecond, func() bool {
		sent = costpersession.SlackText(r.ChatCapture)
		return strings.Contains(sent, claude) && strings.Contains(sent, codex)
	}) {
		t.Fatalf("capture never held both %q and %q:\n%s", claude, codex, sent)
	}
	for _, link := range []string{claude, codex} {
		if n := strings.Count(sent, link); n != 1 {
			t.Errorf("messages with %q = %d, want 1:\n%s", link, n, sent)
		}
	}
	// The check stores every warning before it sends the first, so a Chat or
	// Other message still on its way would show here.
	stored, err := sessioncost.StoredWarnings(r.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	var warned []string
	for _, w := range stored {
		warned = append(warned, w.Harness+":"+w.Group)
	}
	slices.Sort(warned)
	if want := []string{"claude:Evolve", "codex:Queue verify"}; !slices.Equal(warned, want) {
		t.Errorf("warnings = %v, want %v", warned, want)
	}

	got, err := apiclient.New(r.Socket).Reads.StatsSpend(t.Context(), apiclient.SpendQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CostPerSession) != 2 {
		t.Fatalf("cost per session = %d harnesses, want 2", len(got.CostPerSession))
	}
	// Five sessions a side at three times the cost, one side of them today.
	checkCostSamples(t, got.CostPerSession, []costSample{
		{"Claude", "Chat", 3, 1, 5},
		{"Claude", "Chat", 0, 3, 5},
		{"Codex", "Other", 3, 1, 5},
		{"Codex", "Other", 0, 3, 5},
	})
}

func TestCostPerSessionRest(t *testing.T) {
	t.Parallel()
	r := startWith(t, "cost-per-session", nil, "--shape", "rest")
	client := apiclient.New(r.Socket)
	rest, err := client.Rest.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if p := rest.Period; p == nil || p.Kind != wire.RestKindBreak || p.End.Sub(rest.Now) < time.Minute {
		t.Fatalf("rest period = %+v at %v, want a Break with minutes left", p, rest.Now)
	}
	// The check stores a warning before it sends it, so wait for both.
	var stored []sessioncost.Warning
	if !testutil.Poll(r.BudgetLeft(), 50*time.Millisecond, func() bool {
		stored, _ = sessioncost.StoredWarnings(r.StateDir)
		return len(stored) == 2
	}) {
		t.Fatalf("warnings = %+v, want 2", stored)
	}
	if slices.ContainsFunc(stored, func(w sessioncost.Warning) bool { return w.Sent }) {
		t.Errorf("sent during the Break: %+v", stored)
	}
	if sent := costpersession.SlackText(r.ChatCapture); strings.Contains(sent, "cost per session jumped") {
		t.Errorf("capture holds a jump message:\n%s", sent)
	}
	got, err := client.Reads.StatsSpend(t.Context(), apiclient.SpendQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if marked, want := costpersession.Marked(got.CostPerSession), []string{"Claude:Evolve", "Codex:Queue verify"}; !slices.Equal(marked, want) {
		t.Errorf("marked groups = %v, want %v", marked, want)
	}
}

func TestCostPerSessionCalm(t *testing.T) {
	t.Parallel()
	costs := costRead(t, "cost-per-session-calm")
	checkCostGroups(t, costs)
	for _, cost := range costs {
		for _, g := range cost.Groups {
			if len(g.Warnings) != 0 {
				t.Errorf("%s %s: warnings = %v, want none", cost.Harness, g.Group, g.Warnings)
			}
		}
	}
}

func TestCostPerSessionEmpty(t *testing.T) {
	t.Parallel()
	for _, cost := range costRead(t, "cost-per-session-empty") {
		if len(cost.Groups) != 0 {
			t.Errorf("%s: groups = %d, want none", cost.Harness, len(cost.Groups))
		}
	}
}
