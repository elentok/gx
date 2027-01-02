package spendlimit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	sl "github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statspage"
)

// gateway is a server whose claude prints what the test last wrote with say.
type gateway struct {
	*servertest.Harness
	out string
	// noClaude makes claude missing from the path, a skipped reading.
	noClaude *atomic.Bool
}

func startGateway(t *testing.T, extra ...func(*server.Config)) *gateway {
	t.Helper()
	return startGatewayAt(t, t.TempDir(), extra...)
}

func startGatewayAt(t *testing.T, store string, extra ...func(*server.Config)) *gateway {
	t.Helper()
	out := filepath.Join(t.TempDir(), "claude-output")
	script := filepath.Join(t.TempDir(), "claude")
	body := "#!/bin/sh\n[ \"$1 $2\" = '-p /usage' ] || exit 1\nexec cat '" + out + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	noClaude := new(atomic.Bool)
	useScript := func(c *server.Config) {
		lookPath := c.LookPath
		c.LookPath = func(file string) (string, error) {
			if file == "claude" {
				if noClaude.Load() {
					return "", exec.ErrNotFound
				}
				return script, nil
			}
			return lookPath(file)
		}
	}
	h := servertest.StartWithStore(t, store, append([]func(*server.Config){servertest.WithTestHolder(), servertest.WithReadingPrograms(t), useScript}, extra...)...)
	return &gateway{Harness: h, out: out, noClaude: noClaude}
}

