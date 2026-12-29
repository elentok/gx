package limitsflows

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/server/wire/claudeusage"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// wantClaude is what a set of seeded transcripts should show: per local day
// and group, and per day and Other reason.
type wantClaude struct {
	groups  map[string]map[string]claudeusage.Amount
	reasons map[string]map[string]claudeusage.Amount
}

func amountOf(turn limitseed.ClaudeTurn) claudeusage.Amount {
	return claudeusage.Amount{
		Input: int64(turn.Input), CacheWrite: int64(turn.CacheWrite), CacheRead: int64(turn.CacheRead), Output: int64(turn.Output),
		Dollars: metrics.TurnCost(transcript.Usage{
			Model: turn.Model, InputTokens: turn.Input, OutputTokens: turn.Output,
			CacheCreationInputTokens: turn.CacheWrite, CacheReadInputTokens: turn.CacheRead,
		}),
	}
}

// expectClaude sums the turns of the transcripts keep accepts, by local day.
func expectClaude(ts []limitseed.ClaudeTranscript, keep func(limitseed.ClaudeTranscript) bool) wantClaude {
	w := wantClaude{groups: map[string]map[string]claudeusage.Amount{}, reasons: map[string]map[string]claudeusage.Amount{}}
	add := func(m map[string]map[string]claudeusage.Amount, day, key string, a claudeusage.Amount) {
		if m[day] == nil {
			m[day] = map[string]claudeusage.Amount{}
		}
		sum := m[day][key]
		sum.Add(a)
		m[day][key] = sum
	}
	// One response per request and message pair: the copy with the most output
	// is the payload and the earliest copy sets the day. A line without a
	// request ID adds nothing.
	type response struct {
		tr    limitseed.ClaudeTranscript
		best  limitseed.ClaudeTurn
		first time.Time
	}
	responses := map[string]*response{}
	for _, tr := range ts {
		if !keep(tr) {
			continue
		}
		for _, turn := range tr.Turns {
			if turn.RequestID() == "" {
				continue
			}
			key := turn.RequestID() + "|" + turn.MessageID()
			r := responses[key]
			if r == nil {
				responses[key] = &response{tr: tr, best: turn, first: turn.At}
				continue
			}
			if turn.Output > r.best.Output {
				r.best = turn
			}
			if turn.At.Before(r.first) {
				r.first = turn.At
			}
		}
	}
	for _, r := range responses {
		day := r.first.In(time.Local).Format(tokenledger.DayLayout)
		a := amountOf(r.best)
		add(w.groups, day, r.tr.Group, a)
		if r.tr.Reason != "" {
			add(w.reasons, day, r.tr.Reason, a)
		}
	}
	return w
}

func sameAmount(got, want claudeusage.Amount) bool {
	got.Dollars, want.Dollars = 0, 0
	return got == want
}

