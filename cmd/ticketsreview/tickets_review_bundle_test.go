package ticketsreview

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
)

// reviewBundleRepo builds a repo on main with one commit, then a feature
// branch whose changes are files (path -> content). It returns the repo and
// the isolated store with project "proj" and epic "epic" registered to it.
func reviewBundleRepo(t *testing.T, files map[string]string) (repo, store string) {
	t.Helper()
	store = cmdtest.IsolateTicketStore(t)
	repo = t.TempDir()
	env := cmdtest.EnvFor(t)
	gitRun := func(args ...string) {
		t.Helper()
		if _, stderr, err := git.Run(repo, env, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
	}
	gitRun("init", "-b", "main")
	gitRun("config", "user.email", "t@example.com")
	gitRun("config", "user.name", "T")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("add", ".")
	gitRun("commit", "-m", "base")
	gitRun("checkout", "-b", "ralph-loop/epic")
	for name, content := range files {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(files) > 0 {
		gitRun("add", ".")
		gitRun("commit", "-m", "epic/01: change things")
	}
	scratch := cmdtest.AddProject(t, store, "proj", repo)
	ticket := func(file, id, status, typ, body string) {
		fm := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n---\n" + body
		cmdtest.WriteEpicTicket(t, scratch, "epic", file, fm)
	}
	ticket("01-impl.md", "01", "done", "implement", "\n# Impl\n\n## Spec deviations\n\n- narrowed the thing\n")
	ticket("02-review.md", "02", "claimed", "code-review", "\n# Review\n")
	ticket("03-late.md", "03", "open", "implement", "\n# Late fix\n")
	return repo, store
}

func TestExecute_TicketsReviewBundle_SliceStories(t *testing.T) {
	t.Parallel()
	const first = "  - epic: first-impl\n    branch: first-impl\n    title: First\n    stories: [\"1\", \"2\"]\n    delivers: the first part\n"
	const own = "  - epic: epic\n    branch: epic\n"
	// Subtests share the parent's ticket store, so one repo serves every case.
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	design := filepath.Join(store, "proj", "design")
	if err := os.MkdirAll(design, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		slices string
		want   string // the section's body, or "" for no section
	}{
		"second slice": {
			first + own + "    title: Second\n    stories: [\"3\", \"4\"]\n    delivers: the second part\n",
			"This Slice's own user stories: 3, 4. Only these must be complete.",
		},
		"pure refactor": {
			first + own + "    title: Tidy\n    refactor: true\n    delivers: one lookup for both callers\n",
			"This Slice is a pure refactor with no user stories of its own. It delivers: one lookup for both callers",
		},
		"entry with no fields": {first + own, ""},
		"not a slice":          {first, ""},
	} {
		t.Run(name, func(t *testing.T) {
			entry := "---\nkind: map\nslices:\n" + tc.slices + "---\n"
			if err := os.WriteFile(filepath.Join(design, "ticket.md"), []byte(entry), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "bundle")
			if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
				t.Fatal(err)
			}
			index, err := os.ReadFile(filepath.Join(out, "index.md"))
			if err != nil {
				t.Fatal(err)
			}
			_, section, found := strings.Cut(string(index), "## Slice stories\n\n")
			section, _, _ = strings.Cut(section, "\n\n## Commits")
			if found != (tc.want != "") || section != tc.want {
				t.Errorf("Slice stories section = %q (found %v), want %q in:\n%s", section, found, tc.want, index)
			}
		})
	}
}

func TestExecute_TicketsReviewBundle_SplitsByAreaAndCapsSize(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("line of production code\n", 9000) // ~216 KB of diff
	repo, _ := reviewBundleRepo(t, map[string]string{
		"pkg/a.go":              big,
		"pkg/a_test.go":         "package pkg\n",
		"webui/src/App.tsx":     "export {}\n",
		"docs/notes.md":         "# notes\n",
		"pkg/testdata/f.json":   "{}\n",
		"pnpm-lock.yaml":        "lock\n",
		"docs/specs/epic.md":    "# spec\n",
		"skills/x/SKILL.md":     "# skill\n",
		"webui/e2e/flow.e2e.ts": "export {}\n",
	})
	out := filepath.Join(t.TempDir(), "bundle")
	text, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(text, "\n")
	for i, want := range []string{"bundle: " + out, "index: " + filepath.Join(out, "index.md"), "spec: docs/specs/epic.md", "merge-base: ", "commits: 1", "review skills:"} {
		if i >= len(lines) || !strings.HasPrefix(lines[i], want) {
			t.Errorf("stdout line %d is not %q:\n%s", i, want, text)
		}
	}
	if !strings.Contains(text, "gx-code-reviewer") {
		t.Errorf("stdout missing the review skill paths:\n%s", text)
	}
	const subject = "epic/01: change things"
	if strings.Contains(text, subject) {
		t.Errorf("stdout lists commits:\n%s", text)
	}
	index, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), subject) {
		t.Errorf("index.md missing the commit list:\n%s", index)
	}

	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var goParts int
	got := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(out, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > 50*1024 {
			t.Errorf("%s is %d bytes, want at most 50 KB", e.Name(), len(data))
		}
		got[e.Name()] = string(data)
		if strings.HasPrefix(e.Name(), "diff-go") {
			goParts++
		}
	}
	if goParts < 2 {
		t.Errorf("go diff parts = %d, want the big file split over at least 2", goParts)
	}
	all := ""
	for name, content := range got {
		if strings.HasSuffix(name, ".diff") {
			all += "\n" + name + "\n" + content
		}
	}
	for _, want := range []string{"diff-tests", "diff-web", "diff-docs", "a_test.go", "App.tsx", "notes.md"} {
		if !strings.Contains(all, want) {
			t.Errorf("diff files missing %q", want)
		}
	}
	// Fixtures and lockfiles stay out of every diff; docs stay out of code diffs.
	for _, bad := range []string{"testdata/f.json", "pnpm-lock.yaml"} {
		if strings.Contains(all, bad) {
			t.Errorf("diffs contain excluded %q", bad)
		}
	}
	for name, content := range got {
		if strings.HasPrefix(name, "diff-go") && strings.Contains(content, "notes.md") {
			t.Errorf("%s holds a docs file", name)
		}
	}
	if idx := got["index.md"]; !strings.Contains(idx, "pnpm-lock.yaml") || !strings.Contains(idx, "excluded") {
		t.Errorf("index.md does not list excluded files:\n%s", idx)
	}
}

