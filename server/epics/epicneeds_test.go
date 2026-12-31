package epics_test

import (
	"context"
	"encoding/json"
	"github.com/elentok/gx/server/servertest/rigs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/servertest"
)

// writeQuestionLog writes a ticket log holding one open question asked at ts.
func writeQuestionLog(t *testing.T, store, epic, file, ts, summary string) {
	t.Helper()
	line := `{"seq":1,"ts":"` + ts + `","type":"pause.question","by":"agent","summary":"` + summary + `"}` + "\n"
	if err := os.WriteFile(filepath.Join(store, "proj", epic, "issues", file), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEpicList_DirtyTrunkCardHasBothActions(t *testing.T) {
	t.Parallel()
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "dirty", "---\nstatus: open\ncompleted_at: 2026-01-01T11:00:00Z\nland_block_kind: dirty-trunk\nland_block_reason: uncommitted changes on main clash with a.txt\n---\n", done)
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	var row wire.EpicListRow
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		if r.Address == "proj:dirty" {
			row = r
		}
	}
	want := []wire.CardAction{
		{Kind: wire.CardActionStashMerge, Label: "Stash, merge and restore", Target: "proj:dirty"},
		{Kind: wire.CardActionMerge, Label: "Merge again", Target: "proj:dirty"},
	}
	if row.Reason != "Trunk has local changes" || !slices.Equal(row.Actions, want) {
		t.Errorf("dirty row = reason %q actions %v, want both actions (%s)", row.Reason, row.Actions, body)
	}
}

func TestEpicList_BlockedPullRequestOffersRetryRebase(t *testing.T) {
	t.Parallel()
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "stuck", "---\nstatus: open\ncompleted_at: 2026-01-01T11:00:00Z\nland_block_kind: needs-rebase\nland_block_reason: needs rebase\npr_number: 412\npr_url: https://github.com/o/r/pull/412\n---\n", done)
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	var labels []string
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		for _, a := range r.Actions {
			if a.Kind == wire.CardActionMerge {
				labels = append(labels, a.Label)
			}
		}
	}
	if !slices.Equal(labels, []string{"Retry rebase"}) {
		t.Errorf("card merge labels = %v (%s)", labels, body)
	}
	_, d, body := rigs.GetEpicDetail(t, h, base, "proj:stuck")
	if got := d.ActionInfo[wire.ActionMerge].Label; got != "Retry rebase" {
		t.Errorf("detail merge label = %q (%s)", got, body)
	}
}

func TestEpicList_DirtyTrunkBlockEndsWithAPullRequest(t *testing.T) {
	t.Parallel()
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	url := "https://github.com/o/r/pull/412"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "dirty", "---\nstatus: open\ncompleted_at: 2026-01-01T11:00:00Z\nland_block_kind: dirty-trunk\nland_block_reason: uncommitted changes on main clash with a.txt\npr_number: 412\npr_url: "+url+"\n---\n", done)
	})
	want := []wire.CardAction{
		{Kind: wire.CardActionMarkMerged, Label: "Mark as merged", Target: "proj:dirty"},
		{Kind: wire.CardActionOpenPR, Label: "Open on GitHub", Target: "proj:dirty", Link: url},
	}

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	var row wire.EpicListRow
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		if r.Address == "proj:dirty" {
			row = r
		}
	}
	if row.State != wire.EpicListPROpen || !slices.Equal(row.Actions, want) {
		t.Errorf("row = state %q actions %v, want PR open with only the PR buttons (%s)", row.State, row.Actions, body)
	}

	_, d, body := rigs.GetEpicDetail(t, h, base, "proj:dirty")
	if d.State != wire.EpicStatePROpen || d.MergeBlockKind != "" || len(d.Actions) != 0 || !slices.Equal(d.PRActions, want[:1]) {
		t.Errorf("detail = state %q kind %q actions %v pr actions %v, want PR open (%s)", d.State, d.MergeBlockKind, d.Actions, d.PRActions, body)
	}
}

