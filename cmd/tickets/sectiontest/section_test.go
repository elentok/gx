// Package sectiontest_test drives `gx tickets section` through its Execute path.
package sectiontest_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/server/prflow"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

func TestPRTextBodyKeepsItsHeadings(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	path := filepath.Join(epicPath, "issues", "01-pr-text.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicket(t, path, "01", "done", "pr-text")

	body := "## Summary\n\nWhy.\n\n## Comments\n\n````md\n```go\nx()\n```\n````\n\n~~~\n## in tildes\n~~~\n\n## Tickets\n\n- [x] one\n\n```"
	write := func(section, content string, flags ...string) {
		t.Helper()
		env := cmdbase.Env{Stdout: io.Discard, Stderr: io.Discard, Stdin: strings.NewReader(content), Env: cmdtest.EnvFor(t)}
		args := append(append([]string{"tickets", "section"}, flags...), path, section, "-")
		if err := cmdtest.Run(t, env, args, ticketscmd.New(ticketscmd.Deps{Env: env})); err != nil {
			t.Fatalf("write %s: %v", section, err)
		}
	}
	check := func(wantTitle, wantBody string) {
		t.Helper()
		title, got, ok := prflow.LatestText(epicPath)
		if !ok || title != wantTitle || got != wantBody {
			t.Errorf("LatestText = %q %q %v, want %q %q", title, got, ok, wantTitle, wantBody)
		}
		if reason, err := prflow.CheckText(path); err != nil || reason != "" {
			t.Errorf("CheckText = %q %v", reason, err)
		}
	}

	write("Resolution", "Title: First\nBody:\n## Old\n\nstale text\n")
	write("Comments", "not part of the PR")
	write("Resolution", "Title: Add x\nBody:\n"+body+"\n")
	check("Add x", body)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "stale text") || !strings.Contains(string(raw), "## Comments\n\nnot part of the PR") {
		t.Errorf("ticket after rewrite:\n%s", raw)
	}

	write("Resolution", "## More\n\ntail", "--append")
	check("Add x", body+"\n\n## More\n\ntail")
}
