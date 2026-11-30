package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/codexdoctor"
)

func fixtureCodexSource(t *testing.T) codexdoctor.Source {
	t.Helper()
	src, err := codexdoctor.FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	return src
}

func TestRunCodexDoctor_PrintsLinesAndPassesOnFixtures(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(t, out, &strings.Builder{})
	if err := runCodexDoctor(d, codexDoctorOptions{}, fixtureCodexSource(t), ""); err != nil {
		t.Fatalf("runCodexDoctor: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if want := "codex 0.166.0 (MinCodexVersion 0.166.0)"; lines[0] != want {
		t.Errorf("header = %q, want %q", lines[0], want)
	}
	if want := "SKIP codex-version - live only"; lines[1] != want {
		t.Errorf("line 1 = %q, want %q", lines[1], want)
	}
	if !strings.HasPrefix(lines[2], "PASS rollout-format - ") {
		t.Errorf("line 2 = %q, want PASS rollout-format", lines[2])
	}
}

func TestRunCodexDoctor_ExitsOneOnFail(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(t, out, &strings.Builder{})
	opts := codexDoctorOptions{table: []codexdoctor.Check{
		{Name: "broken", Mode: codexdoctor.Fixture, Run: func(codexdoctor.Input) (string, bool) { return "nope", false }},
	}}
	err := runCodexDoctor(d, opts, fixtureCodexSource(t), "")
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("err = %v, want ExitError{1}", err)
	}
	if !strings.Contains(out.String(), "FAIL broken - nope\n") {
		t.Errorf("output = %q, want a FAIL line", out.String())
	}
}

func TestRunCodexDoctor_ShowsTheScreenUnderAFail(t *testing.T) {
	t.Parallel()
	run := func(asJSON bool) string {
		out := &strings.Builder{}
		d := testDeps(t, out, &strings.Builder{})
		opts := codexDoctorOptions{json: asJSON, table: []codexdoctor.Check{
			{Name: "fine", Mode: codexdoctor.Fixture, Session: "drawn", Run: func(codexdoctor.Input) (string, bool) { return "ok", true }},
			{Name: "broken", Mode: codexdoctor.Fixture, Session: "drawn", Run: func(codexdoctor.Input) (string, bool) { return "nope", false }},
		}}
		src := codexdoctor.Source{Session: func(string) (codexdoctor.Recording, error) {
			return codexdoctor.Recording{Frames: []codexdoctor.Frame{{Data: []byte("Allow?\r\n\r\n  1. Yes")}}}, nil
		}}
		if err := runCodexDoctor(d, opts, src, ""); err == nil {
			t.Fatal("runCodexDoctor passed, want exit 1")
		}
		return out.String()
	}

	if want := "PASS fine - ok\nFAIL broken - nope\n    Allow?\n\n      1. Yes\n"; !strings.HasSuffix(run(false), want) {
		t.Errorf("output = %q, want suffix %q", run(false), want)
	}
	var got []map[string]string
	if err := json.Unmarshal([]byte(run(true)), &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got[0]["screen"]; ok || got[1]["screen"] != "Allow?\n\n  1. Yes" {
		t.Errorf("results = %v, want screen on the FAIL only", got)
	}
}

func TestRunCodexDoctor_JSON(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(t, out, &strings.Builder{})
	if err := runCodexDoctor(d, codexDoctorOptions{json: true}, fixtureCodexSource(t), ""); err != nil {
		t.Fatalf("runCodexDoctor: %v", err)
	}
	var got []map[string]string
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("output is not a JSON array: %v\n%s", err, out.String())
	}
	if len(got) != len(codexdoctor.Table) || got[1]["name"] != "rollout-format" || got[1]["mode"] != "fixture" || got[1]["status"] != "PASS" {
		t.Errorf("results = %v", got)
	}
}

func TestRunCodexDoctor_WarnsWhenLiveCodexIsNewerThanFixtures(t *testing.T) {
	t.Parallel()
	stderr := &strings.Builder{}
	d := testDeps(t, &strings.Builder{}, stderr)
	src := fixtureCodexSource(t)
	src.Live, src.CodexVersion = true, "0.170.0"
	if err := runCodexDoctor(d, codexDoctorOptions{table: []codexdoctor.Check{}}, src, "0.166.0"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "codex 0.170.0 is newer than the test fixtures (0.166.0)") {
		t.Errorf("stderr = %q, want newer-than-fixtures warning", stderr.String())
	}
}

func TestRunCodexDoctor_RecordedSessionsLoadBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	frames := []codexdoctor.Frame{{T: 0.5, Data: []byte("\x1b]7501;state=idle:app=codex\a")}}
	src := codexdoctor.Record(codexdoctor.Source{
		Session: func(string) (codexdoctor.Recording, error) { return codexdoctor.Recording{Frames: frames}, nil },
	}, dir)
	sessions := []string{codexdoctor.TurnSession, codexdoctor.QuestionDialogSession, codexdoctor.PermissionDialogSession}
	var opts codexDoctorOptions
	for _, name := range sessions {
		opts.table = append(opts.table, codexdoctor.Check{Name: name, Mode: codexdoctor.Fixture, Session: name,
			Run: func(in codexdoctor.Input) (string, bool) { return "", len(in.Frames) == 1 }})
	}
	d := testDeps(t, &strings.Builder{}, &strings.Builder{})
	if err := runCodexDoctor(d, opts, src, ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range sessions {
		got, err := codexdoctor.ReadStream(dir + "/streams/" + name + ".jsonl")
		if err != nil || len(got) != 1 || got[0].T != 0.5 || !bytes.Equal(got[0].Data, frames[0].Data) {
			t.Errorf("%s: ReadStream = %v, %v, want the recorded frame", name, got, err)
		}
	}
}

func TestRunCodexDoctor_ListsTheDialogChecks(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(t, out, &strings.Builder{})
	if err := runCodexDoctor(d, codexDoctorOptions{}, fixtureCodexSource(t), ""); err != nil {
		t.Fatalf("runCodexDoctor: %v", err)
	}
	for _, name := range []string{"question-dialog", "permission-dialog", "blocked-report"} {
		if want := "SKIP " + name + " - needs codex-version\n"; !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestCodexDoctor_HelpListsJSONLikeClaudeDoctor(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	d := testDeps(t, &out, &out)
	if err := cmdtest.Run(t, d.Env, []string{"codex", "doctor", "--help"}, New(d)); err != nil {
		t.Fatalf("codex doctor --help: %v", err)
	}
	help := out.String()
	for _, flag := range []string{"--json", "--record"} {
		if !strings.Contains(help, flag) {
			t.Errorf("codex doctor --help lists no %s:\n%s", flag, help)
		}
	}
	if !strings.Contains(help, "codex doctor [flags]") {
		t.Errorf("usage line missing:\n%s", help)
	}
}
