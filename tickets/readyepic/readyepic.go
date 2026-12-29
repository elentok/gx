// Package readyepic finds or creates a project's Ready epics, the loop epics
// that collect ready follow-ups until each is queued.
package readyepic

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

const (
	summaryHeading = "Summary"
	// OpenSummary and QueuedSummary are the epic's Summary before and after it
	// is queued.
	OpenSummary   = "Waiting to be queued. New tickets go into the newest ready epic until it is full. Related follow-ups can still join tickets here."
	QueuedSummary = "Queued. It takes no more ready follow-ups."

	// maxAttempts bounds the retries for Ready epics that change between a read
	// and a lock.
	maxAttempts = 20
)

// openMu serialises find-or-create inside this process.
var openMu sync.Mutex

// ensureReview gives epic its code review ticket. The caller holds its lock.
func ensureReview(epic tickets.Epic) error {
	return typedticket.EnsureLocked(epic, epic.Path, io.Discard, typedticket.CodeReview(epic.Path))
}

func waiting(e tickets.Epic) bool { return e.ReadyFollowUps && e.QueuedAt.IsZero() }

// lockWaiting locks every waiting Ready epic, in the path order the queue uses,
// and returns the project's epics as read under those locks, so queued_at holds
// until unlock. A Ready epic that appears between the read and the lock makes it
// lock again.
func lockWaiting(project, projectDir string, lock func(...string) (func(), error)) (epics []tickets.Epic, unlock func(), err error) {
	for range maxAttempts {
		before, err := tickets.Load(projectDir)
		if err != nil {
			return nil, nil, err
		}
		var paths []string
		for _, e := range before {
			if waiting(e) {
				paths = append(paths, e.Path)
			}
		}
		unlock, err = lock(paths...)
		if err != nil {
			return nil, nil, err
		}
		epics, err = tickets.LoadResolved(project, projectDir)
		if err != nil {
			unlock()
			return nil, nil, err
		}
		unlocked := func(e tickets.Epic) bool { return waiting(e) && !slices.Contains(paths, e.Path) }
		if !slices.ContainsFunc(epics, unlocked) {
			return epics, unlock, nil
		}
		unlock()
	}
	return nil, nil, fmt.Errorf("the ready epics of %s kept changing after %d attempts", projectDir, maxAttempts)
}

// newestReady picks by creation time, not by name, as a name can be reused.
func newestReady(epics []tickets.Epic) *tickets.Epic {
	var newest *tickets.Epic
	for _, e := range epics {
		if e.ReadyFollowUps && (newest == nil || e.CreatedAt.After(newest.CreatedAt)) {
			newest = &e
		}
	}
	return newest
}

// nextEpic is the path of the newest Ready epic while it is waiting and is not
// the one at full, which is too full; else of a new epic. An older epic with
// room is never picked.
func nextEpic(conversationsDir, projectDir, project, full string) (string, error) {
	openMu.Lock()
	defer openMu.Unlock()

	epics, err := tickets.Load(projectDir)
	if err != nil {
		return "", err
	}
	if newest := newestReady(epics); newest != nil && newest.QueuedAt.IsZero() && newest.Path != full {
		return newest.Path, nil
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

// Full reports whether epic holds limit or more tickets made from follow-ups.
// Cancelled ones do not count, and a zero limit is never reached.
func Full(epic tickets.Epic, limit int) bool {
	return limit > 0 && followUpCount(epic) >= limit
}

func followUpCount(epic tickets.Epic) int {
	n := 0
	for _, t := range epic.Tickets {
		// gx stamps a ticket that no follow-up made, such as one a person added,
		// with its own address.
		own := ":" + epic.Name + "/" + t.Identifier
		made := isJudged(t) && !slices.ContainsFunc(t.OriginalAddress, func(a string) bool { return strings.HasSuffix(a, own) })
		if made && t.Status != string(schema.StatusCancelled) {
			n++
		}
	}
	return n
}

// fits reports whether epic takes parts new tickets, which stay together. An
// epic with none yet takes them even over the limit.
func fits(epic tickets.Epic, limit, parts int) bool {
	n := followUpCount(epic)
	return limit <= 0 || n == 0 || n+parts <= limit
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
