package prflow_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

var webList = rigs.PRFlowOpts{Server: []func(*server.Config){func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }}}

// Large: a PR text stage could show wrong words or spinner, or land in Needs you; only the
// list response the server builds from the store's ticket files shows them together.
func TestList_PRTextStagesShowTheirWordsAndNeverNeedYou(t *testing.T) {
	f := rigs.StartPRFlow(t, webList)
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	id, _, err := prflow.StartPRText(f.EpicDir(), prflow.TextJob{Epic: "proj:epic-a"})
	if err != nil {
		t.Fatal(err)
	}
	path := ticketFile(t, f, id)
	open := servertest.ReadFile(t, path)
	stages := []struct {
		status, words string
		state         wire.EpicListState
		working       bool
	}{
		{"open", "Waiting to write PR text", wire.EpicListWritingPRText, false},
		{"claimed", "Writing PR text", wire.EpicListWritingPRText, true},
		{"done", "Opening PR", "opening-pr", true},
	}
	for _, s := range stages {
		raw := strings.Replace(open, "status: open", "status: "+s.status, 1)
		if s.status == "done" {
			raw = strings.TrimRight(raw, "\n") + "\n\n## Resolution\n\n" + goodText + "\n"
		}
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		f.Rescan(t)
		row := onlyRow(t, f)
		if row.State != s.state || row.StatusWords != s.words || row.Working != s.working {
			t.Errorf("%s: row = %s %q working=%v", s.status, row.State, row.StatusWords, row.Working)
		}
		assertNoNeedsYou(t, s.status, row)
	}
}

// Large: a failed open could keep spinning or land in Needs you; its reason lives in the
// running server, so only that server's list shows the row.
func TestList_FailedOpenStaysOpeningPRAndNeverNeedsYou(t *testing.T) {
	f := openRig(t, goodText, webList)
	hook := filepath.Join(f.Origin.Bare, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := open(t, f); out != prflow.OutcomeBlocked {
		t.Fatalf("outcome = %s", out)
	}
	f.Tick(t)
	f.Rescan(t)
	row := onlyRow(t, f)
	if row.State != "opening-pr" || row.StatusWords != "Could not open PR" || row.Working {
		t.Errorf("row = %s %q working=%v", row.State, row.StatusWords, row.Working)
	}
	assertNoNeedsYou(t, "failed open", row)
}

// Large: the card list is cached until an event, so only the running server shows
// that an open's outcome announces itself. Nothing may rescan or restart here.
func TestList_OpenOutcomeShowsOnTheNextReadWithNoOtherEvent(t *testing.T) {
	attempts := map[string]func(t *testing.T, f *rigs.PRFlow){
		"create PR":    func(t *testing.T, f *rigs.PRFlow) { createPR(t, f) },
		"watcher tick": func(t *testing.T, f *rigs.PRFlow) { f.Tick(t) },
	}
	for name, attempt := range attempts {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, goodText, webList)
			hook := filepath.Join(f.Origin.Bare, "hooks", "pre-receive")
			if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if row := onlyRow(t, f); row.StatusWords != "Opening PR" {
				t.Fatalf("before the attempt: %q", row.StatusWords)
			}
			attempt(t, f)
			if row := onlyRow(t, f); row.StatusWords != "Could not open PR" {
				t.Fatalf("after the failed open: %q", row.StatusWords)
			}
			if err := os.Remove(hook); err != nil {
				t.Fatal(err)
			}
			attempt(t, f)
			if row := onlyRow(t, f); row.StatusWords == "Could not open PR" {
				t.Errorf("after the open succeeded: %q", row.StatusWords)
			}
		})
	}
}

func onlyRow(t *testing.T, f *rigs.PRFlow) wire.EpicListRow {
	t.Helper()
	hs, err := f.H.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	code, body := servertest.WebDo(t, f.H, http.MethodGet, hs.WebURL+"/v1/epics")
	var list wire.EpicList
	if err := json.Unmarshal([]byte(body), &list); err != nil || code != http.StatusOK || len(list.Epics) != 1 {
		t.Fatalf("list = %d %s (%v)", code, body, err)
	}
	return list.Epics[0]
}

// assertNoNeedsYou checks the row fields the web draws the Needs you pill and the
// amber ring from, and that it offers no Create PR.
func assertNoNeedsYou(t *testing.T, label string, row wire.EpicListRow) {
	t.Helper()
	if row.Section != wire.SectionImplementing || row.StatePill != "" || !row.WaitingSince.IsZero() || row.RebaseState != "" {
		t.Errorf("%s: section=%s pill=%q waiting=%v rebase=%q", label, row.Section, row.StatePill, row.WaitingSince, row.RebaseState)
	}
	for _, a := range row.Actions {
		if a.Kind == wire.CardActionCreatePR {
			t.Errorf("%s: row offers Create PR", label)
		}
	}
}
