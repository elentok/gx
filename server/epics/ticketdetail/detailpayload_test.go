package ticketdetail_test

import (
	"encoding/json"
	"github.com/elentok/gx/server/servertest/rigs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
)

func fetchDetail(t *testing.T, h *servertest.Harness, base, address string) wire.TicketDetail {
	t.Helper()
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/tickets/detail?address="+address)
	if code != http.StatusOK {
		t.Fatalf("status %d: %s", code, body)
	}
	var d wire.TicketDetail
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return d
}

// withRepo gives the project a repo; findTicket refuses a project without one.
func withRepo(t *testing.T, store string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj","repo":"/x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func issueWithBody(id, status, extra, title, body string) string {
	return rigs.IssueMD(id, status, extra, title) + "\n" + body
}

func TestTicketDetail_Cancellable(t *testing.T) {
	t.Parallel()
	judge := func(id, status, extra string) string {
		return strings.Replace(rigs.IssueMD(id, status, extra, "Judge"), "type: implement", "type: judge", 1)
	}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "one-offs", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", "", "Open"),
			"02-b.md": rigs.IssueMD("02", "claimed", "", "Claimed"),
			"03-c.md": rigs.IssueMD("03", "draft", "", "Draft"),
			"04-d.md": rigs.IssueMD("04", "paused", "pause_reason: self-reported\n", "Paused"),
			"05-e.md": rigs.IssueMD("05", "done", "", "Done"),
			"06-f.md": rigs.IssueMD("06", "cancelled", "", "Cancelled"),
			"07-g.md": judge("07", "paused", "pause_reason: self-reported\n"),
			"08-h.md": "---\nid: \"08\"\nstatus: [\n---\n\n# Broken\n",
			"09-i.md": judge("09", "claimed", ""),
		})
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", "", "Epic ticket"),
		})
		withRepo(t, store)
	})

	for address, want := range map[string]bool{
		"proj:one-offs/01": true,
		"proj:one-offs/02": true,
		"proj:one-offs/03": true,
		"proj:one-offs/04": true,
		"proj:one-offs/05": false,
		"proj:one-offs/06": false,
		"proj:one-offs/07": false,
		"proj:one-offs/08": false,
		"proj:one-offs/09": true,
		"proj:work/01":     false,
	} {
		if got := fetchDetail(t, h, base, address).Cancellable; got != want {
			t.Errorf("%s: cancellable = %v, want %v", address, got, want)
		}
	}
}

func TestTicketDetail_LoopTicketPayload(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "", "Own blocker"),
			"02-b.md": rigs.IssueMD("02", "done", "", "The parent"),
			"03-c.md": issueWithBody("03", "done", "parent: \"02\"\nblocked_by: [\"01\", \"other/06\"]\n", "The ticket",
				"## Description\n\nDo it.\n\n## Comments\n\nA note.\n"),
			"04-d.md": rigs.IssueMD("04", "open", "parent: \"03\"\n", "A fork"),
		})

		rigs.WriteEpicFiles(t, store, "other", "---\nstatus: open\n---\n", map[string]string{
			"06-x.md": rigs.IssueMD("06", "claimed", "", "Cross blocker"),
		})

		withRepo(t, store)
	})

	d := fetchDetail(t, h, base, "proj:work/03")
	if d.Type != "implement" || d.Epic != "proj:work" || d.MapEpic {
		t.Fatalf("header = %q %q %v", d.Type, d.Epic, d.MapEpic)
	}
	for _, want := range []string{"## Description", "## Comments", "A note."} {
		if !strings.Contains(d.Body, want) {
			t.Fatalf("body lacks %q: %q", want, d.Body)
		}
	}
	want := []wire.RelatedTicket{
		{Relation: wire.RelationBlocker, Address: "proj:work/01", Linkable: true, Title: "Own blocker", Status: "done"},
		{Relation: wire.RelationBlocker, Address: "proj:other/06", Linkable: true, Title: "Cross blocker", Status: "claimed"},
		{Relation: wire.RelationParent, Address: "proj:work/02", Linkable: true, Title: "The parent", Status: "waiting-for-children"},
		{Relation: wire.RelationFork, Address: "proj:work/04", Linkable: true, Title: "A fork", Status: "open"},
	}
	if !slices.Equal(d.Related, want) {
		t.Fatalf("related = %+v, want %+v", d.Related, want)
	}
	if d.Stats == nil {
		t.Fatal("loop ticket has no stats")
	}
}

func TestTicketDetail_PausedTicketCarriesReason(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": issueWithBody("01", "paused", "pause_reason: merge-conflict\n", "A", "## Paused\n\nConflict in main.go.\n"),
		})

		withRepo(t, store)
	})

	d := fetchDetail(t, h, base, "proj:work/01")
	if d.PauseReason != "merge-conflict" || d.PauseLabel != "Merge conflict" || d.PauseText != "Conflict in main.go." {
		t.Fatalf("pause = %q %q %q", d.PauseReason, d.PauseLabel, d.PauseText)
	}
}

