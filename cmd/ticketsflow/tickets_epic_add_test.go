package ticketsflow

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func setupEpicAddProject(t *testing.T) (cwd, project string) {
	t.Helper()
	store := isolateTicketStore(t)
	repo := testutil.TempRepo(t)
	return repo, addProject(t, store, "mine", repo)
}

func TestExecute_TicketsAddBody_MissingMock(t *testing.T) {
	for _, section := range []string{"Mock check", "Mock states"} {
		t.Run(section, func(t *testing.T) {
			cwd, project := setupEpicAddProject(t)
			epic := filepath.Join(project, "widget-impl")
			mock := filepath.Join(project, "widget", "mocks", "01.html")
			body := "# X\n\n## " + section + "\n\n- Mock file: `" + mock + "`\n"
			add := func() error {
				_, err := runIn(t, cwd, "tickets", "add", "mine:widget-impl", "--slug", "x", "--body", body)
				return err
			}

			if err := add(); err == nil || !strings.Contains(err.Error(), "## "+section+" names a missing mock "+mock) {
				t.Fatalf("err = %v", err)
			}
			if _, err := os.Stat(epic); !os.IsNotExist(err) {
				t.Fatalf("a refused add left the epic dir: %v", err)
			}

			testutil.WriteFile(t, filepath.Dir(mock), "01.html", "<html></html>")
			if err := add(); err != nil {
				t.Fatalf("add with the mock present: %v", err)
			}
		})
	}
}

func TestRunTicketsEpicAdd_CreatesEpics(t *testing.T) {
	cwd, project := setupEpicAddProject(t)

	for _, tc := range []struct {
		arg, kind, status, body string
		want                    []string
	}{
		{"mine:m", "map", "draft", "", []string{"kind: map", "status: draft", "# m"}},
		{"mine:l", "loop", "open", "", []string{"kind: loop", "status: open"}},
		{"bare", "loop", "open", "# Title\n\nwords\n", []string{"kind: loop", "# Title", "words"}},
		{"mine:a", "backlog", "open", "", []string{"kind: backlog", "status: open"}},
		{"mine:p", "loop", "draft", "---\ndestination_unconfirmed: true\n---\n\n# P\n", []string{"destination_unconfirmed: true", "# P"}},
	} {
		var out bytes.Buffer
		if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, tc.arg, tc.kind, tc.status, tc.body, &out); err != nil {
			t.Fatalf("%s: %v", tc.arg, err)
		}
		name := strings.TrimPrefix(tc.arg, "mine:")
		raw, err := os.ReadFile(filepath.Join(project, name, "ticket.md"))
		if err != nil {
			t.Fatalf("%s: %v", tc.arg, err)
		}
		for _, w := range tc.want {
			if !strings.Contains(string(raw), w) {
				t.Errorf("%s: ticket.md missing %q:\n%s", tc.arg, w, raw)
			}
		}
		if got, want := out.String(), "mine:"+name+"\n"; got != want {
			t.Errorf("%s: printed %q, want %q", tc.arg, got, want)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(project, "p", "ticket.md")); strings.Contains(string(raw), "---\n---\n") || strings.Count(string(raw), "---\n") != 2 {
		t.Errorf("body frontmatter was not merged into one block:\n%s", raw)
	}
}

func TestRunTicketsEpicAdd_ThirteenthBacklogIsRefused(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	for i := 0; i < tickets.MaxBacklogs; i++ {
		arg := "mine:backlog-" + string(rune('a'+i))
		if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, arg, "backlog", "open", "", &bytes.Buffer{}); err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
	}
	err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:extra", "backlog", "open", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "backlogs") {
		t.Fatalf("err = %v, want the backlog-limit refusal", err)
	}
	if _, statErr := os.Stat(filepath.Join(project, "extra")); statErr == nil {
		t.Error("refusal wrote an epic directory")
	}
}

