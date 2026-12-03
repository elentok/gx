package judges

import (
	"sync"

	"github.com/elentok/gx/tickets"
)

// lookup finds the tickets of a run of addresses, loading each project and its
// archive once, when first needed. It reads from disk, as the Server's held
// epics are stale right after a person's close.
type lookup struct {
	projects Projects
	loaded   map[string]func() (loadedProject, error)
}

func newLookup(projects Projects) *lookup {
	return &lookup{projects: projects, loaded: map[string]func() (loadedProject, error){}}
}

type loadedProject struct {
	dir     string
	live    []tickets.Epic
	archive func() ([]tickets.Epic, error)
}

// project loads name once, keeping a failure too.
func (l *lookup) project(name string) (loadedProject, error) {
	load, ok := l.loaded[name]
	if !ok {
		load = sync.OnceValues(func() (loadedProject, error) { return l.load(name) })
		l.loaded[name] = load
	}
	return load()
}

func (l *lookup) load(name string) (loadedProject, error) {
	dir, err := l.projects.Dir(name)
	if err != nil {
		return loadedProject{}, err
	}
	live, err := tickets.LoadResolved(name, dir)
	if err != nil {
		return loadedProject{}, err
	}
	archive := sync.OnceValues(func() ([]tickets.Epic, error) { return tickets.LoadArchivedResolved(name, dir, live) })
	return loadedProject{dir: dir, live: live, archive: archive}, nil
}

// locate finds the ticket now at addr, with its epic.
func (l *lookup) locate(addr tickets.Address) (tickets.Location, error) {
	p, err := l.project(addr.Project)
	if err != nil {
		return tickets.Location{}, err
	}
	return tickets.LocateWith(addr.Project, p.dir, p.live, addr, p.archive)
}
