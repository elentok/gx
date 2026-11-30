package migrations

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/oneoff"
)

// repairRetroLinks removes the evolve_ticket of every epic, live or archived,
// whose target is not that epic's own Retro or cannot be opened, so a Retro
// button never leads nowhere. evolved_at stays: no Retro is offered again.
func repairRetroLinks(e Env) ([]tickets.MigrationChange, error) {
	live, err := tickets.Load(e.Root)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(e.Root)
	if err != nil {
		return nil, err
	}
	project := tickets.ProjectName(e.LookupRoot)
	targets := retroTargets{env: e, project: project, loaded: map[string]retroProject{}}
	var changes []tickets.MigrationChange
	for _, epics := range [][]tickets.Epic{live, archived} {
		for _, epic := range epics {
			if epic.EvolveTicket == "" {
				continue
			}
			target, found, err := targets.find(epic.EvolveTicket)
			if err != nil {
				return changes, err
			}
			own := func(name string) bool { return target.Unique == oneoff.RetroKey(project, name) }
			if found && slices.ContainsFunc(retroNames(epic, epics), own) {
				continue
			}
			if err := epicstamp.ClearEpicFieldsInner(epic.Path, "evolve_ticket", "evolve_skipped"); err != nil {
				return changes, err
			}
			changes = append(changes, tickets.MigrationChange{
				Path:  filepath.Join(epic.Path, "ticket.md"),
				Notes: []string{"removed broken Retro link " + epic.EvolveTicket},
			})
		}
	}
	return changes, nil
}

// retroNames are the names a Retro of epic may carry: its own, and the first
// one of an epic renamed on an archive name clash. branch_name holds that on the
// Design half only, and the -impl half follows it.
func retroNames(epic tickets.Epic, siblings []tickets.Epic) []string {
	names := []string{epic.Name}
	if epic.BranchName != "" {
		names = append(names, epic.BranchName)
	}
	if base, ok := strings.CutSuffix(epic.Name, tickets.ImplEpicSuffix); ok {
		for _, s := range siblings {
			if s.Name == base && s.BranchName != "" {
				names = append(names, s.BranchName+tickets.ImplEpicSuffix)
			}
		}
	}
	return names
}

// retroTargets resolves Retro addresses, loading each target project once.
type retroTargets struct {
	env     Env
	project string
	loaded  map[string]retroProject
}

type retroProject struct {
	dir  string
	live []tickets.Epic
}

// find is the ticket address opens on the web. A ticket under .archive does not
// count, as the web cannot open it.
func (r retroTargets) find(address string) (tickets.Ticket, bool, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return tickets.Ticket{}, false, nil
	}
	p, err := r.load(addr.Project)
	if err != nil || p.dir == "" {
		return tickets.Ticket{}, false, err
	}
	at, err := tickets.Locate(addr.Project, p.dir, p.live, addr)
	if _, unopenable := errors.AsType[*tickets.AddressError](err); unopenable {
		return tickets.Ticket{}, false, nil
	}
	if err != nil {
		return tickets.Ticket{}, false, err
	}
	return at.Ticket, !at.Archived, nil
}

// load is the zero retroProject for a project the store does not have.
func (r retroTargets) load(project string) (retroProject, error) {
	if p, ok := r.loaded[project]; ok {
		return p, nil
	}
	dir := r.env.Root
	if project != r.project {
		sibling, err := tickets.ProjectDirByName(filepath.Dir(r.env.LookupRoot), project)
		if _, unknown := errors.AsType[*tickets.AddressError](err); unknown {
			return retroProject{}, nil
		}
		if err != nil {
			return retroProject{}, err
		}
		dir = sibling
	}
	live, err := tickets.Load(dir)
	if err != nil {
		return retroProject{}, err
	}
	r.loaded[project] = retroProject{dir: dir, live: live}
	return r.loaded[project], nil
}
