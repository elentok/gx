package suitehealth

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/check"
)

// oldFullRun is a full trunk run from before the shared read's window.
func oldFullRun() check.Record {
	r := fullRun("old", "t1", pass())
	r.Time = time.Now().Add(-31 * 24 * time.Hour).UTC().Format(time.RFC3339)
	return r
}

func TestSuiteRuns_LeavesOutOldRecords(t *testing.T) {
	recent := fullRun("new", "t2", pass())
	recent.Time = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	old := oldFullRun()
	dir := fixture(t, []check.Record{old, recent}, nil)

	var out bytes.Buffer
	Runs(dir, proj, 10, &out)
	wantLine(t, out.String(), recent.Time)
	if strings.Contains(out.String(), old.Time) {
		t.Errorf("a 31-day record is listed:\n%s", out.String())
	}
}

func TestSuiteHealth_LeavesOutOldRecords(t *testing.T) {
	dir := fixture(t, []check.Record{oldFullRun()}, nil)
	out, _ := health(t, dir, Options{})
	wantLine(t, out, "0 of 0 first attempts passed")
}
