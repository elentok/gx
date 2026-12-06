package ticketsflow

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
)

// setupEpicBlockedByProject is project "mine" with loop epics e and x and map
// epic m, each holding ticket 01; x/01 waits on xBlockedBy when set.
func setupEpicBlockedByProject(t *testing.T, xBlockedBy string) (d Deps, ticketMD string) {
	t.Helper()
	d, ticketMD = setupEpicSetProject(t)
	project := filepath.Dir(filepath.Dir(ticketMD))
	extra := ""
	if xBlockedBy != "" {
		extra = "blocked_by:\n  - \"" + xBlockedBy + "\"\n"
	}
	writeEpicTicket(t, project, "e", "01-a.md", ticketFrontmatter("01", ""))
	writeEpicTicket(t, project, "x", "01-a.md", ticketFrontmatter("01", ""))
	writeEpicTicket(t, project, "m", "01-a.md", ticketFrontmatter("01", ""))
	for epic, kind := range map[string]string{"x": "loop", "m": "map"} {
		fm := "kind: " + kind + "\nstatus: open\n"
		if epic == "x" {
			fm += extra
		}
		if err := os.WriteFile(filepath.Join(project, epic, "ticket.md"), []byte("---\n"+fm+"---\n\n# "+epic+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d, ticketMD
}

func TestTicketsEpicSet_RefusesSlicesFlag(t *testing.T) {
	d, _ := setupEpicBlockedByProject(t, "")
	err := execute(t, []string{"tickets", "epic", "set", "mine:e", "--slices", "x"}, d)
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --slices") {
		t.Fatalf("err = %v, want unknown flag", err)
	}
}

func TestTicketsEpicSet_BlockedByWritesWholeEpicToken(t *testing.T) {
	d, ticketMD := setupEpicBlockedByProject(t, "")

	if err := execute(t, []string{"tickets", "epic", "set", "mine:e", "--blocked-by", "x"}, d); err != nil {
		t.Fatalf("epic set: %v", err)
	}
	raw, _ := os.ReadFile(ticketMD)
	for _, want := range []string{"blocked_by:\n    - x\n", "custom: keep-me", "body words"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("ticket.md missing %q:\n%s", want, raw)
		}
	}
}

func TestTicketsEpicSet_BlockedByRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, xBlockedBy, ref, code, want string
	}{
		{name: "dangling", ref: "nope", code: tickets.CodeUnknownEpic},
		{name: "map epic", ref: "m", code: tickets.CodeBlockedByMapEpic},
		{name: "own ticket", ref: "01", want: `epic e: blocked_by "01" names a ticket of this epic`},
		{name: "cycle", xBlockedBy: "e", ref: "x", want: `epic e: blocked_by "x" closes a cycle: e → x → x/01 → x → e`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, ticketMD := setupEpicBlockedByProject(t, tc.xBlockedBy)
			err := execute(t, []string{"tickets", "epic", "set", "mine:e", "--blocked-by", tc.ref}, d)
			var addrErr *tickets.AddressError
			switch {
			case err == nil:
				t.Fatal("want a refusal")
			case tc.code != "" && (!errors.As(err, &addrErr) || addrErr.Code != tc.code):
				t.Errorf("err = %v, want code %s", err, tc.code)
			case tc.want != "" && !strings.Contains(err.Error(), tc.want):
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
			if raw, _ := os.ReadFile(ticketMD); string(raw) != epicTicketMD {
				t.Errorf("ticket.md changed:\n%s", raw)
			}
		})
	}
}
