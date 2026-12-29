package check

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/testutil"
)

// registeredCheckRepo is a TempRepo registered as project "p" with checksJSON
// committed; it returns the repo and gx's data dir.
func registeredCheckRepo(t *testing.T, checksJSON string) (repo, data string) {
	t.Helper()
	repo = testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, repo, "main")
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	testutil.WriteFile(t, repo, ".gx/checks.json", checksJSON)
	testutil.CommitAll(t, repo, "checks")
	return repo, filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME"), "gx")
}

// affectedRecordRepo is a registered Go module with a leaf and a mid package
// (mid imports leaf), and a commit on top that changes change.
func affectedRecordRepo(t *testing.T, change map[string]string) (repo, data string) {
	t.Helper()
	repo, data = registeredCheckRepo(t, `{"test":{"full":"true"}}`)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/m\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "leaf/leaf.go", "package leaf\n\nfunc L() int { return 1 }\n")
	testutil.WriteFile(t, repo, "mid/mid.go", "package mid\n\nimport \"example.com/m/leaf\"\n\nfunc M() int { return leaf.L() }\n")
	testutil.CommitAll(t, repo, "module")
	for name, body := range change {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "change")
	return repo, data
}

func TestCheck_RecordHasAffectedPickedPackages(t *testing.T) {
	repo, data := affectedRecordRepo(t, map[string]string{"leaf/leaf.go": "package leaf\n\nfunc L() int { return 2 }\n"})
	if out, code := runCheckCmd(t, repo, "--affected", "--since", "HEAD~1", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	a := recs[0].Affected
	if a == nil || !slices.Equal(a.Picked, []string{"./leaf", "./mid"}) || a.Fallback != nil {
		t.Errorf("affected = %+v, want picked ./leaf ./mid and no fallback", a)
	}
}

func TestCheck_RecordPickedHoldsNoBinaryRuns(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":{"full":"true","binary-tests":["./bin:^TestBuildsBinary$"]}}`)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/m\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "bin/bin_test.go", "package bin\n\nimport \"testing\"\n\nfunc TestBuildsBinary(t *testing.T) {}\n")
	testutil.WriteFile(t, repo, "leaf/leaf.go", "package leaf\n\nfunc L() int { return 1 }\n")
	testutil.CommitAll(t, repo, "module")
	testutil.WriteFile(t, repo, "leaf/leaf.go", "package leaf\n\nfunc L() int { return 2 }\n")
	testutil.CommitAll(t, repo, "change")
	out, code := runCheckCmd(t, repo, "--affected", "--since", "HEAD~1", "--kind", "test")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 || recs[0].Affected == nil {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	a := recs[0].Affected
	if !slices.Equal(a.Picked, []string{"./leaf"}) {
		t.Errorf("picked = %q, want only ./leaf", a.Picked)
	}
	if len(a.BinaryRuns) != 1 || !strings.Contains(out, "["+strings.Join(a.BinaryRuns[0], " ")+"]") {
		t.Errorf("binary runs = %q, want one, shown in the affected line:\n%s", a.BinaryRuns, out)
	}
}

func TestCheck_RecordHasAffectedFallbackReasonAndFile(t *testing.T) {
	repo, data := affectedRecordRepo(t, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n"})
	if out, code := runCheckCmd(t, repo, "--affected", "--since", "HEAD~1", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	a := recs[0].Affected
	if a == nil || len(a.Picked) != 0 || a.Fallback == nil || a.Fallback.File != "go.mod" || !strings.Contains(a.Fallback.Reason, "go.mod changed") {
		t.Errorf("affected = %+v, want a go.mod fallback and nothing picked", a)
	}
}

func TestCheck_RecordWithoutAffectedHasNoAffectedKey(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	raw, err := os.ReadFile(check.RecordPath(data, "p"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"affected"`) {
		t.Errorf("a plain run wrote an affected key:\n%s", raw)
	}
	// A line written before the block existed still decodes.
	old := `{"run":"r","time":"t","kinds":[],"exit":0,"scope":"full","branch":"main","head":"h","tree_id":"x","link":"other"}` + "\n"
	if err := os.WriteFile(check.RecordPath(data, "p"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 || recs[0].Affected != nil {
		t.Errorf("old line: records = %+v, err %v", recs, err)
	}
}

func kindRecord(t *testing.T, rec check.Record, kind string) check.KindRecord {
	t.Helper()
	for _, k := range rec.Kinds {
		if k.Kind == kind {
			return k
		}
	}
	t.Fatalf("record has no kind %q: %+v", kind, rec.Kinds)
	return check.KindRecord{}
}

// nodeToolsScript stands in for vitest and playwright: two vitest tests and one
// playwright spec pass, and FAKE_EXIT in the script's name makes vitest fail
// with no failing test.
func nodeToolsScript(vitestExit int) string {
	vitest := `{"numTotalTestSuites":1,"numTotalTests":2,"testResults":[{"name":"a.test.ts","status":"passed","assertionResults":[{"fullName":"one","status":"passed","duration":1},{"fullName":"two","status":"passed","duration":1}]}]}`
	playwright := `{"suites":[{"title":"a.e2e.ts","file":"a.e2e.ts","specs":[{"title":"three","file":"a.e2e.ts","tests":[{"results":[{"duration":1}]}]}]}]}`
	return "#!/bin/sh\nif [ -n \"$PLAYWRIGHT_JSON_OUTPUT_NAME\" ]; then printf '%s' '" + playwright + "' > \"$PLAYWRIGHT_JSON_OUTPUT_NAME\"; exit 0; fi\n" +
		"printf '%s' '" + vitest + "'\nexit " + strconv.Itoa(vitestExit) + "\n"
}

// Large: the count could drift from what brief writes to the index, which needs the real gx binary.
func TestCheck_RecordHasRunTimeAndTestCount(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	const passing = "func TestA(t *testing.T) {\n\tt.Run(\"x\", func(t *testing.T) {})\n\tt.Run(\"y\", func(t *testing.T) {})\n}\n\nfunc TestSkipped(t *testing.T) { t.Skip() }\n"
	goRepo := func(checks, tests string) func(t *testing.T) (string, string) {
		return func(t *testing.T) (string, string) {
			cmdtest.PrependPath(t, cmdtest.SharedGx(t))
			repo, data := registeredCheckRepo(t, checks)
			testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
			testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\n"+tests)
			testutil.CommitAll(t, repo, "module")
			return repo, data
		}
	}
	nodeRepo := func(test string, vitestExit int) func(t *testing.T) (string, string) {
		return func(t *testing.T) (string, string) {
			cmdtest.PrependPath(t, cmdtest.SharedGx(t))
			repo, data := registeredCheckRepo(t, `{"test":"`+test+`"}`)
			testutil.WriteFile(t, repo, "webui/e2e/playwright.config.ts", "")
			testutil.WriteFile(t, repo, "webui/dist/index.html", "")
			testutil.CommitAll(t, repo, "web")
			nodeBin := filepath.Join(repo, "webui", "node_modules", ".bin")
			testutil.Mkdir(t, nodeBin)
			for _, tool := range []string{"vitest", "playwright"} {
				testutil.WriteFile(t, nodeBin, tool, nodeToolsScript(vitestExit))
				if err := os.Chmod(filepath.Join(nodeBin, tool), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			return repo, data
		}
	}
	const goTest = `{"test":"gx brief go-test ./..."}`
	full := []string{"--full", "--kind", "test"}
	for _, c := range []struct {
		name  string
		setup func(t *testing.T) (repo, data string)
		args  []string
		exit  int
		count any // nil means no tests_run key
	}{
		{"subtests and parents, no skipped test", goRepo(goTest, passing), full, 0, 3.0},
		{"a re-run test counts once", func(t *testing.T) (string, string) { return flakyFailRepo(t, false) }, full, 0, 1.0},
		{"vitest names and playwright duration keys", nodeRepo("gx brief -C webui vitest && gx brief -C webui playwright --all", 0), full, 0, 3.0},
		{"a line that failed naming nothing", nodeRepo("gx brief -C webui vitest; true", 1), full, 0, nil},
		{"a build failure", goRepo(`{"test":"gx brief go-test ./...; true"}`, "func TestA(t *testing.T) { undefined() }\n"), full, 0, nil},
		{"the command failed and no line did", goRepo(`{"test":"gx brief go-test ./...; exit 1"}`, passing), full, 1, nil},
		{"the slow limit alone", goRepo(`{"test":{"full":"gx brief go-test ./...","limits":{"slow":"1ns"}}}`, "import \"time\"\n\nfunc TestA(t *testing.T) { <-time.After(50 * time.Millisecond) }\n"), full, 1, 1.0},
		{"--kind without test", goRepo(`{"guards":"gx brief go-test ./...","test":"true"}`, passing), []string{"--full", "--kind", "guards"}, 0, nil},
		{"tests skipped by a red guard", goRepo(`{"guards":"false","test":"gx brief go-test ./..."}`, passing), []string{"--since", "HEAD~1"}, 1, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, data := c.setup(t)
			out, code := runCheckCmdLoad(t, func() float64 { return 0 }, repo, c.args...)
			if code != c.exit {
				t.Fatalf("exit %d, want %d\n%s", code, c.exit, out)
			}
			rec := rawRecord(t, data)
			if ms, _ := rec["run_ms"].(float64); ms <= 0 {
				t.Errorf("run_ms = %v, want a run time", rec["run_ms"])
			}
			if got := rec["tests_run"]; got != c.count {
				t.Errorf("tests_run = %v, want %v\n%s", got, c.count, out)
			}
		})
	}
	// A folder in place of a later day file fails the scan after it has read the
	// run's own lines.
	t.Run("an unreadable index", func(t *testing.T) {
		repo, data := goRepo(`{"test":"true"}`, passing)(t)
		broken := filepath.Join(data, "brief", "index", "9999-12-31.jsonl")
		testutil.WriteFile(t, repo, ".gx/checks.json", `{"test":"gx brief go-test ./... && mkdir '`+broken+`'"}`)
		testutil.CommitAll(t, repo, "break the index")
		out, code := runCheckCmd(t, repo, full...)
		if code != 0 {
			t.Fatalf("exit %d, want 0\n%s", code, out)
		}
		rec := rawRecord(t, data)
		if ms, _ := rec["run_ms"].(float64); ms <= 0 || rec["tests_run"] != nil {
			t.Errorf("run_ms = %v, tests_run = %v; want a run time and no count", rec["run_ms"], rec["tests_run"])
		}
	})
}

// rawRecord is the one record of project p as JSON keys, to tell an absent
// field from a zero one.
func rawRecord(t *testing.T, data string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(check.RecordPath(data, "p"))
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("want one record, got %q: %v", raw, err)
	}
	return rec
}

func TestCheck_RecordHasEveryField(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	rec := recs[0]
	head, err := git.RevParse(repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := history.TreeID(repo)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Run == "" || rec.Time == "" || rec.Exit != 0 || rec.Scope != "full" || rec.KindFilter != "test" ||
		rec.Branch != "main" || rec.Worktree != repo || rec.Head != head || rec.TreeID != tree || rec.Link != check.LinkTrunk {
		t.Errorf("record = %+v", rec)
	}
	if k := kindRecord(t, rec, "test"); k.Status != check.StatusPass {
		t.Errorf("test kind = %+v", k)
	}
}

func TestCheck_UnresolvableProjectCannotRun(t *testing.T) {
	configFile := func(t *testing.T) string {
		return filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "HOME"), ".config", "gx", "config.json")
	}
	brokenSibling := func(t *testing.T) string {
		// Sorts before "p": the store lookup stops at the first read error.
		return filepath.Join(cmdtest.IsolateTicketStore(t), "a-broken", "project.json")
	}
	for name, file := range map[string]func(*testing.T) string{
		"config does not load":    configFile,
		"unreadable project file": brokenSibling,
	} {
		t.Run(name, func(t *testing.T) {
			repo, data := registeredCheckRepo(t, `{"test":"touch marker"}`)
			broken := file(t)
			testutil.Mkdir(t, filepath.Dir(broken))
			testutil.WriteFile(t, filepath.Dir(broken), filepath.Base(broken), "{")

			out, code := runCheckCmd(t, repo)

			if code != check.ExitCantRun || !strings.HasPrefix(out, "check: ") || !strings.Contains(out, broken) {
				t.Errorf("exit %d, want %d and a `check:` line naming %s\n%s", code, check.ExitCantRun, broken, out)
			}
			if _, err := os.Stat(filepath.Join(repo, "marker")); !os.IsNotExist(err) {
				t.Errorf("a check ran: %v", err)
			}
			if records, err := filepath.Glob(filepath.Join(data, "check", "*.jsonl")); err != nil || len(records) != 0 {
				t.Errorf("records = %v, err %v, want none", records, err)
			}
		})
	}
}

func TestCheck_RecordsNoTreeWhenTreeChangesDuringRun(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"echo edit >> edited.txt"}`)
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 1 {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	if rec := recs[0]; rec.TreeID != "" || rec.TreeError != "tree changed during run" {
		t.Errorf("TreeID = %q, TreeError = %q", rec.TreeID, rec.TreeError)
	}
}

func TestCheck_TestsOnRedGuards(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"guards":"false","test":"true"}`)
	testutil.WriteFile(t, repo, "new.txt", "x")
	for i, c := range []struct {
		args   []string
		status check.Status
		reason string
	}{
		{status: check.StatusSkip, reason: check.SkipGuardsFailed},
		{args: []string{"--tests-on-red-guards"}, status: check.StatusPass},
	} {
		if out, code := runCheckCmd(t, repo, c.args...); code != 1 {
			t.Fatalf("%v: exit %d, want 1\n%s", c.args, code, out)
		}
		recs, err := check.ReadRecords(data, "p")
		if err != nil || len(recs) != i+1 {
			t.Fatalf("records = %+v, err %v", recs, err)
		}
		if k := kindRecord(t, recs[i], "test"); k.Status != c.status || k.SkipReason != c.reason {
			t.Errorf("%v: test kind = %+v, want %s %q", c.args, k, c.status, c.reason)
		}
	}
}

const slowSuite = `{"test":{"full":"sleep 3","changed":"sleep 3","limits":{"suite":"1s"}}}`

// Large: a full run over the suite limit could exit 0, which needs a real timed test command.
func TestCheck_SuiteLimitFailsFullRun(t *testing.T) {
	repo, _ := registeredCheckRepo(t, slowSuite)
	out, code := runCheckCmdLoad(t, func() float64 { return 0 }, repo, "--full", "--kind", "test")
	if code != 1 || !strings.Contains(out, "took 3.") || !strings.Contains(out, "1s limit") {
		t.Errorf("code %d, out %q; want exit 1 naming time and limit", code, out)
	}
}

// Large: the full-run suite limit could fail a changed-file run, which needs a real timed run in a git repo.
func TestCheck_SuiteLimitIgnoredOnChangedRun(t *testing.T) {
	repo, _ := registeredCheckRepo(t, slowSuite)
	testutil.WriteFile(t, repo, "new.txt", "x")
	if out, code := runCheckCmdLoad(t, func() float64 { return 0 }, repo, "--kind", "test"); code != 0 {
		t.Errorf("changed run: code %d, out %q", code, out)
	}
}

// Large: a loaded machine could fail a slow suite or record no load or warning, which needs a real timed run.
func TestCheck_SuiteLimitWarnsUnderHighLoadAndRecordsLoad(t *testing.T) {
	repo, data := registeredCheckRepo(t, slowSuite)
	out, code := runCheckCmdLoad(t, func() float64 { return 1000 }, repo, "--full", "--kind", "test")
	if code != 0 || !strings.Contains(out, "warning:") {
		t.Fatalf("code %d, out %q; want exit 0 with a warning", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if len(recs) != 1 || len(kindRecord(t, recs[0], "test").Warnings) != 1 {
		t.Errorf("records = %+v; want one warning", recs)
	}
	if rec := recs[0]; rec.LoadStart != 1000 || rec.LoadEnd != 1000 {
		t.Errorf("load = %v/%v; want 1000/1000", rec.LoadStart, rec.LoadEnd)
	}
}

func TestCheck_RecordHasLoadAverages(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	n := 0
	load := func() float64 { n++; return float64(n) }
	if out, code := runCheckCmdLoad(t, load, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if len(recs) != 1 || recs[0].LoadStart != 1 || recs[0].LoadEnd != 2 {
		t.Errorf("records = %+v; want load 1 then 2", recs)
	}
}

func TestCheck_RecordLinksTicketBranch(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	testutil.MustGitExported(t, repo, "checkout", "-b", "ralph-loop/widgets-item-03")
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if len(recs) != 1 || recs[0].Link != check.LinkTicket || recs[0].Epic != "widgets" || recs[0].Ticket != "03" {
		t.Errorf("records = %+v", recs)
	}
}

func TestCheck_SweepsOldRecordsAndRunLogs(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	checkDir := filepath.Join(data, "check")
	testutil.Mkdir(t, checkDir)
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	testutil.WriteFile(t, checkDir, "p.jsonl",
		`{"run":"expired","time":"`+ago(91*24*time.Hour)+`"}`+"\n"+
			`{"run":"old","time":"`+ago(31*24*time.Hour)+`"}`+"\n"+
			`{"run":"recent","time":"`+ago(time.Hour)+`"}`+"\n")
	oldDir := filepath.Join(checkDir, "old-run")
	testutil.Mkdir(t, oldDir)
	when := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(oldDir, when, when); err != nil {
		t.Fatal(err)
	}

	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	// The file itself: the shared read leaves out the 31-day record.
	raw, err := os.ReadFile(check.RecordPath(data, "p"))
	if err != nil {
		t.Fatal(err)
	}
	for run, want := range map[string]bool{"expired": false, "old": true, "recent": true} {
		if got := strings.Contains(string(raw), `"run":"`+run+`"`); got != want {
			t.Errorf("record %q kept = %v, want %v:\n%s", run, got, want, raw)
		}
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Errorf("old run dir still there: %v", err)
	}
}

func TestCheck_ConfiguredCommandWithoutBriefRecordsNoTestNames(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"echo FAIL some.Test; exit 1"}`)
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if len(recs) != 1 || recs[0].Exit != 1 {
		t.Fatalf("records = %+v", recs)
	}
	if k := kindRecord(t, recs[0], "test"); k.Status != check.StatusFail || len(k.Failed) != 0 {
		t.Errorf("test kind = %+v", k)
	}
}

// Large: a nested brief could lose its link to the check run, so no failing test is recorded; needs the real gx binary.
func TestCheck_BriefCalledByConfiguredCommandNamesFailingTests(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	cmdtest.PrependPath(t, cmdtest.SharedGx(t))
	repo, data := registeredCheckRepo(t, `{"test":"gx brief go-test ./..."}`)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { t.Fail() }\n")
	testutil.CommitAll(t, repo, "module")

	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if len(recs) != 1 {
		t.Fatalf("records = %+v", recs)
	}
	if k := kindRecord(t, recs[0], "test"); !reflect.DeepEqual(k.Failed, []string{"example.com/tiny.TestB"}) {
		t.Errorf("failed = %v", k.Failed)
	}
	lines, err := brief.ReadIndex(data)
	// The failing test is re-run once, alone: a second line of the same run.
	if err != nil || len(lines) != 2 || lines[0].CheckRun != recs[0].Run || lines[1].CheckKind != "test-rerun" {
		t.Errorf("index = %+v, err %v; run %q", lines, err, recs[0].Run)
	}
}

// Large: the hang limit could not reach a nested brief, leaving a hung test unkilled or unnamed; needs real processes.
func TestCheck_HangLimitKillsHungTestAndNamesIt(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	cmdtest.PrependPath(t, cmdtest.SharedGx(t))
	repo, _ := registeredCheckRepo(t, `{"test":{"full":"gx brief go-test -timeout=60s ./...","limits":{"hang":"2s"}}}`)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestStuck(t *testing.T) { select {} }\n")
	testutil.CommitAll(t, repo, "module")

	start := time.Now()
	out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
	if code != 1 || !strings.Contains(logOf(t, out, "test"), "TestStuck") {
		t.Fatalf("exit %d, want 1 naming TestStuck\n%s", code, out)
	}
	if elapsed := time.Since(start); elapsed > 40*time.Second {
		t.Errorf("took %s, want far below the 60s package timeout", elapsed)
	}
}

// slowTestRepo has one Go test that sleeps 1.2s, checked under checksJSON.
func slowTestRepo(t *testing.T, checksJSON string) (repo, data string) {
	t.Helper()
	cmdtest.PrependPath(t, cmdtest.SharedGx(t))
	repo, data = registeredCheckRepo(t, checksJSON)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(1200 * time.Millisecond) }\n")
	testutil.CommitAll(t, repo, "module")
	return repo, data
}

// flakySlowRepo has one Go test that sleeps 1.5s when the file `state` does not
// exist yet (and creates it) and sleeps 0.9s afterwards, under the 1s slow
// limit but long enough to show in the kind's time if it were counted; with
// stayslow it always sleeps 1.5s. onFirst is extra code for the first run only.
func flakySlowRepo(t *testing.T, stayslow bool, onFirst ...string) (repo, data string) {
	t.Helper()
	const brief = `gx brief go-test ./...`
	repo, data = slowTestRepo(t, `{"test":{"full":"`+brief+`","limits":{"slow":"1s","suite":"1m"}}}`)
	state := filepath.Join(t.TempDir(), "state")
	body := "_, err := os.Stat(" + strconv.Quote(state) + ")\n\tif err != nil {\n\t\tos.WriteFile(" + strconv.Quote(state) + ", nil, 0o644)\n\t\ttime.Sleep(1500 * time.Millisecond)\n\t\t" + strings.Join(onFirst, "\n\t\t") + "\n\t} else {\n\t\ttime.Sleep(900 * time.Millisecond)\n\t}"
	if stayslow {
		body = "time.Sleep(1500 * time.Millisecond)"
	}
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) {\n\t"+body+"\n\t_ = os.Stat\n}\n")
	testutil.CommitAll(t, repo, "flaky")
	return repo, data
}

// Large: a load-slowed test could fail the run, or a truly slow one pass, which needs real re-runs on the clock.
func TestCheck_SlowTestRerunUnderHighLoad(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	high := func() float64 { return 1000 }
	t.Run("passes alone: warns, exits 0, record keeps the warning", func(t *testing.T) {
		repo, data := flakySlowRepo(t, false)
		out, code := runCheckCmdLoad(t, high, repo, "--full", "--kind", "test")
		if code != 0 || !strings.Contains(out, "warning:") || !strings.Contains(out, "example.com/tiny.TestSlow") {
			t.Fatalf("exit %d; want 0 with a warning naming the test\n%s", code, out)
		}
		if !strings.Contains(out, "under the time limit when re-run alone") || strings.Contains(out, "the failure still counts") {
			t.Errorf("want a warning about the time only\n%s", out)
		}
		recs, _ := check.ReadRecords(data, "p")
		k := kindRecord(t, recs[0], "test")
		if len(recs) != 1 || len(k.Warnings) != 1 || len(k.Failed) != 0 {
			t.Errorf("record = %+v; want one warning and no failures", recs)
		}
		lines, _ := brief.ReadIndex(data)
		var first, rerun int64
		var firstAttempt, rerunAttempt int
		reruns := 0
		for _, l := range lines {
			switch {
			case l.CheckKind == "test-rerun" && slices.Equal(l.Args, []string{"./...", "-run", "^TestSlow$"}):
				reruns++
				rerun = l.DurationMS
				rerunAttempt = l.Attempt
			case l.CheckKind == "test":
				first = l.DurationMS
				firstAttempt = l.Attempt
			}
		}
		if firstAttempt != 1 || rerunAttempt != 2 {
			t.Errorf("attempts: first run %d, re-run %d; want 1 and 2", firstAttempt, rerunAttempt)
		}
		if reruns != 1 {
			t.Fatalf("index has %d tagged re-runs, want 1: %+v", reruns, lines)
		}
		// The kind's time is the first run plus the check's own overhead, which is
		// less than the re-run would add.
		if over := k.DurationMS - first; over >= rerun {
			t.Errorf("kind took %d ms, first run %d ms, re-run %d ms: the re-run is in the kind's time", k.DurationMS, first, rerun)
		}
	})
	t.Run("slow and failed once: the re-run clears the failure", func(t *testing.T) {
		repo, _ := flakySlowRepo(t, false, `t.Error("boom")`)
		out, code := runCheckCmdLoad(t, high, repo, "--full", "--kind", "test")
		if code != 0 || !strings.Contains(out, "flaky test example.com/tiny.TestSlow failed, then passed when re-run alone") || strings.Contains(out, "the failure still counts") {
			t.Fatalf("exit %d; want 0 with a flaky warning\n%s", code, out)
		}
		note := regexp.MustCompile(`failed, then passed when re-run alone \(took \d+\.\d\ds in the full run, over the 1s slow limit; re-run alone took \d+\.\d\ds; passed alone, but failed under load; check that your change did not slow it\)`)
		if !note.MatchString(out) {
			t.Errorf("flaky warning lacks the timing note\n%s", out)
		}
	})
	t.Run("stays slow: exits 1 and names the test", func(t *testing.T) {
		repo, _ := flakySlowRepo(t, true)
		out, code := runCheckCmdLoad(t, high, repo, "--full", "--kind", "test")
		if code != 1 || !strings.Contains(out, "example.com/tiny.TestSlow") {
			t.Fatalf("exit %d; want 1 naming the test\n%s", code, out)
		}
	})
	t.Run("low load: exits 1 with no re-run", func(t *testing.T) {
		repo, data := flakySlowRepo(t, false)
		out, code := runCheckCmdLoad(t, func() float64 { return 0 }, repo, "--full", "--kind", "test")
		if code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		lines, _ := brief.ReadIndex(data)
		for _, l := range lines {
			if l.CheckKind == "test-rerun" {
				t.Errorf("low load re-ran a test: %+v", l)
			}
		}
	})
}

// manySlowRepo has 11 Go tests that sleep over the 1s slow limit and fail on
// their first run only, and broken tests that always fail at once.
func manySlowRepo(t *testing.T, broken int) (repo, data string) {
	t.Helper()
	repo, data = slowTestRepo(t, `{"test":{"full":"gx brief go-test ./...","limits":{"slow":"1s","suite":"1m"}}}`)
	state := t.TempDir()
	var src strings.Builder
	fmt.Fprintf(&src, "package tiny\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\nfunc slowOnce(t *testing.T) {\n\tt.Parallel()\n\tstate := %s + t.Name()\n\tif _, err := os.Stat(state); err != nil {\n\t\tos.WriteFile(state, nil, 0o644)\n\t\ttime.Sleep(1200 * time.Millisecond)\n\t\tt.Error(\"boom\")\n\t}\n}\n", strconv.Quote(state+"/"))
	for i := range 11 {
		fmt.Fprintf(&src, "\nfunc TestSlow%02d(t *testing.T) { slowOnce(t) }\n", i)
	}
	for i := range broken {
		fmt.Fprintf(&src, "\nfunc TestBroken%02d(t *testing.T) { t.Error(\"broken\") }\n", i)
	}
	testutil.WriteFile(t, repo, "a_test.go", src.String())
	testutil.CommitAll(t, repo, "many")
	return repo, data
}

// rerunsByPattern counts the check's re-run index lines by their -run pattern.
func rerunsByPattern(data string) map[string]int {
	lines, _ := brief.ReadIndex(data)
	reruns := map[string]int{}
	for _, l := range lines {
		if l.CheckKind == "test-rerun" {
			reruns[l.Args[len(l.Args)-1]]++
		}
	}
	return reruns
}

// Large: a load-only timeout among many failures could still fail the check, or a test run twice; needs real re-runs on the clock.
func TestCheck_ManySlowFailuresUnderLoad(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	high := func() float64 { return 1000 }
	run := func(t *testing.T, load func() float64, broken, wantCode int) (string, []string, map[string]int) {
		t.Helper()
		repo, data := manySlowRepo(t, broken)
		out, code := runCheckCmdLoad(t, load, repo, "--full", "--kind", "test")
		if code != wantCode {
			t.Fatalf("exit %d, want %d\n%s", code, wantCode, out)
		}
		recs, _ := check.ReadRecords(data, "p")
		return out, kindRecord(t, recs[0], "test").Failed, rerunsByPattern(data)
	}
	wantOncePerSlow := func(t *testing.T, out string, reruns map[string]int) {
		t.Helper()
		for i := range 11 {
			name := fmt.Sprintf("TestSlow%02d", i)
			if !strings.Contains(out, "flaky test example.com/tiny."+name+" failed") {
				t.Errorf("%s not named flaky\n%s", name, out)
			}
			if n := reruns["^"+name+"$"]; n != 1 {
				t.Errorf("%s re-run %d times, want 1", name, n)
			}
		}
		if strings.Contains(out, "the failure still counts") {
			t.Errorf("a cleared test still counts\n%s", out)
		}
	}
	t.Run("all slow failures are cleared", func(t *testing.T) {
		out, failed, reruns := run(t, high, 0, 0)
		wantOncePerSlow(t, out, reruns)
		if len(failed) != 0 {
			t.Errorf("failed = %v, want none", failed)
		}
	})
	t.Run("one real failure stays and is re-run", func(t *testing.T) {
		out, failed, reruns := run(t, high, 1, 1)
		wantOncePerSlow(t, out, reruns)
		if !reflect.DeepEqual(failed, []string{"example.com/tiny.TestBroken00"}) || reruns["^TestBroken00$"] != 1 {
			t.Errorf("failed = %v, re-runs = %v\n%s", failed, reruns, out)
		}
	})
	t.Run("over ten real failures are left and not re-run", func(t *testing.T) {
		out, failed, reruns := run(t, high, 11, 1)
		wantOncePerSlow(t, out, reruns)
		if !strings.Contains(out, "11 tests are left failing, over the 10 the check re-runs; 11 of them were not re-run") {
			t.Errorf("want the count of the tests left\n%s", out)
		}
		if len(failed) != 11 || len(reruns) != 11 {
			t.Errorf("failed = %v, re-runs = %v; want the 11 broken tests failed and only the slow ones re-run", failed, reruns)
		}
	})
	t.Run("low load: exits 1 with no re-run", func(t *testing.T) {
		out, _, reruns := run(t, func() float64 { return 0 }, 0, 1)
		if len(reruns) != 0 || !strings.Contains(out, "none was re-run") {
			t.Errorf("re-runs = %v\n%s", reruns, out)
		}
	})
}

// Large: a failure the log does not list could be dropped with the listed flakes, passing a broken run; needs two real brief calls.
func TestCheck_UnlistedFailureKeepsKindFailed(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	repo, data := flakyFailRepo(t, false)
	testutil.Mkdir(t, filepath.Join(repo, "broken"))
	testutil.WriteFile(t, repo, "broken/b_test.go", "package broken\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Error(\"broken\") }\n")
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"test":{"full":"gx brief go-test ./broken >/dev/null; gx brief go-test ."}}`)
	testutil.CommitAll(t, repo, "broken")
	out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	recs, _ := check.ReadRecords(data, "p")
	if failed := kindRecord(t, recs[0], "test").Failed; !reflect.DeepEqual(failed, []string{"example.com/tiny/broken.TestBroken"}) {
		t.Errorf("failed = %v\n%s", failed, out)
	}
}

// TestCheck_SlowTestRerunNodeTools stubs vitest and playwright to be slow on
// the first run only, and checks the re-run is narrowed to the one test.
func TestCheck_SlowTestRerunNodeTools(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	high := func() float64 { return 1000 }
	for _, c := range []struct {
		tool, name, report string
		want               []string
	}{
		{
			"vitest", "a.test.ts.suite slow",
			`{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"a.test.ts","status":"passed","assertionResults":[{"fullName":"suite slow","status":"passed","duration":DUR}]}]}`,
			[]string{"-t", "^suite slow$"},
		},
		{
			"playwright", "a.e2e.ts.7. slow",
			`{"suites":[{"title":"a.e2e.ts","file":"a.e2e.ts","specs":[{"title":"7. slow","file":"a.e2e.ts","tests":[{"results":[{"duration":DUR}]}]}]}]}`,
			[]string{"--all", "-g", `(?:\.tsx?|›) 7\. slow$`},
		},
	} {
		t.Run(c.tool, func(t *testing.T) {
			cmdtest.PrependPath(t, cmdtest.SharedGx(t))
			// A bare playwright run is refused, so the full run names --all.
			full := "gx brief -C webui " + c.tool
			if c.tool == "playwright" {
				full += " --all"
			}
			repo, data := registeredCheckRepo(t, `{"test":{"full":"`+full+`","limits":{"slow":{"`+c.tool+`":"1s"},"suite":"1m"}}}`)
			testutil.WriteFile(t, repo, "webui/e2e/playwright.config.ts", "")
			testutil.WriteFile(t, repo, "webui/dist/index.html", "")
			testutil.CommitAll(t, repo, "web")
			// The first run reports 1500 ms and any later run 900 ms. Playwright
			// writes its report to the file named by PLAYWRIGHT_JSON_OUTPUT_NAME;
			// vitest prints it.
			state := filepath.Join(t.TempDir(), "state")
			slow, fast := strings.ReplaceAll(c.report, "DUR", "1500"), strings.ReplaceAll(c.report, "DUR", "900")
			script := "#!/bin/sh\nif [ -e '" + state + "' ]; then R='" + fast + "'; else R='" + slow + "'; : > '" + state + "'; fi\n" +
				"if [ -n \"$PLAYWRIGHT_JSON_OUTPUT_NAME\" ]; then printf '%s' \"$R\" > \"$PLAYWRIGHT_JSON_OUTPUT_NAME\"; else printf '%s' \"$R\"; fi\n"
			nodeBin := filepath.Join(repo, "webui", "node_modules", ".bin")
			testutil.Mkdir(t, nodeBin)
			testutil.WriteFile(t, nodeBin, c.tool, script)
			if err := os.Chmod(filepath.Join(nodeBin, c.tool), 0o755); err != nil {
				t.Fatal(err)
			}

			out, code := runCheckCmdLoad(t, high, repo, "--full", "--kind", "test")
			lines, _ := brief.ReadIndex(data)
			if code != 0 || !strings.Contains(out, "warning:") {
				t.Fatalf("exit %d; want 0 with a warning\n%s\n%+v", code, out, lines)
			}
			reruns := 0
			for _, l := range lines {
				if l.CheckKind == "test-rerun" && slices.Equal(l.Args, c.want) {
					reruns++
				}
			}
			if reruns != 1 {
				t.Fatalf("index has %d re-runs with args %v, want 1: %+v", reruns, c.want, lines)
			}
		})
	}
}

// Large: a config shape could be dropped on the way to brief, so a slow test passes; needs real timed go test runs.
func TestCheck_SlowLimit(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	const brief = `gx brief go-test ./...`
	cases := []struct {
		name, test string
		args       []string
		want       int
	}{
		{"scalar full", `{"full":"` + brief + `","changed":"` + brief + `","limits":{"slow":"1s"}}`, []string{"--full"}, 1},
		{"scalar changed", `{"full":"` + brief + `","changed":"` + brief + `","limits":{"slow":"1s"}}`, nil, 1},
		{"map go", `{"full":"` + brief + `","limits":{"slow":{"go":"1s"}}}`, []string{"--full"}, 1},
		{"map other tool", `{"full":"` + brief + `","limits":{"slow":{"playwright":"1s","vitest":"1s"}}}`, []string{"--full"}, 0},
		{"under limit", `{"full":"` + brief + `","limits":{"slow":"20s"}}`, []string{"--full"}, 0},
		{"no brief", `{"full":"sleep 2","limits":{"slow":"1s"}}`, []string{"--full"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, data := slowTestRepo(t, `{"test":`+c.test+`}`)
			if c.args == nil {
				testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(1300 * time.Millisecond) }\n")
			}
			out, code := runCheckCmd(t, repo, append(c.args, "--kind", "test")...)
			if code != c.want {
				t.Fatalf("exit %d, want %d\n%s", code, c.want, out)
			}
			if c.want == 0 {
				return
			}
			if !strings.Contains(out, "example.com/tiny.TestSlow") || !strings.Contains(out, "over the 1s limit") {
				t.Errorf("output lacks test name and time:\n%s", out)
			}
			recs, _ := check.ReadRecords(data, "p")
			if len(recs) != 1 {
				t.Fatalf("records = %+v", recs)
			}
			if k := kindRecord(t, recs[0], "test"); !reflect.DeepEqual(k.Failed, []string{"example.com/tiny.TestSlow"}) {
				t.Errorf("failed = %v", k.Failed)
			} else if !reflect.DeepEqual(k.Slow, []string{"example.com/tiny.TestSlow"}) {
				t.Errorf("slow = %v", k.Slow)
			}
		})
	}
}

// flakyFailRepo has one Go test that fails the first time it runs (it creates
// the file `state`) and passes afterwards; with always it fails every time.
func flakyFailRepo(t *testing.T, always bool) (repo, data string) {
	t.Helper()
	cmdtest.PrependPath(t, cmdtest.SharedGx(t))
	repo, data = registeredCheckRepo(t, `{"test":{"full":"gx brief go-test ./..."}}`)
	state := filepath.Join(t.TempDir(), "state")
	body := "_, err := os.Stat(" + strconv.Quote(state) + ")\n\tif err != nil {\n\t\tos.WriteFile(" + strconv.Quote(state) + ", nil, 0o644)\n\t\tt.Error(\"boom\")\n\t}"
	if always {
		body = `t.Error("boom")`
	}
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestFlaky(t *testing.T) {\n\t"+body+"\n\t_ = os.Stat\n}\n")
	testutil.CommitAll(t, repo, "flaky")
	return repo, data
}

func TestCheck_FailedTestIsRerunAlone(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	t.Run("passes on the re-run: exits 0, warns, record keeps the warning", func(t *testing.T) {
		repo, data := flakyFailRepo(t, false)
		out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
		if code != 0 || !strings.Contains(out, "flaky test example.com/tiny.TestFlaky failed, then passed when re-run alone") {
			t.Fatalf("exit %d; want 0 with a flaky warning\n%s", code, out)
		}
		if strings.Contains(out, "in the full run") {
			t.Errorf("a test with no slow limit got a timing note\n%s", out)
		}
		recs, _ := check.ReadRecords(data, "p")
		k := kindRecord(t, recs[0], "test")
		if len(k.Warnings) != 1 || len(k.Failed) != 0 {
			t.Errorf("record = %+v; want one warning and no failures", k)
		}
		log, err := os.ReadFile(k.Log)
		if err != nil || !strings.Contains(string(log), "\nflaky test example.com/tiny.TestFlaky failed, then passed when re-run alone\n") {
			t.Errorf("test log lacks the flaky line (%v):\n%s", err, log)
		}
	})
	t.Run("fails again: exits 1 and names the test", func(t *testing.T) {
		repo, _ := flakyFailRepo(t, true)
		out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
		if code != 1 || !strings.Contains(out, "example.com/tiny.TestFlaky") || strings.Contains(out, "flaky test") {
			t.Fatalf("exit %d; want 1 naming the test\n%s", code, out)
		}
	})
}
