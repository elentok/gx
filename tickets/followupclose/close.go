// Package followupclose closes a follow-up with a recorded reason and moves it
// into the project's archive epic, for the CLI and the server alike.
package followupclose

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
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
	// Refuse refuses a ticket that is queued or live. The caller knows how to
	// ask: the CLI asks the server, and the server asks itself.
	Refuse func(tickets.Address) error
}

// Close cancels one draft/open follow-up and archives it. Every refusal runs
// before anything is written.
func Close(req Request) (ticketmove.MovePlan, error) {
	var none ticketmove.MovePlan
	a, src := req.Address, req.Ticket
	if err := CheckReason(req.Reason, req.Note); err != nil {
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

	resolution := fmt.Sprintf("- reason: %s\n", req.Reason)
	if note := strings.TrimSpace(req.Note); note != "" {
		resolution += fmt.Sprintf("- note: %s\n", note)
	}
	resolution += tickets.OriginalLine(a) + "\n"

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
	p, err := Archive(root, a, src, ticketmove.MoveOpts{Archive: true, Resolution: resolution, Friction: &friction})
	if err != nil && created {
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

// Archive moves src into the archive epic under both epic locks.
func Archive(root string, a tickets.Address, src tickets.Ticket, opts ticketmove.MoveOpts) (ticketmove.MovePlan, error) {
	unlock, err := ticketmove.LockEpics(filepath.Join(root, a.Epic), filepath.Join(root, tickets.ArchivedFollowUpsEpic))
	if err != nil {
		return ticketmove.MovePlan{}, err
	}
	defer unlock()

	p, err := ticketmove.PlanMove(root, a, src, tickets.ArchivedFollowUpsEpic, "", opts)
	if err != nil {
		return ticketmove.MovePlan{}, err
	}
	return p, ticketmove.ApplyMove(p)
}
