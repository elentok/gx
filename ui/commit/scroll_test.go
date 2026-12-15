package commit

import (
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/ui/keys"
	"github.com/elentok/gx/ui/uisettings"
)

func newScrollTestModel(t *testing.T) Model {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "file.txt", "a\n")
	testutil.CommitAll(t, repo, "init")
	m := NewModel(repo, "HEAD", "", uisettings.Settings{}, keys.Manager{})
	m.ready = true
	m.width = 120
	m.height = 40
	return m
}

func TestJumpSidebarTop_Empty(t *testing.T) {
	m := newScrollTestModel(t)
	moved := m.sidebar.jumpSidebarTop()
	if moved {
		t.Error("expected jumpSidebarTop=false with empty filetree")
	}
}

func TestJumpSidebarBottom_Empty(t *testing.T) {
	m := newScrollTestModel(t)
	moved := m.sidebar.jumpSidebarBottom()
	if moved {
		t.Error("expected jumpSidebarBottom=false with empty filetree")
	}
}

func TestScrollSidebarPage_NoContent(t *testing.T) {
	m := newScrollTestModel(t)
	m.sidebar.scrollSidebarPage(1) // should not panic
}
