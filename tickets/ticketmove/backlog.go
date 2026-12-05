package ticketmove

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/promotecopy"
	"github.com/elentok/gx/tickets/schema"
)

const defaultBacklogBody = "gx made this Backlog for follow-ups that need deciding."

// EnsureBacklog returns the Backlog of the project at projectDir that a
// follow-up moves to. A named one must exist, and the refusal lists those that
// do. With no name it picks the first, and creates the default one in a project
// that has none.
func EnsureBacklog(conversationsDir, projectDir, want string) (string, error) {
	// Without the lock, two calls at once could each create a default.
	unlock, err := lockEpicFile(projectDir)
	if err != nil {
		return "", err
	}
	defer unlock()

	names, err := tickets.BacklogNames(projectDir)
	if err != nil {
		return "", err
	}
	if want != "" && slices.Contains(names, want) {
		return want, nil
	}
	if len(names) > 0 && want == "" {
		return names[0], nil
	}

	name, err := freeBacklogName(projectDir)
	if err != nil {
		return "", err
	}
	// BacklogChoices offers the default name to a project with no Backlog, so asking for it creates it.
	if want != "" && (len(names) > 0 || want != name) {
		current := "none"
		if len(names) > 0 {
			current = strings.Join(names, ", ")
		}
		return "", MoveRefusal(tickets.CodeUnknownEpic, "no Backlog %q; the Backlogs now are: %s", want, current)
	}
	fields := epicwrite.EpicFields{Kind: tickets.KindBacklog, Status: string(schema.StatusOpen)}
	_, err = epicwrite.CreateEpic(conversationsDir, projectDir, name, fields, "# "+name+"\n\n"+defaultBacklogBody)
	return name, err
}

// BacklogChoices lists the Backlogs a follow-up can move to: the project's own,
// or the default one EnsureBacklog would create when it has none.
func BacklogChoices(projectDir string) ([]string, error) {
	names, err := tickets.BacklogNames(projectDir)
	if err != nil || len(names) > 0 {
		return names, err
	}
	name, err := freeBacklogName(projectDir)
	return []string{name}, err
}

// freeBacklogName is the first of backlog, backlog-2 and so on that no epic,
// live or archived, has and no unfinished promote holds.
func freeBacklogName(projectDir string) (string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return "", err
	}
	name := tickets.KindBacklog
	for n := 2; ; n++ {
		_, err := os.Stat(filepath.Join(projectDir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err != nil && !archived[name] {
			why, err := promotecopy.Held(projectDir, name, "")
			if err != nil {
				return "", err
			}
			if why == "" {
				return name, nil
			}
		}
		name = fmt.Sprintf("%s-%d", tickets.KindBacklog, n)
	}
}
