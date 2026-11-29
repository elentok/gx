// Package oneofflist builds the One-offs list: every project's one-off
// tickets, the archived and aged-out ones included.
package oneofflist

import (
	"cmp"
	"log/slog"
	"slices"

	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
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
	source string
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
			out = append(out, entry{e.Name, t})
		}
	}
	aged, err := tickets.ListAgedOut(dir)
	for _, a := range aged {
		out = append(out, entry{a.Source, a.Ticket})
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
		known[key{e.source, tickets.SiblingKey(id)}] = address(e.source, id).String()
	}
	rows := make([]wirelist.OneOffListRow, 0, len(entries))
	for _, e := range entries {
		t := e.ticket
		addr := address(e.source, t.DisplayNumber())
		row := wirelist.OneOffListRow{
			Address: addr.String(), Title: t.Title, Project: project, Type: t.Type,
			Status: l.status(addr, t), CreatedAt: t.CreatedAt,
		}
		if t.Parent != nil && *t.Parent != "" {
			row.Parent = cmp.Or(known[key{e.source, tickets.SiblingKey(*t.Parent)}], address(e.source, *t.Parent).String())
		}
		rows = append(rows, row)
	}
	return rows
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
