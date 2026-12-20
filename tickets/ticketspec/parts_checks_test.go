package ticketspec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func partBody(build, where string) string {
	return "## What to build\n\n" + build + "\n\n## Test seams\n\n- none — text only\n\n" +
		"## Where to look\n\n" + where + "\n\n## Acceptance criteria\n\n- [ ] it works\n"
}

func checkIn(t *testing.T, parts ...Part) []string {
	t.Helper()
	project := t.TempDir()
	root := filepath.Join(project, "repo")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package pkg\n")
	writeFile(t, filepath.Join(root, "pkg", "a_test.go"), "package pkg\n\nfunc TestHere(t *testing.T) {}\n")
	return CheckParts(PartsCheck{
		Parts:    parts,
		Root:     root,
		EpicPath: filepath.Join(project, "ready-follow-ups"),
		Command: func(words, _ []string) []CommandProblem {
			if len(words) > 0 && words[0] == "nosuch" {
				return []CommandProblem{{Words: words, Text: `no such command "nosuch"`}}
			}
			return nil
		},
	})
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckParts_ReturnsEveryMiss(t *testing.T) {
	broken := "## What to build\n\n" + DraftMarker + " Change `pkg/gone.go`, run `-run 'TestGone'` and `gx nosuch`.\n" +
		"See {{part-2}}.\n\n## Where to look\n\n- `pkg/a.go`\n\n## Mock check\n\nMock file: `mocks/gone.html`\n"
	got := strings.Join(checkIn(t, Part{Body: broken}, Part{Body: partBody("Change it.", "- `pkg/a.go`")}), "\n")
	for _, want := range []string{
		"part 1: no ## Test seams section",
		"part 1: ## Acceptance criteria is missing or empty",
		"part 1: still has a",
		"pkg/gone.go",
		"TestGone",
		`no such command "nosuch"`,
		"gone.html",
		"part 1: body refers to {{part-2}}",
		"pkg/a.go",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("misses lack %q:\n%s", want, got)
		}
	}
}

func TestCheckParts_PerStateLineWithAWrongPartIsAMiss(t *testing.T) {
	project := t.TempDir()
	mock := filepath.Join(project, "demo", "mocks", "01.html")
	writeFile(t, mock, `<div data-mock-state="calm"><b data-mock-part="calm-part"></b></div><div data-mock-state="busy"><b data-mock-part="busy-part"></b></div>`)
	check := func(part string) string {
		return partBody("Change it.", "- `pkg/a.go`") + "\n## Mock check\n\n- " + mock + ", busy, 390px, parts: " + part + "\n"
	}
	root := filepath.Join(project, "repo")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package pkg\n")
	run := func(part string) string {
		return strings.Join(CheckParts(PartsCheck{
			Parts:    []Part{{Body: check(part)}},
			Root:     root,
			EpicPath: filepath.Join(project, "demo-impl"),
		}), "\n")
	}
	if got := run("calm-part"); !strings.Contains(got, "names a part calm-part that mock "+mock+" does not have in state busy") {
		t.Errorf("misses lack the wrong part:\n%s", got)
	}
	if got := run("busy-part"); strings.Contains(got, "names a part") {
		t.Errorf("a part of the state is a miss:\n%s", got)
	}
}

func TestCheckParts_ReportsAPartThatCannotBeParsed(t *testing.T) {
	// The first part's blocker is itself, which the ticket parser rejects.
	got := checkIn(t, Part{Body: partBody("Change it.", "- `pkg/a.go`"), BlockedBy: []int{1}})
	if !slices.ContainsFunc(got, func(miss string) bool { return strings.HasPrefix(miss, "part 1: invalid ticket") }) {
		t.Errorf("no parse miss: %q", got)
	}
}

func TestCheckParts_RefusesAnEmptySection(t *testing.T) {
	got := strings.Join(checkIn(t, Part{Body: partBody("", "")}), "\n")
	for _, want := range []string{"## What to build is missing or empty", "## Where to look is missing or empty"} {
		if !strings.Contains(got, want) {
			t.Errorf("misses lack %q:\n%s", want, got)
		}
	}
}

func TestCheckParts_RefusesTwoUnorderedPartsThatShareAFile(t *testing.T) {
	body := partBody("Change it.", "- `pkg/a.go`")
	got := strings.Join(checkIn(t, Part{Body: body}, Part{Body: body}), "\n")
	if !strings.Contains(got, "pkg/a.go") {
		t.Errorf("no overlap miss:\n%s", got)
	}
}

func TestCheckParts_PassesANameAnEarlierBlockerCreates(t *testing.T) {
	got := checkIn(t,
		Part{Body: partBody("Create the new file `pkg/new.go`.", "- `pkg/a.go`")},
		Part{Body: partBody("Change `pkg/new.go`, after {{part-1}}.", "- `pkg/a.go`"), BlockedBy: []int{1}},
	)
	if len(got) != 0 {
		t.Errorf("want no misses, got:\n%s", strings.Join(got, "\n"))
	}
}
