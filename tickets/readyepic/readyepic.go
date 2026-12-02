// Package readyepic finds or creates a project's open Ready epic, the loop epic
// that collects ready follow-ups until it is queued.
package readyepic

import (
	"fmt"
	"io"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/typedticket"
)

const (
	summaryHeading = "Summary"
	// OpenSummary and QueuedSummary are the epic's Summary before and after it
	// is queued.
	OpenSummary   = "Ready follow-ups join this epic until you queue it or one of its tickets."
	QueuedSummary = "Queued. New ready follow-ups now go into a new ready epic."

	// maxAttempts bounds the loop that moves on when an epic is queued between
	// the find and the lock.
	maxAttempts = 20
)

// openMu serialises find-or-create inside this process.
var openMu sync.Mutex

// OpenEpic returns the project's one open Ready epic, creating it when there
// is none. The epic comes back locked, with queued_at checked under the lock;
// call unlock when the caller is done with it.
func OpenEpic(conversationsDir, projectDir, project string) (epicPath string, unlock func(), err error) {
	openMu.Lock()
	defer openMu.Unlock()

	for range maxAttempts {
		path, err := findOrCreate(conversationsDir, projectDir, project)
		if err != nil {
			return "", nil, err
		}
		epic, unlock, err := ticketmove.LoadLockedEpic(path)
		if err != nil {
			return "", nil, err
		}
		if !epic.QueuedAt.IsZero() {
			unlock()
			continue
		}
		if err := typedticket.EnsureLocked(*epic, path, io.Discard, typedticket.CodeReview(path)); err != nil {
			unlock()
			return "", nil, err
		}
		return path, unlock, nil
	}
	return "", nil, fmt.Errorf("no open ready epic in %s after %d attempts", projectDir, maxAttempts)
}

func findOrCreate(conversationsDir, projectDir, project string) (string, error) {
	epics, err := tickets.Load(projectDir)
	if err != nil {
		return "", err
	}
	for _, e := range epics {
		if e.ReadyFollowUps && e.QueuedAt.IsZero() {
			return filepath.Join(projectDir, e.Name), nil
		}
	}
	name, err := epicname.Next(projectDir, project, tickets.ReadyFollowUpsEpic)
	if err != nil {
		return "", err
	}
	body := "# " + name + "\n\n## " + summaryHeading + "\n\n" + OpenSummary + "\n"
	return epicwrite.CreateEpic(conversationsDir, projectDir, name, epicwrite.EpicFields{
		Kind:           tickets.KindLoop,
		Status:         string(schema.StatusOpen),
		ReadyFollowUps: true,
	}, body)
}

// syncReviewWindow sets the epic's code review ticket to the window its
// current tickets call for. The caller holds the epic's lock.
func syncReviewWindow(epicPath string) error {
	epic := tickets.LoadEpicAt(epicPath)
	want := typedticket.CodeReviewContextWindow(epic)
	for _, t := range epic.Tickets {
		if t.Type != string(schema.TypeCodeReview) {
			continue
		}
		return schema.UpdateTicket(t.FilePath(), func(tk *schema.Ticket) { tk.ExpectedContextWindow = want })
	}
	return nil
}

// MarkQueued rewrites a Ready epic's Summary once it is queued. An epic
// without the mark is left alone.
func MarkQueued(epicPath string) error {
	if !tickets.LoadEpicTicketMD(epicPath).ReadyFollowUps {
		return nil
	}
	return epicwrite.EditEpicBody(filepath.Join(epicPath, "ticket.md"), func(body string) (string, error) {
		return schema.SetSection(body, summaryHeading, QueuedSummary), nil
	})
}
