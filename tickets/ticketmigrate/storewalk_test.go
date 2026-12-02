package ticketmigrate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
)

// ageStore sets every file and folder under root to an hour ago, so the cache
// trusts what it loads.
func ageStore(t *testing.T, root string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// storeSummary lists project/epic with the ticket count, for comparing two loads.
func storeSummary(all []StoreEpic) []string {
	var out []string
	for _, e := range all {
		out = append(out, fmt.Sprintf("%s/%s %d archived=%v", e.Project, e.Epic.Name, len(e.Epic.Tickets), e.Archived))
	}
	return out
}

func countingStoreCache() (*StoreCache, *atomic.Int64) {
	c := NewStoreCache()
	var loads atomic.Int64
	inner := c.load
	c.load = func(dir, name string) tickets.Epic {
		loads.Add(1)
		return inner(dir, name)
	}
	return c, &loads
}

func TestStoreCache_LoadsEachUnchangedEpicOnceAndSeesEveryChange(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	alpha := filepath.Join(store, "alpha")
	if err := os.MkdirAll(alpha, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alpha, "project.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	writeWalkEpic(t, alpha, "live")
	writeWalkEpic(t, alpha, "gone")
	writeWalkEpic(t, filepath.Join(alpha, ".archive"), "old")
	writeWalkEpic(t, filepath.Join(alpha, ".aged-out", "2026-01"), "one-offs")
	ageStore(t, store)

	c, loads := countingStoreCache()
	load := func() []string {
		t.Helper()
		got, err := c.Load(store)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		return storeSummary(got)
	}
	want, err := LoadStoreEpics(store)
	if err != nil {
		t.Fatal(err)
	}
	if first := load(); !slices.Equal(first, storeSummary(want)) {
		t.Fatalf("first Load = %q, want %q", first, storeSummary(want))
	}
	if n := loads.Load(); n != 3 {
		t.Fatalf("first Load loaded %d epics, want 3", n)
	}
	load()
	if n := loads.Load(); n != 3 {
		t.Errorf("a second Load of an unchanged store loaded %d epics, want 3 in all", n)
	}

	step := func(name string, change func(), wantEpics ...string) {
		t.Helper()
		before := loads.Load()
		change()
		if got := load(); !slices.Equal(got, wantEpics) {
			t.Errorf("after %s: %q, want %q", name, got, wantEpics)
		}
		if loads.Load() == before {
			t.Errorf("after %s: no epic was loaded again", name)
		}
	}
	atomicWrite := func(path, body string) func() {
		return func() {
			if err := fsutil.WriteFileAtomic(path, []byte(body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	ticket := "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n"
	live := filepath.Join(alpha, "live")
	step("an atomic write of a ticket", atomicWrite(filepath.Join(live, "issues", "01-a.md"), ticket+"More.\n"),
		"alpha/gone 1 archived=false", "alpha/live 1 archived=false", "alpha/old 1 archived=true", "alpha/one-offs 1 archived=false")
	step("a new ticket", atomicWrite(filepath.Join(live, "issues", "02-b.md"), ticket),
		"alpha/gone 1 archived=false", "alpha/live 2 archived=false", "alpha/old 1 archived=true", "alpha/one-offs 1 archived=false")
	step("a new archived ticket", atomicWrite(filepath.Join(alpha, ".archive", "old", "issues", "02-b.md"), ticket),
		"alpha/gone 1 archived=false", "alpha/live 2 archived=false", "alpha/old 2 archived=true", "alpha/one-offs 1 archived=false")
	step("a removed epic", func() {
		if err := os.RemoveAll(filepath.Join(alpha, "gone")); err != nil {
			t.Fatal(err)
		}
	}, "alpha/live 2 archived=false", "alpha/old 2 archived=true", "alpha/one-offs 1 archived=false")
	step("a new epic", func() { writeWalkEpic(t, alpha, "fresh") },
		"alpha/fresh 1 archived=false", "alpha/live 2 archived=false", "alpha/old 2 archived=true", "alpha/one-offs 1 archived=false")

	// A changed entry file shows, whatever the folders did.
	ageStore(t, store)
	load()
	before := loads.Load()
	entry := filepath.Join(live, "ticket.md")
	if err := os.WriteFile(entry, []byte("---\nkind: map\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	load()
	if got := loads.Load() - before; got != 1 {
		t.Errorf("a changed entry file loaded %d epics, want 1", got)
	}
}

func TestStoreCache_ReloadsAnEpicChangedJustBeforeItsLoad(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	alpha := filepath.Join(store, "alpha")
	if err := os.MkdirAll(alpha, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alpha, "project.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	writeWalkEpic(t, alpha, "live") // its folders were just written
	c, loads := countingStoreCache()
	for range 3 {
		if _, err := c.Load(store); err != nil {
			t.Fatal(err)
		}
	}
	if n := loads.Load(); n != 3 {
		t.Errorf("an epic changed under 2 seconds before its load loaded %d times in 3 calls, want 3", n)
	}
}

func writeWalkEpic(t *testing.T, parent, name string) {
	t.Helper()
	dir := filepath.Join(parent, name, "issues")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, "01-a.md"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBackfillEpicsAndLoadStoreEpics_IncludeAgedOutOneOffsWithoutEpicFiles(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	alpha := filepath.Join(store, "alpha")
	if err := os.MkdirAll(alpha, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alpha, "project.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	// Two months of one source are one epic.
	aged := filepath.Join(alpha, ".aged-out")
	writeWalkEpic(t, filepath.Join(aged, "2026-01"), "one-offs")
	writeWalkEpic(t, filepath.Join(aged, "2026-02"), "one-offs")
	writeWalkEpic(t, filepath.Join(aged, "2026-01"), "one-offs-archived")

	got, err := LoadStoreEpics(store)
	if err != nil {
		t.Fatalf("LoadStoreEpics: %v", err)
	}
	var loaded []string
	for _, e := range got {
		loaded = append(loaded, fmt.Sprintf("%s/%s %d file=%v map=%v archived=%v",
			e.Project, e.Epic.Name, len(e.Epic.Tickets), e.Epic.HasTicketMD, e.Epic.IsMap, e.Archived))
	}
	want := []string{
		"alpha/one-offs 2 file=false map=false archived=false",
		"alpha/one-offs-archived 1 file=false map=false archived=false",
	}
	if !slices.Equal(loaded, want) {
		t.Errorf("LoadStoreEpics = %q, want %q", loaded, want)
	}

	var visited []string
	_, err = backfillEpics(alpha, func(e *tickets.Epic) ([]tickets.MigrationChange, error) {
		visited = append(visited, fmt.Sprintf("%s %d file=%v", e.Name, len(e.Tickets), e.HasTicketMD))
		return nil, nil
	})
	if err != nil {
		t.Fatalf("backfillEpics: %v", err)
	}
	wantVisited := []string{"one-offs 2 file=false", "one-offs-archived 1 file=false"}
	if !slices.Equal(visited, wantVisited) {
		t.Errorf("backfillEpics visited %q, want %q", visited, wantVisited)
	}
}

func TestLoadStoreEpics_ReturnsLiveAndArchivedEpicsPerProject(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	alpha := filepath.Join(store, "alpha")
	beta := filepath.Join(store, "beta")
	for _, dir := range []string{alpha, beta} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeWalkEpic(t, alpha, "live")
	writeWalkEpic(t, alpha, "follow-ups-archived")
	writeWalkEpic(t, alpha, "one-offs-archived")
	writeWalkEpic(t, filepath.Join(alpha, ".archive"), "old")
	writeWalkEpic(t, beta, "other")
	// No project.json: skipped.
	writeWalkEpic(t, filepath.Join(store, "stray"), "ignored")

	got, err := LoadStoreEpics(store)
	if err != nil {
		t.Fatalf("LoadStoreEpics: %v", err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Project+"/"+e.Epic.Name)
	}
	sort.Strings(names)
	want := []string{
		"alpha/follow-ups-archived",
		"alpha/live",
		"alpha/old",
		"alpha/one-offs-archived",
		"beta/other",
	}
	if len(names) != len(want) {
		t.Fatalf("got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("got %v, want %v", names, want)
		}
	}
	for _, e := range got {
		if e.Archived != (e.Epic.Name == "old") {
			t.Errorf("%s/%s: Archived = %v", e.Project, e.Epic.Name, e.Archived)
		}
	}
}
