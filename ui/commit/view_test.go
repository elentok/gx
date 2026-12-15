package commit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/stage"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/ui"
	"github.com/elentok/gx/ui/pushstate"
	"github.com/elentok/gx/ui/tree"
	"github.com/elentok/gx/ui/uisettings"
)

func TestBadgeColorFollowsTrunk(t *testing.T) {
	local, remote := git.RefDecorationLocalBranch, git.RefDecorationRemoteBranch
	cases := []struct {
		kind  git.RefDecorationKind
		name  string
		trunk string
		want  bool
	}{
		{local, "develop", "develop", true},
		{remote, "origin/develop", "develop", true},
		{remote, "origin/release/v2", "release/v2", true},
		{local, "main", "develop", false},
		{remote, "origin/master", "develop", false},
		{local, "feature/develop", "develop", false},
		{local, "main", "", false},
	}
	for _, c := range cases {
		got := badgeColorForDecoration(git.RefDecoration{Kind: c.kind, Name: c.name}, c.trunk) == ui.ColorYellow
		if got != c.want {
			t.Errorf("%s with trunk %q coloured as trunk = %v, want %v", c.name, c.trunk, got, c.want)
		}
	}
}

func TestBadgeColorForDecoration(t *testing.T) {
	cases := []struct {
		kind git.RefDecorationKind
		name string
	}{
		{git.RefDecorationTag, "v1.0"},
		{git.RefDecorationLocalBranch, "main"},
		{git.RefDecorationLocalBranch, "feature"},
		{git.RefDecorationRemoteBranch, "origin/main"},
		{"unknown_kind", "other"},
	}
	for _, c := range cases {
		d := git.RefDecoration{Kind: c.kind, Name: c.name}
		_ = badgeColorForDecoration(d, "main") // just ensure no panic
	}
}

func TestRenderBadges_Empty(t *testing.T) {
	out := renderBadges(nil)
	if out != "" {
		t.Errorf("renderBadges(nil) = %q, want empty", out)
	}
}

func TestRenderBadges_NonEmpty(t *testing.T) {
	decorations := []git.RefDecoration{
		{Kind: git.RefDecorationTag, Name: "v1.0"},
		{Kind: git.RefDecorationLocalBranch, Name: "main"},
	}
	out := renderBadges(decorations)
	if out == "" {
		t.Error("expected non-empty renderBadges output")
	}
}

func TestPackBadgeLines_Empty(t *testing.T) {
	lines := packBadgeLines(nil, 80)
	if len(lines) != 0 {
		t.Errorf("packBadgeLines(nil) = %v, want empty", lines)
	}
}

func TestPackBadgeLines_FitsOnOneLine(t *testing.T) {
	lines := packBadgeLines([]string{"a", "b"}, 80)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "a") || !strings.Contains(lines[0], "b") {
		t.Errorf("expected both badges on line 1, got %q", lines[0])
	}
}

func TestPackBadgeLines_WrapsOntoNewLines(t *testing.T) {
	badges := []string{"aaaaaaaaaa", "bbbbbbbbbb", "cccccccccc"}
	lines := packBadgeLines(badges, 15)
	if len(lines) < 2 {
		t.Fatalf("expected wrapping onto multiple lines, got %v", lines)
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > 15 {
			t.Errorf("line %q exceeds maxWidth", l)
		}
	}
}

func TestHeaderLines_NoDecorations_Unchanged(t *testing.T) {
	m := Model{details: git.CommitDetails{Subject: "fix bug", AuthorName: "Dave"}, width: 80}
	lines := m.header.headerLines(m.headerInput())
	if len(lines) != 2 {
		t.Fatalf("expected subject line + meta line with no decorations, got %d: %v", len(lines), lines)
	}
	if !strings.Contains(ansi.Strip(lines[0]), "fix bug") {
		t.Errorf("expected subject on line 1, got %q", ansi.Strip(lines[0]))
	}
	if !strings.Contains(ansi.Strip(lines[1]), "by Dave") {
		t.Errorf("expected author on line 2, got %q", ansi.Strip(lines[1]))
	}
}

func TestHeaderLines_PushStateColorsSubjectAndAddsLabel(t *testing.T) {
	m := Model{
		details:   git.CommitDetails{Subject: "fix bug", AuthorName: "Dave"},
		width:     80,
		pushState: pushstate.CommitPushState(git.BranchHistoryLocalOnly, false),
	}
	lines := m.header.headerLines(m.headerInput())
	stripped := ansi.Strip(lines[0])
	if !strings.Contains(stripped, "fix bug") || !strings.Contains(stripped, "unpushed") {
		t.Fatalf("expected subject line with unpushed label, got %q", stripped)
	}
	if lines[0] == stripped {
		t.Fatal("expected subject line to be colorized by push state")
	}
}

