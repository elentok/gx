// Package mocklater works out which mock parts only unbuilt tickets list, so
// the screen check can leave them out.
package mocklater

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/slicelookup"
)

// ForTicket is LaterParts of ticketID, loading its epic and the epics of the
// epic's Design. projectDir holds the epics.
func ForTicket(projectDir, epicName, ticketID string) (map[mockmisses.StateKey][]string, error) {
	epic, design, err := load(projectDir, epicName)
	if err != nil {
		return nil, err
	}
	return LaterParts(projectDir, epic, ticketID, design), nil
}

// load is the epic and the epics of its Design.
func load(projectDir, epicName string) (tickets.Epic, []DesignEpic, error) {
	names, err := slicelookup.DesignEpics(projectDir, epicName)
	if err != nil {
		return tickets.Epic{}, nil, err
	}
	var design []DesignEpic
	for _, name := range names {
		d := DesignEpic{}
		dir := projectDir
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			dir, d.Archived = tickets.ArchiveDir(projectDir), true
		}
		d.Epic = tickets.LoadEpic(dir, name)
		design = append(design, d)
	}
	return tickets.LoadEpic(projectDir, epicName), design, nil
}

// ForPath is ForTicket of the ticket file at path, <project>/<epic>/issues/<file>.
func ForPath(path string) (map[mockmisses.StateKey][]string, error) {
	projectDir, epicName, id, ok := splitPath(path)
	if !ok {
		return nil, nil
	}
	return ForTicket(projectDir, epicName, id)
}

// ByBuilder is ForPath with what builds the parts: all of them, and among them
// ofEpics, those of a later unfinished epic of the design. The rest are of later
// open tickets.
func ByBuilder(path string) (all, ofEpics map[mockmisses.StateKey][]string, err error) {
	projectDir, epicName, id, ok := splitPath(path)
	if !ok {
		return nil, nil, nil
	}
	epic, design, err := load(projectDir, epicName)
	if err != nil {
		return nil, nil, err
	}
	return LaterParts(projectDir, epic, id, design), EndParts(projectDir, epic, design), nil
}

func splitPath(path string) (projectDir, epicName, id string, ok bool) {
	epicDir := filepath.Dir(filepath.Dir(path))
	_, id, _, ok = tickets.ParseTicketFilename(filepath.Base(path))
	return filepath.Dir(epicDir), filepath.Base(epicDir), id, ok
}
