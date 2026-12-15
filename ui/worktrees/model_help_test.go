package worktrees

import (
	"slices"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	keymgr "github.com/elentok/gx/ui/keys"
	"github.com/elentok/gx/ui/uisettings"
	"github.com/elentok/gx/ui/worktrees/modal"

	tea "charm.land/bubbletea/v2"
)

func TestQuestionMarkOpensHelpOverlay(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempBareRepoWithWorktrees(t, "feature-a")
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	m := New(*repo, "")
	m.ready = true
	m.width = 120
	m.height = 40
	m = m.resized()

	updated, cmd := m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if cmd != nil {
		t.Fatalf("expected no command when opening help")
	}
	m = updated.(Model)
	hm, ok := m.modal.(modal.Help)
	if !ok {
		t.Fatalf("expected help modal after ?, got %T", m.modal)
	}
	if hm.Model().Viewport.Width() == 0 || hm.Model().Viewport.Height() == 0 {
		t.Fatalf("expected initialized help viewport, got %dx%d", hm.Model().Viewport.Width(), hm.Model().Viewport.Height())
	}

	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if cmd != nil {
		t.Fatalf("expected no command when closing help")
	}
	m = updated.(Model)
	if m.modal != nil {
		t.Fatalf("expected no modal after closing help, got %T", m.modal)
	}
}

func TestHelpListsExtraAppBindings(t *testing.T) {
	t.Parallel()
	app := keymgr.New([]keymgr.Binding{
		{ID: "app-switch-view", Seq: []string{"ctrl+o"}, Categories: []string{"App"}, Title: "switch view"},
	})
	m := NewWithSettings(git.Repo{}, "", uisettings.Settings{}, app)

	for _, s := range m.helpModel.KeySections {
		if s.Title == "App" && slices.ContainsFunc(s.Bindings, func(b keymgr.Binding) bool { return b.Keys() == "ctrl+o" }) {
			return
		}
	}
	t.Fatalf("help sections %+v lack App ctrl+o", m.helpModel.KeySections)
}
