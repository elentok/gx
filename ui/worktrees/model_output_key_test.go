package worktrees

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/ui"
	keymgr "github.com/elentok/gx/ui/keys"
	"github.com/elentok/gx/ui/nav"
	"github.com/elentok/gx/ui/notify"
	"github.com/elentok/gx/ui/uisettings"
	"github.com/elentok/gx/ui/worktrees/modal"

	tea "charm.land/bubbletea/v2"
)

func TestGGJumpsToTop(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a", "feature-b")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := New(*repo, "")
	m.ready = true
	m.worktrees = []git.Worktree{
		{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk},
		{Name: "feature-a", Path: filepath.Join(repoDir, "feature-a"), Branch: "feature-a"},
	}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())
	m.table.SetCursor(1)

	// First g sets keyPrefix
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if cmd == nil {
		// just set keyPrefix, no cmd yet
	}
	m = updated.(Model)
	if p := m.keyManager.Prefix(); len(p) != 1 || p[0] != "g" {
		t.Fatalf("expected prefix=[g] after first g, got %v", p)
	}

	// Second g jumps to top
	updated, cmd = m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if cmd == nil {
		t.Fatalf("gg should load preview data after jumping to top")
	}
	m = updated.(Model)
	if m.table.Cursor() != 0 {
		t.Fatalf("expected gg to jump to top, got cursor=%d", m.table.Cursor())
	}
}

func TestGOOpensLogsMode(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := New(*repo, "")
	m.ready = true
	m.lastJobLog = "hello"

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	m = updated.(Model)
	if p := m.keyManager.Prefix(); len(p) != 1 || p[0] != "g" {
		t.Fatalf("expected prefix=[g] after g, got %v", p)
	}

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if cmd != nil {
		t.Fatalf("go should not launch command")
	}
	m = updated.(Model)
	if _, ok := m.modal.(modal.Logs); !ok {
		t.Fatalf("expected go to open logs modal, got %T", m.modal)
	}
}

func TestGShowsChordHint(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := New(*repo, "")
	m.ready = true

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if cmd != nil {
		t.Fatalf("first g should not launch command")
	}
	m = updated.(Model)

	if p := m.keyManager.Prefix(); len(p) != 1 || p[0] != "g" {
		t.Fatalf("expected prefix=[g], got %v", p)
	}
	// Chord hints are now shown in the chord overlay (via ChordHints), not statusMsg.
	hints := ui.ChordBindingsFromHints(m.keyManager.ChordHints())
	allDescs := ""
	for _, h := range hints {
		allDescs += " " + h.Keys() + " " + h.Title
	}
	for _, want := range []string{"g", "top", "o", "view output"} {
		if !strings.Contains(allDescs, want) {
			t.Fatalf("expected chord hint %q in ChordHints descriptions %q", want, allDescs)
		}
	}
}

func TestLTriggersLazygitLogCommand(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := New(*repo, "")
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'L', Text: "L", ShiftedCode: 'L', Mod: tea.ModShift})
	if cmd == nil {
		t.Fatalf("L should launch lazygit log command and emit a notification")
	}
	// Status notifications are now emitted as notify.NotifyMsg via tea.Cmd (not m.statusMsg).
	_ = updated
}

func TestGLIsNotHandledByWorktreesView(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := NewWithSettings(*repo, "", uisettings.Settings{EnableNavigation: true}, keymgr.Manager{})
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if cmd != nil {
		t.Fatalf("gl should be app-level and not handled by worktrees view directly")
	}
	m = updated.(Model)
	if p := m.keyManager.Prefix(); len(p) != 0 {
		t.Fatalf("expected prefix reset after gl, got %v", p)
	}
}

func TestEnterNavigatesToLogWhenNavigationEnabled(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := NewWithSettings(*repo, "", uisettings.Settings{EnableNavigation: true}, keymgr.Manager{})
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("enter should navigate to log when navigation is enabled")
	}
	vs, ok := nav.IsOpen(cmd())
	if !ok {
		t.Fatalf("expected nav open message")
	}
	if vs.Tab != nav.TabLog {
		t.Fatalf("expected log tab, got %q", vs.Tab)
	}
	_ = updated
}

