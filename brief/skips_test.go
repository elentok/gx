package brief

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestVitestParse_LeavesOutTestsThatDidNotRun(t *testing.T) {
	t.Parallel()
	out := `{"numTotalTestSuites":1,"numTotalTests":5,"testResults":[{"name":"/a.test.ts","status":"failed","assertionResults":[` +
		`{"fullName":"passed","status":"passed","duration":2,"failureMessages":[]},` +
		`{"fullName":"failed","status":"failed","duration":3,"failureMessages":["x"]},` +
		`{"fullName":"skipped","status":"skipped","duration":0,"failureMessages":[]},` +
		`{"fullName":"filtered","status":"pending","duration":0,"failureMessages":[]},` +
		`{"fullName":"todo","status":"todo","duration":0,"failureMessages":[]}]}]}`
	got := Vitest{}.Parse([]byte(out), 1)
	if want := []string{"/a.test.ts.passed", "/a.test.ts.failed"}; !slices.Equal(got.Tests, want) {
		t.Errorf("Tests = %v, want %v", got.Tests, want)
	}
	if want := map[string]int64{"/a.test.ts.passed": 2, "/a.test.ts.failed": 3}; !maps.Equal(got.TestDurations, want) {
		t.Errorf("TestDurations = %v, want %v", got.TestDurations, want)
	}
	if got.Units != 5 {
		t.Errorf("Units = %d, want 5", got.Units)
	}
}

func TestPlaywrightReadReport_LeavesOutSkippedResults(t *testing.T) {
	t.Parallel()
	report := `{"suites":[{"file":"a.e2e.ts","specs":[
	  {"title":"1. Skipped","file":"a.e2e.ts","tests":[{"results":[{"status":"skipped","duration":0}]}]},
	  {"title":"2. Mixed","file":"a.e2e.ts","tests":[{"results":[{"status":"passed","duration":40}]},{"results":[{"status":"skipped","duration":90}]}]}]}]}`
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	durations, runs := Playwright{}.ReadReport(path)
	if want := map[string]int64{"a.e2e.ts.2. Mixed": 40}; !maps.Equal(durations, want) {
		t.Errorf("durations = %v, want %v", durations, want)
	}
	if want := map[string]int{"a.e2e.ts.2. Mixed": 1}; !maps.Equal(runs, want) {
		t.Errorf("runs = %v, want %v", runs, want)
	}
	if got := len(readSpecs(path)); got != 2 {
		t.Errorf("listed %d flows, want 2", got)
	}
}
