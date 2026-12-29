package evolve

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/suitehealth"
	"github.com/elentok/gx/testutil"
)

// A test that failed and was then skipped on the same tree did not pass.
func TestEvolveInputs_ASkipIsNotAPass(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool       brief.Tool
		bin        string
		fail, skip string
	}{
		{
			brief.Vitest{}, "vitest",
			`{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"/a.test.ts","status":"failed","assertionResults":[{"fullName":"one","status":"failed","duration":5,"failureMessages":["x"]}]}]}`,
			`{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"/a.test.ts","status":"passed","assertionResults":[{"fullName":"one","status":"skipped","duration":0,"failureMessages":[]}]}]}`,
		},
		{
			brief.Playwright{}, "playwright",
			`{"suites":[{"file":"a.e2e.ts","specs":[{"title":"1. One","file":"a.e2e.ts","tests":[{"results":[{"status":"failed","duration":5}]}]}]}]}`,
			`{"suites":[{"file":"a.e2e.ts","specs":[{"title":"1. One","file":"a.e2e.ts","tests":[{"results":[{"status":"skipped","duration":0}]}]}]}]}`,
		},
	} {
		t.Run(tc.bin, func(t *testing.T) {
			t.Parallel()
			f, data := checksFixture(t)
			repo := testutil.TempRepo(t)
			testutil.WriteFile(t, repo, "e2e/playwright.config.ts", "")
			testutil.WriteFile(t, repo, "dist/index.html", "")
			// The report is outside the repo, so both runs are on one tree.
			report := filepath.Join(t.TempDir(), "report.json")
			script := "#!/bin/sh\nif [ -n \"$PLAYWRIGHT_JSON_OUTPUT_NAME\" ]; then /bin/cp '" + report +
				"' \"$PLAYWRIGHT_JSON_OUTPUT_NAME\"; else /bin/cat '" + report + "'; fi\n" +
				"read -r line < '" + report + "'; case \"$line\" in *'\"failed\"'*)\n" +
				"echo '  1) a.e2e.ts:1:1 › 1. One'; echo '  1 failed'; exit 1;; esac\n"
			testutil.WriteFile(t, repo, "node_modules/.bin/"+tc.bin, script)
			if err := os.Chmod(filepath.Join(repo, "node_modules", ".bin", tc.bin), 0o755); err != nil {
				t.Fatal(err)
			}
			run := func(json string, args ...string) {
				if err := os.WriteFile(report, []byte(json+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if code := brief.Run(tc.tool, brief.Options{Dir: repo, DataDir: data, Args: args, Out: &out}); code == brief.ExitCantRun {
					t.Fatalf("cannot run:\n%s", out.String())
				}
			}
			var args []string
			if tc.bin == "playwright" {
				args = []string{"a.e2e.ts"}
			}
			run(tc.fail, args...)
			run(tc.skip, args...)

			var lines []brief.IndexEntry
			if err := brief.ScanIndex(data, "", func(e brief.IndexEntry) { lines = append(lines, e) }); err != nil {
				t.Fatal(err)
			}
			if len(lines) != 2 || len(lines[0].Failed) != 1 || lines[0].TreeID == "" || lines[0].TreeID != lines[1].TreeID {
				t.Fatalf("index lines = %+v", lines)
			}
			if d := lines[1].TestDurations; len(d) != 0 {
				t.Errorf("skip added durations %v", d)
			}

			var health bytes.Buffer
			suitehealth.Health(suitehealth.Options{DataDir: data, Project: "proj", AllRuns: true}, &health)
			if !strings.Contains(health.String(), "same tree:\n  none\n") {
				t.Errorf("health lists a skipped test as passed:\n%s", health.String())
			}

			failing := check.Record{Run: "r1", Time: claimBase.Format(time.RFC3339), Scope: "changed",
				Branch: "ralph-loop/epic-item-02", TreeID: lines[0].TreeID,
				Kinds: []check.KindRecord{{Kind: "test", Status: check.StatusFail, Failed: lines[0].Failed}}}
			writeJSONL(t, filepath.Join(data, "check", "proj.jsonl"), []check.Record{failing})
			if flakes := inputsTable(t, f).Flakes; len(flakes) != 0 {
				t.Errorf("flakes = %+v, want none", flakes)
			}
		})
	}
}
