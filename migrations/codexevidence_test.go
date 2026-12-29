package migrations

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestCodexSpendEvidence_LogsAnUnreadableTicketStore(t *testing.T) {
	env, _ := ledgerFixture(t)
	codexSessionRecord(t, env, "cx1")
	ticket := []byte("---\nid: \"01\"\nstatus: done\ntype: implement\nsession_ids: [q1, cx1]\n---\nBody.\n")
	if err := os.WriteFile(env.Root+"/queued/issues/01-a.md", ticket, 0o644); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	unreadable := &evidenceRun{current: true, cache: &EvidenceCache{
		steps: map[string]string{}, slicesErr: errors.New("unreadable store"),
	}}

	groups, evidence := codexSpendEvidence(env.Dirs, []string{env.Root}, unreadable)

	if groups["cx1"] == "" {
		t.Errorf("groups = %v, want cx1", groups)
	}
	if len(evidence.Steps) != 0 {
		t.Errorf("steps = %v, want none", evidence.Steps)
	}
	got := logs.String()
	for _, want := range []string{"level=WARN", "Codex spend evidence", "next tick retries", "unreadable store"} {
		if !strings.Contains(got, want) {
			t.Errorf("log = %q, want %q in it", got, want)
		}
	}
}