// say sets the stream the next reading prints: an assistant line, then lines.
func (g *gateway) say(t *testing.T, assistant map[string]any, result string) {
	t.Helper()
	var data []byte
	for _, line := range []any{assistant, map[string]any{"type": "result", "subtype": "success", "result": result}} {
		b, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, b...), '\n')
	}
	if err := os.WriteFile(g.out, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (g *gateway) refresh(t *testing.T) {
	t.Helper()
	if _, err := g.Client.Admin.UsageRefresh(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (g *gateway) summary(t *testing.T) wire.UsageSummary {
	t.Helper()
	s, err := g.Client.Reads.UsageSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var noReport = map[string]any{"type": "assistant"}

func TestGatewayReadingStoresTheSpendLimit(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, "Spend limit: $248.73 / $300 spent this month (83%) · resets Jan 1, 2099 at 12am (UTC)")
	g.refresh(t)

	want := spendlimit.SpendLimit{
		Used: 248.73, Limit: 300, Symbol: "$", Percent: 83, Period: spendlimit.SpendPeriodMonthly,
		ResetsAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), PeriodKey: 1,
	}
	check := func(t *testing.T, s wire.UsageSummary) {
		t.Helper()
		if s.Mode != wire.UsageModeLimits {
			t.Errorf("mode = %q, want limits", s.Mode)
		}
		got := s.SpendLimit
		if got == nil {
			t.Fatal("no spend_limit block")
		}
		received := got.ReceivedAt
		got.ReceivedAt = 0
		if got.Chip != nil || got.Forecast == nil || got.Forecast.Status != spendlimit.ForecastStatusNeedsData {
			t.Errorf("chip = %v, forecast = %v, want no chip and needs_data", got.Chip, got.Forecast)
		}
		got.Forecast = nil
		if *got != want {
			t.Errorf("spend_limit = %+v, want %+v", *got, want)
		}
		if received == 0 {
			t.Error("received_at is not set")
		}
	}
	check(t, g.summary(t))

	g.Restart(t)
	check(t, g.summary(t))
}

func TestGatewayLineWithoutPeriodOrResetOmitsThem(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, "Spend limit: €5.00 / €10.00 spent (50%)")
	g.refresh(t)

	got := g.summary(t).SpendLimit
	if got == nil {
		t.Fatal("no spend_limit block")
	}
	if got.Period != "" || got.ResetsAt != 0 {
		t.Errorf("period %q and resets_at %d, want both empty", got.Period, got.ResetsAt)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"period", "resets_at"} {
		if _, ok := keys[k]; ok {
			t.Errorf("wire block has %q: %s", k, raw)
		}
	}
}

func TestUsageReportReadingGivesNoSpendLimit(t *testing.T) {
	g := startGateway(t)
	report := map[string]any{"type": "assistant", "usage_report": map[string]any{"rate_limits": map[string]any{
		"limits": []any{map[string]any{"kind": "session", "percent": 12.0,
			"resets_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}}
	g.say(t, report, "Spend limit: $1.50 / $10.00 spent today (15%)")
	g.refresh(t)

	s := g.summary(t)
	if s.Mode != wire.UsageModeLimits || s.Limits.FiveHour == nil || s.Limits.FiveHour.UsedPercentage != 12 {
		t.Errorf("summary = mode %q, five hour %+v, want limits with 12%%", s.Mode, s.Limits.FiveHour)
	}
	if s.SpendLimit != nil {
		t.Errorf("spend_limit = %+v, want none", *s.SpendLimit)
	}
}

const limitLine = "Spend limit: $100.00 / $100.00 spent this month (100%) · resets Jan 1, 2099 at 12am (UTC)"

func (g *gateway) refreshState(t *testing.T) wire.UsageRefreshState {
	t.Helper()
	got, err := g.Client.Admin.UsageRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got.Claude.State
}

func TestClearingReadingsRemoveTheSpendLimit(t *testing.T) {
	tests := []struct {
		name  string
		clear func(g *gateway, t *testing.T)
	}{
		{"no limit line", func(g *gateway, t *testing.T) {
			g.say(t, noReport, "Spend (UTC): $1.00 today")
		}},
		{"usage report", func(g *gateway, t *testing.T) {
			g.say(t, map[string]any{"type": "assistant", "usage_report": map[string]any{"rate_limits": map[string]any{
				"limits": []any{map[string]any{"kind": "session", "percent": 12.0,
					"resets_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}}, limitLine)
		}},
		{"skipped", func(g *gateway, _ *testing.T) { g.noClaude.Store(true) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := startGateway(t)
			g.say(t, noReport, limitLine)
			g.refresh(t)
			if g.summary(t).SpendLimit == nil {
				t.Fatal("no spend_limit stored")
			}
			tc.clear(g, t)
			g.refresh(t)
			if s := g.summary(t); s.SpendLimit != nil {
				t.Errorf("spend_limit = %+v, want none", *s.SpendLimit)
			}
		})
	}
}

func TestLimitAtFullThenNoLimitLineHasNoBlockAndSpendingMode(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, limitLine)
	g.refresh(t)
	if s := g.summary(t); s.SpendLimit == nil || !s.SpendLimit.Reached {
		t.Fatalf("spend_limit = %+v, want reached", s.SpendLimit)
	}
	g.say(t, noReport, "Spend (UTC): $1.00 today")
	g.refresh(t)
	if s := g.summary(t); s.SpendLimit != nil || s.Mode != wire.UsageModeSpending {
		t.Errorf("spend_limit %+v mode %q, want none and spending", s.SpendLimit, s.Mode)
	}
}

func TestUnreadableTextFailsAndKeepsTheBlock(t *testing.T) {
	for name, text := range map[string]string{
		"percent only":  "Spend limit: 83% spent",
		"no spend line": "Nothing useful here",
	} {
		t.Run(name, func(t *testing.T) {
			g := startGateway(t)
			g.say(t, noReport, limitLine)
			g.refresh(t)
			g.say(t, noReport, text)
			if got := g.refreshState(t); got != wire.UsageRefreshStateFailed {
				t.Fatalf("state = %q, want failed", got)
			}
			s := g.summary(t)
			if s.SpendLimit == nil || s.SpendLimit.Used != 100 {
				t.Errorf("spend_limit = %+v, want the kept numbers", s.SpendLimit)
			}
			if !s.Limits.Failed {
				t.Error("limits.failed is false")
			}
			g.say(t, noReport, limitLine)
			g.refresh(t)
			if g.summary(t).Limits.Failed {
				t.Error("limits.failed stays after a good reading")
			}
		})
	}
}

func TestSpendLimitAloneHasReadAtAcrossRestart(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, limitLine)
	g.refresh(t)
	if g.summary(t).Limits.ReadAt == 0 {
		t.Error("read_at is not set")
	}
	g.Restart(t)
	if g.summary(t).Limits.ReadAt == 0 {
		t.Error("read_at is lost after a restart")
	}
}

func TestPastResetIsWaitingNotReached(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, "Spend limit: $100.00 / $100.00 spent this month (100%) · resets Jan 1, 2020 at 12am (UTC)")
	g.refresh(t)
	s := g.summary(t)
	if s.SpendLimit == nil || !s.SpendLimit.Waiting || s.SpendLimit.Reached {
		t.Errorf("spend_limit = %+v, want waiting and not reached", s.SpendLimit)
	}
}

func TestRefreshResultCarriesTheSpendLimitOnlyForAnOKReading(t *testing.T) {
	g := startGateway(t)
	g.say(t, noReport, "Spend limit: $248.73 / $300 spent this month (83%)")
	res, err := g.Client.Admin.UsageRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Claude.State != wire.UsageRefreshStateOK || res.Claude.SpendLimit == nil || res.Claude.SpendLimit.Percent != 83 {
		t.Errorf("claude = %+v, want ok with the 83%% spend limit", res.Claude)
	}
	if res.Codex.SpendLimit != nil {
		t.Errorf("codex has a spend limit: %+v", res.Codex.SpendLimit)
	}

	g.noClaude.Store(true)
	res, err = g.Client.Admin.UsageRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Claude.State != wire.UsageRefreshStateSkipped || res.Claude.SpendLimit != nil {
		t.Errorf("claude = %+v, want skipped without a spend limit", res.Claude)
	}
}

func TestGatewayHistoryKeepsSamplesOfLimitReadingsOnly(t *testing.T) {
	g := startGateway(t)
	count := func() int { return len(sl.OpenHistory(g.StateDir).Samples()) }
	step := func(name string, want int, do func()) {
		t.Helper()
		do()
		if got := count(); got != want {
			t.Fatalf("%s: samples = %d, want %d", name, got, want)
		}
	}
	step("limit reading", 1, func() { g.say(t, noReport, limitLine); g.refresh(t) })
	step("unchanged reading", 1, func() { g.refresh(t) })
	step("changed reading", 2, func() {
		g.say(t, noReport, "Spend limit: $50.00 / $100.00 spent this month (50%) · resets Jan 1, 2099 at 12am (UTC)")
		g.refresh(t)
	})
	step("spend UTC reading", 2, func() { g.say(t, noReport, "Spend (UTC): $1.00 today"); g.refresh(t) })
	step("failed reading", 2, func() { g.say(t, noReport, "Nothing useful here"); g.refresh(t) })
	step("usage report reading", 2, func() {
		g.say(t, map[string]any{"type": "assistant", "usage_report": map[string]any{"rate_limits": map[string]any{
			"limits": []any{map[string]any{"kind": "session", "percent": 12.0,
				"resets_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}}, limitLine)
		g.refresh(t)
	})
	step("skipped reading", 2, func() { g.noClaude.Store(true); g.refresh(t) })

	g.Restart(t)
	if got := count(); got != 2 {
		t.Errorf("after restart: samples = %d, want 2", got)
	}
	if s := sl.OpenHistory(g.StateDir).Samples()[0]; s.Symbol != "$" || s.Period != spendlimit.SpendPeriodMonthly {
		t.Errorf("first sample = %+v, want $ and monthly", s)
	}
}

func TestSummaryCarriesChipAndForecastOnTheSpendLimit(t *testing.T) {
	g := startGateway(t)
	now := time.Now()
	reset := now.Add(10 * 24 * time.Hour).UTC().Truncate(time.Hour)
	var samples []sl.Sample
	for i, used := range []float64{0, 10, 20, 30} {
		at := time.Date(now.Year(), now.Month(), now.Day()-(4-i), 1, 0, 0, 0, time.Local)
		samples = append(samples, sl.Sample{Used: used, Limit: 100, Symbol: "$", Period: spendlimit.SpendPeriodMonthly,
			ResetsAt: reset.Unix(), ReceivedAt: at.Unix()})
	}
	if err := sl.SeedHistory(g.StateDir, samples); err != nil {
		t.Fatal(err)
	}
	g.Restart(t)
	g.say(t, noReport, "Spend limit: $36.00 / $100.00 spent this month (36%) · resets "+reset.Format("Jan 2, 2006 at 3pm")+" (UTC)")
	g.refresh(t)

	s := g.summary(t)
	got := s.SpendLimit
	if got == nil || got.Chip == nil || got.Forecast == nil {
		t.Fatalf("spend_limit = %+v, want a chip and a forecast", got)
	}
	if *got.Chip != (spendlimit.SpendChip{Today: 6, Yesterday: 10, Direction: spendlimit.ChipDirectionDown}) {
		t.Errorf("chip = %+v, want 6 vs 10, down", *got.Chip)
	}
	f := got.Forecast
	if f.Status != spendlimit.ForecastStatusProjected || f.Pace != 10 || f.AtReset < 135 || f.AtReset > 136 || f.RunsOutAt == 0 {
		t.Errorf("forecast = %+v, want projected, pace 10, about 136%%, with a run-out", *f)
	}
	if s.Limits.FiveHour != nil || s.Limits.SevenDay != nil {
		t.Errorf("5-hour and weekly rows = %+v / %+v, want none", s.Limits.FiveHour, s.Limits.SevenDay)
	}
}

// stats reads /v1/stats of g's server.
func (g *gateway) stats(t *testing.T, query string) statspage.Stats {
	t.Helper()
	hs, err := g.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	code, body := servertest.WebDo(t, g.Harness, http.MethodGet, hs.WebURL+"/v1/stats"+query)
	if code != http.StatusOK {
		t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
	}
	var s statspage.Stats
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return s
}

func TestStatsWithoutSpendSampleHasNoLimit(t *testing.T) {
	g := startGateway(t, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	if s := g.stats(t, "").ClaudeSpend; s.HasSamples || s.Limit != nil || s.Days == nil {
		t.Fatalf("with no sample: %+v, want has_samples false, no limit and a days list", s)
	}
}

// The web sign-in does not survive a restart, so the history is seeded and the
// server restarted before the first read: the days come from the saved file.
func TestStatsCarriesTheClaudeSpendBlock(t *testing.T) {
	g := startGateway(t, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })

	now := time.Now()
	reset := now.Add(10 * 24 * time.Hour).UTC().Truncate(time.Hour)
	var samples []sl.Sample
	for i, used := range []float64{0, 10, 20, 30} {
		at := time.Date(now.Year(), now.Month(), now.Day()-(4-i), 1, 0, 0, 0, time.Local)
		samples = append(samples, sl.Sample{Used: used, Limit: 100, Symbol: "$", Period: spendlimit.SpendPeriodMonthly,
			ResetsAt: reset.Unix(), ReceivedAt: at.Unix()})
	}
	if err := sl.SeedHistory(g.StateDir, samples); err != nil {
		t.Fatal(err)
	}
	g.Restart(t)
	g.say(t, noReport, "Spend limit: $36.00 / $100.00 spent this month (36%) · resets "+reset.Format("Jan 2, 2006 at 3pm")+" (UTC)")
	g.refresh(t)

	got := g.stats(t, "").ClaudeSpend
	if !got.HasSamples || got.Currency != "$" || got.Limit == nil || got.Limit.Used != 36 || got.Forecast == nil ||
		got.WeekAverage == nil || *got.WeekAverage != 10 || got.AxisEnd != reset.Unix() || len(got.Samples) != 5 {
		t.Fatalf("block = %+v, want the history, the limit, a forecast and 5 samples", got)
	}

	var amounts []float64
	for _, d := range got.Days[len(got.Days)-5:] {
		amounts = append(amounts, d.Amount)
	}
	if !reflect.DeepEqual(amounts, []float64{0, 10, 10, 10, 6}) {
		t.Errorf("last five days = %v, want the seeded history after the restart", amounts)
	}
	if filtered := g.stats(t, "?project=nope").ClaudeSpend; !reflect.DeepEqual(filtered, g.stats(t, "").ClaudeSpend) {
		t.Errorf("block under a project filter = %+v, want the same", filtered)
	}

	g.say(t, noReport, "Spend (UTC): $1.00 today")
	g.refresh(t)
	kept := g.stats(t, "").ClaudeSpend
	if kept.Limit != nil || kept.Forecast != nil || kept.Samples != nil || kept.AxisStart != 0 || kept.AxisEnd != 0 {
		t.Errorf("after the limit is removed: %+v, want no limit fields", kept)
	}
	if !kept.HasSamples || !reflect.DeepEqual(kept.Days, got.Days) || kept.WeekAverage == nil {
		t.Errorf("after the limit is removed: %+v, want the history kept", kept)
	}
}