func dollarsClose(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

// checkClaude compares every day of the response with want.
func checkClaude(t *testing.T, label string, got claudeusage.Usage, want wantClaude) {
	t.Helper()
	seen := map[string]bool{}
	for _, d := range got.Days {
		seen[d.Day] = true
		gotGroups := map[string]bool{}
		for _, g := range d.Groups {
			gotGroups[g.Group] = true
			w, ok := want.groups[d.Day][g.Group]
			if !ok {
				t.Errorf("%s: %s has unexpected group %q: %+v", label, d.Day, g.Group, g.Amount)
				continue
			}
			if !sameAmount(g.Amount, w) || !dollarsClose(g.Dollars, w.Dollars) {
				t.Errorf("%s: %s %s = %+v, want %+v", label, d.Day, g.Group, g.Amount, w)
			}
			if g.Group != tokenledger.GroupOther {
				continue
			}
			for _, r := range g.Reasons {
				wr, ok := want.reasons[d.Day][r.Reason]
				if !ok || !sameAmount(r.Amount, wr) || !dollarsClose(r.Dollars, wr.Dollars) {
					t.Errorf("%s: %s Other reason %q = %+v, want %+v (known %v)", label, d.Day, r.Reason, r.Amount, wr, ok)
				}
			}
			if len(g.Reasons) != len(want.reasons[d.Day]) {
				t.Errorf("%s: %s Other has %d reasons, want %d", label, d.Day, len(g.Reasons), len(want.reasons[d.Day]))
			}
		}
		for group := range want.groups[d.Day] {
			if !gotGroups[group] {
				t.Errorf("%s: %s is missing group %q", label, d.Day, group)
			}
		}
	}
	for day := range want.groups {
		if !seen[day] {
			t.Errorf("%s: day %s is not in the response", label, day)
		}
	}
}

func claudeDay(u claudeusage.Usage, day string) (claudeusage.Day, bool) {
	for _, d := range u.Days {
		if d.Day == day {
			return d, true
		}
	}
	return claudeusage.Day{}, false
}

func dayOf(now time.Time, ago int) string {
	return limitseed.LocalMidnight(now).AddDate(0, 0, -ago).Format(tokenledger.DayLayout)
}

func TestStatsPageFixture_ClaudeUsageByGroupAndProject(t *testing.T) {
	r := sharedStatsPage(t)
	r.WaitMigrated(t)
	seed := limitseed.ClaudeSeedWithOpenings(r.SeededAt())

	// The quarter range still holds the oldest seeded day after midnight.
	all := r.Stats(t, 90, "")
	checkClaude(t, "all projects", all.ClaudeUsage, expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool { return !tr.Late }))
	// The legacy cost rows and the limit burn stay beside the corrected usage.
	if len(all.Cost.Groups) == 0 || len(all.LimitBurn.ClaudeWeekly.Days) == 0 {
		t.Errorf("cost groups = %d, claude weekly days = %d, want both kept", len(all.Cost.Groups), len(all.LimitBurn.ClaudeWeekly.Days))
	}

	// The demo read drops the unassigned root and the second project's usage.
	demo := r.Stats(t, 90, limitseed.Project)
	checkClaude(t, "demo", demo.ClaudeUsage, expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool {
		return !tr.Late && tr.Project == limitseed.Project
	}))
}

// Large: the seed's edge days could reach the stats API with the wrong coverage; the ledger test never serves them.
func TestStatsPageFixture_ClaudeUsageCoverageAndBoundary(t *testing.T) {
	r := sharedStatsPage(t)
	r.WaitMigrated(t)
	now := r.SeededAt()
	d := limitseed.ClaudeDaysAt(now)
	// The quarter range still holds the boundary day after midnight.
	u := r.Stats(t, 90, "").ClaudeUsage

	for name, c := range map[string]struct {
		ago  int
		want string
	}{
		"boundary":      {d.Boundary, tokenledger.CoverageObserved},
		"observed":      {d.ObservedZero, tokenledger.CoverageObserved},
		"unavailable":   {d.Unavailable, tokenledger.CoverageUnavailable},
		"interrupted":   {d.Interrupted, tokenledger.CoveragePartial},
		"weekly sunday": {d.Sunday, tokenledger.CoveragePartial},
	} {
		day, ok := claudeDay(u, dayOf(now, c.ago))
		if !ok {
			t.Errorf("%s: day %s is not in the response", name, dayOf(now, c.ago))
			continue
		}
		if day.Coverage != c.want {
			t.Errorf("%s: coverage of %s = %q, want %q", name, day.Day, day.Coverage, c.want)
		}
	}
	if day, _ := claudeDay(u, dayOf(now, d.ObservedZero)); len(day.Groups) != 0 {
		t.Errorf("observed zero day has groups %+v", day.Groups)
	}
}

