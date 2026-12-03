package ticketmigrate

import "github.com/elentok/gx/tickets"

// StoreEpic is one epic of the ticket store with the project it belongs to.
// Archived is true for an epic under the project's ".archive/" directory.
type StoreEpic struct {
	Project  string
	Archived bool
	Epic     tickets.Epic
}

// backfillEpics is forEachEpic without the map epics.
func backfillEpics(root string, step func(epic *tickets.Epic) ([]tickets.MigrationChange, error)) ([]tickets.MigrationChange, error) {
	return forEachEpic(root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		if epic.IsMap {
			return nil, nil
		}
		return step(epic)
	})
}

// forEachEpic calls step on every epic of the project at root, live, archived
// and aged-out (see tickets.AgedOutEpics), and collects the changes it reports (also on error, so a
// partial run still reports what it wrote). step may fill in the epic's
// tickets in memory for the steps that follow it on the same epic.
func forEachEpic(root string, step func(epic *tickets.Epic) ([]tickets.MigrationChange, error)) ([]tickets.MigrationChange, error) {
	live, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(root)
	if err != nil {
		return nil, err
	}
	aged, err := tickets.AgedOutEpics(root)
	if err != nil {
		return nil, err
	}
	var changes []tickets.MigrationChange
	for _, epics := range [][]tickets.Epic{live, archived, aged} {
		for i := range epics {
			got, err := step(&epics[i])
			changes = append(changes, got...)
			if err != nil {
				return changes, err
			}
		}
	}
	return changes, nil
}

// LoadStoreEpics returns every epic of every project in the ticket store:
// live epics (which include follow-ups-archived and one-offs-archived, being
// ordinary epic directories), each project's ".archive/" epics and its aged-out
// one-offs. Unlike the listing walkers, it hides nothing.
func LoadStoreEpics(storePath string) ([]StoreEpic, error) {
	return walkStore(storePath, tickets.LoadEpic)
}

// walkStore is LoadStoreEpics with load for each live and archived epic. load
// runs concurrently. Aged-out epics do not go through it.
func walkStore(storePath string, load func(scratchDir, name string) tickets.Epic) ([]StoreEpic, error) {
	dirs, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return nil, err
	}
	var out []StoreEpic
	for _, dir := range dirs {
		project := tickets.ProjectName(dir)
		live, err := tickets.LoadEpicsWith(dir, load)
		if err != nil {
			return nil, err
		}
		for _, e := range live {
			out = append(out, StoreEpic{Project: project, Epic: e})
		}
		archived, err := tickets.LoadEpicsWith(tickets.ArchiveDir(dir), load)
		if err != nil {
			return nil, err
		}
		for _, e := range archived {
			out = append(out, StoreEpic{Project: project, Archived: true, Epic: e})
		}
		aged, err := tickets.AgedOutEpics(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range aged {
			out = append(out, StoreEpic{Project: project, Epic: e})
		}
	}
	return out, nil
}
