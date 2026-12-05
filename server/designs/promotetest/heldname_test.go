package promotetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/promotecopy"
)

func TestNewDesignOnAHeldNameIsRefused(t *testing.T) {
	f := rigs.StartDesigns(t)
	project := filepath.Join(f.H.TicketStore, "proj")
	if err := promotecopy.Save(project, promotecopy.Copy{Name: "held"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"held", "held-design"} {
		res, err := f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: slug, NewDesign: true, Idea: "idea", Project: "proj"})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Refused || res.Reason != wire.ReasonDesignEpicExists {
			t.Errorf("%s: open = %+v, want %s", slug, res, wire.ReasonDesignEpicExists)
		}
		if _, err := os.Stat(filepath.Join(project, slug)); !os.IsNotExist(err) {
			t.Errorf("%s: map was written: %v", slug, err)
		}
	}
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("sessions = %+v, want none", live)
	}
}
