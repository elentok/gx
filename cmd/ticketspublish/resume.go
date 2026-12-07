package ticketspublish

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsmove"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

// unopenedTicket is a written ticket whose row does not say opened. Draft means
// a killed run never opened it; otherwise only the row is behind.
type unopenedTicket struct {
	Slug, Path string
	Draft      bool
}

// setupEpic creates the target's loop epic, its Design list entry and its
// blocker, or finishes what a killed run left of them, noting it in the publish
// record. undo removes what this call made; on error it has already run.
func (d Deps) setupEpic(manifestPath, projectDir, project string, t publishTarget) (undo func(), err error) {
	name := t.Name
	wasListed := t.Planned != nil && listsEpic(tickets.LoadEpicTicketMD(t.Planned.DesignPath).Slices, name)
	key := project + ":" + name
	epicPath := filepath.Join(projectDir, name)
	record, err := ticketspec.ReadPublished(manifestPath)
	if err != nil {
		return nil, err
	}
	var before *ticketspec.PublishedEpic
	if note := record.Epic(key); note != nil {
		copied := *note
		before = &copied
	}
	setNote := func(note *ticketspec.PublishedEpic) error {
		record, err := ticketspec.ReadPublished(manifestPath)
		if err != nil {
			return err
		}
		record.SetEpic(key, note)
		return ticketspec.WritePublished(manifestPath, record)
	}
	var created bool
	var listedOn string
	undo = func() {
		if created {
			_ = os.RemoveAll(epicPath)
		}
		if listedOn != "" {
			_ = designslices.Remove(listedOn, name)
		}
		_ = setNote(before)
	}
	if err := setNote(&ticketspec.PublishedEpic{Epic: key}); err != nil {
		return nil, err
	}
	// Not deferred, so that a kill (a panic) skips it.
	fail := func(err error) (func(), error) {
		undo()
		return nil, err
	}
	_, statErr := os.Stat(filepath.Join(epicPath, "ticket.md"))
	switch {
	case statErr == nil:
		listedOn, err = epicwrite.ListFirstSlice(projectDir, name, tickets.KindLoop)
	case errors.Is(statErr, os.ErrNotExist):
		listedOn, err = d.createDraftLoopEpic(projectDir, project, t)
		created = err == nil
	default:
		err = statErr
	}
	if err != nil {
		return fail(err)
	}
	if p := t.Planned; p != nil {
		// Set first, so that a failed blocker takes the new entry back.
		if !wasListed {
			listedOn = p.DesignPath
		}
		if _, err := p.listAndBlock(epicPath); err != nil {
			return fail(err)
		}
	}
	if err := setNote(&ticketspec.PublishedEpic{Epic: key, Done: true}); err != nil {
		return fail(err)
	}
	return undo, nil
}

// createDraftLoopEpic creates the missing epic a publish is into.
func (d Deps) createDraftLoopEpic(projectDir, project string, t publishTarget) (listedOn string, err error) {
	name := t.Name
	epicPath := filepath.Join(projectDir, name)
	// A killed creation leaves a directory with no ticket in it.
	found, err := filepath.Glob(filepath.Join(epicPath, "issues", "*.md"))
	if err != nil {
		return "", err
	}
	if len(found) == 0 {
		if err := os.RemoveAll(epicPath); err != nil {
			return "", err
		}
	}
	// The name is checked again: it can be taken since the pre-plan check.
	if err := t.refuseName(projectDir, project); err != nil {
		return "", err
	}
	records, err := conversations.DirIn(d.Dirs())
	if err != nil {
		return "", err
	}
	fields := epicwrite.EpicFields{Kind: tickets.KindLoop, Status: string(schema.StatusDraft)}
	_, listedOn, err = epicwrite.CreateListedEpic(records, projectDir, name, fields, "")
	return listedOn, err
}

