package webflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// retroPair is the Retro of an epic and, on a Design, of its impl epic, each as
// "<state> <address>", empty for none.
type retroPair struct{ own, impl string }

func retroText(r *epicslice.Retro) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(string(r.State) + " " + r.Address)
}

func (r *running) retros(t *testing.T, verb, address string) retroPair {
	t.Helper()
	var d wire.EpicDetail
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", verb, address, "--json")), &d); err != nil {
		t.Fatal(err)
	}
	var first *epicslice.Retro
	if len(d.Slices) > 0 {
		first = d.Slices[0].Retro
	}
	return retroPair{retroText(d.Retro), retroText(first)}
}

func (r *running) epicFile(t *testing.T, epic string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.Root(), "data", "gx", "tickets", "demo", epic, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Large: the server could link an epic to the wrong Retro or keep a broken link; no flow reads these links.
func TestRetroLinksScenario(t *testing.T) {
	t.Parallel()
	r := start(t, "retro-links")

	const (
		needsYou = "needs-you demo:one-offs/01"
		cleanupQ = "demo:one-offs/05"
		cleanupD = "demo:one-offs/06"
	)
	live := map[string]retroPair{
		"demo:rl-queued":      {own: "queued demo:one-offs/03"},
		"demo:rl-running":     {own: "running demo:one-offs/02"},
		"demo:rl-needs-you":   {own: needsYou},
		"demo:rl-done":        {own: "done demo:one-offs/07", impl: "queued demo:one-offs/04"},
		"demo:rl-skipped":     {own: "skipped", impl: "done demo:one-offs/08"},
		"demo:rl-none":        {},
		"demo:rl-rerun":       {own: "queued demo:one-offs/10"},
		"demo:rl-dropped":     {own: "done demo:one-offs/11"},
		"quiet:rl-quiet":      {own: "done quiet:one-offs/01"},
		"demo:rl-reused":      {own: "done demo:one-offs/13"},
		"demo:rl-old-address": {own: "done demo:one-offs/81"},

		"demo:rl-cleanup-queued": {own: "queued " + cleanupQ},
		"demo:rl-cleanup-draft":  {own: "needs-you " + cleanupD},
	}
	archived := map[string]retroPair{
		"demo:rl-reused":   {own: "done demo:one-offs/14"},
		"demo:rl-archived": {own: "done demo:one-offs/15", impl: "done demo:one-offs/16"},
	}
	broken := []string{"rl-broken-key", "rl-broken-archive", "rl-broken-missing", "rl-broken-ambiguous"}
	check := func() {
		t.Helper()
		for address, want := range live {
			if got := r.retros(t, "detail", address); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: Retros = %+v, want %+v", address, got, want)
			}
		}
		for address, want := range archived {
			if got := r.retros(t, "archived-detail", address); got != want {
				t.Errorf("archived %s: Retros = %+v, want %+v", address, got, want)
			}
		}
	}

	testutil.WaitFor(t, 60*time.Second, "the running Retro", func() bool {
		return r.retros(t, "detail", "demo:rl-running") == live["demo:rl-running"]
	})
	testutil.WaitFor(t, 60*time.Second, "the broken links to be removed", func() bool {
		for _, epic := range broken {
			if strings.Contains(r.epicFile(t, epic), "evolve_ticket") {
				return false
			}
		}
		return true
	})
	check()
	for _, epic := range broken {
		if got := r.retros(t, "detail", "demo:"+epic); got != (retroPair{}) {
			t.Errorf("%s: Retros = %+v, want none", epic, got)
		}
		if !strings.Contains(r.epicFile(t, epic), "evolved_at") {
			t.Errorf("%s lost evolved_at", epic)
		}
	}
	if !strings.Contains(r.epicFile(t, "rl-old-address"), "evolve_ticket: demo:one-offs/81") {
		t.Error("rl-old-address lost its link")
	}

	var report ops.CleanupReport
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "cleanup", "--project", "demo", "--json")), &report); err != nil {
		t.Fatal(err)
	}
	blocked := map[string]string{}
	for _, row := range report.Epics {
		if row.ArchiveRefusal != "" && strings.HasPrefix(row.Name, "rl-cleanup-") {
			blocked[row.Name] = row.RetroAddress
		}
	}
	if want := map[string]string{"rl-cleanup-queued": cleanupQ, "rl-cleanup-draft": cleanupD}; !reflect.DeepEqual(blocked, want) {
		t.Errorf("blocked epics = %v, want %v", blocked, want)
	}

	archive := []string{"server", "epics", "archive", "demo:rl-cleanup-queued", "--yes"}
	if out, err := r.TryGx(t, archive...); err == nil || !strings.Contains(out, cleanupQ) {
		t.Errorf("archive with a queued Retro: err = %v, output:\n%s", err, out)
	}
	r.Gx(t, "server", "tickets", "cancel", cleanupQ)
	r.Gx(t, archive...)
}
