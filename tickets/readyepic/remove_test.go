package readyepic_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

const readyEpic = "ready-follow-ups"

func partOf(title string, estimate int, files ...string) readyepic.Part {
	return readyepic.Part{Title: title, Body: partBody, Estimate: estimate, Files: files}
}

// publishAs publishes one follow-up that may join an unbuilt ticket of the same
// harness that shares a file with it.
func publishAs(t *testing.T, dir, address, harness string, files []string, parts ...readyepic.Part) []string {
	t.Helper()
	return publishCapped(t, dir, address, harness, 0, files, parts...)
}

// publishCapped is publishAs with a limit on the tickets of one Ready epic.
func publishCapped(t *testing.T, dir, address, harness string, limit int, files []string, parts ...readyepic.Part) []string {
	t.Helper()
	got, _, err := readyepic.Publish(readyepic.Request{
		ConversationsDir: t.TempDir(), ProjectDir: dir, Project: "proj",
		From:    readyepic.FollowUp{Address: address, Evidence: "e", Files: files},
		Harness: harness, Parts: parts, EpicLimit: limit,
		Limits: readybatch.Limits{MaxFollowUps: 5, MaxWork: 100000},
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func remove(dir string, edit func(*readyepic.RemoveRequest), origins ...string) error {
	req := readyepic.RemoveRequest{Project: "proj", ProjectDir: dir, Origins: origins}
	if edit != nil {
		edit(&req)
	}
	return readyepic.Remove(req)
}

func ticketOf(t *testing.T, dir, id string) (schema.Ticket, string) {
	t.Helper()
	for _, tk := range tickets.LoadEpic(dir, readyEpic).Tickets {
		if tk.Identifier == id {
			st, err := schema.ParseTicket(tk.FilePath())
			if err != nil {
				t.Fatal(err)
			}
			return st, tk.Body
		}
	}
	t.Fatalf("no ticket %s in %s", id, readyEpic)
	return schema.Ticket{}, ""
}

func TestRemove_AJoinedMemberLeavesTheTicketAsIfItNeverJoined(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", []string{"a.go"}, partOf("First one", 3000, "a.go"))
	publishAs(t, dir, "proj:follow-ups/06", "claude", []string{"a.go", "c.go"}, partOf("Second one", 4000, "a.go", "c.go"))
	if st, body := ticketOf(t, dir, "02"); len(st.OriginalAddress) != 2 || !strings.HasPrefix(strings.TrimSpace(body), "# First one and 1 more") {
		t.Fatalf("setup: ticket = %v, body %q; want both follow-ups joined", st.OriginalAddress, body)
	}

	if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
		t.Fatal(err)
	}

	st, body := ticketOf(t, dir, "02")
	if !reflect.DeepEqual([]string(st.OriginalAddress), []string{"proj:follow-ups/06"}) ||
		st.PlainEstimate != 4000 || st.ExpectedContextWindow != 4000 || !reflect.DeepEqual(st.Files, []string{"a.go", "c.go"}) {
		t.Errorf("ticket = %+v", st)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "# Second one\n") {
		t.Errorf("title = %q, want the remaining follow-up's own", strings.SplitN(strings.TrimSpace(body), "\n", 2)[0])
	}
	if strings.Contains(body, "proj:follow-ups/05") {
		t.Errorf("body still names the removed follow-up:\n%s", body)
	}
	for _, name := range append(slices.Clone(readyepic.PartSections), "Follow-ups") {
		if !strings.HasPrefix(schema.Section(body, name), "### From proj:follow-ups/06") {
			t.Errorf("%s = %q, want only follow-up 06", name, schema.Section(body, name))
		}
	}
	if err := tickets.ValidateTickets(dir, []string{tickets.LoadEpic(dir, readyEpic).Tickets[1].FilePath()}); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestRemove_ASplitFollowUpLosesEveryTicketAndTheWaitersLetGo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Part one", 3000, "a.go"),
		readyepic.Part{Title: "Part two", Body: partBody, Estimate: 2000, Files: []string{"b.go"}, BlockedBy: []int{1}})
	// Another harness, so it cannot join; it shares a.go, so it waits for part one.
	publishAs(t, dir, "proj:follow-ups/06", "codex", nil, partOf("Waiter", 1000, "a.go"))
	if st, body := ticketOf(t, dir, "04"); !slices.Equal(st.BlockedBy, []schema.TicketID{"02"}) || !strings.Contains(body, "## Older fix") {
		t.Fatalf("setup: waiter blocked_by = %v, body:\n%s", st.BlockedBy, body)
	}

	if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
		t.Fatal(err)
	}

	epic := tickets.LoadEpic(dir, readyEpic)
	var ids []string
	for _, tk := range epic.Tickets {
		ids = append(ids, tk.Identifier)
	}
	if !slices.Equal(ids, []string{"01", "04"}) {
		t.Errorf("tickets = %q, want the code review and the waiter", ids)
	}
	st, body := ticketOf(t, dir, "04")
	if len(st.BlockedBy) != 0 || strings.Contains(body, "Older fix") {
		t.Errorf("waiter blocked_by = %v, body:\n%s; want it released", st.BlockedBy, body)
	}
}

