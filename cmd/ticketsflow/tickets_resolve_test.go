package ticketsflow

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `gx tickets resolve` takes an address and an input file, and prints what it wrote.
func TestTicketsResolve_AddressAndInputFile(t *testing.T) {
	d, ticketMD := setupEpicSetProject(t)
	writeTicketFile(t, ticketMD, "---\nkind: map\nstatus: open\n---\n# Map\n\n## Decisions so far\n\n- [Old](mine:e/01): kept.\n")
	writeTicketFile(t, filepath.Join(filepath.Dir(ticketMD), "issues", "02-pick.md"),
		"---\nid: \"02\"\nstatus: claimed\ntype: grilling\n---\n# Pick a color\n")
	input := filepath.Join(t.TempDir(), "resolve.md")
	if err := os.WriteFile(input, []byte("## Resolution\n\nBlue.\n\n## Decisions\n\n- Blue.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	d.Stdout = &out
	if err := execute(t, []string{"tickets", "resolve", "mine:e/02", input}, d); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(ticketMD)
	if !strings.Contains(string(raw), "- [Old](mine:e/01): kept.\n\n- [Pick a color](mine:e/02): Blue.\n") {
		t.Errorf("map lacks the new line:\n%s", raw)
	}
	for _, want := range []string{"mine:e/02: resolved", "mine:e: 1 line(s) appended", "No open or claimed map tickets left"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}
