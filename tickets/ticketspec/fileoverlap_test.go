package ticketspec

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
)

func overlapTicket(number int, id, body string, blockedBy ...string) tickets.Ticket {
	return tickets.Ticket{Number: number, Identifier: id, Type: "implement", Status: "open", Body: body, BlockedBy: blockedBy}
}

func whereToLook(spans string) string { return "## Where to look\n\n" + spans + "\n" }

func TestFileOverlaps(t *testing.T) {
	t.Parallel()
	const shared = "`pkg/a.go`"
	first := overlapTicket(1, "01", whereToLook(shared))
	second := func(body string, blockedBy ...string) tickets.Ticket {
		return overlapTicket(2, "02", body, blockedBy...)
	}
	parent := "01"
	child := overlapTicket(1, "01a", whereToLook(shared))
	child.Parent = &parent
	done := first
	done.Status = "done"
	cancelled := first
	cancelled.Status = "cancelled"
	research := first
	research.Type = "research"

	cases := []struct {
		name    string
		tickets []tickets.Ticket
		want    []string // shared files, one entry per colliding pair
	}{
		{"same file", []tickets.Ticket{first, second(whereToLook(shared))}, []string{"pkg/a.go"}},
		{"test seams and file:func", []tickets.Ticket{first, second("## Test seams\n\n`./pkg/a.go:Run`\n")}, []string{"pkg/a.go"}},
		{"line ref and planned file", []tickets.Ticket{
			overlapTicket(1, "01", whereToLook("`pkg/a.go:12`, new `pkg/new_test.go`")),
			second(whereToLook("`pkg/new_test.go`, `pkg/a.go`")),
		}, []string{"pkg/a.go, pkg/new_test.go"}},
		{"file named only inside a command", []tickets.Ticket{
			overlapTicket(1, "01", whereToLook("`gx brief -C web vitest src/a.test.ts`")),
			second(whereToLook("`gx brief -C web vitest src/a.test.ts`")),
		}, nil},
		{"no shared file", []tickets.Ticket{first, second(whereToLook("`pkg/b.go`"))}, nil},
		{"direct chain", []tickets.Ticket{first, second(whereToLook(shared), "01")}, nil},
		{"transitive chain", []tickets.Ticket{first, second(whereToLook("none"), "01"), overlapTicket(3, "03", whereToLook(shared), "02")}, nil},
		{"two tickets on one blocker", []tickets.Ticket{
			overlapTicket(1, "01", ""), overlapTicket(2, "02", whereToLook(shared), "01"), overlapTicket(3, "03", whereToLook(shared), "01"),
		}, []string{"pkg/a.go"}},
		{"parent and child", []tickets.Ticket{first, child}, nil},
		{"done", []tickets.Ticket{done, second(whereToLook(shared))}, nil},
		{"cancelled", []tickets.Ticket{cancelled, second(whereToLook(shared))}, nil},
		{"not implement", []tickets.Ticket{research, second(whereToLook(shared))}, nil},
		{"other section", []tickets.Ticket{first, second("## What to build\n\n" + shared + "\n")}, nil},
		{"directory, pattern and bare name", []tickets.Ticket{
			overlapTicket(1, "01", whereToLook("`pkg/sub`, `./pkg/...`, `pkg/*.go`, `a.go`")),
			second(whereToLook("`pkg/sub`, `./pkg/...`, `pkg/*.go`, `a.go`")),
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epic := tickets.Epic{Name: "e", Path: "/store/p/e", Tickets: tc.tickets}
			focus := map[string]string{}
			for _, tk := range tc.tickets {
				focus[tk.Identifier] = ""
			}
			errs := FileOverlaps(epic, focus)
			if len(errs) != len(tc.want) {
				t.Fatalf("errs = %v, want %d", errs, len(tc.want))
			}
			for i, files := range tc.want {
				if msg := errs[i].Error(); !strings.Contains(msg, files) {
					t.Errorf("error %q does not name %q", msg, files)
				}
			}
		})
	}
}

func TestTouchedFiles_ReadOnlyLinesAreSkipped(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"read only", whereToLook("Card id, read only: `pkg/a.go`"), nil},
		{"read-only, any case", whereToLook("Read-Only: `pkg/a.go`"), nil},
		{"normal line", whereToLook("Edit `pkg/a.go`"), []string{"pkg/a.go"}},
		{"both kinds of line", whereToLook("Read only: `pkg/a.go`\nEdit `pkg/a.go`"), []string{"pkg/a.go"}},
		{"other path on a normal line", whereToLook("Read only: `pkg/a.go`\nEdit `pkg/b.go`"), []string{"pkg/b.go"}},
		{"fixture only", whereToLook("Fixture only: `pkg/a.go`"), nil},
		{"bold fixture only in a list item", whereToLook("- **Fixture only**: `pkg/a.go`"), nil},
		{"hyphenated fixture-only is an adjective", whereToLook("Add a fixture-only test in `pkg/a.go`"), []string{"pkg/a.go"}},
		{"fixture only and normal line", whereToLook("Fixture only: `pkg/a.go`\nEdit `pkg/a.go`"), []string{"pkg/a.go"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := TouchedFiles(tc.body); !slices.Equal(got, tc.want) {
				t.Errorf("TouchedFiles = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFileOverlaps_ReadOnlyMentionIsNoOverlap(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Name: "e", Path: "/store/p/e", Tickets: []tickets.Ticket{
		overlapTicket(1, "01", whereToLook("`pkg/a.go`")),
		overlapTicket(2, "02", whereToLook("Read only: `pkg/a.go`")),
	}}
	if errs := FileOverlaps(epic, map[string]string{"01": "", "02": ""}); len(errs) != 0 {
		t.Errorf("errs = %v, want none", errs)
	}
}

func TestFileOverlapsReportsOnlyPairsInFocus(t *testing.T) {
	t.Parallel()
	body := whereToLook("`pkg/a.go`")
	epic := tickets.Epic{Name: "e", Path: "/store/p/e", Tickets: []tickets.Ticket{
		overlapTicket(1, "01", body), overlapTicket(2, "02", body), overlapTicket(3, "03", body),
	}}

	errs := FileOverlaps(epic, map[string]string{"03": "new-slug"})
	if len(errs) != 2 {
		t.Fatalf("errs = %v, want the two pairs holding 03", errs)
	}
	for _, want := range []string{"01 and new-slug", "pkg/a.go", "blocked_by", "--allow-file-overlap"} {
		if msg := errs[0].Error(); !strings.Contains(msg, want) {
			t.Errorf("error %q does not name %q", msg, want)
		}
	}
}
