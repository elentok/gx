package webflows

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// A broken repo is how the fixture reaches the failed notice; no hook is needed.
func TestCleanupListScenario_BrokenRepoFailsItsScan(t *testing.T) {
	t.Parallel()
	r := start(t, "cleanup-list")
	config := filepath.Join(r.Root(), "second-repo", ".git", "config")
	if err := os.WriteFile(config, []byte("[broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var list ops.CleanupList
	var second ops.CleanupProject
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		list = ops.CleanupList{}
		r.Web(t).Get(t, "/v1/cleanup", &list)
		for _, p := range list.Projects {
			if p.Project == "second" {
				second = p
			}
		}
		return second.State != ops.CleanupStateScanning
	}) {
		t.Fatalf("second = %+v, want its scan ended", second)
	}
	if second.State != ops.CleanupStateFailed || !strings.Contains(second.Error, "config") {
		t.Errorf("second = %+v, want it failed with git's reason", second)
	}
	for _, row := range list.Rows {
		if row.Project == "second" {
			t.Errorf("failed project has row %q", row.ID)
		}
	}
}

func TestCleanupListScenario_HoldsFirstScans(t *testing.T) {
	t.Parallel()
	r := start(t, "cleanup-list")
	// standalone.CleanupScanHoldFile, spelled out as the knob docs give it.
	hold := filepath.Join(r.Root(), "cleanup-scan-hold")
	write := func(names string) {
		if err := os.WriteFile(hold, []byte(names), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var list ops.CleanupList
	states := func() map[string]string {
		list = ops.CleanupList{}
		r.Web(t).Get(t, "/v1/cleanup", &list)
		got := map[string]string{}
		for _, p := range list.Projects {
			got[p.Project] = p.State
		}
		return got
	}
	await := func(want map[string]string) {
		t.Helper()
		var got map[string]string
		if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
			got = states()
			return maps.Equal(got, want)
		}) {
			t.Fatalf("project states = %v, want %v", got, want)
		}
	}
	const scanning, done = ops.CleanupStateScanning, ops.CleanupStateDone

	// The mock check opens a state by the page address its mock stores.
	const onePage = "#/cleanup?variant=A&state=filtered"
	if got := r.Pages[onePage]; !strings.HasSuffix(got, "#/cleanup?project=demo") {
		t.Errorf("page %q = %q, want the demo filter", onePage, got)
	}

	write("")
	want := map[string]string{"demo": scanning, "second": scanning, "notes": scanning, "idle": scanning, "scratch": scanning, "kept": scanning, "retro": scanning}
	// notes has no repo to scan, so only the hold can make it wait.
	if got := states(); !maps.Equal(got, want) {
		t.Fatalf("held project states = %v, want %v", got, want)
	}
	write("second\n")
	await(map[string]string{"demo": done, "second": scanning, "notes": done, "idle": done, "scratch": done, "kept": done, "retro": done})
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	await(map[string]string{"demo": done, "second": done, "notes": done, "idle": done, "scratch": done, "kept": done, "retro": done})

	// A card shows 8 rows, so these have to be longer.
	cards := map[string]int{}
	for _, row := range list.Rows {
		cards[row.Verdict+" "+row.Kind]++
	}
	for _, card := range []string{"safe epic", "safe branch", "your-call branch"} {
		if cards[card] <= 8 {
			t.Errorf("%s card has %d rows, want more than 8", card, cards[card])
		}
	}

	// The seeded job hold names local-only, so the chat before it goes.
	var req ops.CleanupCleanRequest
	for _, name := range []string{"quiet-chat", "local-only", "merged-02"} {
		for _, row := range list.Rows {
			if row.Project != "demo" || row.Name != name {
				continue
			}
			clean := ops.CleanupCleanRow{ID: row.ID, Project: row.Project, Token: row.Token}
			for _, p := range row.Parts {
				clean.Parts = append(clean.Parts, ops.CleanupCleanPart{Kind: p.Kind, Name: p.Name, Token: p.Token})
			}
			req.Rows = append(req.Rows, clean)
		}
	}
	r.Web(t).Post(t, "/v1/cleanup/clean", req)
	var job ops.CleanupJob
	poll := func(limit time.Duration, ok func() bool) bool {
		return testutil.Poll(limit, 50*time.Millisecond, func() bool {
			states()
			if list.Job != nil {
				job = *list.Job
			}
			return ok()
		})
	}
	if !poll(10*time.Second, func() bool { return job.Running && job.Done == 1 }) {
		t.Fatalf("job = %+v, want it held after 1 row", job)
	}
	// Longer than an unheld job takes to move on: each git part scans the repo.
	if poll(3*time.Second, func() bool { return !job.Running || job.Done != 1 }) {
		t.Fatalf("held job moved on: %+v", job)
	}
	if err := os.Remove(filepath.Join(r.Root(), "cleanup-job-hold")); err != nil {
		t.Fatal(err)
	}
	// merged-02 has a seeded ref lock, so a clean always leaves one refusal.
	if !poll(30*time.Second, func() bool { return !job.Running }) ||
		job.Removed != 2 || len(job.Stayed) != 1 || job.Stayed[0].ID != "demo:branch:merged-02" {
		t.Errorf("job = %+v, want it done with 2 removed and merged-02 stayed", job)
	}
}
