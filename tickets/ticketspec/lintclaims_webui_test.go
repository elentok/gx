package ticketspec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeWebuiFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLintClaims_WebuiSpecWithoutPrefixIsFound(t *testing.T) {
	root := t.TempDir()
	writeWebuiFile(t, root, "webui/e2e/codex.e2e.ts", "")
	env := NewLintEnv(root, nil)
	if got := ClaimMisses("The flow `e2e/codex.e2e.ts` is red.", env); len(got) != 0 {
		t.Fatalf("misses = %v, want none", got)
	}
}

func TestLintClaims_WebuiMissingSpecStillMisses(t *testing.T) {
	root := t.TempDir()
	env := NewLintEnv(root, nil)
	got := ClaimMisses("The flow `e2e/gone.e2e.ts` is red.", env)
	if len(got) != 1 || !strings.Contains(got[0], "no such file") {
		t.Fatalf("misses = %v, want one no such file", got)
	}
}

func TestLintClaims_WebuiMissingSpecWithCreationWordIsExcused(t *testing.T) {
	root := t.TempDir()
	env := NewLintEnv(root, nil)
	entry := LintEntry{Name: "01", Type: "implement", Body: "## What to build\n\nAdd a new `e2e/gone.e2e.ts` flow.\n"}
	r := LintClaims([]LintEntry{entry}, nil, env)
	if len(r.Misses) != 0 || len(r.Planned) != 1 {
		t.Fatalf("misses = %v, planned = %v, want the claim planned", r.Misses, r.Planned)
	}
}

func TestLintClaims_WebuiRootFileWinsOverWebui(t *testing.T) {
	root := t.TempDir()
	writeWebuiFile(t, root, "e2e/notes.md", "## Root heading\n")
	writeWebuiFile(t, root, "webui/e2e/notes.md", "## Webui heading\n")
	env := NewLintEnv(root, nil)
	if got := ClaimMisses("`e2e/notes.md` `## Root heading`", env); len(got) != 0 {
		t.Fatalf("root heading missed: %v", got)
	}
	got := ClaimMisses("`e2e/notes.md` `## Webui heading`", env)
	if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "no such heading") }) {
		t.Fatalf("misses = %v, want the root file read, so a webui heading misses", got)
	}
}
