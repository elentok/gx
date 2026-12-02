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
	Parts  []Part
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

// Publish writes one open implement ticket per part into the project's open
// Ready epic and returns their addresses, in part order. remove deletes them
// again, for a caller whose next step failed. On error nothing is left.
// Newer tickets wait for the older related ones; see wait and Recompute.
func Publish(req Request) (addresses []string, remove func(), err error) {
	addresses, remove, err = publish(req)
	if err != nil || req.EpicBlocker == nil {
		return addresses, remove, err
	}
	// The epic's lock is free again, as the blocker write takes its own.
	if err := Recompute(req.Project, req.ProjectDir, req.NoGit, true, req.EpicBlocker); err != nil {
		remove()
		return nil, nil, err
	}
	undo := remove
	return addresses, func() {
		undo()
		_ = Recompute(req.Project, req.ProjectDir, req.NoGit, false, req.EpicBlocker)
	}, nil
}

func publish(req Request) (addresses []string, remove func(), err error) {
	epicPath, unlock, err := OpenEpic(req.ConversationsDir, req.ProjectDir, req.Project)
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	epic := tickets.LoadEpicAt(epicPath)
	if joined, restore, ok, err := join(req, epic); err != nil || ok {
		if err != nil {
			return nil, nil, err
		}
		_, id, _ := strings.Cut(joined, "/")
		if err := wait(req.Project, req.ProjectDir, epicPath, req.NoGit, []string{id}, req.Cause); err != nil {
			restore()
			return nil, nil, err
		}
		return []string{joined}, restore, nil
	}
	first, err := ticketmove.NextTicketID(epic, "")
	if err != nil {
		return nil, nil, err
	}
	start, err := strconv.Atoi(first)
	if err != nil {
		return nil, nil, err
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
			return nil, nil, fmt.Errorf("no address for new ticket %s", path)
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
			return nil, nil, fmt.Errorf("marshaling %s: %w", path, err)
		}
		if err := fsutil.WriteFileAtomic(path, data); err != nil {
			return nil, nil, fmt.Errorf("writing ticket %s: %w", path, err)
		}
		paths = append(paths, path)
		addresses = append(addresses, address.String())
	}
	if err := wait(req.Project, req.ProjectDir, epicPath, req.NoGit, slices.Collect(maps.Values(ids)), req.Cause); err != nil {
		return nil, nil, err
	}
	if err := tickets.ValidateTickets(req.ProjectDir, paths); err != nil {
		return nil, nil, err
	}
	for _, p := range paths {
		if err := schema.UpdateTicket(p, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen }); err != nil {
			return nil, nil, err
		}
	}
	if err := syncReviewWindow(epicPath); err != nil {
		return nil, nil, err
	}
	return addresses, remove, nil
}

func slug(title string) string {
	s := []rune(oneoff.Slug(title))
	if len(s) > maxSlugRunes {
		s = s[:maxSlugRunes]
	}
	return string(s)
}