// Large: a live-written child could miss its root's group, or count twice after a restart; the overlap test writes none.
func TestStatsPageFixture_ClaudeUsageCollectedAfterRebuildSurvivesRestart(t *testing.T) {
	r := start(t, "stats-page")
	defer r.Stop(t)
	now := time.Now()
	seed := limitseed.ClaudeSeedWithOpenings(now)
	var root, child limitseed.ClaudeTranscript
	for _, tr := range seed.Transcripts {
		switch {
		case tr.Session != "seed-late":
		case tr.Child == "":
			root = tr
		default:
			child = tr
		}
	}
	today := dayOf(now, 0)
	todayGroup := func() claudeusage.UsageGroup {
		day, _ := claudeDay(r.Stats(t, 30, "").ClaudeUsage, today)
		for _, g := range day.Groups {
			if g.Group == root.Group {
				return g
			}
		}
		return claudeusage.UsageGroup{}
	}
	wantFor := func(ts ...limitseed.ClaudeTranscript) claudeusage.Amount {
		var sum claudeusage.Amount
		for _, tr := range ts {
			for _, turn := range tr.Turns {
				sum.Add(amountOf(turn))
			}
		}
		return sum
	}
	check := func(label string, want claudeusage.Amount) {
		t.Helper()
		got := todayGroup()
		if !sameAmount(got.Amount, want) || !dollarsClose(got.Dollars, want.Dollars) {
			t.Errorf("%s: %s today = %+v, want %+v", label, root.Group, got.Amount, want)
		}
	}

	if err := root.Write(r.Home()); err != nil {
		t.Fatal(err)
	}
	rootOnly := wantFor(root)
	waitUntil(t, "the collected root", func() bool { return sameAmount(todayGroup().Amount, rootOnly) })
	check("root", rootOnly)

	if err := child.Write(r.Home()); err != nil {
		t.Fatal(err)
	}
	both := wantFor(root, child)
	waitUntil(t, "the collected child", func() bool { return sameAmount(todayGroup().Amount, both) })
	check("child", both)

	r.restartWeb(t)
	waitUntil(t, "the rescan after restart", func() bool { return sameAmount(todayGroup().Amount, both) })
	check("after restart", both)
	// The earlier days still count once.
	checkClaude(t, "after restart", r.Stats(t, 30, "").ClaudeUsage, expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool { return !tr.Late || tr.Session == "seed-late" }))
}

// lateOf is the late transcript of a root's child file.
func lateOf(t *testing.T, seed *limitseed.ClaudeUsage, child string) limitseed.ClaudeTranscript {
	t.Helper()
	for _, tr := range seed.Transcripts {
		if tr.Late && tr.Child == child {
			return tr
		}
	}
	t.Fatalf("no late transcript %q", child)
	return limitseed.ClaudeTranscript{}
}

// pastDays are the days before today, which the ongoing observation keeps
// extending.
func pastDays(u claudeusage.Usage, now time.Time) []claudeusage.Day {
	var out []claudeusage.Day
	for _, d := range u.Days {
		if d.Day != dayOf(now, 0) {
			out = append(out, d)
		}
	}
	return out
}

