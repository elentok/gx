package archive_test

import (
	"context"
	"maps"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestArchive_DryRunOnAProjectWithNoRepo(t *testing.T) {
	store := t.TempDir()
	servertest.WriteCompleteEpic(t, store, "done")
	servertest.WriteTicket(t, store, "proj", "open", "01", "t", "")
	if err := servertest.WriteEpic(store, "proj", "charting"); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(store, "proj", "charting"), "ticket.md", "---\nkind: map\ndesign_step: chart\n---\n")
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Admin.ArchiveEpics(context.Background(), []string{"proj:done", "proj:open", "proj:charting"}, false, true)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, r := range res.Results {
		got[r.Target] = string(r.Status) + " " + r.Reason
	}
	want := map[string]string{
		"proj:done":     string(wire.TargetFits) + " ",
		"proj:open":     string(wire.TargetRefused) + " " + ops.ReasonCleanupNotDone,
		"proj:charting": string(wire.TargetRefused) + " " + wire.ReasonArchiveNotFinished,
	}
	if !maps.Equal(got, want) {
		t.Errorf("results = %v, want %v", got, want)
	}
}