func TestHeaderLines_WithDecorations_KeepsBadgeOnMetaLineWhenItFits(t *testing.T) {
	m := Model{
		details: git.CommitDetails{
			Subject:     "fix bug",
			AuthorName:  "Dave",
			Decorations: []git.RefDecoration{{Kind: git.RefDecorationLocalBranch, Name: "main"}},
		},
		width: 80,
	}
	lines := m.header.headerLines(m.headerInput())
	if len(lines) != 2 {
		t.Fatalf("expected subject line + meta line with badge, got %d lines: %v", len(lines), lines)
	}
	stripped := ansi.Strip(lines[1])
	byIdx := strings.Index(stripped, "by Dave")
	badgeIdx := strings.Index(stripped, "main")
	if badgeIdx == -1 || byIdx == -1 || badgeIdx < byIdx {
		t.Errorf("expected badge after author on the meta line, got %q", stripped)
	}
}

func TestHeaderLines_WithDecorations_WrapsBadgeWhenItDoesNotFit(t *testing.T) {
	m := Model{
		details: git.CommitDetails{
			Subject:     "fix bug",
			AuthorName:  "Dave",
			Decorations: []git.RefDecoration{{Kind: git.RefDecorationLocalBranch, Name: "main"}},
		},
		width: 15,
	}
	lines := m.header.headerLines(m.headerInput())
	if len(lines) != 3 {
		t.Fatalf("expected subject line + meta line + separate badge line, got %d lines: %v", len(lines), lines)
	}
	if !strings.Contains(ansi.Strip(lines[1]), "by Dave") {
		t.Errorf("expected meta line without badge, got %q", ansi.Strip(lines[1]))
	}
	if !strings.Contains(ansi.Strip(lines[2]), "main") {
		t.Errorf("expected badge on its own line, got %q", ansi.Strip(lines[2]))
	}
}

func TestVisibleFileLines_UsesCommitSpecificLabelAndMeta(t *testing.T) {
	m := Model{settings: uisettings.Settings{}, sidebar: filesPane{fileTreeModel: tree.NewModel[stage.CommitFile]()}}
	m.sidebar.fileTreeModel.SetEntries([]tree.Entry[stage.CommitFile]{
		{DisplayName: "new.go", Value: stage.CommitFile{Path: "new.go", RenameFrom: "old.go", Status: "R "}},
	})

	lines := m.sidebar.visibleFileLines(m.filesInput(), 30, 3)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
	if got := ansi.Strip(lines[0]); !strings.Contains(got, "old.go -> new.go") || !strings.Contains(got, "R") {
		t.Fatalf("line = %q, want rename path and commit status metadata", got)
	}
}

func TestContainerFocusDisablesCommitPaneActiveStyling(t *testing.T) {
	m := Model{settings: uisettings.Settings{}, sidebar: filesPane{fileTreeModel: tree.NewModel[stage.CommitFile]()}}
	m.sidebar.fileTreeModel.SetEntries([]tree.Entry[stage.CommitFile]{
		{DisplayName: "selected.go", Value: stage.CommitFile{Path: "selected.go", Status: "M "}},
	})

	if m.sidebar.filesPaneBorderColor(m.filesInput()) != ui.ColorOrange {
		t.Fatal("expected active file tree border by default")
	}
	if !m.sidebar.filetreeRenderOpts(m.filesInput()).Active {
		t.Fatal("expected file tree render opts active by default")
	}
	if line := m.sidebar.visibleFileLines(m.filesInput(), 30, 3)[0]; !strings.Contains(line, "\x1b[48;2;") {
		t.Fatal("expected active selected file row to have a highlight background")
	}

	inactive := m.WithContainerFocus(false)
	if inactive.sidebar.filesPaneBorderColor(inactive.filesInput()) != ui.ColorBorder {
		t.Fatal("expected inactive file tree border when container is not focused")
	}
	if inactive.sidebar.filetreeRenderOpts(inactive.filesInput()).Active {
		t.Fatal("expected inactive file tree render opts when container is not focused")
	}
	if line := inactive.sidebar.visibleFileLines(inactive.filesInput(), 30, 3)[0]; strings.Contains(line, "\x1b[48;2;") {
		t.Fatal("expected inactive selected file row without highlight background")
	}

	inactive.focusDiff = true
	if diffPaneBorderColor(!inactive.inactive && inactive.focusDiff) != ui.ColorBorder {
		t.Fatal("expected inactive diff border even when diff has internal focus")
	}

	inactive.focusDiff = false
	inactive.focusHeader = true
	if inactive.header.headerPaneBorderColor(inactive.headerInput()) != ui.ColorBorder {
		t.Fatal("expected inactive header border even when header has internal focus")
	}
}