// Large: a fuller or pruned transcript copy could double-count or shrink spend; only the live collector across restarts shows it.
func TestStatsPageFixture_ClaudeOverlapSurvivesRebuildCollectRestartAndPrune(t *testing.T) {
	r := start(t, "stats-page")
	defer r.Stop(t)
	r.waitMigrated(t)
	now := time.Now()
	seed := limitseed.ClaudeSeedWithOpenings(now)
	d := limitseed.ClaudeDaysAt(now)
	grown, afterPrune := lateOf(t, seed, "grown"), lateOf(t, seed, "after-prune")
	usage := func() claudeusage.Usage { return r.Stats(t, 30, "").ClaudeUsage }
	// A response is one amount per request and message pair, whatever copies exist.
	groupOn := func(u claudeusage.Usage, ago int) claudeusage.Amount {
		day, _ := claudeDay(u, dayOf(now, ago))
		for _, g := range day.Groups {
			if g.Group == tokenledger.GroupQueueImplement {
				return g.Amount
			}
		}
		return claudeusage.Amount{}
	}

	// The first rebuild: copies across files count once, the line without a
	// request ID adds no spend and flags its day, and two responses that share
	// one identity component are both charged.
	rebuilt := usage()
	checkClaude(t, "rebuild", rebuilt, expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool { return !tr.Late }))
	if day, _ := claudeDay(rebuilt, dayOf(now, d.Interrupted)); day.Coverage != tokenledger.CoveragePartial {
		t.Errorf("coverage of the partial identity day = %q, want %q", day.Coverage, tokenledger.CoveragePartial)
	}

	// Ongoing collection: a later, more complete copy replaces the earlier one.
	lessComplete := groupOn(rebuilt, d.Monday)
	if err := grown.Write(r.Home()); err != nil {
		t.Fatal(err)
	}
	withGrown := expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool { return !tr.Late || tr.Child == "grown" })
	waitUntil(t, "the more complete copy", func() bool { return groupOn(usage(), d.Monday).Output > lessComplete.Output })
	checkClaude(t, "collected", usage(), withGrown)

	r.restartWeb(t)
	// The restart runs the startup import again; past days settle only after it.
	r.waitMigrated(t)
	checkClaude(t, "restart", usage(), withGrown)
	beforePrune := pastDays(usage(), now)

	// Remove the sources, then collect again: what was collected survives, a
	// pruned partial copy cannot shrink it, and the past days stay equal.
	if err := os.RemoveAll(filepath.Join(r.Home(), ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := afterPrune.Write(r.Home()); err != nil {
		t.Fatal(err)
	}
	all := expectClaude(seed.Transcripts, func(tr limitseed.ClaudeTranscript) bool { return tr.Session != "seed-late" })
	today := func() claudeusage.Amount { return groupOn(usage(), 0) }
	waitUntil(t, "the rescan after the prune", func() bool { return today().Output > 0 })
	checkClaude(t, "pruned", usage(), all)
	if got := pastDays(usage(), now); !reflect.DeepEqual(got, beforePrune) {
		t.Errorf("past days changed over the prune:\n%s", dayDiff(beforePrune, got))
	}
}

// dayDiff names each day and field that differs, with both values.
func dayDiff(before, after []claudeusage.Day) string {
	if len(before) != len(after) {
		return fmt.Sprintf("day count %d -> %d", len(before), len(after))
	}
	var out string
	for i, b := range before {
		a := after[i]
		if b.Day != a.Day {
			out += fmt.Sprintf("row %d day %s -> %s\n", i, b.Day, a.Day)
			continue
		}
		if b.Coverage != a.Coverage {
			out += fmt.Sprintf("%s coverage %q -> %q\n", b.Day, b.Coverage, a.Coverage)
		}
		if len(b.Groups) != len(a.Groups) {
			out += fmt.Sprintf("%s groups %+v -> %+v\n", b.Day, b.Groups, a.Groups)
			continue
		}
		for j, g := range b.Groups {
			if !reflect.DeepEqual(g, a.Groups[j]) {
				out += fmt.Sprintf("%s group %s: %+v -> %+v\n", b.Day, g.Group, g, a.Groups[j])
			}
		}
	}
	return out
}

func TestStatsPageFixture_ClaudeSelectionWithNoSpend(t *testing.T) {
	r := sharedStatsPage(t)
	r.WaitMigrated(t)
	u := r.Stats(t, 30, "no-such-project").ClaudeUsage
	if len(u.Days) == 0 {
		t.Fatal("the selection has no days")
	}
	for _, day := range u.Days {
		for _, g := range day.Groups {
			if g.Dollars != 0 {
				t.Errorf("%s %s = $%v, want no estimated spend", day.Day, g.Group, g.Dollars)
			}
		}
	}
}
