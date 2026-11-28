package history

import (
	"path/filepath"

	"github.com/elentok/gx/claudehistory"
	"github.com/elentok/gx/ui"
	"github.com/elentok/gx/ui/program"
)

// Run launches the history browser TUI against home's .claude/projects
// tree. It is a standalone program (not wired into gx's app/nav tab shell)
// since Claude session history isn't scoped to the current git worktree.
func Run(home string) error {
	root := filepath.Join(home, ".claude", "projects")
	listProjects := func(root string) ([]claudehistory.Project, error) {
		return claudehistory.ListProjects(root, home)
	}
	m := NewModel(root, listProjects, claudehistory.ListConversations, claudehistory.GrepTranscripts)
	m.terminal = ui.DetectTerminal()
	p := program.New(m)
	_, err := p.Run()
	return err
}