// reviewBundleAreaChunks runs the command and returns index.md and one area's
// diff files in their numbered order.
func reviewBundleAreaChunks(t *testing.T, repo, area string) (index string, chunks []string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; ; n++ {
		chunk, err := os.ReadFile(filepath.Join(out, fmt.Sprintf("diff-%s-%d.diff", area, n)))
		if errors.Is(err, fs.ErrNotExist) {
			return string(data), chunks
		}
		if err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, string(chunk))
	}
}

func TestExecute_TicketsReviewBundle_ChunksAreReadSafe(t *testing.T) {
	t.Parallel()
	numbered := func(format string, n int) (lines []string) {
		for i := range n {
			lines = append(lines, fmt.Sprintf(format, i))
		}
		return lines
	}
	join := func(lines []string) string { return strings.Join(lines, "\n") + "\n" }

	// a.go gets many hunks, b.go one hunk over the byte cap, c.go one hunk that
	// is over the line cap while well under the byte cap.
	many := numbered("unchanged line %05d padded to make the diff big enough", 4000)
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": join(many)})
	env := cmdtest.EnvFor(t)
	gitRun := func(args ...string) string {
		t.Helper()
		stdout, stderr, err := git.Run(repo, env, args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
		return stdout
	}
	gitRun("branch", "-f", "main", "HEAD")
	var added []string
	for i := 0; i < len(many); i += 20 {
		many[i] = fmt.Sprintf("changed line %05d padded to make the diff big enough", i)
		added = append(added, "+"+many[i])
	}
	huge := numbered("huge hunk line %05d padded to make the hunk big", 3000)
	short := numbered("%d", 5000)
	for _, l := range slices.Concat(huge, short) {
		added = append(added, "+"+l)
	}
	for name, lines := range map[string][]string{"pkg/a.go": many, "pkg/b.go": huge, "pkg/c.go": short} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(join(lines)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun("add", ".")
	gitRun("commit", "-m", "epic/01: big change")
	whole := map[string]bool{}
	for line := range strings.SplitSeq(gitRun("diff", "main...HEAD"), "\n") {
		whole[line] = true
	}

	index, chunks := reviewBundleAreaChunks(t, repo, "go")

	var got []string
	for i, chunk := range chunks {
		name := fmt.Sprintf("diff-go-%d.diff", i+1)
		lines := strings.Split(strings.TrimSuffix(chunk, "\n"), "\n")
		if len(chunk) > 32*1024 || len(lines) >= 2000 {
			t.Errorf("%s is %d bytes, %d lines: over a cap", name, len(chunk), len(lines))
		}
		if !strings.HasPrefix(chunk, "diff --git ") {
			t.Errorf("%s does not start with a file header: %q", name, lines[0])
		}
		inHeader := false
		for j, line := range lines {
			switch {
			case !whole[line]:
				t.Errorf("%s holds a line git never printed (cut?): %q", name, line)
			case strings.HasPrefix(line, "diff --git "):
				inHeader = true
			case inHeader && strings.HasPrefix(line, "@@"):
				inHeader = false
				if !strings.HasPrefix(lines[j-1], "+++ ") {
					t.Errorf("%s: hunk follows an incomplete header: %q", name, lines[j-1])
				}
			case !inHeader && strings.HasPrefix(line, "+"):
				got = append(got, line)
			}
		}
		if want := fmt.Sprintf("%s (%d bytes, %d lines)", name, len(chunk), len(lines)); !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
	if !slices.Equal(got, added) {
		t.Errorf("added lines: got %d, want %d, each once and in order", len(got), len(added))
	}
	for _, file := range []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"} {
		var holding []string
		for i, chunk := range chunks {
			if strings.Contains(chunk, "diff --git a/"+file+" ") {
				holding = append(holding, fmt.Sprintf("diff-go-%d.diff", i+1))
			}
		}
		want := fmt.Sprintf("- %s: go, %s\n", file, strings.Join(holding, ", "))
		if len(holding) < 2 || !strings.Contains(index, want) {
			t.Errorf("index.md wants %q for a split file:\n%s", want, index)
		}
	}
}

func TestExecute_TicketsReviewBundle_CutsOnlyAnOversizedLine(t *testing.T) {
	t.Parallel()
	// Multi-byte runes, so a byte-offset cut would split a character.
	long := strings.Repeat("é€", 30_000)
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/long.go": "before\n" + long + "\nafter\n"})

	_, chunks := reviewBundleAreaChunks(t, repo, "go")

	var body strings.Builder
	for i, chunk := range chunks {
		if len(chunk) > 32*1024 || !utf8.ValidString(chunk) {
			t.Errorf("chunk %d is %d bytes, valid UTF-8 %v", i+1, len(chunk), utf8.ValidString(chunk))
		}
		header, hunk, ok := strings.Cut(chunk, "\n@@")
		if !ok || !strings.HasPrefix(header, "diff --git a/pkg/long.go ") {
			t.Fatalf("chunk %d has no header and hunk line", i+1)
		}
		_, content, _ := strings.Cut(hunk, "\n")
		body.WriteString(strings.ReplaceAll(content, "\n", ""))
	}
	if want := "+before+" + long + "+after"; body.String() != want {
		t.Errorf("rejoined content is %d bytes, want %d", body.Len(), len(want))
	}
	if !slices.ContainsFunc(chunks, func(c string) bool { return strings.Contains(c, "\n+before\n") }) {
		t.Errorf("the short line before the long one was cut")
	}
}

// reviewBundleOutput runs the command and returns index.md and every whole diff
// file joined.
func reviewBundleOutput(t *testing.T, repo string) (index, diffs string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(filepath.Join(out, "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case filepath.Base(name) == "index.md":
			index = string(data)
		case strings.HasPrefix(filepath.Base(name), "diff-"):
			diffs += string(data)
		}
	}
	return index, diffs
}

func TestExecute_TicketsReviewBundle_ExcludesTheEpicsNewSpec(t *testing.T) {
	t.Parallel()
	const specPath = "docs/specs/epic.md"
	bundle := func(t *testing.T, repo string) (read func(string) string, all string) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "bundle")
		if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
			t.Fatal(err)
		}
		read = func(name string) string {
			t.Helper()
			data, err := os.ReadFile(filepath.Join(out, name))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		names, err := filepath.Glob(filepath.Join(out, "*.diff"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			all += read(filepath.Base(name))
		}
		return read, all
	}

	// The cases run one after another: EnvFor shares one env per top-level test.
	t.Run("added spec is listed as excluded and in no diff file", func(t *testing.T) {
		repo, _ := reviewBundleRepo(t, map[string]string{
			specPath:        "# Spec\n\nSPEC-BODY-MARKER\n",
			"docs/notes.md": "NOTES-BODY-MARKER\n",
		})
		commitForTicket(t, repo, "01", map[string]string{specPath: "# Spec\n\nSPEC-BODY-MARKER\nmore\n"})
		read, all := bundle(t, repo)
		index := read("index.md")
		if want := "- " + specPath + ": excluded (spec)\n"; !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
		if want := "spec: " + specPath + "\n"; !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
		if strings.Contains(all, "SPEC-BODY-MARKER") {
			t.Errorf("a diff file holds the spec text")
		}
		if !strings.Contains(read("diff-docs-1.diff"), "NOTES-BODY-MARKER") {
			t.Errorf("diff-docs-1.diff lost the other new docs file")
		}
	})

	t.Run("edited spec stays in the docs chunks", func(t *testing.T) {
		repo, _ := reviewBundleRepo(t, nil)
		env := cmdtest.EnvFor(t)
		gitRun := func(args ...string) {
			t.Helper()
			if _, stderr, err := git.Run(repo, env, args...); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, stderr)
			}
		}
		gitRun("checkout", "main")
		if err := os.MkdirAll(filepath.Join(repo, "docs", "specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, specPath), []byte("# Spec\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun("add", ".")
		gitRun("commit", "-m", "add spec")
		gitRun("checkout", "ralph-loop/epic")
		gitRun("merge", "main")
		commitForTicket(t, repo, "01", map[string]string{specPath: "# Spec\n\nEDIT-BODY-MARKER\n"})
		read, all := bundle(t, repo)
		if !strings.Contains(read("diff-docs-1.diff"), "EDIT-BODY-MARKER") {
			t.Errorf("diff-docs-1.diff lacks the edited spec")
		}
		if strings.Contains(read("index.md"), "excluded (spec)") {
			t.Errorf("an edited spec is listed as excluded")
		}
		if !strings.Contains(all, "EDIT-BODY-MARKER") {
			t.Errorf("no diff file holds the edit")
		}
	})
}

func TestExecute_TicketsReviewBundle_StackedEpicStartsAtItsStartingPoint(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	env := cmdtest.EnvFor(t)
	gitRun := func(args ...string) string {
		t.Helper()
		stdout, stderr, err := git.Run(repo, env, args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
		return strings.TrimSpace(stdout)
	}
	commit := func(file, message string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, file), []byte("package pkg\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun("add", ".")
		gitRun("commit", "-m", message)
	}
	commit("first.go", "first work\n\nRalph-Loop-Ticket: first/01")
	point := gitRun("rev-parse", "HEAD")
	gitRun("update-ref", "refs/gx/squashed/first", point)
	commit("own.go", "own work\n\nRalph-Loop-Ticket: epic/01")
	tip := gitRun("rev-parse", "HEAD")

	index, diffs := reviewBundleOutput(t, repo)

	for _, want := range []string{"merge-base: " + point, "own work", "own.go"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
	for _, leftover := range []string{"first work", "first.go"} {
		if strings.Contains(index+diffs, leftover) {
			t.Errorf("bundle holds the first epic's %q:\n%s%s", leftover, index, diffs)
		}
	}
	if got := gitRun("rev-parse", "HEAD"); got != tip {
		t.Errorf("branch tip moved from %s to %s", tip, got)
	}
}

func TestExecute_TicketsReviewBundle_RenameListsBothPaths(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	env := cmdtest.EnvFor(t)
	for _, args := range [][]string{
		{"mv", "base.txt", "pkg.go"},
		{"commit", "-m", "epic/01: rename"},
	} {
		if _, stderr, err := git.Run(repo, env, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
	}
	index, diffs := reviewBundleOutput(t, repo)
	for _, want := range []string{"- base.txt: other, diff-other-1.diff", "- pkg.go: go, diff-go-1.diff"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
	for _, want := range []string{"diff --git a/base.txt b/base.txt\ndeleted file", "diff --git a/pkg.go b/pkg.go\nnew file"} {
		if !strings.Contains(diffs, want) {
			t.Errorf("diffs missing %q:\n%s", want, diffs)
		}
	}
}

func TestExecute_TicketsReviewBundle_OddPathsAndUserConfig(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, map[string]string{
		"pkg/a b.go":     "package spaced\n",
		"pkg/q\"é.go":    "package quoted\n",
		"pkg/typed.go":   "package typed\n",
		"pkg/z_other.go": "package other\n",
	})
	env := cmdtest.EnvFor(t)
	// A file turned into a symlink gives one name two diff parts.
	if err := os.Remove(filepath.Join(repo, "base.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("pkg/typed.go", filepath.Join(repo, "base.txt")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"commit", "-am", "epic/01: symlink"},
		{"config", "diff.noprefix", "true"},
		{"config", "color.ui", "always"},
		{"config", "diff.external", "false"},
	} {
		if _, stderr, err := git.Run(repo, env, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
	}
	index, diffs := reviewBundleOutput(t, repo)
	for _, want := range []string{"- pkg/a b.go: go, diff-go-1.diff\n", "- pkg/q\"é.go: go, diff-go-1.diff\n"} {
		if strings.Count(index, want) != 1 {
			t.Errorf("index.md wants %q once:\n%s", want, index)
		}
	}
	for want, n := range map[string]int{
		"diff --git a/pkg/a b.go b/pkg/a b.go\n":             1,
		"+package spaced\n":                                  1,
		"diff --git \"a/pkg/q\\\"é.go\" \"b/pkg/q\\\"é.go\"": 1,
		"+package quoted\n":                                  1,
		"diff --git a/base.txt b/base.txt\n":                 2,
	} {
		if got := strings.Count(diffs, want); got != n {
			t.Errorf("diffs hold %q %d times, want %d:\n%s", want, got, n, diffs)
		}
	}
}

func TestSplitReviewDiff_UnlistedPartIsAnError(t *testing.T) {
	t.Parallel()
	_, err := splitReviewDiff("diff --git a/x.go b/x.go\n+x\n", []string{"y.go"})
	if err == nil || !strings.Contains(err.Error(), "x.go") {
		t.Fatalf("err = %v, want an error naming the unlisted part", err)
	}
}

func TestReviewBundle_WritesTheSharedRules(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	out := filepath.Join(t.TempDir(), "bundle")
	stdout, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "rules.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"You must verify a suspicion before you report it",
		"finished through its own finish gate", "Never use a raw `go test`",
		"Open verify tickets own test gaps",
		"If the write is refused, do not retry under another name", "`Not read: none`", "`Covered:",
		"## Reading the bundle", "with the Read tool only", "(N lines omitted)",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("rules.md missing %q", want)
		}
	}
	index, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "rules.md") {
		t.Errorf("index.md does not name rules.md:\n%s", index)
	}
	if want := "rules: " + filepath.Join(out, "rules.md") + "\n"; !strings.Contains(stdout, want) {
		t.Errorf("stdout lacks %q:\n%s", want, stdout)
	}
}

func TestExecute_TicketsReviewBundle_ListsDeviationsAndPostHandoffTickets(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "deviations.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"narrowed the thing", "proj:epic/01", "- proj:epic/03 Late fix (open)\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("deviations.md missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "proj:epic/02") {
		t.Errorf("the code-review ticket itself is listed:\n%s", text)
	}
}

func TestExecute_TicketsReviewBundle_DigestsCodeTicketsInRanges(t *testing.T) {
	t.Parallel()
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	scratch := filepath.Join(store, "proj")
	ticket := func(id, status, typ, body string) {
		fm := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n---\n\n# Title " + id + "\n" + body
		cmdtest.WriteEpicTicket(t, scratch, "epic", id+"-t.md", fm)
	}
	ticket("04", "done", "verify", "")
	ticket("05", "done", "merge", "")
	ticket("06", "cancelled", "implement", "")
	// 01 and 03 come from the repo setup.
	code := []string{"01", "03"}
	for i := 7; i <= 30; i++ {
		id := fmt.Sprintf("%02d", i)
		ticket(id, "done", "implement", "\n## What to build\n\nbuild "+id+"\n\n## Spec deviations\n\n- deviation "+id+"\n")
		code = append(code, id)
	}
	ticket("31", "done", "implement", "\n## Problem\n\nbroken thing\n")
	ticket("32", "open", "implement", "\n## What to build\n\n"+strings.Repeat("é€", 30_000)+"\n"+
		strings.Repeat("line\n", 3000)+"\n## Spec deviations\n\n- deviation 32\n")
	code = append(code, "31", "32")

	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	index := read("index.md")
	if want := fmt.Sprintf("Code-changing tickets (M): %d\n", len(code)); !strings.Contains(index, want) {
		t.Errorf("index.md missing %q:\n%s", want, index)
	}

	var listed []string
	var all strings.Builder
	files, err := filepath.Glob(filepath.Join(out, "tickets-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= len(files); n++ {
		name := fmt.Sprintf("tickets-%d.md", n)
		text := read(name)
		all.WriteString(text)
		if len(text) > 50*1024 || strings.Count(text, "\n") >= 2000 || !utf8.ValidString(text) {
			t.Errorf("%s is not Read-safe: %d bytes, %d lines", name, len(text), strings.Count(text, "\n"))
		}
		var ids []string
		for line := range strings.Lines(text) {
			if rest, ok := strings.CutPrefix(line, "## proj:epic/"); ok {
				id, _, _ := strings.Cut(rest, " ")
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 || len(ids) > 12 {
			t.Fatalf("%s holds %d tickets, want 1 to 12", name, len(ids))
		}
		want := fmt.Sprintf("- %s: proj:epic/%s to proj:epic/%s, %d tickets\n", name, ids[0], ids[len(ids)-1], len(ids))
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
		listed = append(listed, ids...)
	}
	// Equal to the ascending list: every code ticket once, ranges never overlap.
	if !slices.Equal(listed, code) {
		t.Errorf("digest tickets = %v, want %v", listed, code)
	}
	for _, want := range []string{
		"## proj:epic/07 — Title 07\nstatus: done\n", "### What to build\n\nbuild 07\n", "- deviation 07\n",
		"- narrowed the thing\n", "### Problem\n\nbroken thing\n", "- deviation 32\n",
		"gx tickets show proj:epic/32",
	} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("digests missing %q", want)
		}
	}
}

func TestExecute_TicketsReviewBundle_ResolvesReviewSkills(t *testing.T) {
	t.Parallel()
	const repoRoot, claude, codex = "skills", ".claude/skills", ".agents/skills"
	const name = "gx-code-reviewer"
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	// git prints the resolved repo root, which differs under a symlinked temp dir.
	realRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		desc      string
		installed []string // roots holding the skill
		want      string   // winning root, "" for unresolved
	}{
		{"claude only", []string{claude}, claude},
		{"codex only", []string{codex}, codex},
		{"repo wins", []string{repoRoot, claude, codex}, repoRoot},
		{"claude beats codex", []string{claude, codex}, claude},
		{"none", nil, ""},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			// The subtests share one repo and Env, so each starts from no
			// repo skill and its own home.
			if err := os.RemoveAll(filepath.Join(realRepo, repoRoot)); err != nil {
				t.Fatal(err)
			}
			home := t.TempDir()
			cmdtest.SetEnvFor(t, "HOME", home)
			path := func(root string) string {
				base := home
				if root == repoRoot {
					base = realRepo
				}
				return filepath.Join(base, root, name, "SKILL.md")
			}
			for _, root := range tc.installed {
				if err := os.MkdirAll(filepath.Dir(path(root)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path(root), []byte("# skill\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(t.TempDir(), "bundle")
			text, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out)
			if err != nil {
				t.Fatal(err)
			}
			want := "- " + name + ": "
			if tc.want != "" {
				want += path(tc.want) + "\n"
			} else {
				want += fmt.Sprintf("unresolved (tried %s, %s, %s)\n", path(repoRoot), path(claude), path(codex))
			}
			index, err := os.ReadFile(filepath.Join(out, "index.md"))
			if err != nil {
				t.Fatal(err)
			}
			for from, got := range map[string]string{"stdout": text, "index.md": string(index)} {
				if !strings.Contains(got, want) {
					t.Errorf("%s missing %q:\n%s", from, want, got)
				}
			}
		})
	}
}

func TestExecute_TicketsReviewBundle_EmptyDiffFailsEarly(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	out := filepath.Join(t.TempDir(), "bundle")
	_, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out)
	if err == nil || !strings.Contains(err.Error(), "empty diff") {
		t.Fatalf("err = %v, want an empty diff error", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Errorf("bundle dir was created for an empty diff")
	}
}

func TestExecute_TicketsReviewBundle_ListsCommitlessSplitParents(t *testing.T) {
	t.Parallel()
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	scratch := filepath.Join(store, "proj")
	ticket := func(id, status, typ, parent string, commitless bool) {
		fm := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n"
		if parent != "" {
			fm += "parent: \"" + parent + "\"\n"
		}
		if commitless {
			fm += "commitless: true\n"
		}
		cmdtest.WriteEpicTicket(t, scratch, "epic", id+"-t.md", fm+"---\n\n# Title "+id+"\n")
	}
	ticket("10", "done", "implement", "", true) // listed with 11 and 12
	ticket("11", "done", "implement", "10", false)
	ticket("12", "done", "implement", "10", false)
	ticket("20", "done", "implement", "", false) // has commits of its own
	ticket("21", "done", "implement", "20", false)
	ticket("30", "done", "implement", "", true) // trailer commit, bare
	ticket("31", "done", "implement", "30", false)
	ticket("40", "done", "implement", "", true) // trailer commit, project-qualified
	ticket("41", "done", "implement", "40", false)
	ticket("50", "done", "implement", "", true) // only child is cancelled
	ticket("51", "cancelled", "implement", "50", false)
	ticket("60", "done", "implement", "", true) // nested split
	ticket("61", "done", "implement", "60", true)
	ticket("62", "done", "implement", "61", false)
	ticket("70", "open", "implement", "02", false) // fix child of the code-review ticket
	cmdtest.WriteEpicTicket(t, scratch, "epic", "10-t.md",
		"---\nid: \"10\"\nstatus: done\ntype: implement\ncommitless: true\n---\n\n# Title 10\n\n## Spec deviations\n\n- parent deviation\n")
	env := cmdtest.EnvFor(t)
	for _, id := range []string{"epic/30", "proj:epic/40"} {
		if _, stderr, err := git.Run(repo, env, "commit", "--allow-empty", "-m", "work\n\nRalph-Loop-Ticket: "+id); err != nil {
			t.Fatalf("git commit: %v\n%s", err, stderr)
		}
	}

	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "Split parents with no commit of their own:")
	section, _, _ = strings.Cut(section, "\n\n")
	want := "\n- proj:epic/10: proj:epic/11, proj:epic/12\n- proj:epic/60: proj:epic/61\n- proj:epic/61: proj:epic/62"
	if section != want {
		t.Errorf("split parent list = %q, want %q", section, want)
	}

	// Parents with no commit have no digest entry; the others keep theirs.
	var digests strings.Builder
	files, err := filepath.Glob(filepath.Join(out, "tickets-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		digests.Write(text)
	}
	all := digests.String()
	for _, id := range []string{"10", "60", "61"} {
		if strings.Contains(all, "## proj:epic/"+id+" ") {
			t.Errorf("digests have an entry for split parent %s", id)
		}
	}
	for _, id := range []string{"11", "20", "30", "40", "62"} {
		if !strings.Contains(all, "## proj:epic/"+id+" ") {
			t.Errorf("digests lack an entry for ticket %s", id)
		}
	}
	if want := fmt.Sprintf("Code-changing tickets (M): %d\n", strings.Count(all, "## proj:epic/")); !strings.Contains(string(data), want) {
		t.Errorf("index.md missing %q:\n%s", want, data)
	}
	if !strings.Contains(all, "proj:epic/10: - parent deviation\n") {
		t.Errorf("last digest lost the split parent's deviation line:\n%s", all)
	}
}

func TestExecute_TicketsReviewBundle_NoSplitParentsReadsNone(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Split parents with no commit of their own: none\n"; !strings.Contains(string(data), want) {
		t.Errorf("index.md missing %q:\n%s", want, data)
	}
}

// nonDigestBundle builds a bundle whose epic has verify, merge and cancelled
// tickets with the given deviation text, and returns a reader of its files.
func nonDigestBundle(t *testing.T, verifyDeviations string) (read func(name string) string, digests int) {
	t.Helper()
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	scratch := filepath.Join(store, "proj")
	ticket := func(id, status, typ, body string) {
		fm := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n---\n\n# Title " + id + "\n" + body
		cmdtest.WriteEpicTicket(t, scratch, "epic", id+"-t.md", fm)
	}
	ticket("04", "done", "verify", verifyDeviations)
	ticket("05", "done", "merge", "\n## Spec deviations\n\n- merge deviation\n")
	ticket("06", "cancelled", "implement", "\n## Spec deviations\n\n- cancelled deviation\n")
	ticket("07", "done", "verify", "\n## What to build\n\nno deviations here\n")
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(out, "tickets-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}, len(files)
}

func TestExecute_TicketsReviewBundle_LastDigestHoldsNonDigestDeviations(t *testing.T) {
	t.Parallel()
	read, n := nonDigestBundle(t, "\n## Spec deviations\n\n- verify deviation\n")
	want := []string{
		"proj:epic/04: - verify deviation\n",
		"proj:epic/05: - merge deviation\n",
		"proj:epic/06: - cancelled deviation\n",
	}
	for i := 1; i <= n; i++ {
		text := read(fmt.Sprintf("tickets-%d.md", i))
		for _, w := range want {
			if got := strings.Contains(text, w); got != (i == n) {
				t.Errorf("tickets-%d.md contains %q = %v, want %v", i, w, got, i == n)
			}
		}
		if strings.Contains(text, "proj:epic/07:") {
			t.Errorf("tickets-%d.md has a line for a ticket without deviations", i)
		}
	}
	// Tickets 01 and 03 are the code-changing ones.
	if index := read("index.md"); !strings.Contains(index, "Code-changing tickets (M): 2\n") {
		t.Errorf("index.md changed its code ticket count:\n%s", index)
	}
	if first := read("tickets-1.md"); !strings.Contains(first, "## proj:epic/01") || !strings.Contains(first, "## proj:epic/03") {
		t.Errorf("digest lost a code ticket entry:\n%s", first)
	}
}

func TestExecute_TicketsReviewBundle_NonDigestDeviationsAreCutToFit(t *testing.T) {
	t.Parallel()
	read, n := nonDigestBundle(t, "\n## Spec deviations\n\n"+strings.Repeat("- é€ big deviation\n", 20_000))
	last := read(fmt.Sprintf("tickets-%d.md", n))
	if len(last) > 50*1024 || strings.Count(last, "\n") >= 2000 || !utf8.ValidString(last) {
		t.Errorf("last digest is not Read-safe: %d bytes, %d lines", len(last), strings.Count(last, "\n"))
	}
	if !strings.Contains(last, "proj:epic/04: - é€ big deviation\n") || !strings.Contains(last, "deviations.md") {
		t.Errorf("last digest lacks the cut lines or the deviations file name:\n%.300s", last)
	}
	if !strings.Contains(read("tickets-1.md"), "## proj:epic/01") {
		t.Error("earlier ticket entries were cut")
	}
}
