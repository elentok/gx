// Package oneofflist builds the One-offs list: every project's one-off
// tickets, the archived and aged-out ones included.
package oneofflist

import (
	"cmp"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	unreadableLine = "ticket file format is invalid"
	scheduledType  = "scheduled"
)

// Projects reads a project's loaded epics.
type Projects interface {
	Epics(project string) ([]tickets.Epic, error)
}

// Prompts finds the pending permission prompt of a ticket's live agent.
type Prompts interface {
	PermissionCard(addr tickets.Address) (*wire.PermissionCard, error)
}

// Lister reads the One-offs list. A nil ProjectCache reads the store from disk,
// and a nil Log drops the warnings.
type Lister struct {
	TicketStore  string
	ProjectCache *tickets.ProjectCache
	Projects     Projects
	Prompts      Prompts
	Log          *slog.Logger
}

// entry is a one-off with the epic that holds it, or held it before it aged out.
type entry struct {
	epic   tickets.Epic
	ticket tickets.Ticket
}

// List returns every project's one-offs, newest first. A project that cannot be
// read is left out, so one bad project does not empty the page.
func (l *Lister) List() (wirelist.OneOffList, error) {
	list := wirelist.OneOffList{OneOffs: []wirelist.OneOffListRow{}}
	dirs, err := l.ProjectCache.Dirs(l.TicketStore)
	if err != nil {
		return list, err
	}
	for _, dir := range dirs {
		project := l.ProjectCache.Name(dir)
		entries, err := l.entries(project, dir)
		if err != nil && l.Log != nil {
			l.Log.Warn("one-offs list: read project", "project", project, "err", err)
		}
		list.OneOffs = append(list.OneOffs, l.rows(project, entries)...)
	}
	slices.SortFunc(list.OneOffs, func(a, b wirelist.OneOffListRow) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.Address, b.Address))
	})
	return list, nil
}

// entries returns what it could read next to the error: a broken aged-out folder
// still leaves the loaded one-offs.
func (l *Lister) entries(project, dir string) ([]entry, error) {
	epics, err := l.Projects.Epics(project)
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, e := range epics {
		if e.Name != tickets.OneOffsEpic && e.Name != tickets.ArchivedOneOffsEpic {
			continue
		}
		for _, t := range e.Tickets {
			out = append(out, entry{e, t})
		}
	}
	aged, err := tickets.ListAgedOut(dir)
	agedEpics := map[string]tickets.Epic{}
	for _, a := range aged {
		e := agedEpics[a.Source]
		e.Name, e.Tickets = a.Source, append(e.Tickets, a.Ticket)
		agedEpics[a.Source] = e
	}
	for _, a := range aged {
		out = append(out, entry{agedEpics[a.Source], a.Ticket})
	}
	return out, err
}

func (l *Lister) rows(project string, entries []entry) []wirelist.OneOffListRow {
	address := func(source, id string) tickets.Address {
		return tickets.Address{Project: project, Epic: source, ID: id}
	}
	// A parent is looked up among all of its source epic's one-offs, so a child
	// still names it after the two aged into different months.
	type key struct{ source, id string }
	known := map[key]string{}
	for _, e := range entries {
		id := e.ticket.DisplayNumber()
		known[key{e.epic.Name, tickets.SiblingKey(id)}] = address(e.epic.Name, id).String()
	}
	rows := make([]wirelist.OneOffListRow, 0, len(entries))
	for _, e := range entries {
		t := e.ticket
		source := e.epic.Name
		row := l.row(address(source, t.DisplayNumber()), e)
		if t.RawStatus() != tickets.StatusError && t.Parent != nil && *t.Parent != "" {
			row.Parent = cmp.Or(known[key{source, tickets.SiblingKey(*t.Parent)}], address(source, *t.Parent).String())
		}
		rows = append(rows, row)
	}
	return rows
}

// row is everything of a one-off's row but its parent.
func (l *Lister) row(addr tickets.Address, e entry) wirelist.OneOffListRow {
	t := e.ticket
	row := wirelist.OneOffListRow{Address: addr.String(), Project: addr.Project, Status: l.status(addr, t)}
	// Nothing parsed from a file gx cannot read as valid is shown.
	if t.RawStatus() == tickets.StatusError {
		path := t.FilePath()
		row.Title, row.SecondLine = filepath.Base(path), unreadableLine
		if info, err := os.Stat(path); err == nil {
			row.CreatedAt = info.ModTime()
		}
		return row
	}
	row.Title, row.Type = t.Title, t.Type
	if strings.HasPrefix(t.Unique, tickets.ScheduleUniquePrefix) {
		row.Type = scheduledType
	}
	row.CreatedAt = cmp.Or(t.CreatedAt, t.FinishedAt())
	switch row.Status {
	case wirelist.OneOffListStatusNeedsYou:
		// Empty for a claimed ticket, so a permission-only row has no second line.
		row.SecondLine = ticketlog.PauseDetail(e.epic, t)
		return row
	case wirelist.OneOffListStatusRunning:
		row.ClaimedAt = t.ClaimedAt
	case wirelist.OneOffListStatusDone, wirelist.OneOffListStatusCancelled:
		row.ElapsedTime = t.ElapsedTime
	}
	row.SecondLine = t.ResultLine()
	return row
}

// status maps the stored status, so a blocked one-off still reads as queued. A
// file gx cannot read as valid, and any pause, needs a person.
func (l *Lister) status(addr tickets.Address, t tickets.Ticket) wirelist.OneOffListStatus {
	switch t.RawStatus() {
	case tickets.StatusClaimed:
		if card, err := l.Prompts.PermissionCard(addr); err == nil && card != nil {
			return wirelist.OneOffListStatusNeedsYou
		}
		return wirelist.OneOffListStatusRunning
	case tickets.StatusOpen:
		return wirelist.OneOffListStatusQueued
	case tickets.StatusDone:
		return wirelist.OneOffListStatusDone
	case tickets.StatusCancelled:
		return wirelist.OneOffListStatusCancelled
	case tickets.StatusDraft:
		return wirelist.OneOffListStatusDraft
	default:
		return wirelist.OneOffListStatusNeedsYou
	}
}
