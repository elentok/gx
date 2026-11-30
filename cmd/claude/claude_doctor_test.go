package claude

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/claudedoctor"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/nativerunner"
)

func configWithAgentRunner(agentRunner string) func() (config.Config, error) {
	return func() (config.Config, error) {
		return config.Config{AgentRunner: agentRunner}, nil
	}
}

func TestRunClaudeDoctor_DefaultRunnerFollowsConfig(t *testing.T) {
	t.Parallel()
	table := []claudedoctor.Check{
		{Runner: "headless", Name: "h", Mode: claudedoctor.Fixture, Run: func(claudedoctor.Input) (string, bool) { return "", true }},
		{Runner: "pty", Name: "p", Mode: claudedoctor.Fixture, Run: func(claudedoctor.Input) (string, bool) { return "", true }},
	}
	cases := []struct {
		agentRunner, wantRunner, wantHeader string
	}{
		{"pty", "pty", "runner: pty (agent-runner pty)"},
		{"headless", "headless", "runner: headless (agent-runner headless)"},
		{"auto", "pty", "runner: pty (agent-runner auto)"},
		{"", "pty", "runner: pty (agent-runner auto)"},
	}
	for _, tc := range cases {
		out := &strings.Builder{}
		d := testDeps(out, &strings.Builder{})
		d.LoadConfig = configWithAgentRunner(tc.agentRunner)
		if err := runClaudeDoctor(d, claudeDoctorOptions{table: table}, fixtureDoctorSource(t), ""); err != nil {
			t.Fatalf("agent-runner %s: %v", tc.agentRunner, err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if lines[0] != tc.wantHeader {
			t.Errorf("agent-runner %s: header = %q, want %q", tc.agentRunner, lines[0], tc.wantHeader)
		}
		wantName := tc.wantRunner[:1]
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, "PASS "+wantName+" ") {
			t.Errorf("agent-runner %s: ran %q, want check %q", tc.agentRunner, last, wantName)
		}
	}
}

func TestRunClaudeDoctor_ExplicitRunnerHasNoRunnerHeader(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})
	d.LoadConfig = configWithAgentRunner("pty")
	if err := runClaudeDoctor(d, claudeDoctorOptions{runner: "headless", table: claudedoctor.Table[:1]}, fixtureDoctorSource(t), ""); err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	if strings.Contains(out.String(), "runner:") {
		t.Errorf("output = %q, want no runner header", out.String())
	}
}

func TestRunClaudeDoctor_DefaultedRunnerJSONIsUnchanged(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})
	d.LoadConfig = configWithAgentRunner("pty")
	opts := claudeDoctorOptions{json: true, table: claudedoctor.Table[:1]}
	if err := runClaudeDoctor(d, opts, fixtureDoctorSource(t), ""); err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "[]" {
		t.Errorf("output = %q, want []", got)
	}
}

func TestRunClaudeDoctor_ShowsTheScreenUnderAFail(t *testing.T) {
	t.Parallel()
	run := func(asJSON bool) string {
		out := &strings.Builder{}
		d := testDeps(out, &strings.Builder{})
		opts := claudeDoctorOptions{runner: "pty", json: asJSON, table: []claudedoctor.Check{
			{Runner: "pty", Name: "fine", Mode: claudedoctor.Fixture, Session: "drawn", Run: func(claudedoctor.Input) (string, bool) { return "ok", true }},
			{Runner: "pty", Name: "broken", Mode: claudedoctor.Fixture, Session: "drawn", Run: func(claudedoctor.Input) (string, bool) { return "nope", false }},
		}}
		src := claudedoctor.Source{Session: func(string) (claudedoctor.Recording, error) {
			return claudedoctor.Recording{Frames: []string{"Allow?   \n\n  1. Yes\n   \n"}}, nil
		}}
		if err := runClaudeDoctor(d, opts, src, ""); err == nil {
			t.Fatal("runClaudeDoctor passed, want exit 1")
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
	if _, ok := got[0]["screen"]; ok || got[1]["screen"] == "" {
		t.Errorf("results = %v, want screen on the FAIL only", got)
	}
}

func fixtureDoctorSource(t *testing.T) claudedoctor.Source {
	t.Helper()
	src, err := claudedoctor.FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	return src
}

func TestRunClaudeDoctor_PrintsHeaderAndResultLines(t *testing.T) {
	t.Parallel()
	out, errOut := &strings.Builder{}, &strings.Builder{}
	d := testDeps(out, errOut)

	err := runClaudeDoctor(d, claudeDoctorOptions{runner: "headless"}, fixtureDoctorSource(t), "")
	if err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	wantHeader := "claude 2.1.293 (MinClaudeVersion " + nativerunner.MinClaudeVersion + ")"
	if lines[0] != wantHeader {
		t.Errorf("header = %q, want %q", lines[0], wantHeader)
	}
	if lines[1] != "PASS claude-version - 2.1.293 >= "+nativerunner.MinClaudeVersion {
		t.Errorf("result line = %q", lines[1])
	}
	if errOut.Len() != 0 {
		t.Errorf("unexpected stderr: %q", errOut.String())
	}
}

func TestRunClaudeDoctor_FailExitsOne(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})
	src := claudedoctor.Source{Live: true, ClaudeVersion: "1.0.0"}

	err := runClaudeDoctor(d, claudeDoctorOptions{runner: "headless"}, src, "")
	var exitErr *cmdbase.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("err = %v, want ExitError{1}", err)
	}
	if !strings.Contains(out.String(), "FAIL claude-version - ") {
		t.Errorf("output missing FAIL line: %q", out.String())
	}
}

