package spendlimit_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

const (
	slowRate  = 30 * time.Minute
	fastRate  = 15 * time.Minute
	spendRate = 5 * time.Minute
)

// timerRig is a gateway whose reading timer runs on a clock that never moves.
type timerRig struct {
	*gateway
	wakes chan time.Duration
}

func startTimerRig(t *testing.T, store string, extra ...func(*server.Config)) *timerRig {
	t.Helper()
	clock := time.Now().Truncate(time.Second)
	wakes := make(chan time.Duration, 32)
	after := func(d time.Duration) <-chan time.Time {
		wakes <- d
		return make(chan time.Time)
	}
	g := startGatewayAt(t, store, append([]func(*server.Config){
		servertest.WithLimitsReads(servertest.LimitsReads{Now: func() time.Time { return clock }, After: after}),
	}, extra...)...)
	r := &timerRig{gateway: g, wakes: wakes}
	// The first reading fails: claude prints nothing yet.
	r.wantWake(t, slowRate)
	return r
}

func (r *timerRig) wantWake(t *testing.T, want time.Duration) {
	t.Helper()
	select {
	case got := <-r.wakes:
		if got != want {
			t.Fatalf("wake-up delay = %s, want %s", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for a wake-up in %s", want)
	}
}

func TestSpendTimer_RateFollowsTheSpendLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		text string
		want time.Duration
	}{
		{"hold on", reachedReset, spendRate},
		{"hold on with no reset", reached, spendRate},
		{"over the limit", over, spendRate},
		{"percent above 85", "Spend limit: $215.00 / $250 spent (86%)", fastRate},
		{"percent at 85", "Spend limit: $212.50 / $250 spent (85%)", slowRate},
		{"percent far below", room, slowRate},
		{"past the reset keeps the percent rule", "Spend limit: $250.00 / $250 spent this month (100%) · resets Jan 1, 2020 at 12am (UTC)", fastRate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := startTimerRig(t, t.TempDir())
			r.say(t, noReport, tc.text)
			r.refresh(t)
			r.wantWake(t, tc.want)
		})
	}
}

func TestSpendTimer_OverrideMovesTheNextReadingToTheFastRate(t *testing.T) {
	t.Parallel()
	r := startTimerRig(t, t.TempDir())
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	r.wantWake(t, spendRate)
	if res, err := r.Client.Admin.UsageOverride(t.Context(), "claude"); err != nil || !res.Spend {
		t.Fatalf("override = %+v, %v", res, err)
	}
	r.wantWake(t, fastRate)
}

func TestSpendTimer_ChangedThresholdMovesTheNextReading(t *testing.T) {
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	r := startTimerRig(t, store, servertest.WithConfigFile(path))
	r.say(t, noReport, "Spend limit: $200.00 / $250 spent (80%)")
	r.refresh(t)
	r.wantWake(t, slowRate)
	servertest.WriteConfig(t, path, store, map[string]any{"budget": map[string]any{"claude-spend-warn-below": 60.0}})
	servertest.Reload(t, r.Harness)
	r.wantWake(t, fastRate)
}
