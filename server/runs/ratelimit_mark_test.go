package runs

import (
	"log/slog"
	"testing"
	"time"
)

func TestRunRegistry_RateLimitMarkSetsAndClears(t *testing.T) {
	t.Parallel()
	r, _, err := Open(t.TempDir(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	r.runs["p:e/01"] = TrackedRun{Run: Run{Address: "p:e/01"}}
	r.runs["p:e/02"] = TrackedRun{Run: Run{Address: "p:e/02"}}
	reset := time.Now().Add(time.Hour)

	r.MarkRateLimit("p:e/01", true, reset)
	held := r.RateLimitedRuns()
	if len(held) != 1 || held[0].Address != "p:e/01" || !held[0].RateLimitReset.Equal(reset) {
		t.Fatalf("held = %+v, want only 01 with its reset", held)
	}

	r.MarkRateLimit("p:e/01", false, time.Time{})
	if held := r.RateLimitedRuns(); len(held) != 0 {
		t.Errorf("held after release = %+v, want none", held)
	}
}

func TestRunRegistry_RateLimitReleaseIsTakenOnceOnAHeldRun(t *testing.T) {
	t.Parallel()
	r, _, err := Open(t.TempDir(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	r.runs["p:e/01"] = TrackedRun{Run: Run{Address: "p:e/01"}}
	take := TakeRateLimitRelease(r, "p:e/01")

	if ReleaseRateLimit(r, "p:e/01") || ReleaseRateLimit(r, "p:e/99") {
		t.Fatal("a request on a run that is not held, or unknown, was accepted")
	}
	r.MarkRateLimit("p:e/01", true, time.Time{})
	if !ReleaseRateLimit(r, "p:e/01") {
		t.Fatal("a request on a held run was refused")
	}
	r.MarkRateLimitWait("p:e/01", time.Time{})
	if !take() {
		t.Error("a second mark of the held run dropped the request")
	}
	if take() {
		t.Error("the request was taken twice")
	}

	ReleaseRateLimit(r, "p:e/01")
	r.MarkRateLimit("p:e/01", false, time.Time{})
	r.MarkRateLimit("p:e/01", true, time.Time{})
	if take() {
		t.Error("a request that was not taken ended a later hold")
	}
}
