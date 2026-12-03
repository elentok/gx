// Package followupclose closes a follow-up with a recorded reason and moves it
// into the project's archive epic, for the CLI and the server alike.
package followupclose

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
)

// Reasons are the reasons a follow-up can be closed with.
var Reasons = []string{"fixed", "obsolete", "duplicate", "not-worth-it", "promoted"}

// CheckReason refuses an unknown reason, and a duplicate without a note.
func CheckReason(reason, note string) error {
	if !slices.Contains(Reasons, reason) {
		return &tickets.AddressError{Code: tickets.CodeCloseReason, Msg: fmt.Sprintf("reason %q; want one of %s", reason, strings.Join(Reasons, ", "))}
	}
	if reason == "duplicate" && strings.TrimSpace(note) == "" {
		return &tickets.AddressError{Code: tickets.CodeCloseNoteNeeded, Msg: "a duplicate needs --note naming the kept ticket's address"}
	}
	return nil
}

// Request is one follow-up to close.
type Request struct {
	Dirs    config.Dirs
	Address tickets.Address
	Ticket  tickets.Ticket
	Reason  string
	Note    string
	// Kept is the ticket a duplicate keeps. It counts as a note for CheckReason.
	Kept string
	// Refuse refuses a ticket that is queued or live. The caller knows how to
	// ask: the CLI asks the server, and the server asks itself.
	Refuse func(tickets.Address) error
	// Edits are written with the close: when one fails, or the ticket cannot
	// move, none of them stays.
	Edits []Edit
}

// Edit changes the ticket at Path, or its log.
type Edit struct {
	Path  string
	Apply func(path string) error
}

// Close cancels one draft/open follow-up and archives it. Every refusal runs
// before anything is written.
func Close(req Request) (ticketmove.MovePlan, error) {
	var none ticketmove.MovePlan
	a, src := req.Address, req.Ticket
	if err := CheckReason(req.Reason, req.Kept+req.Note); err != nil {
		return none, err
	}
	if tickets.IsAgedOutPath(src.Path) {
		return none, tickets.AgedOutRefusal(a.String())
	}
	if a.Epic != tickets.FollowUpsEpic {
		return none, &tickets.AddressError{Code: tickets.CodeNotFollowUpsEpic, Msg: fmt.Sprintf("close works on tickets in a %s epic, not %q", tickets.FollowUpsEpic, a.Epic)}
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(src.Path)))

	if err := req.Refuse(a); err != nil {
		return none, err
	}

	resolution := schema.Resolution{Reason: req.Reason, Note: req.Note, Kept: req.Kept, Original: a.String()}.Render()

	runEvents, _, err := runlog.ReadEvents(root, a.Epic)
	if err != nil {
		return none, err
	}
	log, err := ticketlog.ReadLog(src.Path)
	if err != nil {
		return none, err
	}
	friction := ticketops.Friction(a.ID, runEvents, log)

	created, err := EnsureArchiveEpic(req.Dirs, root)
	if err != nil {
		return none, err
	}
	p, err := Archive(root, a, src, ticketmove.MoveOpts{Archive: true, Resolution: resolution, Friction: &friction}, req.Edits...)
	// A new file that stayed after the error is a ticket refs may name.
	if err != nil && created && !exists(p.NewPath) {
		_ = os.RemoveAll(filepath.Join(root, tickets.ArchivedFollowUpsEpic))
	}
	return p, err
}

// EnsureArchiveEpic creates the archive epic draft when missing, of the same
// kind as the follow-ups epic it archives. It reports whether it created it.
func EnsureArchiveEpic(dirs config.Dirs, root string) (bool, error) {
	if info, err := os.Stat(filepath.Join(root, tickets.ArchivedFollowUpsEpic)); err == nil && info.IsDir() {
		return false, nil
	}
	records, err := conversations.DirIn(dirs)
	if err != nil {
		return false, err
	}
	kind := tickets.KindLoop
	if tickets.IsMapEpic(filepath.Join(root, tickets.FollowUpsEpic)) {
		kind = tickets.KindMap
	}
	_, err = epicwrite.CreateEpic(records, root, tickets.ArchivedFollowUpsEpic, epicwrite.EpicFields{Kind: kind, Status: string(schema.StatusDraft)}, "")
	return err == nil, err
}

// Archive moves src into the archive epic, as Move does.
func Archive(root string, a tickets.Address, src tickets.Ticket, opts ticketmove.MoveOpts, edits ...Edit) (ticketmove.MovePlan, error) {
	return Move(root, a, src, tickets.ArchivedFollowUpsEpic, opts, edits...)
}

// Move moves src into dstEpic under the locks of both epics and of each edit's
// epic. When an edit or the move fails, no edit stays.
func Move(root string, a tickets.Address, src tickets.Ticket, dstEpic string, opts ticketmove.MoveOpts, edits ...Edit) (p ticketmove.MovePlan, err error) {
	epics := []string{filepath.Join(root, a.Epic), filepath.Join(root, dstEpic)}
	for _, e := range edits {
		epics = append(epics, filepath.Dir(filepath.Dir(e.Path)))
	}
	// Locking one epic twice blocks forever.
	slices.Sort(epics)
	unlock, err := ticketmove.LockEpics(slices.Compact(epics)...)
	if err != nil {
		return p, err
	}
	defer unlock()

	restore, err := snapshot(edits)
	if err != nil {
		return p, err
	}
	defer func() {
		// A failed move removes its new file. One that stayed could not be
		// undone, and the edits went with it.
		if err != nil && !exists(p.NewPath) {
			err = errors.Join(err, restore())
		}
	}()
	for _, e := range edits {
		if err := e.Apply(e.Path); err != nil {
			return p, err
		}
	}
	// Planned after the edits, as the plan holds the text the move writes.
	p, err = ticketmove.PlanMove(root, a, src, dstEpic, "", opts)
	if err != nil {
		return p, err
	}
	return p, ticketmove.ApplyMove(p)
}

// exists is false only for a path known to be missing, "" included.
func exists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// snapshot reads each edited ticket and its log, and returns what puts them back.
func snapshot(edits []Edit) (restore func() error, err error) {
	before := map[string][]byte{} // nil for a file that was missing
	for _, e := range edits {
		for _, path := range []string{e.Path, ticketlog.LogPath(e.Path)} {
			data, err := os.ReadFile(path)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			before[path] = data
		}
	}
	return func() error {
		var errs []error
		for path, data := range before {
			if data != nil {
				errs = append(errs, fsutil.WriteFileAtomic(path, data))
			} else if err := os.Remove(path); !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}, nil
}
