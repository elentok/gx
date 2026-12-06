// Package slicelookup answers Slice and Design questions from a project
// directory and an epic name, for callers that hold no loaded epics.
package slicelookup

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// index is the Slice index of the project at projectDir. It reads entry files
// only.
func index(projectDir string) (*sliceslist.Index, error) {
	live, err := tickets.LoadEpicsWith(projectDir, func(dir, name string) tickets.Epic {
		epic := tickets.LoadEpicTicketMD(filepath.Join(dir, name))
		epic.Name = name
		return epic
	})
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchivedMeta(projectDir)
	if err != nil {
		return nil, err
	}
	return tickets.SliceIndex(live, archived), nil
}

// DesignOf is the Design of epic when epic is a Slice: listed by a Design, or
// the not-yet-listed first Slice of a `kind: map` Design. ok is false for any
// other epic.
func DesignOf(projectDir, epic string) (design string, ok bool) {
	ix, err := index(projectDir)
	if err != nil {
		return "", false
	}
	if claim, found := ix.DesignOf(epic); found {
		return claim.Design, true
	}
	return ix.Unlisted(epic)
}

// FirstOf is the epic name of the Design's first Slice, listed or not yet
// listed. ok is false when design is no `kind: map` Design.
func FirstOf(projectDir, design string) (epic string, ok bool) {
	ix, err := index(projectDir)
	if err != nil {
		return "", false
	}
	if first, found := ix.First(design); found {
		return first.Epic, true
	}
	if tickets.LoadEpic(projectDir, design).IsMap {
		return sliceslist.FirstEpic(design), true
	}
	return "", false
}
