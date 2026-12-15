package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/testutil"
)

// budgetRunner builds a runner whose index holds one go-test line of its run.
func budgetRunner(t *testing.T, mode Mode, budgets string, load float64, durations map[string]int64) *runner {
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	if budgets != "" {
		testutil.WriteFile(t, root, budgetsFile, budgets)
	}
	r := &runner{root: root, dataDir: data, runID: "run1", mode: mode, loadAvg: func() float64 { return load }}
	line, err := json.Marshal(brief.IndexEntry{Tool: "go-test", CheckRun: "run1", CheckKind: "test", TestDurations: durations})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(data, "brief", "index")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-01-01.jsonl"), append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return r
}

var budgetDurations = map[string]int64{
	"example.com/mod/server.TestA":     3000,
	"example.com/mod/server.TestB":     2000,
	"example.com/mod/server.TestB/sub": 2000, // TestB is a parent: not counted twice
	"example.com/mod/other.TestC":      30000,
}

func budgetResult() *KindResult { return &KindResult{Kind: "test", Status: StatusPass} }

func TestBudgetOverrideFailsAndNamesPackage(t *testing.T) {
	r := budgetRunner(t, ModeFull, `{"default": 40, "packages": {"example.com/mod/server": 4}}`, 0, budgetDurations)
	res := budgetResult()
	r.enforceBudget(res)
	out := strings.Join(res.Tail, "\n")
	if res.Status != StatusFail || !strings.Contains(out, "example.com/mod/server tests took 5.00s, over its 4s budget") || strings.Contains(out, "other") {
		t.Errorf("status %v, tail %q", res.Status, out)
	}
}

func TestBudgetDefaultJudgesPackageWithoutOverride(t *testing.T) {
	r := budgetRunner(t, ModeFull, `{"default": 20}`, 0, budgetDurations)
	res := budgetResult()
	r.enforceBudget(res)
	out := strings.Join(res.Tail, "\n")
	if res.Status != StatusFail || !strings.Contains(out, "example.com/mod/other tests took 30.00s, over its 20s budget") {
		t.Errorf("status %v, tail %q", res.Status, out)
	}
}

func TestBudgetNoFileOrNoDefaultIsNoop(t *testing.T) {
	for name, budgets := range map[string]string{"no file": "", "no default": `{"packages": {"example.com/mod/server": 1}}`} {
		t.Run(name, func(t *testing.T) {
			res := budgetResult()
			budgetRunner(t, ModeFull, budgets, 0, budgetDurations).enforceBudget(res)
			if res.Status != StatusPass || len(res.Tail) != 0 || len(res.Warnings) != 0 {
				t.Errorf("status %v, tail %q, warnings %q", res.Status, res.Tail, res.Warnings)
			}
		})
	}
}

func TestBudgetMalformedFileFailsNamingFile(t *testing.T) {
	res := budgetResult()
	budgetRunner(t, ModeFull, `{nope`, 0, budgetDurations).enforceBudget(res)
	if res.Status != StatusFail || !strings.Contains(strings.Join(res.Tail, "\n"), budgetsFile) {
		t.Errorf("status %v, tail %q", res.Status, res.Tail)
	}
}

func TestBudgetUnreadableIndexFailsKind(t *testing.T) {
	r := budgetRunner(t, ModeFull, `{"default": 20}`, 0, budgetDurations)
	// brief/index becomes a file, so reading the index fails.
	idx := filepath.Join(r.dataDir, "brief", "index")
	if err := os.RemoveAll(idx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idx, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := budgetResult()
	r.enforceBudget(res)
	if res.Status != StatusFail || len(res.Tail) == 0 {
		t.Errorf("status %v, tail %q", res.Status, res.Tail)
	}
}

func TestBudgetHighLoadWarnsAndPasses(t *testing.T) {
	load := 2 * HighLoadPerCore * float64(runtime.NumCPU())
	res := budgetResult()
	budgetRunner(t, ModeFull, `{"default": 20}`, load, budgetDurations).enforceBudget(res)
	if res.Status != StatusPass || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "load") || !strings.Contains(res.Warnings[0], "example.com/mod/other") {
		t.Errorf("status %v, warnings %q", res.Status, res.Warnings)
	}
}

// staleDurations: package server sums to 10s.
var staleDurations = map[string]int64{"example.com/mod/server.TestA": 10000}

func TestBudgetStaleOverride(t *testing.T) {
	const override = `{"default": %s, "packages": {"example.com/mod/server": 20}}`
	for name, tc := range map[string]struct {
		def  string
		fail bool
	}{
		"boundary 12.5 is stale":     {"12.5", true},
		"roomy default is stale":     {"15", true},
		"tight default is not":       {"12", false},
		"just below boundary is not": {"12.4", false},
	} {
		t.Run(name, func(t *testing.T) {
			res := budgetResult()
			budgetRunner(t, ModeFull, strings.Replace(override, "%s", tc.def, 1), 0, staleDurations).enforceBudget(res)
			out := strings.Join(res.Tail, "\n")
			want := "delete the override for example.com/mod/server from " + budgetsFile
			if tc.fail != (res.Status == StatusFail) || tc.fail != strings.Contains(out, want) {
				t.Errorf("status %v, tail %q", res.Status, out)
			}
		})
	}
}

func TestBudgetStaleOverrideWithoutTestsIsSkipped(t *testing.T) {
	res := budgetResult()
	budgetRunner(t, ModeFull, `{"default": 15, "packages": {"example.com/mod/gone": 20}}`, 0, staleDurations).enforceBudget(res)
	if res.Status != StatusPass || len(res.Tail) != 0 || len(res.Warnings) != 0 {
		t.Errorf("status %v, tail %q, warnings %q", res.Status, res.Tail, res.Warnings)
	}
}

func TestBudgetStaleOverrideWarnsUnderHighLoad(t *testing.T) {
	load := 2 * HighLoadPerCore * float64(runtime.NumCPU())
	res := budgetResult()
	budgetRunner(t, ModeFull, `{"default": 15, "packages": {"example.com/mod/server": 20}}`, load, staleDurations).enforceBudget(res)
	if res.Status != StatusPass || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "delete the override for example.com/mod/server") {
		t.Errorf("status %v, warnings %q", res.Status, res.Warnings)
	}
}

func TestBudgetStaleAndOverBudgetReportedTogether(t *testing.T) {
	res := budgetResult()
	budgetRunner(t, ModeFull, `{"default": 20, "packages": {"example.com/mod/server": 20}}`, 0, budgetDurations).enforceBudget(res)
	out := strings.Join(res.Tail, "\n")
	if res.Status != StatusFail || !strings.Contains(out, "delete the override for example.com/mod/server") || !strings.Contains(out, "example.com/mod/other tests took") {
		t.Errorf("status %v, tail %q", res.Status, out)
	}
}

func TestBudgetSkipsNonFullModes(t *testing.T) {
	res := budgetResult()
	budgetRunner(t, ModeChanged, `{"default": 1}`, 0, budgetDurations).enforceBudget(res)
	if res.Status != StatusPass || len(res.Tail) != 0 {
		t.Errorf("status %v, tail %q", res.Status, res.Tail)
	}
}
