package ticketsflow

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockrun"
)

func TestMockBuildCommands_StopBeforeTheBuildLeavesNoLogAndHelpNamesIt(t *testing.T) {
	f := newHandOverFixture(t)
	for _, args := range [][]string{
		{"tickets", "mock", "check", "mine:epic/03"},
		{"tickets", "mock", "repair", "mine:epic/03", "--mock", f.mock, "--state", "down"},
	} {
		var stdout bytes.Buffer
		d := testDeps(t, &stdout, io.Discard, func() (string, error) { return f.cwd, nil })
		dataDir, err := d.Env.Dirs().DataDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := execute(t, args, d); err == nil {
			t.Errorf("%v: err = nil, want a stop before the build", args)
		}
		if logs, _ := filepath.Glob(filepath.Join(dataDir, "brief", "*-mock-web-build*.log")); len(logs) != 0 {
			t.Errorf("%v made a log: %v", args, logs)
		}

		if err := execute(t, []string{"tickets", "mock", args[2], "--help"}, d); err != nil {
			t.Fatal(err)
		}
		if help := strings.Join(strings.Fields(stdout.String()), " "); !strings.Contains(help, "brief folder of the gx data directory") {
			t.Errorf("%s help does not name the log location:\n%s", args[2], stdout.String())
		}
	}
}

// A recorded run settles the finish as the same hand-written lines do.
func TestFinish_RecordedRunSettlesTheMockCheck(t *testing.T) {
	f := newHandOverFixture(t)
	testutil.WriteFile(t, f.cwd, "webui/src/a.ts", "a")
	testutil.CommitAll(t, f.cwd, "add web")
	testutil.WriteFile(t, filepath.Dir(f.mock), filepath.Base(f.mock),
		`<div data-mock-state="down" data-mock-width="390" data-mock-scenario="s"><b data-mock-part="pill"></b><i data-mock-part="strip"></i></div>`)
	wt := filepath.Join(t.TempDir(), "wt")
	testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)
	if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "not checked") {
		t.Fatalf("finish before the run = %v, want not checked", err)
	}

	err := mockrun.Run(context.Background(), mockrun.Options{
		TicketPath: f.orig, ProjectDir: filepath.Dir(filepath.Dir(filepath.Dir(f.orig))),
		Browser: mockcapture.Browser{Dir: wt}, Out: io.Discard,
	}, mockrun.Deps{
		Prepare: func(context.Context, string) error { return nil },
		Start: func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
			return mockcapture.Fixture{Stop: func() error { return nil }}, nil
		},
		Compare: func(context.Context, mockcapture.Browser, mockcapture.CompareRequest) (mockcapture.Compared, error) {
			return mockcapture.Compared{Parts: []mockcapture.ComparedPart{{Name: "pill"}, {Name: "strip"}}}, nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := f.finish(t); err != nil && strings.Contains(err.Error(), "not checked") {
		t.Fatalf("finish after the run = %v, want every state checked", err)
	}
}
