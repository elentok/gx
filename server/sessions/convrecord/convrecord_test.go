package convrecord_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/transcript"
)

type fakeHost struct{ claude, codex string }

func (h fakeHost) EnvHome() (string, error)   { return h.claude, nil }
func (h fakeHost) CodexHome() (string, error) { return h.codex, nil }
func (h fakeHost) OnMapEpic(string) bool      { return false }

func TestRecord_MarkerOnlyOnTicketlessRecord(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.DiscardHandler), Host: fakeHost{}}
	s := convrecord.Session{ID: "s1", Dir: "/d", Harness: "claude", ConversationID: "c1", Name: "n", Flow: "design", Initiative: "i", InitiativeStep: "st"}

	rec.Record(s)
	got, err := conversations.Read(root, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "n" || got.Flow != "design" || got.Initiative != "i" || got.InitiativeStep != "st" || got.Kind != conversations.KindSession {
		t.Errorf("ticketless record = %+v, want session fields and the marker", got)
	}

	s.Ticket = "p:e/01"
	rec.Record(s)
	got, _ = conversations.Read(root, "c1")
	if got.Kind != "" || got.Ticket != "p:e/01" || got.Name != "n" {
		t.Errorf("ticketed record = %+v, want session fields, the ticket and no marker", got)
	}

	s2 := convrecord.Session{ID: "s2", ConversationID: "c2", Ticket: "p:e/02", Name: "m"}
	rec.Record(s2)
	if got, _ := conversations.Read(root, "c2"); got.Kind != "" || got.Name != "m" {
		t.Errorf("record born with a ticket = %+v, want no marker", got)
	}

	rec.Record(convrecord.Session{ID: "s3", Name: "x"})
	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		t.Errorf("%d files written, want 2 (none for an empty conversation id)", len(entries))
	}
}

func TestClose_LogsAFailedWrite(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.NewTextHandler(&logs, nil)), Host: fakeHost{}}

	rec.Close(convrecord.Session{ID: "s1", ConversationID: "c1"}, conversations.Closed{PlainChat: true})

	if !strings.Contains(logs.String(), "record conversation") {
		t.Errorf("log = %q, want the failed write", logs.String())
	}
}

func TestRecord_LeavesOldUnmarkedRecordsUntouched(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old := filepath.Join(root, "old.json")
	// Written before the session marker existed: no kind, no ticket.
	const body = `{"id":"old","name":"legacy","dir":"/d"}` + "\n"
	if err := os.WriteFile(old, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.DiscardHandler), Host: fakeHost{}}

	rec.Record(convrecord.Session{ID: "s1", Dir: "/d", Harness: "claude", ConversationID: "new", Name: "n"})
	rec.Record(convrecord.Session{ID: "s2", Dir: "/d", Harness: "claude", ConversationID: "new2", Ticket: "p:e/01"})

	got, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Errorf("old record changed to %q; want it byte-for-byte unchanged", got)
	}
}

func TestSweepDesignCounts_SkipsMarkedRecords(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	codexHome := t.TempDir()
	var logs bytes.Buffer
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.NewTextHandler(&logs, nil)), Host: fakeHost{claude: t.TempDir(), codex: codexHome}}

	// Both records have a Design flag; only the unmarked one may be counted.
	for _, c := range []conversations.Record{
		{ID: "c1", Dir: "/work/dir", Harness: string(agent.AgentCodex), Ticket: "p:map", Design: true},
		{ID: "cm", Dir: "/work/dir", Harness: string(agent.AgentCodex), Design: true, Kind: conversations.KindSession},
	} {
		if err := conversations.Save(root, c); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(codexHome, "sessions", "2026", "01", "02")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"c1", "cm"} {
		round := `{"timestamp":"2026-01-02T03:04:00Z","type":"session_meta","payload":{"id":"` + id + `","cwd":"/work/dir"}}` + "\n" +
			`{"timestamp":"2026-01-02T03:04:05Z","ordinal":3,"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"❓ **Q1** - **Alpha**: one two"}]}}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "rollout-2026-01-02T03-04-05-"+id+".jsonl"), []byte(round), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rec.SweepDesignCounts()

	if got, err := conversations.Read(root, "c1"); err != nil || len(got.Grilling) != 1 {
		t.Errorf("unmarked record = %+v, %v; want one counted round", got, err)
	}
	if got, err := conversations.Read(root, "cm"); err != nil || got.Grilling != nil {
		t.Errorf("marked record = %+v, %v; want no counts", got, err)
	}
	if logs.Len() != 0 {
		t.Errorf("sweep logged %q, want nothing", logs.String())
	}
}

func TestSaveTotals_TranscriptUnderAnotherProjectFolder(t *testing.T) {
	t.Parallel()
	claudeHome := t.TempDir()
	root := t.TempDir()
	s := convrecord.Session{ID: "s1", Dir: "/moved", Ticket: "p:epic/01", ConversationID: "c1"}
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.DiscardHandler), Host: fakeHost{claude: claudeHome}}
	rec.Record(s)

	path := transcript.PathIn(claudeHome, "/first", "c1")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","timestamp":"2026-01-02T03:04:05Z","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5}}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	rec.SaveTotals(s, s.ConversationID)
	got, err := conversations.Read(root, s.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals == nil || got.Totals.TotalTokens != 15 {
		t.Errorf("Totals = %+v, want 15 tokens", got.Totals)
	}
}

func TestSaveTotals_CodexDesignSavesGrillingCounts(t *testing.T) {
	t.Parallel()
	codexHome := t.TempDir()
	root := t.TempDir()
	s := convrecord.Session{ID: "s1", Dir: "/work/dir", Harness: string(agent.AgentCodex), Ticket: "p:map", ConversationID: "c1", Design: true}
	rec := &convrecord.Recorder{Dir: root, Log: slog.New(slog.DiscardHandler), Host: fakeHost{claude: t.TempDir(), codex: codexHome}}
	rec.Record(s)

	dir := filepath.Join(codexHome, "sessions", "2026", "01", "02")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The totals read comes first and needs the rollout's own meta and token lines.
	round := `{"timestamp":"2026-01-02T03:04:00Z","type":"session_meta","payload":{"id":"c1","cwd":"/work/dir"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":10},"last_token_usage":{"input_tokens":10}}}}` + "\n" +
		`{"timestamp":"2026-01-02T03:04:05Z","ordinal":3,"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"❓ **Q1** - **Alpha**: one two"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "rollout-2026-01-02T03-04-05-c1.jsonl"), []byte(round), 0o644); err != nil {
		t.Fatal(err)
	}

	rec.SaveTotals(s, s.ConversationID)
	got, err := conversations.Read(root, s.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Design || len(got.Grilling) != 1 || got.Grilling[0].MessageID != "o3" {
		t.Errorf("record = %+v; want the Design flag and one counted round", got)
	}
}
