// Package slicelookup answers Slice and Design questions from a project
// directory and an epic name, for callers that hold no loaded epics.
package slicelookup

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// liveEpics loads the entry files of the epics in dir.
func liveEpics(dir string) ([]tickets.Epic, error) {
	return tickets.LoadEpicsWith(dir, func(dir, name string) tickets.Epic {
		epic := tickets.LoadEpicTicketMD(filepath.Join(dir, name))
		epic.Name = name
		epic.Planned, epic.PlannedErr = sliceslist.LoadPlanned(epic.Path, epic.IsMap, false)
		return epic
	})
}

// index is the Slice index of the project at projectDir. It reads entry files
// only.
func index(projectDir string) (*sliceslist.Index, error) {
	live, err := liveEpics(projectDir)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchivedMeta(projectDir)
	if err != nil {
		return nil, err
	}
	return tickets.SliceIndex(live, archived), nil
}

// DesignOf is the Design of epic when epic is a Slice: listed by a Design, or a
// not-yet-listed Slice of a `kind: map` Design. ok is false for any other epic.
func DesignOf(projectDir, epic string) (design string, ok bool, err error) {
	ix, err := index(projectDir)
	if err != nil {
		return "", false, err
	}
	design, ok = ix.DesignFor(epic)
	return design, ok, nil
}

// DesignEpics is the epic names, in order, of the Design that epic is a Slice
// of; nil when epic is no Slice.
func DesignEpics(projectDir, epic string) ([]string, error) {
	ix, err := index(projectDir)
	if err != nil {
		return nil, err
	}
	design, ok := ix.DesignFor(epic)
	if !ok {
		return nil, nil
	}
	return ix.EpicNames(design), nil
}

// EntryOf answers what a Slice covers: its Design and its list entry. A
// not-yet-listed Slice gets an entry with only the epic, so it covers the whole
// spec. ok is false for an epic that is not a Slice.
func EntryOf(projectDir, epic string) (design string, entry sliceslist.Entry, ok bool, err error) {
	ix, err := index(projectDir)
	if err != nil {
		return "", sliceslist.Entry{}, false, err
	}
	if claim, found := ix.DesignOf(epic); found {
		if entry, ok = ix.Slice(claim.Design, epic); ok {
			return claim.Design, entry, true, nil
		}
	}
	if design, ok = ix.Unlisted(epic); ok {
		return design, sliceslist.Entry{Epic: epic}, true, nil
	}
	return "", sliceslist.Entry{}, false, nil
}

// DesignOrSelf is the Design of epic when it is a Slice, else epic itself: the
// epic whose `mocks/` folder and drafts hold the epic's files.
func DesignOrSelf(projectDir, epic string) (string, error) {
	design, ok, err := DesignOf(projectDir, epic)
	if err != nil || !ok {
		return epic, err
	}
	return design, nil
}

// ListedIn is the Design among the epics held directly in dir that lists epic.
// It answers only a listing, never the not-yet-listed first Slice, and dir may
// be the archive folder.
func ListedIn(dir, epic string) (design string, ok bool, err error) {
	epics, err := liveEpics(dir)
	if err != nil {
		return "", false, err
	}
	claim, ok := tickets.SliceIndex(epics, nil).DesignOf(epic)
	return claim.Design, ok, nil
}

// FirstOf is the epic name of the Design's first Slice, listed or not yet
// listed. ok is false when design is no `kind: map` Design.
func FirstOf(projectDir, design string) (epic string, ok bool, err error) {
	ix, err := index(projectDir)
	if err != nil {
		return "", false, err
	}
	if !ix.IsMap(design) {
		return "", false, nil
	}
	return ix.EpicNames(design)[0], true, nil
}