func TestRunClaudeDoctor_DialogChecks(t *testing.T) {
	t.Parallel()
	names := []string{
		"question-dialog-single", "question-dialog-multi-question", "question-dialog-multi-select",
		"question-dialog-review", "question-dialog-preview", "question-dialog-panel", "permission-dialog-panel",
	}
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})
	if err := runClaudeDoctor(d, claudeDoctorOptions{runner: "pty"}, fixtureDoctorSource(t), ""); err != nil {
		t.Fatalf("runClaudeDoctor: %v\n%s", err, out)
	}
	for _, name := range names {
		if !strings.Contains(out.String(), "PASS "+name+" - ") {
			t.Errorf("output missing PASS %s:\n%s", name, out)
		}
	}

	out.Reset()
	broken := fixtureDoctorSource(t)
	fixtures := broken.Session
	broken.Session = func(name string) (claudedoctor.Recording, error) {
		if name == "pty-ask-review" {
			return claudedoctor.Recording{}, nil
		}
		return fixtures(name)
	}
	err := runClaudeDoctor(d, claudeDoctorOptions{runner: "pty"}, broken, "")
	var exitErr *cmdbase.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("err = %v, want ExitError{1}", err)
	}
	if !strings.Contains(out.String(), "FAIL question-dialog-review - ") {
		t.Errorf("output missing FAIL line:\n%s", out)
	}
}

func TestRunClaudeDoctor_JSON(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})

	opts := claudeDoctorOptions{runner: "headless", json: true, table: claudedoctor.Table[:1]}
	if err := runClaudeDoctor(d, opts, fixtureDoctorSource(t), ""); err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	var got []map[string]string
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("output is not a JSON array: %v\n%s", err, out.String())
	}
	want := map[string]string{"runner": "headless", "name": "claude-version", "mode": "fixture", "status": "PASS", "detail": "2.1.293 >= " + nativerunner.MinClaudeVersion}
	if len(got) != 1 || len(got[0]) != len(want) {
		t.Fatalf("got %v, want [%v]", got, want)
	}
	for k, v := range want {
		if got[0][k] != v {
			t.Errorf("%s = %q, want %q", k, got[0][k], v)
		}
	}
}

func TestRunClaudeDoctor_JSONIsEmptyArrayForRunnerWithoutChecks(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	d := testDeps(out, &strings.Builder{})

	opts := claudeDoctorOptions{runner: "pty", json: true, table: claudedoctor.Table[:1]}
	if err := runClaudeDoctor(d, opts, fixtureDoctorSource(t), ""); err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "[]" {
		t.Errorf("output = %q, want []", got)
	}
}

func TestRunClaudeDoctor_WarnsWhenLiveClaudeIsNewerThanFixtures(t *testing.T) {
	t.Parallel()
	errOut := &strings.Builder{}
	d := testDeps(&strings.Builder{}, errOut)
	src := claudedoctor.Source{Live: true, ClaudeVersion: "2.1.400"}

	opts := claudeDoctorOptions{runner: "headless", table: claudedoctor.Table[:1]}
	if err := runClaudeDoctor(d, opts, src, "2.1.293"); err != nil {
		t.Fatalf("runClaudeDoctor: %v", err)
	}
	if !strings.Contains(errOut.String(), "newer than the test fixtures (2.1.293)") {
		t.Errorf("stderr = %q, want a newer-than-fixtures warning", errOut.String())
	}
}

func TestRunClaudeDoctor_RejectsUnknownRunner(t *testing.T) {
	t.Parallel()
	d := testDeps(&strings.Builder{}, &strings.Builder{})
	for _, runner := range []string{"herdr", "auto", "bogus"} {
		if err := runClaudeDoctor(d, claudeDoctorOptions{runner: runner}, claudedoctor.Source{}, ""); err == nil {
			t.Errorf("--runner %s: expected an error", runner)
		}
	}
}
