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

func TestLintClaims_TestPatternMissNamesTheCreationMark(t *testing.T) {
	env := LintEnv{GoTests: []string{"TestOther"}}
	lint := func(what string) LintReport {
		entry := LintEntry{Name: "01", Type: "implement", Body: "## What to build\n\n" + what + " `-run 'TestGone'`.\n"}
		return LintClaims([]LintEntry{entry}, nil, env)
	}

	unmarked := lint("Run").Misses
	want := "matches no Test function (if the ticket creates it, put one of new, add, adds, added, adding within 5 words before the name, in What to build or Acceptance criteria)"
	if len(unmarked) != 1 || !strings.HasSuffix(unmarked[0].Text, want) {
		t.Errorf("unmarked misses = %+v, want one ending %q", unmarked, want)
	}
	if r := lint("It adds"); len(r.Misses) != 0 || len(r.Planned) != 1 {
		t.Errorf("marked: misses = %v, planned = %v, want the claim planned", r.Misses, r.Planned)
	}
	blocker := LintEntry{Name: "01", Type: "implement", Body: "## Acceptance criteria\n\n- [ ] adds `TestGone`\n"}
	blocked := LintEntry{Name: "02", Type: "implement", BlockedBy: []string{"01"}, Body: "## What to build\n\nRun `-run 'TestGone'`.\n"}
	if r := LintClaims([]LintEntry{blocker, blocked}, nil, env); len(r.Misses) != 0 {
		t.Errorf("marked by a blocker: misses = %v, want none", r.Misses)
	}
}

func TestLintClaims_UnknownFlowMissNamesTheMarkAndNearestFlows(t *testing.T) {
	env := LintEnv{Flows: map[int]bool{2: true, 5: true, 7: true, 9: true, 20: true, 30: true, 40: true, 50: true}}
	for body, want := range map[string]string{
		"Covers flow 10.": "nearest catalog flows: 5, 7, 9, 20, 30, 40",
		"Covers flow 3.":  "nearest catalog flows: 2, 5, 7, 9",
		"Covers flow 99.": "nearest catalog flows: 30, 40, 50",
	} {
		n := strings.TrimSuffix(strings.TrimPrefix(body, "Covers "), ".")
		got := ClaimMisses(body, env)
		if len(got) != 1 || !strings.Contains(got[0], n+" is not in the catalog") || !strings.Contains(got[0], "`new "+n+"`") || !strings.HasSuffix(got[0], want) {
			t.Errorf("%s: misses = %v, want the mark rule and %q", body, got, want)
		}
	}
}

func TestLintClaims_ExtensionlessModulePath(t *testing.T) {
	root := t.TempDir()
	writeWebuiFile(t, root, "webui/src/agents/modelName.ts", "")
	writeWebuiFile(t, root, "webui/src/agents/ModelPicker.tsx", "")
	writeWebuiFile(t, root, "webui/src/agents/rows.test.ts", "")
	env := NewLintEnv(root, nil)
	for _, claim := range []string{"webui/src/agents/modelName", "src/agents/ModelPicker", "webui/src/agents/rows.test"} {
		if got := ClaimMisses("See `"+claim+"`.", env); len(got) != 0 {
			t.Errorf("%s: misses = %v, want none", claim, got)
		}
	}
	for _, claim := range []string{"webui/src/agents/gone", "webui/src/agents/modelPicker"} {
		got := ClaimMisses("See `"+claim+"`.", env)
		if len(got) != 1 || !strings.Contains(got[0], "no such file") {
			t.Errorf("%s: misses = %v, want one no such file", claim, got)
		}
	}
}

func TestLintClaims_PackageDirIsPlannedByACreationWord(t *testing.T) {
	env := LintEnv{Root: t.TempDir()}
	run := "## What to build\n\nRun `go test ./upload/...`.\n"
	lint := func(body string, blockers ...LintEntry) LintReport {
		entry := LintEntry{Name: "02", Type: "implement", Body: body}
		for _, b := range blockers {
			entry.BlockedBy = append(entry.BlockedBy, b.Name)
		}
		return LintClaims([]LintEntry{entry}, blockers, env)
	}

	if r := lint(run); len(r.Misses) != 1 {
		t.Errorf("unmarked misses = %+v, want one", r.Misses)
	}
	blocker := LintEntry{Name: "01", Type: "implement", Body: "## Acceptance criteria\n\n- [ ] adds `upload/`\n"}
	for name, r := range map[string]LintReport{
		"in the entry":      lint("## What to build\n\nIt adds `upload`.\nRun `go test ./upload/...`.\n"),
		"through a blocker": lint(run, blocker),
	} {
		if len(r.Misses) != 0 || len(r.Planned) != 1 {
			t.Errorf("%s: misses = %v, planned = %v, want the claim planned", name, r.Misses, r.Planned)
		}
	}
}

func TestLintClaims_MissingFileFuncIsPlannedByEitherMark(t *testing.T) {
	env := LintEnv{Root: t.TempDir()}
	for name, what := range map[string]string{
		"file marked":     "Adds `webui/src/Upload.tsx`.\nSee `webui/src/Upload.tsx:useUpload`.",
		"function marked": "Adds `useUpload`.\nSee `webui/src/Upload.tsx:useUpload`.",
	} {
		entry := LintEntry{Name: "01", Type: "implement", Body: "## What to build\n\n" + what + "\n"}
		if r := LintClaims([]LintEntry{entry}, nil, env); len(r.Misses) != 0 {
			t.Errorf("%s: misses = %v, want none", name, r.Misses)
		}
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

func TestLintClaims_Suggest(t *testing.T) {
	root := t.TempDir()
	writeWebuiFile(t, root, "webui/src/agents/FailureBanner.tsx", "")
	writeWebuiFile(t, root, "webui/src/a/Twin.tsx", "")
	writeWebuiFile(t, root, "webui/src/b/Twin.tsx", "")
	env := NewLintEnv(root, nil)
	for _, c := range []struct{ name, body, want string }{
		{"short path names the full path", "See `agents/FailureBanner.tsx`.", "no such file; did you mean webui/src/agents/FailureBanner.tsx"},
		{"file:func lists both", "See `Twin.tsx:Twin`.", "did you mean webui/src/a/Twin.tsx, webui/src/b/Twin.tsx"},
	} {
		got := ClaimMisses(c.body, env)
		if len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: misses = %v, want %q", c.name, got, c.want)
		}
	}
	got := ClaimMisses("See `agents/Gone.tsx`.", env)
	if len(got) != 1 || !strings.Contains(got[0], "no such file") || strings.Contains(got[0], "did you mean") {
		t.Errorf("no match: misses = %v", got)
	}
	if got := ClaimMisses("See `webui/src/agents/FailureBanner.tsx`.", env); len(got) != 0 {
		t.Errorf("full path: misses = %v", got)
	}
	entry := LintEntry{Name: "01", Type: "implement", Body: "## What to build\n\nAdd a new `agents/FailureBanner.tsx` file.\n"}
	if r := LintClaims([]LintEntry{entry}, nil, env); len(r.Misses) != 0 || len(r.Planned) != 1 {
		t.Errorf("creation word: misses = %v, planned = %v", r.Misses, r.Planned)
	}
}
