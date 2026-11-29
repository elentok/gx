package runlogview

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func writeRunLog(t *testing.T, epicDir string, lines []string) {
	t.Helper()
	testutil.Mkdir(t, epicDir)
	path := filepath.Join(epicDir, "run-log.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatalf("writing run-log.jsonl: %v", err)
	}
}

// filterRunLog runs Print over a run log holding lines.
func filterRunLog(t *testing.T, lines []string, filter Filter) string {
	t.Helper()
	epicDir := filepath.Join(testutil.TempRepo(t), ".scratch", "widget-epic")
	writeRunLog(t, epicDir, lines)
	var buf bytes.Buffer
	if err := Print(epicDir, filter, &buf); err != nil {
		t.Fatalf("Print: %v", err)
	}
	return buf.String()
}

func TestPrint_ExcludesEvents(t *testing.T) {
	t.Parallel()
	out := filterRunLog(t, []string{
		`{"time":"2026-01-01T00:00:00Z","type":"iteration-started","ticket":"01"}`,
		`{"time":"2026-01-01T00:01:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"scheduler-scan","ticket":""}`,
		`{"time":"2026-01-01T00:03:00Z","type":"cherry-picked","ticket":"01"}`,
	}, Filter{ExcludeEvents: []string{"iteration-started", "paused", "scheduler-scan"}, Scans: true})

	if strings.Count(out, `"type":`) != 1 || !strings.Contains(out, "cherry-picked") {
		t.Errorf("output = %s, want only the cherry-picked event", out)
	}
}

func TestPrint_TailKeepsLastMatches(t *testing.T) {
	t.Parallel()
	lines := []string{
		`{"time":"2026-01-01T00:00:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:01:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:03:00Z","type":"paused","ticket":"02"}`,
		`{"time":"2026-01-01T00:04:00Z","type":"scheduler-scan","ticket":""}`,
	}
	out := filterRunLog(t, lines, Filter{Ticket: "01", Tail: 2})

	first := strings.Index(out, "00:01:00Z")
	second := strings.Index(out, "00:02:00Z")
	if strings.Count(out, `"type":`) != 2 || first == -1 || second < first {
		t.Errorf("output = %s, want ticket 01's last two events in file order", out)
	}

	if all := filterRunLog(t, lines, Filter{Tail: 10}); strings.Count(all, `"type":`) != 4 {
		t.Errorf("output = %s, want every visible event when tail exceeds them", all)
	}
}

func TestPrint_NegativeTailErrors(t *testing.T) {
	t.Parallel()
	epicDir := filepath.Join(testutil.TempRepo(t), ".scratch", "widget-epic")
	testutil.Mkdir(t, epicDir)

	if err := Print(epicDir, Filter{Tail: -1}, &bytes.Buffer{}); err == nil {
		t.Fatal("Print: want error for negative tail, got nil")
	}
}

func TestIsSchedulerScan(t *testing.T) {
	t.Parallel()
	if !IsSchedulerScan("scheduler-scan") {
		t.Error("scheduler-scan: want true, so paused and filter-run-log hide it")
	}
	if IsSchedulerScan("iteration-started") {
		t.Error("iteration-started: want false, so it is kept")
	}
}

func TestPrint_FiltersByTicket(t *testing.T) {
	t.Parallel()
	out := filterRunLog(t, []string{
		`{"time":"2026-01-01T00:00:00Z","type":"iteration-started","ticket":"01"}`,
		`{"time":"2026-01-01T00:01:00Z","type":"iteration-finished","ticket":"02"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"iteration-started","ticket":"01"}`,
	}, Filter{Ticket: "01"})

	if strings.Count(out, `"ticket": "01"`) != 2 {
		t.Errorf("output = %s, want exactly 2 events for ticket 01", out)
	}
	if strings.Contains(out, `"ticket": "02"`) {
		t.Errorf("output = %s, should not contain ticket 02", out)
	}
	firstIdx := strings.Index(out, `"iteration-started"`)
	secondIdx := strings.Index(out, `"time": "2026-01-01T00:02:00Z"`)
	if firstIdx == -1 || secondIdx == -1 || firstIdx > secondIdx {
		t.Errorf("events not printed in file order: %s", out)
	}
}

func TestPrint_FiltersByEvent(t *testing.T) {
	t.Parallel()
	out := filterRunLog(t, []string{
		`{"time":"2026-01-01T00:00:00Z","type":"iteration-started","ticket":"01"}`,
		`{"time":"2026-01-01T00:01:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"scheduler-scan","ticket":""}`,
	}, Filter{Events: []string{"paused", "scheduler-scan"}})

	if strings.Contains(out, "iteration-started") {
		t.Errorf("output = %s, should not contain iteration-started", out)
	}
	if !strings.Contains(out, "paused") || !strings.Contains(out, "scheduler-scan") {
		t.Errorf("output = %s, want both paused and scheduler-scan events", out)
	}
}

func TestPrint_HidesSchedulerScansUnlessAsked(t *testing.T) {
	t.Parallel()
	lines := []string{
		`{"time":"2026-01-01T00:01:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"scheduler-scan","ticket":""}`,
	}
	if hidden := filterRunLog(t, lines, Filter{}); !strings.Contains(hidden, "paused") || strings.Contains(hidden, "scheduler-scan") {
		t.Errorf("default output = %s, want paused only", hidden)
	}
	if shown := filterRunLog(t, lines, Filter{Scans: true}); !strings.Contains(shown, "paused") || !strings.Contains(shown, "scheduler-scan") {
		t.Errorf("--scans output = %s, want both events", shown)
	}
}

func TestPrint_CombinesTicketAndEventFilters(t *testing.T) {
	t.Parallel()
	out := filterRunLog(t, []string{
		`{"time":"2026-01-01T00:00:00Z","type":"iteration-started","ticket":"01"}`,
		`{"time":"2026-01-01T00:01:00Z","type":"paused","ticket":"01"}`,
		`{"time":"2026-01-01T00:02:00Z","type":"paused","ticket":"02"}`,
	}, Filter{Ticket: "01", Events: []string{"paused"}})

	if strings.Count(out, `"type": "paused"`) != 1 || !strings.Contains(out, `"ticket": "01"`) {
		t.Errorf("output = %s, want exactly one paused event for ticket 01", out)
	}
}

func TestPrint_NoRunLogYet(t *testing.T) {
	t.Parallel()
	epicDir := filepath.Join(testutil.TempRepo(t), ".scratch", "widget-epic")
	testutil.Mkdir(t, epicDir)

	var buf bytes.Buffer
	if err := Print(epicDir, Filter{}, &buf); err != nil {
		t.Fatalf("Print: %v", err)
	}

	if !strings.Contains(buf.String(), "no run-log.jsonl yet") {
		t.Errorf("output = %q, want a clear no-run-log message", buf.String())
	}
}

func TestPrint_MissingEpicErrors(t *testing.T) {
	t.Parallel()
	epicDir := filepath.Join(testutil.TempRepo(t), ".scratch", "no-such-epic")

	if err := Print(epicDir, Filter{}, &bytes.Buffer{}); err == nil {
		t.Fatal("Print: want error for missing epic, got nil")
	}
}
