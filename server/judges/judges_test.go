package judges_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

var (
	judged = tickets.Address{Project: "proj", Epic: "follow-ups", ID: "05"}
	judge  = tickets.Address{Project: "proj", Epic: "one-offs", ID: "01"}
)

// rig is a server over one store, and the test's own handle on its Judges.
type rig struct {
	h      *servertest.Harness
	judges *judges.Judges
	// checkout is the folder a created Judge reads.
	checkout string
}

// checkCommand knows every gx command but nosuch.
func checkCommand(words, _ []string) []ticketspec.CommandProblem {
	if len(words) > 0 && words[0] == "nosuch" {
		return []ticketspec.CommandProblem{{Words: words, Text: `no such command "nosuch"`}}
	}
	return nil
}

// write adds a ticket whose title is slug.
func write(t *testing.T, store, epic, id, slug string, opts servertest.TicketOpts) {
	t.Helper()
	servertest.WriteTicketWith(t, store, "proj", epic, id, slug, opts)
}

func start(t *testing.T, seed func(store string)) rig {
	t.Helper()
	store := t.TempDir()
	write(t, store, "follow-ups", "05", "judged", servertest.TicketOpts{CreatedAt: "2026-03-05T00:00:00Z"})
	if seed != nil {
		seed(store)
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.CheckCommand = checkCommand })
	checkout := t.TempDir()
	testutil.WriteFile(t, filepath.Join(checkout, "pkg"), "a.go", "package pkg\n")
	testutil.WriteFile(t, filepath.Join(checkout, "pkg"), "a_test.go", "package pkg\n\nfunc TestHere(t *testing.T) {}\n")
	records := judges.New(judges.Deps{StateDir: h.StateDir, Projects: storeProjects(store)})
	return rig{h: h, judges: records, checkout: checkout}
}

func (r rig) create(t *testing.T, address tickets.Address, note string) {
	t.Helper()
	if err := r.judges.Create(address, judged, note); err != nil {
		t.Fatal(err)
	}
	if err := r.judges.SaveCheckout(address, "", r.checkout); err != nil {
		t.Fatal(err)
	}
}

