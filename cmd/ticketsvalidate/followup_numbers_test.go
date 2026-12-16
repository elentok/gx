package ticketsvalidate

import (
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
)

func TestSharedFollowUpNumbers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmdtest.WriteEpicTicket(t, dir, "follow-ups", "1330-live.md", cmdtest.TicketFrontmatter("1330", ""))
	cmdtest.WriteEpicTicket(t, dir, "follow-ups", "1331-live.md", cmdtest.TicketFrontmatter("1331", ""))
	archived := cmdtest.WriteEpicTicket(t, dir, "follow-ups-archived", "1330-old.md", cmdtest.TicketFrontmatter("1330", ""))
	cmdtest.WriteEpicTicket(t, dir, "follow-ups-archived", "07-old.md", cmdtest.TicketFrontmatter("07", ""))

	err := sharedFollowUpNumbers(dir)
	if err == nil {
		t.Fatal("sharedFollowUpNumbers = nil, want the shared number 1330 reported")
	}
	for _, want := range []string{archived + ": ", "follow-ups-archived/1330", "follow-ups/1330"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "1331") || strings.Contains(err.Error(), "/07") {
		t.Errorf("error %q names a distinct number", err)
	}
}

func TestSharedFollowUpNumbers_DistinctNumbersPass(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmdtest.WriteEpicTicket(t, dir, "follow-ups", "1331-live.md", cmdtest.TicketFrontmatter("1331", ""))
	cmdtest.WriteEpicTicket(t, dir, "follow-ups-archived", "1330-old.md", cmdtest.TicketFrontmatter("1330", ""))
	if err := sharedFollowUpNumbers(dir); err != nil {
		t.Fatalf("sharedFollowUpNumbers = %v, want none", err)
	}
}