func TestRemove_TheLastFollowUpTakesTheEpicAndItsReviewTicket(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Only one", 3000, "a.go"))

	if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
		t.Fatal(err)
	}

	if epics, err := tickets.Load(dir); err != nil || len(epics) != 0 {
		t.Errorf("epics = %d (err %v), want none", len(epics), err)
	}
}

func TestRemove_ATicketAPersonAddedKeepsTheEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Only one", 3000, "a.go"))
	mine := schema.Ticket{ID: "09", Status: schema.StatusOpen, Type: schema.TypeImplement, PlainEstimate: 1000, ExpectedContextWindow: 1000}
	mine.StampCreated(time.Now().UTC())
	data, err := schema.MarshalTicket(mine, "\n# Mine\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, readyEpic, "issues", "09-mine.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, tk := range tickets.LoadEpic(dir, readyEpic).Tickets {
		ids = append(ids, tk.Identifier)
	}
	if !slices.Equal(ids, []string{"01", "09"}) {
		t.Errorf("tickets = %q, want the code review and the person's", ids)
	}
}

func TestRemove_AnEpicBlockerNothingNeedsGoes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("First", 3000, "a.go"))
	publishAs(t, dir, "proj:follow-ups/06", "codex", nil, partOf("Second", 3000, "b.go"))
	blockers := []string{"other"}
	if err := epicwrite.UpdateEpicFields(filepath.Join(dir, readyEpic, "ticket.md"), epicwrite.EpicUpdate{BlockedBy: &blockers, RemovableBlockers: &blockers}); err != nil {
		t.Fatal(err)
	}
	var calls []string
	apply := func(epic, blocker string, remove bool) error {
		calls = append(calls, epic+" "+blocker+" "+map[bool]string{true: "remove", false: "add"}[remove])
		return nil
	}

	err := remove(dir, func(r *readyepic.RemoveRequest) { r.EpicBlocker = apply }, "proj:follow-ups/05")

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{readyEpic + " other remove"}; !slices.Equal(calls, want) {
		t.Errorf("blocker calls = %q, want %q", calls, want)
	}
}

func TestRemove_ARefusalChangesNothing(t *testing.T) {
	t.Parallel()
	t.Run("a queued epic", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Only one", 3000, "a.go"))
		epic := filepath.Join(dir, readyEpic)
		if err := epicstamp.StampEpicFields(epic, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		if err := readyepic.MarkQueued(epic); err != nil {
			t.Fatal(err)
		}
		before := snapshotDir(t, epic)

		err := remove(dir, nil, "proj:follow-ups/05")

		if !errors.Is(err, readyepic.ErrNotOpen) {
			t.Errorf("err = %v, want ErrNotOpen", err)
		}
		if after := snapshotDir(t, epic); !reflect.DeepEqual(before, after) {
			t.Errorf("the queued epic changed:\n%v\n%v", before, after)
		}
	})
	t.Run("an unknown follow-up", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Only one", 3000, "a.go"))
		before := snapshotDir(t, filepath.Join(dir, readyEpic))

		err := remove(dir, nil, "proj:follow-ups/99")

		if !errors.Is(err, readyepic.ErrNoFollowUp) {
			t.Errorf("err = %v, want ErrNoFollowUp", err)
		}
		if after := snapshotDir(t, filepath.Join(dir, readyEpic)); !reflect.DeepEqual(before, after) {
			t.Errorf("the epic changed:\n%v\n%v", before, after)
		}
	})
}

func TestRemove_AFailingFinishPutsTheEpicBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("Part one", 3000, "a.go"),
		readyepic.Part{Title: "Part two", Body: partBody, Estimate: 2000, Files: []string{"b.go"}, BlockedBy: []int{1}})
	before := snapshotDir(t, filepath.Join(dir, readyEpic))
	boom := errors.New("finish failed")

	err := remove(dir, func(r *readyepic.RemoveRequest) { r.Finish = func() error { return boom } }, "proj:follow-ups/05")

	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the finish error", err)
	}
	if after := snapshotDir(t, filepath.Join(dir, readyEpic)); !reflect.DeepEqual(before, after) {
		t.Errorf("the epic was not put back:\n%v\n%v", before, after)
	}
}

