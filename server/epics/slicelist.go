package epics

import (
	"slices"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/slicereorder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// runningListStates are the list states of an epic gx is still working on.
var runningListStates = []wire.EpicListState{
	wire.EpicListRunning, wire.EpicListMerging, wire.EpicListAwaitingMerge,
	wire.EpicListWritingPRText, wire.EpicListOpeningPR, wire.EpicListFixingCI,
}

// sliceState is the word for the Slice whose epic card is row. The first case
// that fits wins.
func sliceState(row wire.EpicListRow) epicslice.SliceState {
	switch {
	case !row.MergedAt.IsZero():
		return epicslice.SliceStateMerged
	case row.Section == wire.SectionNeedsYou:
		return epicslice.SliceStateNeedsYou
	case slices.Contains(runningListStates, row.State):
		return epicslice.SliceStateRunning
	case row.State == wire.EpicListPROpen:
		return epicslice.SliceStatePROpen
	case row.Queued:
		return epicslice.SliceStateQueued
	}
	return epicslice.SliceStateWaiting
}

// sliceRows is one row for each Slice the Design e lists, from the ticket files
// alone. byName holds the epics of the side the page shows.
func sliceRows(project string, e tickets.Epic, byName map[string]tickets.Epic) []epicslice.EpicSlice {
	address := func(name string) string { return queue.RootRef{Project: project, Epic: name}.String() }
	var rows []epicslice.EpicSlice
	for _, entry := range e.Slices {
		slice, ok := byName[entry.Epic]
		row := epicslice.EpicSlice{Address: address(entry.Epic), Exists: ok, Title: entry.Title, Done: slice.DoneCount(), Total: slice.TotalCount()}
		for _, need := range entry.Needs {
			row.Needs = append(row.Needs, address(need))
		}
		rows = append(rows, row)
	}
	return rows
}

// sliceEpic finds the epic of row in byName.
func sliceEpic(row epicslice.EpicSlice, byName map[string]tickets.Epic) (tickets.Epic, bool) {
	root, err := queue.ParseRootRef(row.Address)
	if err != nil {
		return tickets.Epic{}, false
	}
	e, ok := byName[root.Epic]
	return e, ok
}

// fillArrows sets the move-button facts of each Slice of a Design of 2 or more.
// The first Slice and the started ones have no arrows. A move may not pass the
// first Slice or a started one, so up is live from the third row on and past the
// last started one, and down is live on every row but the last. Whether the
// server will accept the move is left to the reorder write.
func fillArrows(d *wire.EpicDetail, repo string, design tickets.Epic, byName map[string]tickets.Epic, archived []tickets.Epic) {
	if len(d.Slices) < 2 || len(design.Slices) != len(d.Slices) {
		return
	}
	gone := map[string]bool{}
	for _, e := range archived {
		gone[e.Name] = true
	}
	// The reorder write refuses a Design with a draft or missing Slice, so no
	// row offers a move then.
	for _, entry := range design.Slices {
		e, live := byName[entry.Epic]
		if live && e.Status == string(schema.StatusDraft) || !live && !gone[entry.Epic] {
			return
		}
	}
	started := make([]bool, len(design.Slices))
	last := -1
	for i, entry := range design.Slices {
		e, live := byName[entry.Epic]
		if started[i] = (live || gone[entry.Epic]) && slicereorder.Started(e, !live, repo, entry.Branch); started[i] {
			last = i
		}
	}
	up, down := slicereorder.Movable(started)
	for i := 1; i < len(d.Slices); i++ {
		row := &d.Slices[i]
		if !row.Exists || i <= last {
			continue
		}
		row.Arrows = true
		row.UpLive, row.DownLive = up[i], down[i]
	}
}

// fillSliceStates sets the live state and queued flag of each Slice in d. A
// Slice missing from byName is waiting.
func (s *Epics) fillSliceStates(d *wire.EpicDetail, project string, byName map[string]tickets.Epic) {
	qidx := s.newQueueIndex()
	for i := range d.Slices {
		listed := &d.Slices[i]
		listed.State = epicslice.SliceStateWaiting
		if slice, ok := sliceEpic(*listed, byName); ok {
			row := s.epicListRow(project, slice, qidx)
			listed.State, listed.Queued = sliceState(row), row.Queued
		}
	}
}
