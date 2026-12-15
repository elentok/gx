package tickets

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/ui/keys"
	"github.com/elentok/gx/ui/tickets/internal/tickettest"
	"github.com/elentok/gx/ui/tickets/preview"
	"github.com/elentok/gx/ui/tickets/rowactions"
	"github.com/elentok/gx/ui/tickets/sidebar"
	"github.com/elentok/gx/ui/uisettings"
)

// stubClipboard swaps rowactions.ClipboardWrite for the test's duration, so
// these tests must not run in parallel.
func stubClipboard(t *testing.T) *string {
	t.Helper()
	var got string
	orig := rowactions.ClipboardWrite
	rowactions.ClipboardWrite = func(s string) error { got = s; return nil }
	t.Cleanup(func() { rowactions.ClipboardWrite = orig })
	return &got
}

func selectEpicRow(t *testing.T, m *Model, name string) {
	t.Helper()
	for i, e := range m.sidebar.Tree.Entries() {
		if e.Value.Kind == sidebar.NodeEpic && !e.Value.Archived && m.sidebar.Epics[e.Value.EpicIdx].Name == name {
			m.sidebar.Tree.SetSelectedIndex(i)
			return
		}
	}
	t.Fatalf("no epic row %q", name)
}

func TestYank_EpicRowSummaryIsEpicName(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteTicket(t, root, "my-epic", "01-first.md", "Status: open\n\nBody.\n")
	m := deliverLoad(t, NewModel(root, uisettings.Settings{}, keys.New(nil)))
	selectEpicRow(t, &m, "my-epic")
	got := stubClipboard(t)

	m.yankTicketSummary()()

	if *got != "my-epic" {
		t.Fatalf("expected epic name yanked, got %q", *got)
	}
}

func TestYank_EpicRowFilePathIsTicketMD(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteTicket(t, root, "my-epic", "01-first.md", "Status: open\n\nBody.\n")
	m := deliverLoad(t, NewModel(root, uisettings.Settings{}, keys.New(nil)))
	selectEpicRow(t, &m, "my-epic")
	got := stubClipboard(t)

	m.yankTicketFilePath()()

	want := filepath.Join(root, ".scratch", "my-epic", "ticket.md")
	if *got != want {
		t.Fatalf("expected %q yanked, got %q", want, *got)
	}
}

func TestEpicTicketMDPath_ServerModeEpicFindsDirFromTicketFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	tickettest.WriteTicket(t, root, "my-epic", "01-first.md", "Status: open\n\nBody.\n")
	file := filepath.Join(root, ".scratch", "my-epic", "issues", "01-first.md")
	epic := tickets.Epic{
		Name:    "proj:my-epic",
		Path:    "proj:my-epic",
		Tickets: []tickets.Ticket{{Path: "proj:my-epic/01", File: file}},
	}

	got, ok := preview.EpicTicketMDPath(epic)

	want := filepath.Join(root, ".scratch", "my-epic", "ticket.md")
	if !ok || got != want {
		t.Fatalf("expected %q, got %q (ok=%v)", want, got, ok)
	}
}
