package epicflows_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	wiretw "github.com/elentok/gx/server/wire/ticketwriting"
	"github.com/elentok/gx/transcript"
)

func writeDrafts(t *testing.T, store, epic string) {
	t.Helper()
	dir := filepath.Join(store, "proj", epic, "drafts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"manifest.yaml": "- slug: first\n  type: implement\n  body: first.md\n- slug: second\n  type: implement\n  body: second.md\n",
		"first.md":      "body\n",
		"second.md":     "body\n",
		"manifest.progress.json": `{"tickets":[` +
			`{"slug":"second","title":"Second","writer":1,"state":"waiting"},` +
			`{"slug":"first","title":"First","writer":1,"state":"written"}]}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func ticketWritingOf(t *testing.T, h *servertest.Harness, base, epic string) *wiretw.TicketWriting {
	t.Helper()
	code, _, body := rigs.GetEpicDetail(t, h, base, "proj:"+epic)
	if code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", epic, code, body)
	}
	var d struct {
		TicketWriting *wiretw.TicketWriting `json:"ticket_writing"`
	}
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	return d.TicketWriting
}

func TestEpicDetail_TicketWritingSlices(t *testing.T) {
	t.Parallel()
	const entries = "  - slug: first\n    type: implement\n    body: first.md\n  - slug: second\n    type: implement\n    body: second.md\n"
	store := t.TempDir()
	design := func(name, slicesList, manifest string) {
		t.Helper()
		rigs.WriteEpicFiles(t, store, name, "---\nstatus: open\nkind: map\ndesign_step: create-tickets\n"+slicesList+"---\n", nil)
		writeDrafts(t, store, name)
		if manifest != "" {
			path := filepath.Join(store, "proj", name, "drafts", "manifest.yaml")
			if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	slice := func(epic string, issues map[string]string) {
		t.Helper()
		rigs.WriteEpicFiles(t, store, epic, "---\nstatus: draft\n---\n", issues)
	}
	first := rigs.IssueMD("01", "open", "", "First")

	design("big", "slices:\n  - epic: big-impl-1\n    branch: big-impl-1\n", "")
	slice("big-impl-1", map[string]string{"01-first.md": first, "02-second.md": rigs.IssueMD("02", "open", "", "Second")})

	design("two", "slices:\n  - epic: two-impl-1\n    branch: two-impl-1\n  - epic: two-impl-2\n    branch: two-impl-2\n",
		"slices:\n  - title: One\n    delivers: A.\n  - title: Two\n    delivers: B.\ntickets:\n"+
			"  - slug: first\n    type: implement\n    slice: 1\n    body: first.md\n"+
			"  - slug: second\n    type: implement\n    slice: 2\n    body: second.md\n")
	slice("two-impl-1", map[string]string{"01-first.md": first})
	slice("two-impl-2", map[string]string{"01-second.md": rigs.IssueMD("01", "open", "", "Second")})

	design("plan", "", "slices:\n  - epic: plan-impl-1\ntickets:\n"+entries)
	slice("plan-impl-1", map[string]string{"01-first.md": first})

	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	published := func(number, title, slice string) wiretw.DraftedTicket {
		return wiretw.DraftedTicket{Number: number, Title: title, State: wiretw.DraftStatePublished, Slice: slice}
	}
	for epic, want := range map[string][]wiretw.DraftedTicket{
		"big":  {published("01", "First", ""), published("02", "Second", "")},
		"two":  {published("01", "First", "proj:two-impl-1"), published("01", "Second", "proj:two-impl-2")},
		"plan": {published("01", "First", ""), {Number: "02", Title: "Second", State: wiretw.DraftStateWaiting}},
	} {
		got := ticketWritingOf(t, h, hs.WebURL, epic)
		if got == nil || len(got.Writers) != 1 {
			t.Errorf("%s: ticket writing = %+v", epic, got)
			continue
		}
		if rows := got.Writers[0].Tickets; !slices.Equal(rows, want) {
			t.Errorf("%s: rows = %+v, want %+v", epic, rows, want)
		}
		if wantCount := len(want); epic != "plan" && got.Published != wantCount {
			t.Errorf("%s: published = %d, want %d", epic, got.Published, wantCount)
		}
	}
}

func TestEpicDetail_TicketWriting(t *testing.T) {
	t.Parallel()
	const mapMD = "---\nstatus: open\nkind: map\ndesign_step: create-tickets\n---\n"
	store, claude, cwd := t.TempDir(), t.TempDir(), t.TempDir()
	for _, epic := range []string{"m", "m-pub", "m-bare"} {
		rigs.WriteEpicFiles(t, store, epic, mapMD, nil)
	}
	writeDrafts(t, store, "m")
	writeDrafts(t, store, "m-pub")
	rigs.WriteEpicFiles(t, store, "m-pub-impl", "---\nstatus: draft\n---\n", map[string]string{
		"07-first.md": rigs.IssueMD("07", "open", "", "First"),
	})
	h := servertest.StartWithStore(t, store, servertest.WithEnv("CLAUDE_CONFIG_DIR="+claude),
		func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	base := hs.WebURL

	if got := ticketWritingOf(t, h, base, "m-bare"); got != nil {
		t.Errorf("without a manifest = %+v", got)
	}

	published := ticketWritingOf(t, h, base, "m-pub")
	if published == nil || published.Published != 1 || published.Written != 1 || published.Total != 2 {
		t.Fatalf("published = %+v", published)
	}
	if got := published.Writers[0].Tickets[0]; got.Number != "07" || got.State != wiretw.DraftStatePublished {
		t.Errorf("published row = %+v", got)
	}
	// The progress view counts the tickets itself, so the step label drops its own count.
	if _, _, body := rigs.GetEpicDetail(t, h, base, "proj:m-pub"); !strings.Contains(body, `"label":"Create tickets"`) {
		t.Errorf("create-tickets step label has a suffix: %s", body)
	}

	// A Design session whose writer 1 is still running.
	const conv = "11111111-1111-1111-1111-111111111111"
	meta, err := json.Marshal(map[string]any{
		"id": "design", "harness": "claude", "project": "proj", "dir": cwd, "ticket": "proj:m/01",
		"flow": "design", "conversation_id": conv, "status": map[string]any{"state": "working"},
	})
	if err != nil {
		t.Fatal(err)
	}
	servertest.WriteTranscript(t, filepath.Join(h.SessionsDir, "design", "meta.json"), string(meta))
	parent := filepath.Join(claude, "projects", transcript.Slugify(cwd), conv+".jsonl")
	now := time.Now().UTC().Format(time.RFC3339)
	servertest.WriteTranscript(t, parent, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":"a1","name":"Agent","input":{"description":"writer 1","prompt":"p"}}]}}`, now))
	sub := filepath.Join(parent[:len(parent)-len(".jsonl")], "subagents")
	servertest.WriteTranscript(t, filepath.Join(sub, "agent-x.meta.json"), `{"toolUseId":"a1"}`)
	call := func(id, command string) string {
		return fmt.Sprintf(`{"isSidechain":true,"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":"Bash","input":{"command":%q}}]}}`, now, id, command)
	}
	child := filepath.Join(sub, "agent-x.jsonl")
	servertest.WriteTranscript(t, child, call("t1", "ls /one"))

	writer := func() wiretw.TicketWriter {
		t.Helper()
		got := ticketWritingOf(t, h, base, "m")
		if got == nil || len(got.Writers) != 1 || got.Total != 2 || got.Written != 1 {
			t.Fatalf("ticket writing = %+v", got)
		}
		return got.Writers[0]
	}
	w := writer()
	if w.Name != "writer 1" || w.State != wiretw.WriterStateRunning || w.SessionID != "design" || w.CallID != "a1" || w.CurrentCall != "ls /one" {
		t.Errorf("writer = %+v", w)
	}
	if len(w.Tickets) != 2 || w.Tickets[0].Number != "01" || w.Tickets[0].Title != "First" || w.Tickets[1].State != wiretw.DraftStateWaiting {
		t.Errorf("tickets = %+v", w.Tickets)
	}

	servertest.AppendLines(t, child,
		`{"isSidechain":true,"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"x"}]}}`,
		call("t2", "ls /two"))
	if got := writer().CurrentCall; got != "ls /two" {
		t.Errorf("after a new call, current call = %q", got)
	}
}