func TestRunTicketsEpicAdd_StampsCreatedAtAndMapCompletedAt(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	for _, arg := range []string{"mine:m", "mine:other"} {
		kind := "map"
		if arg == "mine:other" {
			kind = "loop"
		}
		if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, arg, kind, "open", "", &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}
	if tickets.LoadEpicTicketMD(filepath.Join(project, "m")).CreatedAt.IsZero() {
		t.Error("new map has no created_at")
	}
	if !tickets.LoadEpicTicketMD(filepath.Join(project, "m")).CompletedAt.IsZero() {
		t.Error("map completed before its impl epic exists")
	}
	if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:m-impl", "loop", "open", "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	m := tickets.LoadEpicTicketMD(filepath.Join(project, "m"))
	impl := tickets.LoadEpicTicketMD(filepath.Join(project, "m-impl"))
	if impl.CreatedAt.IsZero() || m.CompletedAt.IsZero() || !m.CompletedAt.Equal(impl.CreatedAt) {
		t.Errorf("map completed_at %v, impl created_at %v; want equal and set", m.CompletedAt, impl.CreatedAt)
	}
	if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:other-impl", "loop", "open", "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !tickets.LoadEpicTicketMD(filepath.Join(project, "other")).CompletedAt.IsZero() {
		t.Error("a loop epic's completed_at was stamped by its -impl sibling")
	}
}

func TestRunTicketsEpicAdd_RefusalsWriteNothing(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:exists", "loop", "open", "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(project, "exists", "ticket.md"))

	for _, tc := range []struct {
		name, arg, kind, body, wantErr string
	}{
		{"server-stamped", "mine:x", "loop", "---\ncompleted_at: 2026-01-01T00:00:00Z\n---\n\n# X\n", "server-stamped"},
		{"created_at", "mine:x", "loop", "---\ncreated_at: 2026-01-01T00:00:00Z\n---\n\n# X\n", "server-stamped"},
		{"merged_at", "mine:x", "loop", "---\nmerged_at: 2026-01-01T00:00:00Z\n---\n\n# X\n", "server-stamped"},
		{"queued_at", "mine:x", "loop", "---\nqueued_at: 2026-01-01T00:00:00Z\n---\n\n# X\n", "server-stamped"},
		{"design_started_at", "mine:x", "loop", "---\ndesign_started_at: 2026-01-01T00:00:00Z\n---\n\n# X\n", "server-stamped"},
		{"range_base", "mine:x", "loop", "---\nrange_base: abc\n---\n\n# X\n", "server-stamped"},
		{"range_tip", "mine:x", "loop", "---\nrange_tip: abc\n---\n\n# X\n", "server-stamped"},
		{"merged_at cleared", "mine:x", "loop", "---\nmerged_at:\n---\n\n# X\n", "server-stamped"},
		{"unknown field", "mine:x", "loop", "---\nbogus: 1\n---\n\n# X\n", "unknown field"},
		{"existing", "mine:exists", "map", "", "already exists"},
		{"bad kind", "mine:x", "tree", "", "kind"},
		{"kind conflict", "mine:x", "map", "---\nkind: loop\n---\n\n# X\n", "conflicts"},
	} {
		err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, tc.arg, tc.kind, "", tc.body, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: err = %v, want containing %q", tc.name, err, tc.wantErr)
		}
		if _, statErr := os.Stat(filepath.Join(project, "x")); statErr == nil {
			t.Errorf("%s: refusal wrote an epic directory", tc.name)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(project, "exists", "ticket.md")); string(after) != string(before) {
		t.Errorf("existing epic changed:\n%s", after)
	}

	err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "nope:x", "loop", "open", "", &bytes.Buffer{})
	var addrErr *tickets.AddressError
	if !errors.As(err, &addrErr) || addrErr.Code != tickets.CodeUnknownProject {
		t.Errorf("unknown project: err = %v, want %s", err, tickets.CodeUnknownProject)
	}
}

