package archive_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// writeRetro adds the Retro of proj/epic to the one-offs. It runs after the
// server started, so run recovery does not touch the ticket.
func writeRetro(t *testing.T, store, id, epic string, opts servertest.TicketOpts) {
	t.Helper()
	opts.Type, opts.Unique = "evolve", "evolve:proj/"+epic
	servertest.WriteTicketWith(t, store, "proj", "one-offs", id, "retro", opts)
}

// assertRetroRefuses archives target for real and as a dry run, and expects both
// to name the Retro and move nothing.
func assertRetroRefuses(t *testing.T, r rig, target, retro string) {
	t.Helper()
	for _, dryRun := range []bool{true, false} {
		got := r.archive(t, true, dryRun, target)[0]
		if got.Status != wire.TargetRefused || got.Reason != wire.ReasonArchiveRetroUnfinished {
			t.Errorf("archive %s (dry=%v) = %+v, want refused retro-unfinished", target, dryRun, got)
		}
		for _, want := range []string{retro, "wait", "cancel"} {
			if !strings.Contains(got.Message, want) {
				t.Errorf("message %q lacks %q", got.Message, want)
			}
		}
	}
	if a := r.archived(t); len(a) != 0 {
		t.Errorf("archived = %v, want nothing", a)
	}
}

func TestArchive_UnfinishedRetroRefuses(t *testing.T) {
	cases := map[string]servertest.TicketOpts{
		"queued":    {Status: "open"},
		"running":   {Status: "claimed"},
		"needs-you": {PauseReason: "merge-conflict"},
		"draft":     {Status: "draft"},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			r := start(t, "done")
			writeRetro(t, r.store, "01", "done", opts)
			assertRetroRefuses(t, r, "proj:done", "proj:one-offs/01")
		})
	}
}

func TestArchiveDesign_UnfinishedRetroOfEitherHalfRefusesBothAddresses(t *testing.T) {
	for _, half := range []string{"foo", "foo-impl"} {
		t.Run(half, func(t *testing.T) {
			r := startPair(t, "done", false)
			writeRetro(t, r.store, "01", half, servertest.TicketOpts{})
			for _, target := range []string{"proj:foo", "proj:foo-impl"} {
				assertRetroRefuses(t, r, target, "proj:one-offs/01")
			}
		})
	}
}

func TestArchive_DoneRetroBlocksOnlyWhileItsRunIsTracked(t *testing.T) {
	r := start(t, "done")
	writeRetro(t, r.store, "01", "done", servertest.TicketOpts{Status: "done"})
	const retro = "proj:one-offs/01"
	r.H.Server.Registry().PutRun(r.store, runs.Run{Address: retro, Runner: "pty"})

	assertRetroRefuses(t, r, "proj:done", retro)

	r.H.Server.Registry().Delete(retro)
	if got := r.archive(t, false, false, "proj:done")[0]; got.Status != wire.TargetDone {
		t.Fatalf("archive after the run ended = %+v", got)
	}
}