func TestEpicList_PRTrunkCardsShowTheirButtons(t *testing.T) {
	t.Parallel()
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	block := func(kind string) string {
		return "---\nstatus: open\ncompleted_at: 2026-01-01T11:00:00Z\nland_block_kind: " + kind + "\nland_block_reason: \"PR #412 merged on GitHub, but local main cannot fast-forward\"\n---\n"
	}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "dirty", block("pr-dirty-trunk"), done)
		rigs.WriteEpicFiles(t, store, "withpr", strings.Replace(block("pr-dirty-trunk"), "status: open\n", "status: open\npr_number: 412\npr_url: https://github.com/o/r/pull/412\n", 1), done)
		rigs.WriteEpicFiles(t, store, "update", block("pr-trunk-update"), done)
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	rows := map[string]wire.EpicListRow{}
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		rows[r.Address] = r
	}
	dirty, update := rows["proj:dirty"], rows["proj:update"]
	if dirty.Reason != "Trunk has local changes" || len(dirty.Actions) != 2 || dirty.Actions[0].Kind != wire.CardActionStashMerge {
		t.Errorf("pr-dirty-trunk row = reason %q actions %v", dirty.Reason, dirty.Actions)
	}
	if withPR := rows["proj:withpr"]; len(withPR.Actions) == 0 || withPR.Actions[0].Kind != wire.CardActionStashMerge {
		t.Errorf("pr-dirty-trunk row with a PR number = actions %v, want stash-merge", withPR.Actions)
	}
	if !strings.HasPrefix(update.Reason, "PR #412 merged") || len(update.Actions) != 1 || update.Actions[0].Kind != wire.CardActionMerge {
		t.Errorf("pr-trunk-update row = reason %q actions %v", update.Reason, update.Actions)
	}
}

func TestEpicList_NeedsYouReasons(t *testing.T) {
	t.Parallel()
	loop := "---\nstatus: open\ncreated_at: 2026-01-01T10:00:00Z\n---\n"
	asking := map[string]string{"01-a.md": rigs.IssueMD("01", "paused", "pause_reason: self-reported\n", "A")}
	repair := map[string]string{"01-a.md": rigs.IssueMD("01", "paused", "pause_reason: zero-commit\n", "A")}
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	cycle := map[string]string{
		"01-a.md": rigs.IssueMD("01", "cancelled", "", "A"),
		"02-b.md": rigs.IssueMD("02", "open", "parent: \"01\"\n", "B"),
	}
	ready := map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")}
	realCycle := map[string]string{
		"01-a.md": rigs.IssueMD("01", "open", "blocked_by: [\"02\"]\n", "A"),
		"02-b.md": rigs.IssueMD("02", "open", "blocked_by: [\"01\"]\n", "B"),
	}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "asking", loop, asking)
		writeQuestionLog(t, store, "asking", "01-a.jsonl", "2026-03-01T10:00:00Z", "Which store?")
		rigs.WriteEpicFiles(t, store, "repair", loop, repair)
		rigs.WriteEpicFiles(t, store, "cycle", loop, cycle)
		rigs.WriteEpicFiles(t, store, "realcycle", loop, realCycle)
		rigs.WriteEpicFiles(t, store, "waiter", "---\nstatus: open\ncreated_at: 2026-01-01T10:00:00Z\nblocked_by: [ready]\n---\n", ready)
		rigs.WriteEpicFiles(t, store, "blocked", "---\nstatus: open\ncompleted_at: 2026-01-01T11:00:00Z\nland_block_kind: self-reported\nland_block_reason: conflict\n---\n", done)
		rigs.WriteEpicFiles(t, store, "awaiting", loop, done)
		rigs.WriteEpicFiles(t, store, "ready", loop, map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")})
		rigs.WriteProjectEpic(t, store, "auto", "awaiting", loop, done)
		rigs.WriteProjectEpic(t, store, "auto", "held", "---\nstatus: open\nauto_merge: false\n---\n", done)
		if err := servertest.WriteProjectRepo(store, "auto", t.TempDir(), `,"auto-ff-merge":true`); err != nil {
			t.Fatal(err)
		}
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	got := map[string]wire.EpicListRow{}
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		got[r.Address] = r
	}

	want := map[string]struct {
		section wire.CardSection
		pill    string
		reason  string
		action  wire.CardAction
	}{
		"proj:asking": {wire.SectionNeedsYou, "Question", "01 A: Which store?",
			wire.CardAction{Kind: wire.CardActionAnswer, Label: "Answer", Target: "proj:asking/01"}},
		"proj:repair": {wire.SectionNeedsYou, "Paused", "01 A: ",
			wire.CardAction{Kind: wire.CardActionOpenTicket, Label: "Open ticket", Target: "proj:repair/01"}},
		"proj:cycle": {wire.SectionNeedsYou, "Deadlocked", "proj:cycle/02 waits on proj:cycle/01",
			wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: "proj:cycle"}},
		"proj:realcycle": {wire.SectionNeedsYou, "Deadlocked", " waits on ",
			wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: "proj:realcycle"}},
		"proj:blocked": {wire.SectionNeedsYou, "Merge blocked", "conflict",
			wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: "proj:blocked"}},
		"proj:awaiting": {wire.SectionNeedsYou, "Awaiting merge", "Auto-merge is off for proj",
			wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: "proj:awaiting"}},
		"auto:awaiting": {wire.SectionImplementing, "", "", wire.CardAction{}},
		"auto:held": {wire.SectionNeedsYou, "Awaiting merge", "Auto-merge is off for this epic",
			wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: "auto:held"}},
		"proj:ready": {wire.SectionReadyToQueue, "", "", wire.CardAction{}},
	}
	for addr, w := range want {
		r, ok := got[addr]
		if !ok {
			t.Errorf("%s is missing from %s", addr, body)
			continue
		}
		if r.Section != w.section || r.StatePill != w.pill || !strings.Contains(r.Reason, w.reason) || (w.pill != "" && r.Reason == "") {
			t.Errorf("%s = section %q pill %q reason %q, want %q %q containing %q", addr, r.Section, r.StatePill, r.Reason, w.section, w.pill, w.reason)
		}
		// The main action comes first; Create PR may follow it.
		if w.pill != "" && (len(r.Actions) == 0 || r.Actions[0] != w.action) {
			t.Errorf("%s actions = %v, want [%v ...]", addr, r.Actions, w.action)
		}
	}
	if r, ok := got["proj:waiter"]; !ok || r.Section == wire.SectionNeedsYou || r.StatePill != "" || r.State == wire.EpicListPaused {
		t.Errorf("proj:waiter = %+v, want no Needs-you card and not paused", r)
	}
	if r := got["proj:asking"]; r.WaitingSince.Format("2006-01-02") != "2026-03-01" {
		t.Errorf("asking waits since %v, want the question time", r.WaitingSince)
	}
	if r := got["proj:blocked"]; r.WaitingSince.Format("2006-01-02") != "2026-01-01" {
		t.Errorf("blocked waits since %v, want completed_at", r.WaitingSince)
	}
}