func TestOHidesTerminalMenuWhenHerdrMultiplexerDown(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := NewWithSettings(*repo, "", uisettings.Settings{Terminal: ui.TerminalHerdr, MultiplexerDown: true}, keymgr.Manager{})
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if _, ok := updated.(Model).modal.(modal.TerminalMenu); ok {
		t.Fatalf("o entered the terminal menu with the herdr multiplexer down")
	}
	if cmd == nil {
		t.Fatalf("expected an info notification")
	}
	msg, ok := cmd().(notify.NotifyMsg)
	if !ok || !strings.Contains(msg.Message, "herdr multiplexer is not answering") {
		t.Fatalf("got %#v, want a message saying the herdr multiplexer is not answering", msg)
	}
	if strings.Contains(msg.Message, "use tmux, kitty, herdr or ghostty") {
		t.Fatalf("message %q still shows the more-options text", msg.Message)
	}
}

func TestOOnPlainShowsMoreOptionsInfo(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := NewWithSettings(*repo, "", uisettings.Settings{Terminal: ui.TerminalPlain}, keymgr.Manager{})
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if cmd == nil {
		t.Fatalf("expected an info notification")
	}
	msg, ok := cmd().(notify.NotifyMsg)
	if !ok || msg.Message != "use tmux, kitty, herdr or ghostty for more options" {
		t.Fatalf("got %#v, want the ghostty-aware info string", msg)
	}
}

func TestTerminalMenuItemsHideSessionOnGhosttyOnly(t *testing.T) {
	t.Parallel()
	values := func(term ui.Terminal) []string {
		var out []string
		for _, it := range modal.TerminalMenuItems(term) {
			out = append(out, it.Value)
		}
		return out
	}
	if got := strings.Join(values(ui.TerminalGhostty), ","); got != "hsplit,vsplit,tab" {
		t.Errorf("ghostty items = %q", got)
	}
	for _, term := range []ui.Terminal{ui.TerminalTmux, ui.TerminalKittyRemote, ui.TerminalHerdr} {
		if got := strings.Join(values(term), ","); got != "session,hsplit,vsplit,tab" {
			t.Errorf("%v items = %q", term, got)
		}
	}
}

func TestGhosttyTerminalMenuActionsUseSplitShell(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}
	m := NewWithSettings(*repo, "", uisettings.Settings{Terminal: ui.TerminalGhostty}, keymgr.Manager{})
	m = m.enterTerminalMenuFor("main", filepath.Join(repoDir, "main"))
	tm := m.modal.(modal.TerminalMenu)
	if len(tm.Menu().Items) != 3 {
		t.Fatalf("expected 3 ghostty items, got %d", len(tm.Menu().Items))
	}
	for _, action := range []string{"hsplit", "vsplit", "tab"} {
		cmd := tm.Action(action)
		if cmd == nil {
			t.Errorf("%s: expected a command", action)
		}
	}
}

func TestOEntersTerminalMenuMode(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := NewWithSettings(*repo, "", uisettings.Settings{Terminal: ui.TerminalTmux}, keymgr.Manager{})
	m.ready = true
	m.worktrees = []git.Worktree{{Name: "main", Path: filepath.Join(repoDir, "main"), Branch: repo.Trunk}}
	resizeTable(&m.table, 100, 10)
	m.table.SetRows(m.buildRows())

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if cmd != nil {
		t.Fatalf("o should not launch command")
	}
	m = updated.(Model)
	if _, ok := m.modal.(modal.TerminalMenu); !ok {
		t.Fatalf("expected o to open the terminal menu, got %T", m.modal)
	}
	if !m.InputFocused() {
		t.Fatalf("terminal menu must report InputFocused so the shell passes printable keys to its filter")
	}

	updated, cmd = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if cmd != nil {
		t.Fatalf("s should filter the menu, not launch a session")
	}
	m = updated.(Model)
	tm, ok := m.modal.(modal.TerminalMenu)
	if !ok || tm.Menu().Filter != "s" {
		t.Fatalf("expected s to filter the open menu, got modal=%T", m.modal)
	}
}
