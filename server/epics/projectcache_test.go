package epics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/tickettest"
)

// cachedStore is a one-project store whose project.json reads are counted and
// whose generation the test moves by hand.
type cachedStore struct {
	dir   string
	reads int
	gen   uint64
}

func newCachedStore(t *testing.T) (*cachedStore, Deps) {
	t.Helper()
	cs := &cachedStore{dir: t.TempDir()}
	cs.writeProject(t, "alpha", "alpha")
	cache := tickets.NewProjectCache(func() uint64 { return cs.gen })
	cache.Read = func(dir string) (config.ProjectFile, error) {
		cs.reads++
		return config.ReadProjectFile(dir)
	}
	d := fakeEpics()
	d.TicketStore = cs.dir
	d.ProjectCache = cache
	return cs, d
}

func (cs *cachedStore) writeProject(t *testing.T, dirName, name string) {
	t.Helper()
	dir := filepath.Join(cs.dir, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(`{"name":"`+name+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func serve[T any](t *testing.T, route http.HandlerFunc) (body T) {
	t.Helper()
	rec := httptest.NewRecorder()
	route(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func epicListOf(t *testing.T, s *Epics) wire.EpicList {
	t.Helper()
	return serve[wire.EpicList](t, s.EpicList)
}

func TestEpicList_ProjectFilesAreReadOncePerStoreGeneration(t *testing.T) {
	cs, d := newCachedStore(t)
	s := New(d)

	epicListOf(t, s)
	s.NeedsYouCounts()
	epicListOf(t, s)
	if cs.reads != 1 {
		t.Fatalf("project.json reads = %d across three card builds with no store change, want 1", cs.reads)
	}

	cs.writeProject(t, "alpha", "renamed")
	cs.writeProject(t, "beta", "beta")
	cs.gen++
	list := epicListOf(t, s)
	if !slices.Equal(list.Projects, []string{"renamed", "beta"}) {
		t.Fatalf("projects after a rescan = %v, want [renamed beta]", list.Projects)
	}
}

// A route that reads project.json past the cache sees the hand edit before the
// generation moves, which the read count alone would miss.
func TestBacklogArchivedAndFinished_ProjectFilesAreReadOncePerStoreGeneration(t *testing.T) {
	t.Parallel()
	cs, d := newCachedStore(t)
	d.Projects = &fakeProjects{epics: map[string][]tickets.Epic{"alpha": {{Name: "later", IsBacklog: true}}}}
	dir := filepath.Join(cs.dir, "alpha")
	tickettest.WriteFile(t, filepath.Join(tickets.ArchiveDir(dir), "old", "ticket.md"), "---\nstatus: open\n---\n")
	loaded := map[string][]tickets.Epic{dir: {{CompletedAt: time.Unix(1, 0), Tickets: []tickets.Ticket{{Status: "done"}}}}}
	s := New(d)
	projects := func() (names []string) {
		for _, p := range serve[wire.BacklogList](t, s.Backlog).Projects {
			names = append(names, "backlog "+p.Project)
		}
		for _, e := range serve[wire.ArchivedEpicList](t, s.ArchivedList).Epics {
			names = append(names, "archived "+e.Project)
		}
		for _, f := range RecentlyFinished(d.ProjectCache, cs.dir, loaded, 5) {
			names = append(names, "finished "+f.Project)
		}
		return names
	}

	projects()
	cs.writeProject(t, "alpha", "renamed")
	want := []string{"backlog alpha", "archived alpha", "finished alpha"}
	if got := projects(); !slices.Equal(got, want) || cs.reads != 1 {
		t.Fatalf("projects = %v, reads = %d, want %v after 1 read", got, cs.reads, want)
	}
}

func TestEpicList_LiveInputsStayFreshWithNoStoreChange(t *testing.T) {
	cs, d := newCachedStore(t)
	d.Projects = &fakeProjects{epics: map[string][]tickets.Epic{"alpha": {{
		Name:    "e",
		Tickets: []tickets.Ticket{{Number: 1, Identifier: "1", Status: "open"}},
	}}}}
	s := New(d)

	slot := func() int {
		for _, r := range epicListOf(t, s).Epics {
			if r.Address == "alpha:e" {
				return r.QueueSlot
			}
		}
		t.Fatal("no card for alpha:e")
		return 0
	}
	if got := slot(); got != 0 {
		t.Fatalf("slot before queueing = %d, want 0", got)
	}
	s.Queue = fakeQueue{items: []wire.QueueItem{{Address: "alpha:e/01"}}}
	if got := slot(); got != 1 {
		t.Fatalf("slot after queueing = %d, want 1 with no store change (reads = %d)", got, cs.reads)
	}
}
