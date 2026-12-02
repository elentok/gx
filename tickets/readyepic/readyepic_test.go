package readyepic_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/readyepic"
)

func writeEpic(t *testing.T, projectDir, rel, ticketMD string) string {
	t.Helper()
	dir := filepath.Join(projectDir, rel)
	if err := os.MkdirAll(filepath.Join(dir, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte(ticketMD), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func open(t *testing.T, projectDir string) string {
	t.Helper()
	path, unlock, err := readyepic.OpenEpic(t.TempDir(), projectDir, "proj")
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	return path
}

func ticketMD(t *testing.T, epicPath string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(epicPath, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The server reads an unset auto_merge and base from the project (see
// merge.Merger.AutoFFMerge), so following its merge settings means setting
// neither.
func TestPublish_ReadyEpicFollowsTheProjectsMergeSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", []string{"a.go"}, partOf("First one", 3000, "a.go"))

	epic := tickets.LoadEpic(dir, readyEpic)
	if epic.AutoMerge != nil {
		t.Errorf("auto_merge = %v, want unset", *epic.AutoMerge)
	}
	if epic.Base != "" {
		t.Errorf("base = %q, want unset", epic.Base)
	}
}

func TestOpenEpic_CreatesThenReturnsTheSameEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()

	path := open(t, projectDir)
	if want := filepath.Join(projectDir, "ready-follow-ups"); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	if got := open(t, projectDir); got != path {
		t.Errorf("second call = %s, want %s", got, path)
	}

	md := ticketMD(t, path)
	for _, want := range []string{"ready_follow_ups: true", "kind: loop", "status: open", readyepic.OpenSummary} {
		if !strings.Contains(md, want) {
			t.Errorf("ticket.md lacks %q:\n%s", want, md)
		}
	}
	epic := tickets.LoadEpicTicketMD(path)
	if !epic.ReadyFollowUps {
		t.Error("epic is not marked ready_follow_ups")
	}
	epics, err := tickets.Load(projectDir)
	if err != nil || len(epics) != 1 {
		t.Fatalf("epics = %d, %v", len(epics), err)
	}
	if got := epics[0].Tickets; len(got) != 1 || got[0].Type != "code-review" {
		t.Errorf("tickets = %+v, want one code-review", got)
	}
}

func TestOpenEpic_QueuedEpicGivesTheNextName(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	first := open(t, projectDir)
	if err := epicstamp.StampEpicFields(first, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := readyepic.MarkQueued(first); err != nil {
		t.Fatal(err)
	}

	if got, want := open(t, projectDir), filepath.Join(projectDir, "ready-follow-ups-2"); got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
	if md := ticketMD(t, first); !strings.Contains(md, readyepic.QueuedSummary) || strings.Contains(md, readyepic.OpenSummary) {
		t.Errorf("queued epic's Summary not replaced:\n%s", md)
	}
}

func TestOpenEpic_SkipsArchivedNameAndUnmarkedLoopEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	writeEpic(t, projectDir, ".archive/ready-follow-ups", "---\nkind: loop\nstatus: open\n---\n\n# old\n")
	writeEpic(t, projectDir, "ready-follow-ups-2", "---\nkind: loop\nstatus: open\n---\n\n# not ready\n")

	if got, want := open(t, projectDir), filepath.Join(projectDir, "ready-follow-ups-3"); got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
}

func TestMarkQueued_LeavesUnmarkedEpicAlone(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	const md = "---\nkind: loop\nstatus: open\n---\n\n# e\n\n## Summary\n\nmine\n"
	dir := writeEpic(t, projectDir, "e", md)
	if err := readyepic.MarkQueued(dir); err != nil {
		t.Fatal(err)
	}
	if got := ticketMD(t, dir); got != md {
		t.Errorf("ticket.md changed:\n%s", got)
	}
}

func TestOpenEpic_ParallelCallsGiveOneEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	const n = 8
	paths := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, unlock, err := readyepic.OpenEpic(t.TempDir(), projectDir, "proj")
			if err != nil {
				t.Error(err)
				return
			}
			unlock()
			paths[i] = p
		}()
	}
	wg.Wait()
	for _, p := range paths {
		if p != paths[0] {
			t.Fatalf("paths differ: %v", paths)
		}
	}
	entries, _ := os.ReadDir(projectDir)
	if len(entries) != 1 {
		t.Errorf("project has %d entries, want 1", len(entries))
	}
}