// writeInitiativeImages gives the initiative "init" the named images, each
// holding its own name as bytes.
func writeInitiativeImages(t *testing.T, project string, names ...string) string {
	t.Helper()
	dir := filepath.Join(project, "init", "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func addMilestoneMap(t *testing.T, cwd, body string, extra ...string) (string, error) {
	t.Helper()
	args := append([]string{"tickets", "epic", "add", "mine:m", "--kind", "map", "--body", body}, extra...)
	return runIn(t, cwd, args...)
}

func epicBody(t *testing.T, epicDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(epicDir, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := schema.SplitFrontmatter(string(raw))
	if !ok {
		t.Fatalf("no frontmatter:\n%s", raw)
	}
	return body
}

func TestExecute_TicketsEpicAdd_CopiesInitiativeImages(t *testing.T) {
	const prompt = "# M\n\n## Initial prompt\n\ngoal\n\n## Notes\n\nkeep me\n"
	flags := []string{"--initiative", "init", "--milestone", "one"}
	for _, tc := range []struct {
		name, body, wantBefore, wantAfter string
		extra                             []string
	}{
		{"flag", prompt, "# M\n\n## Initial prompt\n\ngoal\n\n", "\n## Notes\n\nkeep me\n", flags},
		{"body frontmatter", "---\ninitiative: init\nmilestone: one\n---\n\n" + prompt, "# M\n\n## Initial prompt\n\ngoal\n\n", "\n## Notes\n\nkeep me\n", nil},
		{"no prompt section", "# M\n\nwords\n", "# M\n\nwords\n\n## Initial prompt\n\n", "", flags},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd, project := setupEpicAddProject(t)
			writeInitiativeImages(t, project, "a.png", "own name.jpg")

			if _, err := addMilestoneMap(t, cwd, tc.body, tc.extra...); err != nil {
				t.Fatal(err)
			}

			images := filepath.Join(project, "m", "images")
			for _, n := range []string{"a.png", "own name.jpg"} {
				if b, err := os.ReadFile(filepath.Join(images, n)); err != nil || string(b) != n {
					t.Errorf("%s: copy = %q, %v", n, b, err)
				}
			}
			list := "Images:\n" + filepath.Join(images, "a.png") + "\n" + filepath.Join(images, "own name.jpg") + "\n"
			want := "\n" + tc.wantBefore + list + tc.wantAfter
			if got := epicBody(t, filepath.Join(project, "m")); got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestExecute_TicketsEpicAdd_NoImagesKeepsBody(t *testing.T) {
	const body = "## Initial prompt\n\ngoal\n"
	flags := []string{"--initiative", "init", "--milestone", "one"}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, project string)
		extra []string
	}{
		{"no images folder", func(*testing.T, string) {}, flags},
		{"empty images folder", func(t *testing.T, p string) { writeInitiativeImages(t, p) }, flags},
		{"no initiative", func(t *testing.T, p string) { writeInitiativeImages(t, p, "a.png") }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd, project := setupEpicAddProject(t)
			tc.setup(t, project)

			if _, err := addMilestoneMap(t, cwd, body, tc.extra...); err != nil {
				t.Fatal(err)
			}

			if got := epicBody(t, filepath.Join(project, "m")); got != "\n"+body {
				t.Errorf("body = %q, want it unchanged", got)
			}
			if _, err := os.Stat(filepath.Join(project, "m", "images")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("images folder: stat err = %v, want not exist", err)
			}
		})
	}
}

func TestExecute_TicketsEpicAdd_FailedImageCopyLeavesNoMap(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	src := filepath.Join(writeInitiativeImages(t, project, "a.png", "b.png"), "b.png")
	if err := os.Chmod(src, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(src, 0o644) })

	out, err := addMilestoneMap(t, cwd, "## Initial prompt\n\ngoal\n", "--initiative", "init", "--milestone", "one")

	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("err = %v, want permission denied", err)
	}
	if out != "" {
		t.Errorf("printed %q, want nothing", out)
	}
	if _, err := os.Stat(filepath.Join(project, "m")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("new epic folder: stat err = %v, want not exist", err)
	}
}

func TestExecute_TicketsEpicAdd(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	out, err := runIn(t, cwd, "tickets", "epic", "add", "mine:viaexec", "--kind", "map")
	if err != nil {
		t.Fatal(err)
	}
	if out != "mine:viaexec\n" {
		t.Errorf("printed %q", out)
	}
	if _, err := os.Stat(filepath.Join(project, "viaexec", "ticket.md")); err != nil {
		t.Error(err)
	}
}