const secondEpic = readyEpic + "-2"

// olderOf is the "Older fix" section of the first follow-up ticket of epic.
func olderOf(t *testing.T, dir, epic string) string {
	t.Helper()
	for _, tk := range tickets.LoadEpic(dir, epic).Tickets {
		if tk.Identifier == "02" {
			return schema.Section(tk.Body, "Older fix")
		}
	}
	t.Fatalf("no ticket 02 in %s", epic)
	return ""
}

func markQueued(t *testing.T, epicPath string) {
	t.Helper()
	if err := epicstamp.StampEpicFields(epicPath, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := readyepic.MarkQueued(epicPath); err != nil {
		t.Fatal(err)
	}
}

func TestRemove_EveryWaitingEpicLosesTheOlderFixLine(t *testing.T) {
	t.Parallel()
	for name, limit := range map[string]int{"the holding epic goes": 1, "the holding epic stays": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			publish := func(address, harness, file string) {
				publishCapped(t, dir, address, harness, limit, nil, partOf(address, 1000, file))
			}
			publish("proj:follow-ups/05", "claude", "d/a.go")
			if limit == 2 {
				publish("proj:follow-ups/07", "claude", "e/z.go")
			}
			publish("proj:follow-ups/06", "codex", "d/a.go")
			markQueued(t, filepath.Join(dir, secondEpic))
			publish("proj:follow-ups/08", "gemini", "d/a.go")
			third := readyEpic + "-3"
			gone, kept := "`proj:"+readyEpic+"/02`", "`proj:"+secondEpic+"/02`"
			if older := olderOf(t, dir, third); !strings.Contains(older, gone) || !strings.Contains(older, kept) {
				t.Fatalf("setup: older fix = %q, want both older tickets", older)
			}
			queued := snapshotDir(t, filepath.Join(dir, secondEpic))

			if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
				t.Fatal(err)
			}

			if older := olderOf(t, dir, third); strings.Contains(older, gone) || !strings.Contains(older, kept) {
				t.Errorf("older fix = %q, want only %s", older, kept)
			}
			if after := snapshotDir(t, filepath.Join(dir, secondEpic)); !reflect.DeepEqual(queued, after) {
				t.Errorf("the queued epic changed:\n%v\n%v", queued, after)
			}
		})
	}
}

func TestRemove_AFollowUpInTwoWaitingEpicsLeavesBoth(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishCapped(t, dir, "proj:follow-ups/05", "claude", 1, nil, partOf("One", 1000, "a.go"))
	publishCapped(t, dir, "proj:follow-ups/05", "codex", 1, nil, partOf("Two", 1000, "b.go"))

	if err := remove(dir, nil, "proj:follow-ups/05"); err != nil {
		t.Fatal(err)
	}

	if epics, err := tickets.Load(dir); err != nil || len(epics) != 0 {
		t.Errorf("epics = %d (err %v), want none", len(epics), err)
	}
}

func TestRemove_AFailingFinishPutsEveryWaitingEpicBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishCapped(t, dir, "proj:follow-ups/05", "claude", 1, nil, partOf("First", 1000, "a.go"))
	publishCapped(t, dir, "proj:follow-ups/06", "codex", 1, nil, partOf("Second", 1000, "a.go"))
	first, second := filepath.Join(dir, readyEpic), filepath.Join(dir, secondEpic)
	beforeFirst, beforeSecond := snapshotDir(t, first), snapshotDir(t, second)
	boom := errors.New("finish failed")

	err := remove(dir, func(r *readyepic.RemoveRequest) {
		r.Finish = func() error {
			if older := olderOf(t, dir, secondEpic); older != "" {
				t.Errorf("older fix at finish = %q, want the section gone", older)
			}
			return boom
		}
	}, "proj:follow-ups/05")

	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the finish error", err)
	}
	if after := snapshotDir(t, first); !reflect.DeepEqual(beforeFirst, after) {
		t.Errorf("the first epic was not put back:\n%v\n%v", beforeFirst, after)
	}
	if after := snapshotDir(t, second); !reflect.DeepEqual(beforeSecond, after) {
		t.Errorf("the second epic was not put back:\n%v\n%v", beforeSecond, after)
	}
}

// snapshotDir maps each file under dir, but the lock file, to its text.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".alloc.lock" {
			return err
		}
		data, err := os.ReadFile(path)
		out[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
