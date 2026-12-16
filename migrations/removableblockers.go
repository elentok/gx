package migrations

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets"
)

const oldBlockersKey = "gx_blocked_by:"

// renameRemovableBlockers renames the epic frontmatter key gx_blocked_by to
// removable_blockers in every epic ticket.md, active and archived. The line is
// renamed in place, so the list and its order are untouched.
func renameRemovableBlockers(e Env) ([]tickets.MigrationChange, error) {
	changes, err := renameBlockersIn(e.Root, e.DryRun)
	if err != nil {
		return changes, err
	}
	archived, err := renameBlockersIn(tickets.ArchiveDir(e.Root), e.DryRun)
	return append(changes, archived...), err
}

func renameBlockersIn(dir string, dryRun bool) ([]tickets.MigrationChange, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var changes []tickets.MigrationChange
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, entry.Name(), "ticket.md")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		next, ok := renameKeyInFrontMatter(string(data))
		if !ok {
			continue
		}
		if !dryRun {
			if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
				return changes, err
			}
		}
		changes = append(changes, tickets.MigrationChange{Path: path, Notes: []string{"gx_blocked_by renamed to removable_blockers"}})
	}
	return changes, nil
}

// renameKeyInFrontMatter renames the first top-level gx_blocked_by line inside
// the leading frontmatter block.
func renameKeyInFrontMatter(s string) (string, bool) {
	if !strings.HasPrefix(s, "---\n") {
		return s, false
	}
	end := strings.Index(s[4:], "\n---")
	if end < 0 {
		return s, false
	}
	front := s[:4+end]
	i := strings.Index(front, "\n"+oldBlockersKey)
	if i < 0 {
		return s, false
	}
	i++
	return s[:i] + "removable_blockers:" + s[i+len(oldBlockersKey):], true
}
