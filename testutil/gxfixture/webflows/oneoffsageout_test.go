package webflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// oneOffsAgedOut are demo's one-offs the first sweep takes, by source epic.
var oneOffsAgedOut = map[string][]string{
	tickets.OneOffsEpic: {
		"audit-the-old-hooks", "drop-the-old-spike", "evolve-the-greeting-cache", "export-the-old-data",
		"finish-the-two-month-job", "start-the-two-month-job", "weather-check", "weather-check",
	},
	tickets.ArchivedOneOffsEpic: {"close-the-old-sprint"},
}

// oneOffsKept is every seeded demo one-off the sweep leaves, by source epic.
func oneOffsKept(t *testing.T) map[string][]string {
	t.Helper()
	sc, ok := spec.OneOffsPageScenario("full")
	if !ok {
		t.Fatal("no full shape")
	}
	kept := map[string][]string{}
	for _, epic := range sc.Epics {
		if epic.Project != "demo" || oneOffsAgedOut[epic.Name] == nil {
			continue
		}
		for _, tk := range epic.Tickets {
			if !slices.Contains(oneOffsAgedOut[epic.Name], tk.Slug) {
				kept[epic.Name] = append(kept[epic.Name], tk.Slug)
			}
		}
		slices.Sort(kept[epic.Name])
	}
	return kept
}

// snapshotOneOffs is the sorted titles of demo's one-offs in the snapshot, by epic.
func (r *running) snapshotOneOffs(t *testing.T) map[string][]string {
	t.Helper()
	var snap wire.Snapshot
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "snapshot", "--json")), &snap); err != nil {
		t.Fatal(err)
	}
	titles := map[string][]string{}
	for _, tk := range snap.Tickets {
		for epic := range oneOffsAgedOut {
			if strings.HasPrefix(tk.Address, "demo:"+epic+"/") {
				titles[epic] = append(titles[epic], tk.Title)
			}
		}
	}
	for _, got := range titles {
		slices.Sort(got)
	}
	return titles
}

func TestOneOffsPageScenario_FirstSweepAgesOutTheOldOneOffs(t *testing.T) {
	t.Parallel()
	r := startWith(t, "one-offs-page", nil)
	want := oneOffsKept(t)
	var got map[string][]string
	testutil.WaitFor(t, 30*time.Second, "the snapshot to hold only the kept one-offs", func() bool {
		got = r.snapshotOneOffs(t)
		return slices.Equal(got[tickets.OneOffsEpic], want[tickets.OneOffsEpic]) &&
			slices.Equal(got[tickets.ArchivedOneOffsEpic], want[tickets.ArchivedOneOffsEpic])
	})
	project := filepath.Join(r.Root(), "data", "gx", "tickets", "demo")

	// addresses maps each aged-out slug to its address; the Schedule's two runs
	// share a slug.
	addresses := map[string][]string{}
	months := map[string]string{}
	paths, err := filepath.Glob(filepath.Join(project, ".aged-out", "*", "*", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	aged := map[string][]string{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tk, err := schema.ParseTicketFromRaw(string(raw), path)
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Base(filepath.Dir(filepath.Dir(path)))
		month := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path))))
		if created := tk.CreatedAt.UTC().Format("2006-01"); month != created {
			t.Errorf("%s: month folder %s, created %s", path, month, created)
		}
		id, slug, _ := strings.Cut(strings.TrimSuffix(filepath.Base(path), ".md"), "-")
		aged[source] = append(aged[source], slug)
		addresses[slug] = append(addresses[slug], "demo:"+source+"/"+id)
		months[slug] = month
		if slug == "audit-the-old-hooks" {
			log, err := os.ReadFile(ticketlog.LogPath(path))
			if err != nil || !strings.Contains(string(log), "Include the global hooks?") {
				t.Errorf("moved log = %q, %v", log, err)
			}
		}
	}
	for source, wantSlugs := range oneOffsAgedOut {
		slices.Sort(aged[source])
		if !slices.Equal(aged[source], wantSlugs) {
			t.Errorf("aged out of %s = %v, want %v", source, aged[source], wantSlugs)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	if parent, child := months["start-the-two-month-job"], months["finish-the-two-month-job"]; parent == child {
		t.Errorf("parent and child share the month folder %s", parent)
	}

	var runs []string
	for _, run := range r.scheduleRuns(t, "demo:weather-check") {
		runs = append(runs, run.Address)
	}
	slices.Sort(runs)
	wantRuns := slices.Sorted(slices.Values(addresses["weather-check"]))
	if !slices.Equal(runs, wantRuns) {
		t.Errorf("Schedule runs = %v, want %v", runs, wantRuns)
	}

	left, err := filepath.Glob(filepath.Join(project, tickets.ArchivedOneOffsEpic, "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || !strings.HasSuffix(left[0], "-close-the-last-sprint.md") {
		t.Errorf("%s holds %v, want only close-the-last-sprint", tickets.ArchivedOneOffsEpic, left)
	}
	for slug, result := range map[string]string{
		"audit-the-old-hooks":  "The marmalade hook is the slow one.",
		"close-the-old-sprint": "Closed.",
	} {
		addr := addresses[slug][0]
		if out := r.Gx(t, "tickets", "show", addr); !strings.HasPrefix(out, addr+" ") || !strings.Contains(out, result) {
			t.Errorf("tickets show %s = %q, want its address and %q", addr, out, result)
		}
	}
}
