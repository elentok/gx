package prflow_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// controlEpic adds epic-b with a finished text, so a test that expects no draft
// for epic-a also proves the tick followed something through.
func controlEpic(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-b", "01", "other", servertest.TicketOpts{Status: "done"})
	servertest.CommitOnBranch(t, f.Origin.Local, "epic-b")
	finishText(t, f, "epic-b", goodText)
}

func TestFollowThrough_AFinishedTextOpensTheDraftOnce(t *testing.T) {
	for name, extra := range map[string]string{"auto-pr on": autoOn, "auto-pr off": deliveryPR} {
		t.Run(name, func(t *testing.T) {
			f := autoRig(t, extra)
			f.Tick(t)
			f.Tick(t)
			if creates(f) != 1 {
				t.Fatalf("pr create calls = %d, want 1", creates(f))
			}
			if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber == 0 {
				t.Error("epic not stamped")
			}
		})
	}
}

// Large: only a real run shows the finish reaching the watcher before its next poll.
func TestFollowThrough_AFinishedPRTextRunOpensTheDraftWithoutATick(t *testing.T) {
	f := openRig(t, "")
	setProject(t, f, deliveryPR)
	wtDir, err := deps.DefaultDeps().WorktreeDir(f.Origin.Local)
	if err != nil {
		t.Fatal(err)
	}
	servertest.GitOut(t, f.Origin.Local, "worktree", "add", filepath.Join(wtDir, "epic-a"), "epic-a")
	id := startText(t, f)
	path := ticketFile(t, f, id)
	f.H.OnTurn(func(turn *servertest.Turn) {
		raw := strings.TrimRight(servertest.ReadFile(t, path), "\n") + "\n\n## Resolution\n\n" + goodText + "\n"
		testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), raw)
		report := func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusFinished }
		if err := schema.UpdateTicket(path, report); err != nil {
			t.Error(err)
		}
	})
	f.Rescan(t)
	addEpic(t, f, "proj:epic-a/"+id)
	// The rig's watcher has made its first pass, so only a wake can open this
	// before the idle interval, which is far beyond Await's limit.
	servertest.Await(t, func() bool { return creates(f) == 1 })
}

func TestFollowThrough_AnInvalidOrMissingTextOpensNothing(t *testing.T) {
	cases := map[string]func(t *testing.T, f *rigs.PRFlow){
		"PR closed newer than the text": func(t *testing.T, f *rigs.PRFlow) {
			finishText(t, f, "epic-a", goodText)
			if err := prflow.Append(f.EpicDir(), prflow.Entry{Kind: prflow.KindPRClosed}); err != nil {
				t.Fatal(err)
			}
		},
		"text ticket cancelled before it finished": func(t *testing.T, f *rigs.PRFlow) {
			path := ticketFile(t, f, startText(t, f))
			raw := strings.Replace(servertest.ReadFile(t, path), "status: open", "status: "+string(schema.StatusCancelled), 1)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"no text": func(*testing.T, *rigs.PRFlow) {},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, "")
			setup(t, f)
			texts := len(prTextTickets(f))
			controlEpic(t, f)
			f.Rescan(t)
			f.Tick(t)
			if creates(f) != 1 {
				t.Errorf("pr create calls = %d, want only the control epic's", creates(f))
			}
			if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber != 0 {
				t.Errorf("epic-a got PR %d", e.PRNumber)
			}
			if n := len(prTextTickets(f)); n != texts {
				t.Errorf("pr-text tickets = %d, want %d", n, texts)
			}
		})
	}
}

func TestFollowThrough_ARestartedServerOpensTheDraft(t *testing.T) {
	f := openRig(t, goodText)
	f.H.Restart(t)
	f.Rescan(t)
	f.Tick(t)
	if creates(f) != 1 {
		t.Errorf("pr create calls = %d, want 1", creates(f))
	}
}

func TestFollowThrough_AFailedOpenKeepsItsReasonAndRetries(t *testing.T) {
	f := openRig(t, goodText)
	f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true })
	f.Rescan(t)
	f.Tick(t)
	if f.H.Server.PR.PROpenBlock(epicRoot) == "" {
		t.Fatal("no reason kept for the failed open")
	}
	f.GH.Update(func(s *ghfake.State) { s.LoggedOut = false })
	f.Tick(t)
	if creates(f) != 1 {
		t.Errorf("pr create calls = %d, want 1", creates(f))
	}
	if got := f.H.Server.PR.PROpenBlock(epicRoot); got != "" {
		t.Errorf("reason = %q after the draft opened", got)
	}
}
