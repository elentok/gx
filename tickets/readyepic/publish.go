package readyepic

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// maxSlugRunes keeps a long title from making a long file name.
const maxSlugRunes = 40

// Part is one ticket a ready result proposes.
type Part struct {
	Title    string
	Body     string
	Estimate int
	Files    []string
	// BlockedBy holds the positions, counted from 1, of earlier parts.
	BlockedBy []int
}

// Request is one follow-up's ready result to publish.
type Request struct {
	ConversationsDir, ProjectDir, Project string
	From                                  FollowUp
	// Harness is the agent that judged the follow-up.
	Harness string
	// Ratio turns a part's plain estimate into the ticket's window, once, here.
	// Zero keeps the plain estimate.
	Ratio float64
	// Cause is the older ready ticket the Judge named as having the same cause.
	Cause string
	// Limits are the effective Fix batch limits; zero joins nothing.
	Limits readybatch.Limits
	// EpicLimit is the most follow-up tickets a Ready epic holds; zero means no
	// limit. See Full.
	EpicLimit int
	Parts     []Part
	// NoGit is a project without a trunk, where a done ticket is built.
	NoGit bool
	// EpicBlocker adds or removes the gx epic blockers a newer ticket needs;
	// nil leaves them alone.
	EpicBlocker BlockerFunc
}

// IsSplitPart reports whether t is one of several tickets made from one
// follow-up. Such parts are chained, so a later follow-up never joins them.
func IsSplitPart(epic tickets.Epic, t tickets.Ticket) bool {
	if len(t.OriginalAddress) == 0 {
		return false
	}
	n := 0
	for _, other := range epic.Tickets {
		if slices.Equal(other.OriginalAddress, t.OriginalAddress) {
			n++
		}
	}
	return n > 1
}

// Publish writes one open implement ticket per part into the project's newest
// Ready epic, or into a new one when they do not fit, and returns their
// addresses, in part order. remove deletes them
// again, for a caller whose next step failed. On error nothing is left.
// Newer tickets wait for the older related ones; see wait and Recompute.
func Publish(req Request) (addresses []string, remove func(), err error) {
	addresses, remove, waits, err := publish(req)
	if err != nil || req.EpicBlocker == nil {
		return addresses, remove, err
	}
	// The epic's lock is free again, as the blocker write takes its own.
	if err := Recompute(req.Project, req.ProjectDir, req.NoGit, waits, req.EpicBlocker); err != nil {
		remove()
		return nil, nil, err
	}
	undo := remove
	return addresses, func() {
		undo()
		_ = Recompute(req.Project, req.ProjectDir, req.NoGit, NewWaits{}, req.EpicBlocker)
	}, nil
}

func publish(req Request) (addresses []string, remove func(), waits NewWaits, err error) {
	// Held throughout, so no migration moves the project under the publish.
	unlockProject, err := projectlock.Shared(req.ProjectDir)
	if err != nil {
		return nil, nil, waits, err
	}
	defer unlockProject()

	for range maxAttempts {
		addresses, remove, waits, done, err := tryPublish(req)
		if done || err != nil {
			return addresses, remove, waits, err
		}
	}
	return nil, nil, waits, fmt.Errorf("no open ready epic in %s after %d attempts", req.ProjectDir, maxAttempts)
}

// tryPublish publishes under the locks of the waiting Ready epics, so the join
// and the new ticket are decided from one state. With done false and no error no
// epic could take the tickets: nextEpic found or made one, so the caller locks
// again.
func tryPublish(req Request) (addresses []string, remove func(), waits NewWaits, done bool, err error) {
	all, unlock, err := lockWaiting(req.Project, req.ProjectDir, ticketmove.LockEpicAllocations)
	if err != nil {
		return nil, nil, waits, false, err
	}
	defer unlock()

	// The join comes first, as a full epic still takes one.
	joined, epic, restore, ok, err := join(req, all)
	if err != nil {
		return nil, nil, waits, false, err
	}
	if ok {
		_, id, _ := strings.Cut(joined, "/")
		waits, err = wait(req.Project, req.ProjectDir, epic.Path, req.NoGit, []string{id}, req.Cause)
		if err != nil {
			restore()
			return nil, nil, waits, false, err
		}
		return []string{joined}, restore, waits, true, nil
	}

	newest := newestReady(all)
	var full string
	if newest != nil && waiting(*newest) {
		if fits(*newest, req.EpicLimit, len(req.Parts)) {
			if err := ensureReview(*newest); err != nil {
				return nil, nil, waits, false, err
			}
			addresses, remove, waits, err = create(req, newest.Path)
			return addresses, remove, waits, true, err
		}
		full = newest.Path
	}
	_, err = nextEpic(req.ConversationsDir, req.ProjectDir, req.Project, full)
	return nil, nil, waits, false, err
}