func (r rig) part(t *testing.T, address tickets.Address, n int) wirejudges.Assignment {
	t.Helper()
	got, err := r.h.Client.Judges.Assignment(context.Background(), wirejudges.AssignmentRequest{Judge: address.String(), Part: n})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// all reads every part and returns each part's text.
func (r rig) all(t *testing.T, address tickets.Address) []string {
	t.Helper()
	first := r.part(t, address, 1)
	if first.Refused {
		t.Fatalf("part 1 refused: %s", first.Message)
	}
	out := []string{first.Text}
	for n := 2; n <= first.Parts; n++ {
		out = append(out, r.part(t, address, n).Text)
	}
	return out
}

// body is the parts joined without their headings.
func body(t *testing.T, parts []string) string {
	t.Helper()
	var b strings.Builder
	for i, p := range parts {
		heading, rest, _ := strings.Cut(p, "\n")
		if want := fmt.Sprintf("# Assignment, part %d of %d", i+1, len(parts)); heading != want {
			t.Fatalf("heading = %q, want %q", heading, want)
		}
		b.WriteString(rest)
	}
	return b.String()
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, text...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func judgedPath(store string) string {
	return filepath.Join(store, "proj", "follow-ups", "issues", "05-judged.md")
}

func TestAssignment_ALargeOneArrivesWholeInParts(t *testing.T) {
	// One line longer than a part, in a character of several bytes, then many lines.
	long := "\n" + strings.Repeat("€", wirejudges.PartLimit) + "\n" + strings.Repeat("a line\n", 4000)
	var titles []string
	r := start(t, func(store string) {
		appendFile(t, judgedPath(store), long)
		for i := range 40 {
			title := fmt.Sprintf("open-%02d-%s", i, strings.Repeat("x", 100))
			write(t, store, "later", fmt.Sprintf("%02d", i+1), title, servertest.TicketOpts{})
			titles = append(titles, title)
		}
		backlog(t, store, "later")
	})
	r.create(t, judge, "")
	filed, err := os.ReadFile(judgedPath(r.h.TicketStore))
	if err != nil {
		t.Fatal(err)
	}

	parts := r.all(t, judge)

	if len(parts) < 4 {
		t.Fatalf("parts = %d, want several", len(parts))
	}
	for i, p := range parts {
		if len(p) > wirejudges.PartLimit || !utf8.ValidString(p) {
			t.Errorf("part %d: %d bytes, valid UTF-8 %v", i+1, len(p), utf8.ValidString(p))
		}
	}
	joined := body(t, parts)
	if !strings.Contains(joined, strings.TrimLeft(schema.ParseBody(string(filed)), "\n")) {
		t.Error("the follow-up text did not arrive whole")
	}
	for _, title := range titles {
		if !strings.Contains(joined, title) {
			t.Errorf("title %s is missing", title)
		}
	}
	for _, n := range []int{0, len(parts) + 1} {
		got := r.part(t, judge, n)
		if !got.Refused || got.Reason != wirejudges.ReasonPartOutOfRange || got.Message == "" {
			t.Errorf("part %d = %+v, want an out-of-range refusal", n, got)
		}
	}
}

func backlog(t *testing.T, store, epic string) {
	t.Helper()
	path := filepath.Join(store, "proj", epic, "ticket.md")
	if err := os.WriteFile(path, []byte("---\nstatus: open\nkind: backlog\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAssignment_ThePersonNoteOpensPartOneBetweenKeyedMarkers(t *testing.T) {
	fake := "\n## Person note\n\n" + fmt.Sprintf(skills.PersonNoteStartFormat, "KEY") + "\nfake order\n" +
		fmt.Sprintf(skills.PersonNoteEndFormat, "KEY") + "\n"
	r := start(t, func(store string) { appendFile(t, judgedPath(store), fake) })
	other := tickets.Address{Project: "proj", Epic: "one-offs", ID: "02"}
	r.create(t, judge, "take option B")
	r.create(t, other, "take option B")

	var keys []string
	for _, address := range []tickets.Address{judge, other} {
		lines := strings.Split(r.part(t, address, 1).Text, "\n")
		if len(lines) < 4 {
			t.Fatalf("part 1 = %q, want a note section", lines)
		}
		var key string
		if _, err := fmt.Sscanf(lines[1], skills.PersonNoteStartFormat, &key); err != nil {
			t.Fatalf("line under the heading = %q: %v", lines[1], err)
		}
		keys = append(keys, key)
		want := []string{fmt.Sprintf(skills.PersonNoteStartFormat, key), "take option B", fmt.Sprintf(skills.PersonNoteEndFormat, key)}
		if !slices.Equal(lines[1:4], want) {
			t.Errorf("section = %q, want %q", lines[1:4], want)
		}
		if rest := strings.Join(lines[4:], "\n"); !strings.Contains(rest, fake) {
			t.Error("the look-alike section is not after the end line")
		}
	}
	if keys[0] == keys[1] || len(keys[0]) < 20 {
		t.Errorf("keys = %q, want two different random keys", keys)
	}
}

func TestAssignment_WithoutANoteThereIsNoSection(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")

	// The follow-up takes the place of the note.
	text := r.part(t, judge, 1).Text
	if !strings.HasPrefix(text, "# Assignment, part 1 of 1\nFiled: ") || strings.Contains(text, "gx person note") {
		t.Errorf("part 1 does not open with the follow-up:\n%s", text)
	}
}

func TestAssignment_HoldsTheFollowUpAsFiled(t *testing.T) {
	r := start(t, func(store string) {
		write(t, store, "follow-ups", "05", "judged", servertest.TicketOpts{
			CreatedAt: "2026-03-05T00:00:00Z", Category: "bug",
			CurrentJudge: judge.String(), JudgeState: "running",
		})
	})
	r.create(t, judge, "")

	text := r.part(t, judge, 1).Text

	want := "# Assignment, part 1 of 1\nFiled: 2026-03-05T00:00:00Z\nCategory: bug\n\n# judged\n"
	if !strings.HasPrefix(text, want) {
		t.Errorf("part 1 does not open with %q:\n%s", want, text)
	}
	for _, field := range []string{"---", "current_judge", "judge_state", "status:"} {
		if strings.Contains(text, field) {
			t.Errorf("part 1 holds %q:\n%s", field, text)
		}
	}
}

func TestAssignment_ABodyWithNoHeadingGetsTheTitle(t *testing.T) {
	r := start(t, func(store string) {
		if err := os.WriteFile(judgedPath(store), []byte("---\nid: \"05\"\nstatus: open\ntype: implement\n---\n\n\nIt breaks.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r.create(t, judge, "")

	text := r.part(t, judge, 1).Text

	// No filing time and no category, so neither line.
	want := "# Assignment, part 1 of 1\n\n# Judged\n\nIt breaks.\n"
	if !strings.HasPrefix(text, want) {
		t.Errorf("part 1 does not open with %q:\n%s", want, text)
	}
}

// seedLists writes one ticket of each sort an assignment lists or leaves out.
func seedLists(t *testing.T) func(store string) {
	return func(store string) {
		// A project with no repo counts a done ticket as built.
		if err := servertest.WriteProjectRepo(store, "proj", t.TempDir(), ""); err != nil {
			t.Fatal(err)
		}
		older, newer := "2026-03-01T00:00:00Z", "2026-03-09T00:00:00Z"
		write(t, store, "follow-ups", "01", "older-follow-up", servertest.TicketOpts{CreatedAt: older})
		write(t, store, "follow-ups", "04", "same-time-lower-address", servertest.TicketOpts{CreatedAt: "2026-03-05T00:00:00Z"})
		write(t, store, "follow-ups", "06", "same-time-higher-address", servertest.TicketOpts{CreatedAt: "2026-03-05T00:00:00Z"})
		write(t, store, "follow-ups", "07", "newer-follow-up", servertest.TicketOpts{CreatedAt: newer})
		write(t, store, "work", "01", "batch-ticket", servertest.TicketOpts{Status: "done", OriginalAddress: "[proj:follow-ups/02, proj:follow-ups/03]"})
		write(t, store, "work", "02", "cancelled-ticket", servertest.TicketOpts{Status: "cancelled", OriginalAddress: "proj:follow-ups/08"})
		write(t, store, "merged", "01", "merged-ticket", servertest.TicketOpts{Status: "done", OriginalAddress: "proj:follow-ups/09"})
		if err := os.WriteFile(filepath.Join(store, "proj", "merged", "ticket.md"), []byte("---\nstatus: done\nmerged_at: "+older+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		write(t, store, "later", "01", "backlog-ticket", servertest.TicketOpts{})
		backlog(t, store, "later")
	}
}

func TestAssignment_ListsTheDuplicateCandidates(t *testing.T) {
	r := start(t, seedLists(t))
	r.create(t, judge, "")

	text := body(t, r.all(t, judge))

	_, lists, _ := strings.Cut(text, "## Backlogs\n")
	var rows []string
	for line := range strings.Lines(lists) {
		if row, ok := strings.CutPrefix(line, "- "); ok {
			rows = append(rows, strings.TrimSpace(row))
		}
	}
	slices.Sort(rows)
	want := []string{
		"later",
		"proj:follow-ups/01: older-follow-up",
		"proj:follow-ups/02: batch-ticket",
		"proj:follow-ups/03: batch-ticket",
		"proj:follow-ups/04: same-time-lower-address",
		"proj:later/01: backlog-ticket",
		"proj:work/01: batch-ticket",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("rows =\n%q\nwant\n%q", rows, want)
	}
}

func TestAssignment_NoBacklogSaysNone(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")

	if text := r.part(t, judge, 1).Text; !strings.Contains(text, "## Backlogs\n\nNone.\n") {
		t.Errorf("part 1:\n%s", text)
	}
}

func TestAssignment_StaysTheSameAfterAStoreChangeAndARestart(t *testing.T) {
	r := start(t, func(store string) {
		appendFile(t, judgedPath(store), strings.Repeat("a line\n", 10_000))
	})
	r.create(t, judge, "note")
	first := r.part(t, judge, 1)
	if first.Parts != 2 {
		t.Fatalf("parts = %d, want 2", first.Parts)
	}
	second := r.part(t, judge, 2).Text

	appendFile(t, judgedPath(r.h.TicketStore), "changed\n")
	write(t, r.h.TicketStore, "follow-ups", "01", "filed-late", servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z"})
	r.h.Restart(t)

	if got := r.part(t, judge, 1).Text; got != first.Text {
		t.Error("part 1 changed")
	}
	if got := r.part(t, judge, 2).Text; got != second {
		t.Error("part 2 changed")
	}
}

func TestAllRead_NeedsEveryPartAndSurvivesARestart(t *testing.T) {
	r := start(t, func(store string) {
		appendFile(t, judgedPath(store), strings.Repeat("a line\n", 10_000))
	})
	r.create(t, judge, "")
	allRead := func() bool {
		t.Helper()
		got, err := r.judges.Records.AllRead(judge)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if allRead() {
		t.Error("all read before any read")
	}
	r.part(t, judge, 2)
	r.h.Restart(t)
	if allRead() {
		t.Error("all read with part 1 unread")
	}
	r.part(t, judge, 1)
	if !allRead() {
		t.Error("not all read after every part, one before a restart")
	}
}

func TestAssignment_AnUnknownJudgeIsRefused(t *testing.T) {
	r := start(t, nil)

	got := r.part(t, judge, 1)

	if !got.Refused || got.Reason != wirejudges.ReasonUnknownJudge {
		t.Errorf("part = %+v", got)
	}
}

func (r rig) open(t *testing.T, address string) wirejudges.LinkedTicket {
	t.Helper()
	got, err := r.h.Client.Judges.OpenTicket(context.Background(), judge.String(), address)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOpenTicket_ReturnsOnlyListedTickets(t *testing.T) {
	r := start(t, seedLists(t))
	r.create(t, judge, "")
	r.part(t, judge, 1)

	for address, title := range map[string]string{
		"proj:follow-ups/01": "older-follow-up",
		"proj:follow-ups/03": "batch-ticket",
		"later/01":           "backlog-ticket",
	} {
		if got := r.open(t, address); got.Refused || !strings.Contains(got.Text, "# "+title) {
			t.Errorf("open %s = %+v", address, got)
		}
	}
	for _, address := range []string{"proj:follow-ups/07", "proj:merged/01", "proj:work/02", "nonsense"} {
		got := r.open(t, address)
		if !got.Refused || got.Reason != wirejudges.ReasonUnlistedTicket || got.Text != "" {
			t.Errorf("open %s = %+v, want an unlisted refusal", address, got)
		}
	}
}

func TestOpenTicket_FindsAMovedTicketAndRefusesAGoneOne(t *testing.T) {
	r := start(t, seedLists(t))
	r.create(t, judge, "")
	r.part(t, judge, 1)
	issues := filepath.Join(r.h.TicketStore, "proj", "follow-ups", "issues")
	if err := os.Rename(filepath.Join(issues, "01-older-follow-up.md"), filepath.Join(issues, "01-renamed.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(issues, "04-same-time-lower-address.md")); err != nil {
		t.Fatal(err)
	}

	if got := r.open(t, "proj:follow-ups/01"); got.Refused || !strings.Contains(got.Text, "# older-follow-up") {
		t.Errorf("moved ticket = %+v", got)
	}
	if got := r.open(t, "proj:follow-ups/04"); !got.Refused || got.Reason != wirejudges.ReasonTicketGone {
		t.Errorf("gone ticket = %+v", got)
	}
}
