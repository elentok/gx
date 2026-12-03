package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// followUp files an open follow-up with the given Problem text in the fixture project.
func (f *finishFixture) followUp(t *testing.T, id, problem string) {
	t.Helper()
	dir := filepath.Join(f.projectDir, "follow-ups")
	if err := os.MkdirAll(filepath.Join(dir, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, dir, "ticket.md", "---\nstatus: open\n---\n\n# Follow-ups\n")
	cmdtest.WriteTicketFile(t, filepath.Join(dir, "issues", id+"-x.md"), "---\nid: \""+id+"\"\nstatus: open\ntype: research\n---\n\n# Flake\n\n## Problem\n"+problem+"\n")
}

func TestExecute_TicketsSet_FinishGuardFailureNames(t *testing.T) {
	const (
		size    = "github.com/elentok/gx/sizeguard.TestSizeLimits"
		vitest  = "src/pages/X.test.tsx.shows the title"
		pkgFail = "github.com/elentok/gx/sizeguard package failed"
	)
	// matched is the text the follow-up covers the failure with; empty means it does not.
	cases := []struct{ name, failing, problem, matched string }{
		{"full import path", size, size + " fails.", size},
		{"short form", size, "`sizeguard.TestSizeLimits` fails.", "sizeguard.TestSizeLimits"},
		{"shared host only", size, "github.com/elentok/gx/skills/skilltext.TestAgentIndexLineLength fails.", ""},
		{"bare test name", size, "TestSizeLimits fails.", ""},
		{"longer test name", size, "sizeguard.TestSizeLimitsOfDocs fails.", ""},
		{"longer package name", size, "bigsizeguard.TestSizeLimits fails.", ""},
		{"subtest by short parent", size + "/docs.md", "sizeguard.TestSizeLimits fails.", "sizeguard.TestSizeLimits"},
		{"subtest by full parent", size + "/docs", size + " fails.", size},
		{"subtest with no package", "TestA/x", "TestA fails.", "TestA"},
		{"vitest full name", vitest, vitest + " fails.", vitest},
		{"vitest base file name", vitest, "X.test.tsx.shows the title fails.", "X.test.tsx.shows the title"},
		{"vitest folder only", vitest, "Something under src fails.", ""},
		{"package failure", pkgFail, pkgFail + ".", pkgFail},
		{"package failure by host", pkgFail, "github.com is down.", ""},
		{"flow name is not cut", "flows/login", "flows are slow.", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFinishFixture(t)
			cmdtest.CommitFile(t, f.wt, "a.txt", "a")
			f.followUp(t, "07", c.problem)
			f.record(t, check.ExitFail, "", c.failing)

			hint := "known flake: p:follow-ups/07 (" + c.failing + `) matched "` + c.matched + `"`
			err := f.finish(t)
			switch {
			case err == nil:
				t.Fatal("no addresses: want a refusal")
			case c.matched == "" && strings.Contains(err.Error(), "known flake"):
				t.Errorf("want no known-flake line, got %v", err)
			case c.matched != "" && !strings.Contains(err.Error(), hint):
				t.Errorf("want %s, got %v", hint, err)
			}

			err = f.finish(t, "--check-failures=p:follow-ups/07")
			if c.matched != "" && err != nil {
				t.Errorf("want the follow-up accepted, got %v", err)
			}
			if c.matched == "" && (err == nil || !strings.Contains(err.Error(), "do not name these failing tests")) {
				t.Errorf("want the follow-up refused, got %v", err)
			}
		})
	}
}
