package fixturectl

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestReplaceQuestion_ChangesTheSeededTicketThenPingsTheServer(t *testing.T) {
	data := t.TempDir()
	issues := filepath.Join(data, "gx", "tickets", "demo", "q-epic", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(issues, "02-short.md")
	if err := os.WriteFile(path, []byte("---\nid: \"02\"\nstatus: paused\n---\n\n# X\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := questionseed.Seed(path, questionseed.Question{Summary: "old?", Handoff: "h"}); err != nil {
		t.Fatal(err)
	}
	info := output.Output{Socket: "/s.sock", Env: []string{"HOME=/h", "XDG_DATA_HOME=" + data}}

	var pinged []string
	ping := func(socket, address string) error {
		evs, err := ticketlog.ReadLog(path)
		if err != nil {
			return err
		}
		pinged = append(pinged, socket, address, ticketlog.OpenQuestion(evs).Summary)
		return nil
	}
	if err := replaceQuestion(info, "demo:q-epic/2", ping); err != nil {
		t.Fatal(err)
	}
	want := []string{"/s.sock", "demo:q-epic/02", questionseed.Replacement.Summary}
	if len(pinged) != 3 || pinged[0] != want[0] || pinged[1] != want[1] || pinged[2] != want[2] {
		t.Errorf("pinged = %q, want %q", pinged, want)
	}
}

func TestReplaceQuestion_RefusesAnUnknownTicket(t *testing.T) {
	info := output.Output{Env: []string{"XDG_DATA_HOME=" + t.TempDir()}}
	err := replaceQuestion(info, "demo:q-epic/09", func(string, string) error {
		t.Error("pinged for a missing ticket")
		return nil
	})
	if err == nil {
		t.Fatal("want an error")
	}
}