func TestRenderHeaderPopup_HasBorder(t *testing.T) {
	m := Model{
		ready: true, width: 80, height: 30,
		details: git.CommitDetails{FullHash: "abc123", Hash: "abc123", Subject: "a subject", AuthorName: "Jane"},
	}
	m.focusHeader = true
	out := m.header.renderHeaderPopup(m.headerInput())
	if !strings.Contains(out, "╭") || !strings.Contains(out, "╮") ||
		!strings.Contains(out, "╰") || !strings.Contains(out, "╯") {
		t.Errorf("expected bordered popup output, got:\n%s", out)
	}
}

func TestView_FiletreeSearchOverlayAppearsInView(t *testing.T) {
	m := Model{ready: true, width: 100, height: 20, sidebar: filesPane{fileTreeModel: tree.NewModel[stage.CommitFile]()}}
	m.sidebar.fileTreeModel.Search().Start("files")
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "files") {
		t.Fatalf("expected filetree search overlay, got %q", got)
	}
}

func TestInputFocused_DiffSearchDelegatesIntoDiffModel(t *testing.T) {
	m := Model{ready: true, width: 100, height: 20, sidebar: filesPane{fileTreeModel: tree.NewModel[stage.CommitFile]()}}
	m.focusDiff = true
	m.diff.diffModel.Search().Start("diff")
	if !m.InputFocused() {
		t.Fatal("expected InputFocused=true when diffModel search is active")
	}
}

func TestRenderDiffPaneShowsActiveHunkMarkerInUnifiedMode(t *testing.T) {
	repo := testutil.TempRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, "dir"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	testutil.WriteFile(t, repo, "dir/file.txt", "one\ntwo\nthree\nfour\n")
	testutil.CommitAll(t, repo, "base")
	testutil.WriteFile(t, repo, "dir/file.txt", "one\nTWO\nTHREE\nfour\n")
	testutil.CommitAll(t, repo, "change")

	m := newTestModel(repo, "HEAD")
	m.ready = true
	m.width = 100
	m.height = 24
	m.focusDiff = true
	m.syncDiffViewport()

	pane := m.renderDiffPane(70, 10)
	if !strings.Contains(pane, "▌") {
		t.Fatalf("expected active hunk marker in diff pane, got:\n%s", pane)
	}
}

func TestViewFitsWindowHeight(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "a.txt", "one\ntwo\n")
	testutil.CommitAll(t, repo, "base")
	testutil.WriteFile(t, repo, "a.txt", "ONE\nTWO\n")
	testutil.CommitAll(t, repo, "change")

	m := newTestModel(repo, "HEAD")
	m.ready = true
	m.width = 100
	m.height = 24

	view := m.View().Content
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	if len(lines) != m.height {
		t.Fatalf("expected exactly %d lines, got %d", m.height, len(lines))
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != m.width {
			t.Fatalf("line %d width: got %d want %d", i, got, m.width)
		}
	}
}

func TestHeaderViewportMaxRowsAndScrollMarkers(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "a.txt", "one\n")
	testutil.CommitAll(t, repo, "subject\n\nl1\nl2\nl3\nl4\nl5\nl6\nl7\nl8")

	m := newTestModel(repo, "HEAD")
	m.ready = true
	m.width = 100
	m.height = 24

	if got := m.header.headerViewportRowsCount(m.headerInput()); got != 9 {
		t.Fatalf("expected header viewport rows capped at 9 (50%% of height=24), got %d", got)
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "\t"})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "\t"})
	m = updated.(Model)
	if !m.focusHeader {
		t.Fatalf("expected second tab to open the header popup")
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "↓") && !strings.Contains(view, "") {
		t.Fatalf("expected bottom overflow marker at top of header scroll")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: 'J', Text: "J", ShiftedCode: 'J'})
	m = updated.(Model)
	view = ansi.Strip(m.View().Content)
	if !strings.Contains(view, "↑") && !strings.Contains(view, "") {
		t.Fatalf("expected top overflow marker after scrolling header")
	}
}

func TestHeaderScrollRequiresHeaderFocus(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "a.txt", "one\n")
	testutil.CommitAll(t, repo, "subject\n\nl1\nl2\nl3\nl4\nl5\nl6\nl7\nl8")

	m := newTestModel(repo, "HEAD")
	m.ready = true
	m.width = 100
	m.height = 24

	before := m.header.headerOffset
	updated, _ := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m = updated.(Model)
	if m.header.headerOffset != before {
		t.Fatalf("expected j without header focus not to scroll header")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "\t"})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "\t"})
	m = updated.(Model)
	if !m.focusHeader {
		t.Fatalf("expected header focus after second tab")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m = updated.(Model)
	if m.header.headerOffset <= before {
		t.Fatalf("expected j with header focus to scroll header")
	}
}
