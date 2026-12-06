package spendlimit_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/spendlimit"
)

// gateway is a server whose claude prints what the test last wrote with say.
type gateway struct {
	*servertest.Harness
	out string
}

func startGateway(t *testing.T) *gateway {
	t.Helper()
	out := filepath.Join(t.TempDir(), "claude-output")
	script := filepath.Join(t.TempDir(), "claude")
	body := "#!/bin/sh\n[ \"$1 $2\" = '-p /usage' ] || exit 1\nexec cat '" + out + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	useScript := func(c *server.Config) {
		lookPath := c.LookPath
		c.LookPath = func(file string) (string, error) {
			if file == "claude" {
				return script, nil
			}
			return lookPath(file)
		}
	}
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder(), servertest.WithReadingPrograms(t), useScript)
	return &gateway{Harness: h, out: out}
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
	g.say(t, noReport, "Spend limit: $248.73 / $300 spent this month (83%) · resets Jan 1, 2027 at 12am (UTC)")
	g.refresh(t)

	want := spendlimit.SpendLimit{
		Used: 248.73, Limit: 300, Symbol: "$", Percent: 83, Period: spendlimit.SpendPeriodMonthly,
		ResetsAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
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
