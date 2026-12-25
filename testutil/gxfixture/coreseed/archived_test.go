package coreseed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

var archivedOpts = servertest.TicketOpts{
	Status:      "done",
	Type:        "grilling",
	Parent:      "proj:old/01",
	Category:    "bug",
	CreatedAt:   "2026-01-05T10:00:00Z",
	DoneAt:      "2026-01-06T10:00:00Z",
	TotalTokens: 1200,
	ActualCost:  1.5,
}

func seedOneArchived(t *testing.T, full bool) (store, ticket string) {
	t.Helper()
	store = t.TempDir()
	a := spec.ArchivedEpic{Project: "proj", Name: "old", Full: full, Tickets: []spec.Ticket{{ID: "02", Slug: "thing", Opts: archivedOpts}}}
	if err := Archived(store, "/root", []spec.ArchivedEpic{a}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store, "proj", ".archive", "old", "issues", "02-thing.md"))
	if err != nil {
		t.Fatal(err)
	}
	return store, string(data)
}

func TestArchived_FullWritesEveryOptionAndNoProjectConfig(t *testing.T) {
	store, got := seedOneArchived(t, true)
	want := servertest.TicketFrontMatter("02", archivedOpts) + "# thing\n"
	if got != want {
		t.Fatalf("ticket file:\n%s\nwant:\n%s", got, want)
	}
	for _, field := range []string{"done_at: 2026-01-06", "type: grilling", "parent: \"proj:old/01\"", "category: bug", "created_at: 2026-01-05", "total_tokens: 1200", "actual_cost: 1.5"} {
		if !strings.Contains(got, field) {
			t.Errorf("missing %q in\n%s", field, got)
		}
	}
	if _, err := os.Stat(filepath.Join(store, "proj", ".archive", "project.json")); err == nil {
		t.Error("project config written into the archive")
	}
}

func TestArchived_DefaultStaysThin(t *testing.T) {
	_, got := seedOneArchived(t, false)
	want := "---\nid: \"02\"\nstatus: done\ntype: implement\n---\n# thing\n"
	if got != want {
		t.Fatalf("ticket file:\n%s\nwant:\n%s", got, want)
	}
}