func TestEpicList_NeedsYouSortsOldestWaitFirst(t *testing.T) {
	t.Parallel()
	loop := "---\nstatus: open\ncreated_at: 2026-01-01T10:00:00Z\n---\n"
	ask := map[string]string{"01-a.md": rigs.IssueMD("01", "paused", "pause_reason: self-reported\n", "A")}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		for epic, ts := range map[string]string{
			"middle": "2026-02-01T10:00:00Z", "newest": "2026-03-01T10:00:00Z", "oldest": "2026-01-01T10:00:00Z",
		} {
			rigs.WriteEpicFiles(t, store, epic, loop, ask)
			writeQuestionLog(t, store, epic, "01-a.jsonl", ts, "q")
		}
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	var names []string
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		if r.Section == wire.SectionNeedsYou {
			names = append(names, r.Name)
		}
	}
	if want := []string{"oldest", "middle", "newest"}; !slices.Equal(names, want) {
		t.Errorf("needs-you order = %v, want %v", names, want)
	}
}

func TestEpicList_SeveralWaitingTicketsNameTheOldest(t *testing.T) {
	t.Parallel()
	loop := "---\nstatus: open\ncreated_at: 2026-01-01T10:00:00Z\n---\n"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "many", loop, map[string]string{
			"01-a.md": rigs.IssueMD("01", "paused", "pause_reason: self-reported\n", "A"),
			"02-b.md": rigs.IssueMD("02", "paused", "pause_reason: self-reported\n", "B"),
		})

		writeQuestionLog(t, store, "many", "01-a.jsonl", "2026-03-01T10:00:00Z", "later")
		writeQuestionLog(t, store, "many", "02-b.jsonl", "2026-02-01T10:00:00Z", "earlier")
	})

	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	rows := rigs.GetEpicList(t, code, body).Epics
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.Reason != "02 B: earlier (+1 more)" || len(r.Actions) != 1 || r.Actions[0].Target != "proj:many/02" {
		t.Errorf("row = reason %q actions %v, want the 02 question with one more", r.Reason, r.Actions)
	}
}

func TestEpicList_PermissionWaitingIsNeedsYou(t *testing.T) {
	t.Parallel()
	h, _ := startBlockedClaimed(t, &agentrunner.Pending{
		ID: "req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`), Description: "List files",
	})
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The server learns of the pending request on its own poll, so the row
	// reads "implementing" until then.
	var r wire.EpicListRow
	waitFor(t, func() bool {
		code, body := servertest.WebDo(t, h, http.MethodGet, hs.WebURL+"/v1/epics")
		r = wire.EpicListRow{}
		for _, row := range rigs.GetEpicList(t, code, body).Epics {
			if row.Address == "proj:epic-a" {
				r = row
			}
		}
		return r.StatePill == "Permission"
	})
	want := wire.CardAction{Kind: wire.CardActionAnswer, Label: "Answer", Target: answerAddr}
	if r.Section != wire.SectionNeedsYou || r.StatePill != "Permission" || !strings.Contains(r.Reason, "List files") || !slices.Equal(r.Actions, []wire.CardAction{want}) {
		t.Errorf("row = section %q pill %q reason %q actions %v", r.Section, r.StatePill, r.Reason, r.Actions)
	}
}
