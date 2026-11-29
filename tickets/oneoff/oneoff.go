// Package oneoff holds the names and file layout of one-off tickets.
package oneoff

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// OneOffFile is the name of a one-off's single ticket; nothing else writes it.
const OneOffFile = "01-one-off.md"

// IsOneOffsEpicName reports whether name is one of the one-offs epics.
func IsOneOffsEpicName(name string) bool {
	return name == tickets.OneOffsEpic || name == tickets.ArchivedOneOffsEpic
}

// IsOneOffTicket reports whether ticketPath (project/epic/issues/file) is a
// one-off's ticket: in a one-offs epic, or the single ticket of an old
// one-epic-per-one-off submit.
func IsOneOffTicket(ticketPath string) bool {
	epic := filepath.Base(filepath.Dir(filepath.Dir(ticketPath)))
	return IsOneOffsEpicName(epic) || filepath.Base(ticketPath) == OneOffFile
}

// IsFinishedOneOff reports whether ticketPath is a one-off that is over. It
// stays in place for a while, so every verb that would start it again, or end
// it a second time, must refuse it.
func IsFinishedOneOff(ticketPath, status string) bool {
	s := schema.Status(status)
	return IsOneOffTicket(ticketPath) && (s == schema.StatusDone || s == schema.StatusCancelled)
}

// IsOneOffEpic reports whether e is a one-off epic: one of the one-offs epics,
// or an old single-ticket epic whose ticket is the one-off file.
func IsOneOffEpic(e tickets.Epic) bool {
	if IsOneOffsEpicName(filepath.Base(e.Path)) {
		return true
	}
	for _, t := range e.Tickets {
		if IsOneOffTicket(t.FilePath()) {
			return true
		}
	}
	return false
}

// retroKeyPrefix starts the dedupe key of a Retro one-off, which names the epic
// the Retro covers.
const retroKeyPrefix = "evolve:"

// RetroKey is the dedupe key of the Retro of project:epic.
func RetroKey(project, epic string) string {
	return retroKeyPrefix + project + "/" + epic
}

// ParseRetroKey is the epic a Retro's dedupe key names; ok is false for any
// other key.
func ParseRetroKey(unique string) (project, epic string, ok bool) {
	target, ok := strings.CutPrefix(unique, retroKeyPrefix)
	if !ok {
		return "", "", false
	}
	return strings.Cut(target, "/")
}

// UnfinishedRetro finds the Retro of project:epic that is not over yet in the
// live one-offs of epics, which are the epics of project.
func UnfinishedRetro(epics []tickets.Epic, project, epic string) (tickets.Ticket, bool) {
	return BlockingRetro(epics, project, epic, func(tickets.Ticket) bool { return false })
}

// BlockingRetro is UnfinishedRetro that also finds a done or cancelled Retro
// whose run tracked still reports, as its result may not be written yet.
func BlockingRetro(epics []tickets.Epic, project, epic string, tracked func(tickets.Ticket) bool) (tickets.Ticket, bool) {
	key := RetroKey(project, epic)
	for _, e := range epics {
		if e.Name != tickets.OneOffsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Unique != key {
				continue
			}
			if s := t.RawStatus(); (s != tickets.StatusDone && s != tickets.StatusCancelled) || tracked(t) {
				return t, true
			}
		}
	}
	return tickets.Ticket{}, false
}

// EpicAddress is the "project:epic" part of a ticket address, whatever project
// the session itself runs in.
func EpicAddress(addr string) string {
	epicPart, _, _ := strings.Cut(addr, "/")
	return epicPart
}
