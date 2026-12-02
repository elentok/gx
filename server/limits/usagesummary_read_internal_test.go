package limits

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/elentok/gx/server/wire"
)

func readSummary(t *testing.T, l *Limits) wire.UsageSummary {
	t.Helper()
	rec := httptest.NewRecorder()
	l.summaryRead(rec, httptest.NewRequest("GET", "/v1/usage/summary", nil))
	var u wire.UsageSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

// numbers is the 5h and weekly percentages of both providers; -1 means no window.
func numbers(u wire.UsageSummary) [4]float64 {
	of := func(w *wire.UsageLimitWindow) float64 {
		if w == nil {
			return -1
		}
		return w.UsedPercentage
	}
	var codex wire.UsageLimits
	if u.Codex != nil {
		codex = *u.Codex
	}
	return [4]float64{of(u.Limits.FiveHour), of(u.Limits.SevenDay), of(codex.FiveHour), of(codex.SevenDay)}
}

func TestSummaryRead_ReadingIsTrueOnlyWhileAReadingRuns(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	l := r.limits(refreshEnv(claude, newFakeProvider(t, "codex", codexAnswer)), 0)
	t.Cleanup(func() { release(t, claude) })
	if readSummary(t, l).Reading {
		t.Fatal("reading before any reading")
	}

	done := startRefresh(context.Background(), l)
	waitHeld(t, claude)
	if !readSummary(t, l).Reading {
		t.Error("not reading while a reading runs")
	}
	release(t, claude)
	await(t, done, "the reading")

	if readSummary(t, l).Reading {
		t.Error("still reading after the reading ended")
	}
}

func TestSummaryRead_FailedFlagFollowsTheLastReading(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	codex := newFakeProvider(t, "codex", codexAnswer)
	l := r.limits(refreshEnv(newFakeProvider(t, "claude", failingAnswer), codex), 0)
	if u := readSummary(t, l); u.Limits.Failed || u.Codex.Failed {
		t.Fatalf("failed before any reading: %+v", u)
	}
	events := subscribe(t, l)

	mustRefresh(t, l)
	waitReadEnded(t, events)

	u := readSummary(t, l)
	if !u.Limits.Failed || u.Codex.Failed {
		t.Errorf("failed = claude %v, codex %v, want claude only", u.Limits.Failed, u.Codex.Failed)
	}
	if got, want := numbers(u), [4]float64{90, 90, 12, 7}; got != want {
		t.Errorf("numbers = %v, want claude's unchanged: %v", got, want)
	}
	if u.Limits.ReadAt != oldWindow.ReceivedAt {
		t.Errorf("claude read_at = %d, want the old number's %d", u.Limits.ReadAt, oldWindow.ReceivedAt)
	}

	l.env = refreshEnv(newFakeProvider(t, "claude", claudeAnswer), codex)
	l.lookPath = envLookup(l.env)
	mustRefresh(t, l)

	if u := readSummary(t, l); u.Limits.Failed {
		t.Errorf("claude is still failed after a success: %+v", u.Limits)
	}
}
