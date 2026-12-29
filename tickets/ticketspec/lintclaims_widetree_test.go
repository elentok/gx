package ticketspec

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec/repowalk"
)

func TestLintClaims_WideTestTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	addTestDir := func(dir string) {
		writeFile(t, filepath.Join(root, dir, "x_test.go"), "package x\n")
	}
	for i := range repowalk.MaxTestDirs + 1 {
		addTestDir(fmt.Sprintf("wide/p%02d", i))
	}
	for i := range repowalk.MaxTestDirs {
		addTestDir(fmt.Sprintf("narrow/p%02d", i))
	}
	// Were any of these counted, narrow would be over the limit.
	for _, skipped := range []string{"testdata", "vendor", "node_modules", ".worktrees"} {
		addTestDir(filepath.Join("narrow", skipped, "p"))
	}
	env := LintEnv{Root: root}
	lint := func(typ, section, content string) LintReport {
		return LintClaims([]LintEntry{{Name: "a", Type: typ, Body: "## " + section + "\n\n" + content + "\n"}}, nil, env)
	}

	wideTreeCount := fmt.Sprintf("%d test packages", repowalk.MaxTestDirs+1)
	refused := []struct{ section, command, count string }{
		{"Test seams", "gx brief go-test -run 'TestX' ./wide/...", wideTreeCount},
		{"Where to look", "go test ./wide/...", wideTreeCount},
		{"Acceptance criteria", "gx brief -C wide go-test ./...", wideTreeCount},
		{"Test seams", "gx brief go-test ./...", fmt.Sprintf("%d test packages", 2*repowalk.MaxTestDirs+1)},
	}
	for _, c := range refused {
		r := lint("implement", c.section, "Run `"+c.command+"`.")
		if !r.Refused() || len(r.Misses) != 1 {
			t.Errorf("%s in %s: report = %+v, want one refusal", c.command, c.section, r)
			continue
		}
		for _, want := range []string{c.command, c.count, "name the packages"} {
			if !strings.Contains(r.Misses[0].Text, want) {
				t.Errorf("miss %q lacks %q", r.Misses[0].Text, want)
			}
		}
	}

	allowed := []struct{ name, section, content string }{
		{"tree at the limit", "Test seams", "`go test ./narrow/...`"},
		{"one package", "Test seams", "`go test ./wide/p00`"},
		{"go-build", "Test seams", "`gx brief go-build ./wide/...`"},
		{"go-vet", "Test seams", "`gx brief go-vet ./wide/...`"},
		{"What to build", "What to build", "`go test ./wide/...`"},
		{"fenced block", "Test seams", "```\ngo test ./wide/...\n```"},
	}
	for _, c := range allowed {
		if r := lint("implement", c.section, c.content); len(r.Misses)+len(r.Warnings)+len(r.Planned) != 0 {
			t.Errorf("%s: report = %+v, want none", c.name, r)
		}
	}

	r := lint("verify", "Test seams", "`go test ./wide/...`")
	if r.Refused() || len(r.Warnings) != 1 {
		t.Errorf("verify ticket: report = %+v, want one warning", r)
	}

	r = lint("implement", "Acceptance criteria", "- [ ] new `go test ./wide/...`")
	if !r.Refused() {
		t.Errorf("creation word: report = %+v, want a refusal", r)
	}

	r = lint("implement", "Test seams", "`go test ./gone/...`")
	if len(r.Misses) != 1 || !strings.Contains(r.Misses[0].Text, "gone") || strings.Contains(r.Misses[0].Text, "test packages") {
		t.Errorf("missing folder: report = %+v, want the missing path alone", r)
	}
}
