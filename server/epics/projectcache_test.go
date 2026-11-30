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
	cache := tickets.NewProjectCache(cs.dir, func() uint64 { return cs.gen })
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

func TestEpicList_ProjectFilesAreReadOncePerStoreGeneration(t *testing.T) {
	cs, d := newCachedStore(t)
	s := New(d)

	serve[wire.EpicList](t, s.EpicList)
	s.NeedsYouCounts()
	serve[wire.EpicList](t, s.EpicList)
	if cs.reads != 1 {
		t.Fatalf("project.json reads = %d across three card builds with no store change, want 1", cs.reads)
	}

	cs.writeProject(t, "alpha", "renamed")
	cs.writeProject(t, "beta", "beta")
	cs.gen++
	list := serve[wire.EpicList](t, s.EpicList)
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
		for _, f := range RecentlyFinished(d.ProjectCache, loaded, 5) {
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

func TestProjectCache_FirstReadBuildsTheSnapshot(t *testing.T) {
	t.Parallel()
	tests := map[string]func(cs *cachedStore, d Deps){
		"Name": func(cs *cachedStore, d Deps) {
			d.ProjectCache.Name(filepath.Join(cs.dir, "alpha"))
			d.ProjectCache.Name(filepath.Join(cs.dir, "beta"))
		},
		"RecentlyFinished": func(cs *cachedStore, d Deps) {
			loaded := map[string][]tickets.Epic{filepath.Join(cs.dir, "alpha"): nil, filepath.Join(cs.dir, "beta"): nil}
			RecentlyFinished(d.ProjectCache, loaded, 5)
		},
	}
	for name, read := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cs, d := newCachedStore(t)
			cs.writeProject(t, "beta", "beta")
			read(cs, d)
			read(cs, d)
			if cs.reads != 2 {
				t.Fatalf("project.json reads = %d with two projects and no Dirs call, want 2", cs.reads)
			}
		})
	}
}

func TestProjectCache_ABadProjectFileFailsOneScanPerGeneration(t *testing.T) {
	t.Parallel()
	cs, d := newCachedStore(t)
	cache := d.ProjectCache
	// The scan goes in name order, so it stops between the two good projects.
	cs.writeProject(t, "broken", `"`)
	cs.writeProject(t, "zeta", "last")
	zeta := filepath.Join(cs.dir, "zeta")
	step := func(what string, wantReads int) {
		t.Helper()
		before := cs.reads
		if got := cache.Name(zeta); got != "last" {
			t.Fatalf("%s: name = %q, want last", what, got)
		}
		if pf, err := cache.File(zeta); err != nil || pf.Name == nil || *pf.Name != "last" {
			t.Fatalf("%s: file = %+v, %v", what, pf, err)
		}
		if _, err := cache.Dirs(); err == nil {
			t.Fatalf("%s: Dirs gave no error for a bad project file", what)
		}
		if got := cs.reads - before; got != wantReads {
			t.Fatalf("%s: project.json reads = %d, want %d", what, got, wantReads)
		}
	}
	// A scan reads alpha and broken; Name and File then read zeta from disk.
	step("first read", 4)
	step("same generation", 2)
	cs.gen++
	step("next generation", 4)
	cache.Invalidate()
	step("after Invalidate", 4)

	cs.writeProject(t, "broken", "mended")
	cs.gen++
	if dirs, err := cache.Dirs(); err != nil || len(dirs) != 3 {
		t.Fatalf("dirs after the file is mended = %v, %v, want 3", dirs, err)
	}
}

func TestProjectCache_WithNoGenerationReadsTheDiskEachTime(t *testing.T) {
	t.Parallel()
	cs, _ := newCachedStore(t)
	cache := tickets.NewProjectCache(cs.dir, nil)
	dir := filepath.Join(cs.dir, "alpha")
	if got := cache.Name(dir); got != "alpha" {
		t.Fatalf("name = %q, want alpha", got)
	}
	cs.writeProject(t, "alpha", "renamed")
	cs.writeProject(t, "beta", "beta")
	if got := cache.Name(dir); got != "renamed" {
		t.Fatalf("name after an edit = %q, want renamed", got)
	}
	if dirs, err := cache.Dirs(); err != nil || len(dirs) != 2 {
		t.Fatalf("dirs = %v, %v, want 2", dirs, err)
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
		for _, r := range serve[wire.EpicList](t, s.EpicList).Epics {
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