// create writes the request's parts as new tickets of the epic at epicPath. The
// caller holds the epic's lock.
func create(req Request, epicPath string) (addresses []string, remove func(), waits NewWaits, err error) {
	// Loaded again, as the review ticket may be new.
	epic := tickets.LoadEpicAt(epicPath)
	first, err := ticketmove.NextTicketID(epic, "")
	if err != nil {
		return nil, nil, waits, err
	}
	start, err := strconv.Atoi(first)
	if err != nil {
		return nil, nil, waits, err
	}

	ids := map[string]string{}
	for i := range req.Parts {
		ids[fmt.Sprintf("part-%d", i+1)] = fmt.Sprintf("%02d", start+i)
	}
	var paths []string
	remove = func() {
		for _, p := range paths {
			_ = os.Remove(p)
		}
	}
	defer func() {
		if err != nil {
			remove()
			addresses, remove = nil, nil
		}
	}()

	now := time.Now().UTC()
	for i, part := range req.Parts {
		id := ids[fmt.Sprintf("part-%d", i+1)]
		path := filepath.Join(epicPath, "issues", id+"-"+slug(part.Title)+".md")
		address, ok := tickets.AddressOfPath(path, id)
		if !ok {
			return nil, nil, waits, fmt.Errorf("no address for new ticket %s", path)
		}
		t := schema.Ticket{
			ID:                    schema.TicketID(id),
			Status:                schema.StatusDraft,
			Type:                  schema.TypeImplement,
			ExpectedContextWindow: ticketspec.RealWork(part.Estimate, cmp.Or(req.Ratio, 1)),
			PlainEstimate:         part.Estimate,
			JudgeHarness:          req.Harness,
			Files:                 part.Files,
		}
		for _, n := range part.BlockedBy {
			t.BlockedBy = append(t.BlockedBy, schema.TicketID(ids[fmt.Sprintf("part-%d", n)]))
		}
		t.StampCreated(now, req.From.Address)
		from := req.From
		from.Estimate, from.Window = part.Estimate, t.ExpectedContextWindow
		body := Render(part.Title, ticketspec.RenderManifestBody(part.Body, ids), from)
		data, err := schema.MarshalTicket(t, "\n"+body)
		if err != nil {
			return nil, nil, waits, fmt.Errorf("marshaling %s: %w", path, err)
		}
		if err := fsutil.WriteFileAtomic(path, data); err != nil {
			return nil, nil, waits, fmt.Errorf("writing ticket %s: %w", path, err)
		}
		paths = append(paths, path)
		addresses = append(addresses, address.String())
	}
	waits, err = wait(req.Project, req.ProjectDir, epicPath, req.NoGit, slices.Collect(maps.Values(ids)), req.Cause)
	if err != nil {
		return nil, nil, waits, err
	}
	if err := tickets.ValidateTickets(req.ProjectDir, paths); err != nil {
		return nil, nil, waits, err
	}
	for _, p := range paths {
		if err := schema.UpdateTicket(p, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen }); err != nil {
			return nil, nil, waits, err
		}
	}
	if err := syncReviewWindow(epicPath); err != nil {
		return nil, nil, waits, err
	}
	return addresses, remove, waits, nil
}

func slug(title string) string {
	s := []rune(oneoff.Slug(title))
	if len(s) > maxSlugRunes {
		s = s[:maxSlugRunes]
	}
	return string(s)
}
