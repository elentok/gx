package evolve

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec"
)

func TestWriterRefusals_KeepsTheTextOfWrittenTickets(t *testing.T) {
	mapDir := t.TempDir()
	manifest := ticketspec.DraftManifestPath(mapDir)
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ticketspec.WriteProgress(manifest, ticketspec.Progress{Tickets: []ticketspec.TicketProgress{
		{Slug: "clean", Writer: 1, State: ticketspec.ProgressWritten},
		{Slug: "fixed", Writer: 2, State: ticketspec.ProgressWritten, Tries: []int{2}, LastProblems: []string{"docs/nowhere.md: no such file"}},
	}}); err != nil {
		t.Fatal(err)
	}

	got := writerRefusals(mapDir)
	if len(got) != 1 || got[0].Slug != "fixed" || got[0].Writer != 2 {
		t.Fatalf("writerRefusals = %+v, want only the fixed ticket", got)
	}
	var out bytes.Buffer
	if err := printWriterRefusals(&out, InputsTable{WriterRefusals: got}); err != nil {
		t.Fatal(err)
	}
	if want := "writer-refusal fixed (writer 2, 1 problem(s)):\n  - docs/nowhere.md: no such file\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestWriterRefusals_NoProgressFile(t *testing.T) {
	if got := writerRefusals(filepath.Join(t.TempDir(), "none")); len(got) != 0 {
		t.Errorf("writerRefusals = %+v, want none", got)
	}
}
