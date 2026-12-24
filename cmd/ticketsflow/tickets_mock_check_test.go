package ticketsflow

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockrun"
)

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
