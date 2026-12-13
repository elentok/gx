package migrations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

// writeCodexRollout stores a finished Codex rollout with one model request.
func writeCodexRollout(t *testing.T, env Env, id string) {
	t.Helper()
	dir := filepath.Join(env.Dirs.CodexHome(), "sessions", "2026", "01", "01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ts := "2026-01-01T12:00:00Z"
	lines := fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":%q,"cwd":"/work"}}`+"\n"+
		`{"timestamp":%q,"type":"turn_context","payload":{"model":"gpt-5"}}`+"\n"+
		`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
		`"total_token_usage":{"input_tokens":100,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":10,"total_tokens":110},`+
		`"last_token_usage":{"input_tokens":100,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":10,"total_tokens":110}}}}`+"\n",
		ts, id, ts, ts)
	if err := os.WriteFile(filepath.Join(dir, "rollout-"+id+".jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
}

// codexSessionRecord makes cx1 a Codex session of queue ticket 01.
func codexSessionRecord(t *testing.T, env Env, id string) {
	t.Helper()
	dir, err := conversations.DirIn(env.Dirs)
	if err != nil {
		t.Fatal(err)
	}
	if err := conversations.Save(dir, conversations.Record{ID: id, Harness: "codex", Ticket: "proj:queued/01"}); err != nil {
		t.Fatal(err)
	}
}

func codexGroupOf(t *testing.T, state, id string) string {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	group, _, ok, err := st.RootGroup(id)
	if err != nil || !ok {
		t.Fatalf("root %s stored = %v, err %v", id, ok, err)
	}
	return group
}

func TestCodexImport_PastQueueRolloutReadsItsGroupFromEvidence(t *testing.T) {
	env, state := ledgerFixture(t)
	writeCodexRollout(t, env, "cx1")
	writeCodexRollout(t, env, "stranger")
	codexSessionRecord(t, env, "cx1")
	// cx1 is the session of queued/01, which names q1; add it to the ticket.
	root := env.Root
	if err := os.WriteFile(filepath.Join(root, "queued/issues/01-a.md"),
		[]byte("---\nid: \"01\"\nstatus: done\ntype: implement\nsession_ids: [q1, cx1]\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	if got := codexGroupOf(t, state, "cx1"); got != tokenledger.GroupQueueImplement {
		t.Fatalf("cx1 group = %q, want %q", got, tokenledger.GroupQueueImplement)
	}
	if got := codexGroupOf(t, state, "stranger"); got != tokenledger.GroupOther {
		t.Fatalf("stranger group = %q, want Other", got)
	}
}

func TestCodexImport_MarkerWaitsForTheCodexFill(t *testing.T) {
	env, state := ledgerFixture(t)
	fillCodexRollouts = func(string, *spendstore.Store, *time.Location, map[string]string, spendcollect.ProjectEvidence) error {
		return errors.New("codex fill failed")
	}
	t.Cleanup(func() { fillCodexRollouts = spendcollect.FillCodex })
	if err := runSpendImport(t, env); err == nil {
		t.Fatal("import succeeded, want the Codex fill error")
	}
	if _, err := os.Stat(filepath.Join(state, spendDoneFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker after a failed Codex fill: err = %v, want not exist", err)
	}
}