// openLeftovers opens the drafts a killed run left, changing only their status.
func (p *publishPlan) openLeftovers() error {
	for _, t := range p.Unopened {
		if t.Draft {
			if err := schema.UpdateTicket(t.Path, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen }); err != nil {
				return fmt.Errorf("opening ticket %s: %w", t.Path, err)
			}
		}
		p.Record.Row(t.Slug, p.Keys...).State = ticketspec.PublishedOpened
		if err := ticketspec.WritePublished(p.ManifestPath, p.Record); err != nil {
			return err
		}
	}
	return nil
}

// archivePromoted closes as `promoted` each follow-up that a written ticket of
// slugs promoted and that publish is not done with, noting every citing ticket.
// It stops at the first failure and names the follow-up.
func (d Deps) archivePromoted(cwd, manifestPath string, epicKeys, slugs []string) error {
	unlock, err := ticketspec.LockProgress(manifestPath)
	if err != nil {
		return err
	}
	defer unlock()
	record, err := ticketspec.ReadPublished(manifestPath)
	if err != nil {
		return err
	}
	var order []string
	citers := map[string][]*ticketspec.PublishedRow{}
	for _, slug := range slugs {
		row := record.Row(slug, epicKeys...)
		if row == nil {
			continue
		}
		for _, from := range row.From {
			if citers[from] == nil {
				order = append(order, from)
			}
			citers[from] = append(citers[from], row)
		}
	}
	closeFn := d.CloseFollowUp
	if closeFn == nil {
		closeFn = func(addr, reason, note string, w io.Writer) error {
			return ticketsmove.CloseFollowUp(d.Env, addr, reason, note, w)
		}
	}
	for _, from := range order {
		var addresses []string
		pending := false
		for _, row := range citers[from] {
			addresses = append(addresses, row.Address())
			pending = pending || !slices.Contains(row.ClosedFrom, from)
		}
		if !pending {
			continue
		}
		open, err := d.followUpOpen(cwd, from)
		if err == nil && open {
			err = closeFn(from, ticketsmove.ReasonPromoted, promotedNote+strings.Join(addresses, ", "), io.Discard)
		}
		if err != nil {
			return fmt.Errorf("tickets published, but archiving follow-up %s failed: %w", from, err)
		}
		for _, row := range citers[from] {
			if !slices.Contains(row.ClosedFrom, from) {
				row.ClosedFrom = append(row.ClosedFrom, from)
			}
		}
		if err := ticketspec.WritePublished(manifestPath, record); err != nil {
			return err
		}
	}
	return nil
}

const promotedNote = "promoted to "

// followUpOpen reports whether the follow-up at addr is still there to close.
func (d Deps) followUpOpen(cwd, addr string) (bool, error) {
	a, at, err := ticketref.Locate(d.Dirs(), cwd, addr)
	if _, gone := errors.AsType[*tickets.AddressError](err); gone {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return at.FollowedRefusal(a) == nil && isUnclosed(at.Ticket.Status), nil
}

func isUnclosed(status string) bool {
	return status == string(schema.StatusDraft) || status == string(schema.StatusOpen)
}

// promotedByRecord reports whether the closed follow-up first filed at addr was
// promoted to a ticket of this manifest's record. The address itself now leads
// to the promoted ticket, so the closed copy is searched for.
func promotedByRecord(projectDir, manifestPath string, addr tickets.Address) (bool, error) {
	record, err := ticketspec.ReadPublished(manifestPath)
	if err != nil || len(record.Tickets) == 0 {
		return false, err
	}
	all, err := projectTickets(projectDir)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(t tickets.Ticket) bool {
		res := schema.ParseResolution(t.Body)
		names, ok := strings.CutPrefix(res.Note, promotedNote)
		if !ok || res.Reason != ticketsmove.ReasonPromoted || !tickets.IsOriginal(t, addr) {
			return false
		}
		cited := strings.Split(names, ", ")
		return slices.ContainsFunc(record.Tickets, func(r ticketspec.PublishedRow) bool { return slices.Contains(cited, r.Address()) })
	}), nil
}
