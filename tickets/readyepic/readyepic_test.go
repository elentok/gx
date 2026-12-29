package readyepic_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/readybatch"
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

func TestPublish_CreatesTheReadyEpicAndReusesIt(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	path := filepath.Join(projectDir, readyEpic)

	publishLimited(t, projectDir, 0, "proj:follow-ups/01", "a1/x.go")
	publishLimited(t, projectDir, 0, "proj:follow-ups/02", "b1/x.go")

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
	var types []string
	for _, tk := range epics[0].Tickets {
		types = append(types, tk.Type)
	}
	if want := []string{"code-review", "implement", "implement"}; !slices.Equal(types, want) {
		t.Errorf("ticket types = %q, want %q", types, want)
	}
}

func TestPublish_AQueuedEpicGivesTheNextName(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	publishLimited(t, projectDir, 0, "proj:follow-ups/01", "a1/x.go")
	first := filepath.Join(projectDir, readyEpic)
	if err := epicstamp.StampEpicFields(first, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := readyepic.MarkQueued(first); err != nil {
		t.Fatal(err)
	}

	publishLimited(t, projectDir, 0, "proj:follow-ups/02", "b1/x.go")

	wantCounts(t, projectDir, map[string]int{readyEpic: 1, nextReadyEpic: 1})
	if md := ticketMD(t, first); !strings.Contains(md, readyepic.QueuedSummary) || strings.Contains(md, readyepic.OpenSummary) {
		t.Errorf("queued epic's Summary not replaced:\n%s", md)
	}
}

func TestPublish_SkipsArchivedNameAndUnmarkedLoopEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	writeEpic(t, projectDir, ".archive/ready-follow-ups", "---\nkind: loop\nstatus: open\n---\n\n# old\n")
	writeEpic(t, projectDir, "ready-follow-ups-2", "---\nkind: loop\nstatus: open\n---\n\n# not ready\n")

	publishLimited(t, projectDir, 0, "proj:follow-ups/01", "a1/x.go")

	wantCounts(t, projectDir, map[string]int{"ready-follow-ups-2": 0, readyEpic + "-3": 1})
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

func TestPublish_ParallelUnrelatedFollowUpsGiveOneEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	const n = 8
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			file := fmt.Sprintf("a%d/x.go", i)
			_, _, err := readyepic.Publish(readyepic.Request{
				ConversationsDir: t.TempDir(), ProjectDir: projectDir, Project: "proj",
				From:    readyepic.FollowUp{Address: fmt.Sprintf("proj:follow-ups/%02d", i+1), Evidence: "e", Files: []string{file}},
				Harness: "claude", Parts: []readyepic.Part{partOf("fix", 2000, file)},
				Limits: readybatch.Limits{MaxFollowUps: 5, MaxWork: 100000},
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	wantCounts(t, projectDir, map[string]int{readyEpic: n})
	ids := map[string]bool{}
	for _, tk := range followUpTickets(projectDir, readyEpic) {
		ids[tk.Identifier] = true
	}
	if len(ids) != n {
		t.Errorf("ids = %v, want %d distinct", ids, n)
	}
}

// originCounts are the follow-ups behind each follow-up ticket of epic.
func originCounts(dir, epic string) []int {
	var out []int
	for _, tk := range followUpTickets(dir, epic) {
		out = append(out, len(tk.OriginalAddress))
	}
	return out
}

func TestPublish_AFollowUpJoinsATicketOfAFullOlderEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	publishLimited(t, dir, 1, "proj:follow-ups/01", "a1/one.go")
	publishLimited(t, dir, 1, "proj:follow-ups/02", "b1/two.go")
	publishLimited(t, dir, 1, "proj:follow-ups/03", "a1/one.go")

	wantCounts(t, dir, map[string]int{readyEpic: 1, nextReadyEpic: 1})
	if got := originCounts(dir, readyEpic); !slices.Equal(got, []int{2}) {
		t.Errorf("%s follow-ups per ticket = %v, want [2]", readyEpic, got)
	}
}

func TestPublish_AJoinThatNowRelatesToAnOlderTicketMakesItsEpicWait(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var blockers []string
	for i, file := range []string{"d/x.go", "d/x.go", "d/y.go", "e/z.go", "d/x.go"} {
		_, _, err := readyepic.Publish(readyepic.Request{
			ConversationsDir: t.TempDir(), ProjectDir: dir, Project: "proj",
			From:    readyepic.FollowUp{Address: fmt.Sprintf("proj:follow-ups/%02d", i+1), Evidence: "e", Files: []string{file}},
			Harness: "claude", Parts: []readyepic.Part{partOf("fix", 2000, file)}, EpicLimit: 1,
			Limits: readybatch.Limits{MaxFollowUps: 2, MaxWork: 100000},
			EpicBlocker: func(epic, blocker string, remove bool) error {
				blockers = append(blockers, fmt.Sprintf("%s waits for %s, remove=%v", epic, blocker, remove))
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 && len(blockers) != 0 {
			t.Errorf("blockers after a shared folder only = %v, want none", blockers)
		}
	}

	wantCounts(t, dir, map[string]int{readyEpic: 1, nextReadyEpic: 1, readyEpic + "-3": 1})
	joined := followUpTickets(dir, nextReadyEpic)[0]
	if len(joined.OriginalAddress) != 2 || !strings.Contains(joined.Body, "## Older fix") {
		t.Errorf("joined ticket has origins %v and body:\n%s", joined.OriginalAddress, joined.Body)
	}
	if want := nextReadyEpic + " waits for " + readyEpic + ", remove=false"; !slices.Contains(blockers, want) {
		t.Errorf("blockers = %v, want %q", blockers, want)
	}
}

func TestPublish_JoinsThatAreNotAllowed(t *testing.T) {
	t.Parallel()
	const queuedAt = "queued_at: 2026-01-02T00:00:00Z\n"
	for _, tc := range []struct {
		name string
		// arrange edits the epics after the first two follow-ups, which leave one
		// ticket on a1/x.go in the first epic.
		second, harness string
		arrange         func(dir string)
		parts           int
	}{
		{
			// The queued epic holds the newer ticket, and is not the newest.
			name: "a newer ticket of a queued epic shares the file", second: "a1/x.go", harness: "codex", parts: 1,
			arrange: func(dir string) {
				writeEpic(t, dir, nextReadyEpic, readyMD("2000-01-01", queuedAt))
			},
		},
		{
			name: "the ticket's epic is queued", second: "b1/x.go", harness: "claude", parts: 1,
			arrange: func(dir string) {
				writeEpic(t, dir, readyEpic, readyMD("2000-01-01", queuedAt))
			},
		},
		{name: "a split part", second: "b1/x.go", harness: "claude", parts: 2, arrange: func(string) {}},
	} {
		dir := t.TempDir()
		publishLimited(t, dir, 1, "proj:follow-ups/01", "a1/x.go")
		_, _, err := readyepic.Publish(readyepic.Request{
			ConversationsDir: t.TempDir(), ProjectDir: dir, Project: "proj",
			From:    readyepic.FollowUp{Address: "proj:follow-ups/02", Evidence: "e", Files: []string{tc.second}},
			Harness: tc.harness, Parts: []readyepic.Part{partOf("second", 2000, tc.second)}, EpicLimit: 1,
			Limits: readybatch.Limits{MaxFollowUps: 5, MaxWork: 100000},
		})
		if err != nil {
			t.Fatal(err)
		}
		tc.arrange(dir)

		var parts []readyepic.Part
		for range tc.parts {
			parts = append(parts, partOf("third", 2000, "a1/x.go"))
		}
		publishLimited(t, dir, 5, "proj:follow-ups/03", "a1/x.go", parts...)

		if got := originCounts(dir, readyEpic); slices.Max(got) != 1 {
			t.Errorf("%s: %s follow-ups per ticket = %v, want no join", tc.name, readyEpic, got)
		}
	}
}
