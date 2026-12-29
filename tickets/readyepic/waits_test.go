package readyepic_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func whereToLook(files ...string) string {
	body := "# t\n\n## Where to look\n\n"
	for _, f := range files {
		body += "- `" + f + "`\n"
	}
	return body
}

func TestOldersFollowsAChangedTicket(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "01.md")
	save := func(file string) {
		raw := "---\nid: \"01\"\ntype: implement\nstatus: open\nfiles:\n    - " + file + "\n---\n"
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tk := tickets.Ticket{
		Identifier: "01", Type: "implement", Status: "open", File: path,
		OriginalAddress: schema.OriginalAddresses{"proj:follow-ups/01"},
	}
	blocks := func(file string) bool {
		epic := tickets.Epic{Name: "ready-follow-ups", ReadyFollowUps: true, Tickets: []tickets.Ticket{tk}}
		n := readyepic.Newer{Epic: "ready-follow-ups-2", Created: time.Now(), Files: []string{file}}
		return len(readyepic.Olders("proj", []tickets.Epic{epic}, false, n)) == 1
	}

	save("pkg/a.go")
	for range 2 {
		if !blocks("pkg/a.go") {
			t.Fatal("a saved file does not block on every call")
		}
	}

	save("pkg/longer.go")
	if blocks("pkg/a.go") || !blocks("pkg/longer.go") {
		t.Error("Olders does not follow the rewritten ticket file")
	}

	// A caller may hold a body that is older or newer than the file.
	tk.Body = whereToLook("pkg/body.go")
	if !blocks("pkg/body.go") {
		t.Error("Olders does not follow the changed body")
	}
}

// publishRecording publishes one follow-up, one ticket per Ready epic, and
// returns the blocker calls it made. The calls change nothing on disk, so an
// epic never lists a blocker, as after the Person removed it.
func publishRecording(t *testing.T, dir string, n int, harness string, batch int, file string) []string {
	t.Helper()
	var calls []string
	_, _, err := readyepic.Publish(readyepic.Request{
		ConversationsDir: t.TempDir(), ProjectDir: dir, Project: "proj",
		From:    readyepic.FollowUp{Address: fmt.Sprintf("proj:follow-ups/%02d", n), Evidence: "e", Files: []string{file}},
		Harness: harness, Parts: []readyepic.Part{partOf("fix", 2000, file)}, EpicLimit: 1,
		Limits: readybatch.Limits{MaxFollowUps: batch, MaxWork: 100000},
		EpicBlocker: func(epic, blocker string, remove bool) error {
			calls = append(calls, fmt.Sprintf("%s waits for %s, remove=%v", epic, blocker, remove))
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return calls
}

func TestPublish_ARemovedBlockerStaysRemovedUntilANewReason(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishRecording(t, dir, 1, "claude", 1, "a/x.go")
	first := nextReadyEpic + " waits for " + readyEpic + ", remove=false"
	if got := publishRecording(t, dir, 2, "claude", 1, "a/x.go"); !slices.Equal(got, []string{first}) {
		t.Fatalf("blocker calls = %v, want %q", got, first)
	}

	if got := publishRecording(t, dir, 3, "claude", 1, "b/y.go"); len(got) != 0 {
		t.Errorf("blocker calls of an unrelated follow-up = %v, want none", got)
	}

	want := []string{
		readyEpic + "-4 waits for " + readyEpic + ", remove=false",
		readyEpic + "-4 waits for " + nextReadyEpic + ", remove=false",
	}
	if got := publishRecording(t, dir, 4, "claude", 1, "a/x.go"); !slices.Equal(got, want) {
		t.Errorf("blocker calls of a related follow-up = %v, want %v", got, want)
	}
}

func TestPublish_AJoinThatNamesNothingNewAddsNoBlocker(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Another harness, so the last follow-up joins the second ticket only.
	publishRecording(t, dir, 1, "codex", 1, "a/x.go")
	publishRecording(t, dir, 2, "claude", 1, "a/x.go")

	got := publishRecording(t, dir, 3, "claude", 2, "a/x.go")

	if counts := originCounts(dir, nextReadyEpic); !slices.Equal(counts, []int{2}) {
		t.Fatalf("%s follow-ups per ticket = %v, want [2]", nextReadyEpic, counts)
	}
	if len(got) != 0 {
		t.Errorf("blocker calls = %v, want none", got)
	}
}

func TestOlders(t *testing.T) {
	t.Parallel()
	day := func(n int) time.Time { return time.Date(2026, 3, n, 0, 0, 0, 0, time.UTC) }
	older := func(mutate func(*tickets.Ticket)) tickets.Ticket {
		tk := tickets.Ticket{
			Identifier: "01", Type: "implement", Status: "open", CreatedAt: day(1),
			OriginalAddress: schema.OriginalAddresses{"proj:follow-ups/01"},
			Body:            whereToLook("pkg/a.go"),
		}
		if mutate != nil {
			mutate(&tk)
		}
		return tk
	}
	newer := readyepic.Newer{
		Address: "proj:ready-follow-ups-2/01", Epic: "ready-follow-ups-2", ID: "01", Created: day(5),
		Origins: []string{"proj:follow-ups/02"}, Files: []string{"pkg/a.go"},
	}

	tests := []struct {
		name   string
		mutate func(*tickets.Ticket)
		epic   func(*tickets.Epic)
		newer  func(*readyepic.Newer)
		want   bool
	}{
		{name: "a shared file blocks", want: true},
		{name: "a shared cause blocks", mutate: func(tk *tickets.Ticket) { tk.Body = whereToLook("pkg/other.go") },
			newer: func(n *readyepic.Newer) { n.Files = nil; n.Named = []string{"proj:follow-ups/01"} }, want: true},
		{name: "a shared folder alone does not", mutate: func(tk *tickets.Ticket) { tk.Body = whereToLook("pkg/other.go") }},
		{name: "an older one is never waited for by a newer one", newer: func(n *readyepic.Newer) { n.Created = day(0) }},
		{name: "a cancelled older ticket does not block", mutate: func(tk *tickets.Ticket) { tk.Status = "cancelled" }},
		{name: "an older ticket of a merged epic does not block", epic: func(e *tickets.Epic) { e.MergedAt = day(3) }},
		{name: "a done ticket in an unmerged epic blocks", mutate: func(tk *tickets.Ticket) { tk.Status = "done" }, want: true},
		{name: "a ticket a person added is ignored", mutate: func(tk *tickets.Ticket) { tk.OriginalAddress = nil }},
		{name: "a code review ticket is ignored", mutate: func(tk *tickets.Ticket) { tk.Type = "code-review" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			epic := tickets.Epic{Name: "ready-follow-ups", ReadyFollowUps: true, Tickets: []tickets.Ticket{older(tt.mutate)}}
			if tt.epic != nil {
				tt.epic(&epic)
			}
			n := newer
			if tt.newer != nil {
				tt.newer(&n)
			}

			got := readyepic.Olders("proj", []tickets.Epic{epic}, false, n)

			if tt.want != (len(got) == 1) {
				t.Errorf("Olders = %d tickets, want one: %v", len(got), tt.want)
			}
			if tt.want && got[0].Address.String() != "proj:ready-follow-ups/01" {
				t.Errorf("older = %s, want proj:ready-follow-ups/01", got[0].Address)
			}
		})
	}
}
