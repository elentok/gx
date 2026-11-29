package ticketmigrate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/elentok/gx/tickets"
)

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