func TestTicketDetail_FollowedAddressIsReadOnly(t *testing.T) {
	t.Parallel()
	paused := func(extra string) map[string]string {
		return map[string]string{"01-a.md": issueWithBody("01", "paused", "pause_reason: merge-conflict\n"+extra, "A", "## Paused\n\nConflict.\n")}
	}
	var movedPath string
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", paused("original_address: proj:follow-ups/05\n"))
		rigs.WriteEpicFiles(t, store, ".archive/old", "---\nstatus: done\n---\n", paused(""))
		movedPath = filepath.Join(store, "proj", "work", "issues", "01-a.md")
		withRepo(t, store)
	})
	if d := fetchDetail(t, h, base, "proj:work/01"); len(d.Actions) == 0 {
		t.Fatal("the current address of a paused ticket has no actions")
	}
	for asked, want := range map[string]string{"proj:follow-ups/05": "proj:work/01", "proj:old/01": "proj:old/01"} {
		if d := fetchDetail(t, h, base, asked); d.Address != want || len(d.Actions) != 0 {
			t.Errorf("detail of %s = %s with actions %v, want %s with none", asked, d.Address, d.Actions, want)
		}
	}

	before, err := os.ReadFile(movedPath)
	if err != nil {
		t.Fatal(err)
	}
	cookie := servertest.Login(t, h.StateDir, servertest.WebBase(base))
	for _, route := range []string{"/v1/tickets/cancel", "/v1/tickets/resume", "/v1/queue/add"} {
		code, body := servertest.WebPostJSON(t, base+route, `{"address":"proj:follow-ups/05","state":"1:repair"}`, cookie, "", servertest.JSONPost(base))
		var res wire.QueueResult
		if err := json.Unmarshal([]byte(body), &res); err != nil {
			t.Fatalf("%s: status %d, body %q: %v", route, code, body, err)
		}
		if !res.Refused || res.Reason != wire.ReasonOldAddress || !strings.Contains(res.Message, "proj:work/01") {
			t.Errorf("%s = %+v, want an old-address refusal naming proj:work/01", route, res)
		}
	}
	if after, err := os.ReadFile(movedPath); err != nil || string(after) != string(before) {
		t.Errorf("the refused writes changed the ticket (err %v):\n%s", err, after)
	}
}

func TestTicketDetail_MapTicketHasNoStats(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "atlas", "---\nstatus: open\nkind: map\n---\n", map[string]string{
			"01-q.md": issueWithBody("01", "done", "", "Which way?", "## Resolution\n\nWest.\n\n## Question\n\nWhere to?\n"),
		})

		withRepo(t, store)
	})

	d := fetchDetail(t, h, base, "proj:atlas/01")
	if !d.MapEpic || d.Stats != nil {
		t.Fatalf("map = %v, stats = %+v", d.MapEpic, d.Stats)
	}
	if !strings.Contains(d.Body, "## Resolution") || !strings.Contains(d.Body, "## Question") {
		t.Fatalf("body = %q", d.Body)
	}
}

func TestTicketDetail_CostAndContextAppearOnceMerged(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "elapsed_time: 60\nactual_cost: 1.5\nactual_context_window: 90000\n", "Merged"),
			"02-b.md": rigs.IssueMD("02", "open", "", "Unmerged"),
		})

		withRepo(t, store)
	})

	merged := fetchDetail(t, h, base, "proj:work/01").Stats
	if merged == nil || merged.Elapsed != 60 || merged.Cost != 1.5 || merged.ContextWindow != 90000 {
		t.Fatalf("merged stats = %+v", merged)
	}
	open := fetchDetail(t, h, base, "proj:work/02").Stats
	if open == nil || open.Cost != 0 || open.ContextWindow != 0 {
		t.Fatalf("unmerged stats = %+v", open)
	}
}

func TestTicketDetail_LatestSummaryHasAgentAndGxEntries(t *testing.T) {
	t.Parallel()
	body := "## Iteration summaries\n\n" +
		"### old — 2026-11-07T10:00:00Z — agent\n\n- Did: first\n- Went wrong: x\n- Decisions: y\n- Left: z\n\n" +
		"### sess-2 — 2026-11-07T11:00:00Z — agent\n\n- Did: wired it\n- Went wrong: flaky fixture\n- Decisions: kept table\n- Left: docs\n- Overrun: read the whole spec\n\n" +
		"### sess-2 — 2026-11-07T11:05:00Z — gx\n\n- Did: resent continue once\n- Went wrong: none recorded\n- Decisions: none\n- Left: none\n"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": issueWithBody("01", "open", "", "A", body),
			"02-b.md": rigs.IssueMD("02", "open", "", "No summary"),
		})
		withRepo(t, store)
	})

	s := fetchDetail(t, h, base, "proj:work/01").LatestSummary
	if s == nil || s.Agent == nil || s.Gx == nil {
		t.Fatalf("latest summary = %+v", s)
	}
	if a := *s.Agent; a.SessionID != "sess-2" || a.Did != "wired it" || a.WentWrong != "flaky fixture" || a.Decisions != "kept table" || a.Left != "docs" {
		t.Errorf("agent entry = %+v", a)
	}
	if got := s.Agent.Overrun; got != "read the whole spec" {
		t.Errorf("agent overrun = %q, want the entry's Overrun bullet", got)
	}
	if g := *s.Gx; g.Did != "resent continue once" || g.Label != "gx" {
		t.Errorf("gx entry = %+v", g)
	}
	if d := fetchDetail(t, h, base, "proj:work/02"); d.LatestSummary != nil {
		t.Errorf("ticket without summaries has %+v", d.LatestSummary)
	}
}
