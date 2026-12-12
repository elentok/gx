package ticketsmigrate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// ledgerCmdFixture is a store project with one old session on 2026-01-01 and
// 2026-01-02, under this test's own HOME and state dir.
func ledgerCmdFixture(t *testing.T) (dirs config.Dirs, root, state string) {
	t.Helper()
	dirs = config.DirsFrom(cmdtest.EnvFor(t))
	root = filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "project.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	home, err := dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	path := transcript.PathIn(home, "/work/loose", "loose")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// Lines without a request id and a message id are not Claude responses.
	turn := func(ts string, in int) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req-%d","message":{"id":"msg-%d","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":0}}}`+"\n", ts, in, in, in)
	}
	data := turn("2026-01-01T12:00:00Z", 500) + turn("2026-01-02T12:00:00Z", 700)
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if state, err = dirs.StateDir(); err != nil {
		t.Fatal(err)
	}
	return dirs, root, state
}

func ledgerCmdDayTokens(t *testing.T, state, day string) int64 {
	t.Helper()
	st := openSpend(t, state)
	defer st.Close()
	sums, err := st.SumDay(day)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, g := range sums {
		total += g.Input + g.CacheWrite + g.CacheRead + g.Output
	}
	return total
}

func openSpend(t *testing.T, state string) *spendstore.Store {
	t.Helper()
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// ledgerCmdSnapshot is every Jan 1 and Jan 2 group sum in the spend store.
func ledgerCmdSnapshot(t *testing.T, state string) []spendstore.GroupSum {
	t.Helper()
	st := openSpend(t, state)
	defer st.Close()
	var all []spendstore.GroupSum
	for _, day := range []string{"2026-01-01", "2026-01-02"} {
		sums, err := st.SumDay(day)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, sums...)
	}
	return all
}

func TestMigrateLedger_RebuildsThenRerunChangesNothing(t *testing.T) {
	dirs, root, state := ledgerCmdFixture(t)
	var out bytes.Buffer
	if err := runTicketsMigrate(dirs, root, false, &out); err != nil {
		t.Fatalf("run: %v\n%s", err, out.String())
	}
	if got := ledgerCmdDayTokens(t, state, "2026-01-01"); got != 500 {
		t.Errorf("Jan 1 tokens = %d, want 500", got)
	}
	before := ledgerCmdSnapshot(t, state)
	if err := runTicketsMigrate(dirs, root, false, &out); err != nil {
		t.Fatal(err)
	}
	if after := ledgerCmdSnapshot(t, state); !reflect.DeepEqual(before, after) {
		t.Errorf("rerun changed the ledger:\n%+v\n%+v", before, after)
	}
}

func TestMigrateLedger_SkipsDaysTheLivePollWrote(t *testing.T) {
	dirs, root, state := ledgerCmdFixture(t)
	// A response the live collector saved with more output than the transcript
	// copy is more complete, so the backfill leaves it alone.
	st := openSpend(t, state)
	live := spendstore.Record{ID: "req-700/msg-700", Harness: spendstore.HarnessClaude, At: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), Day: "2026-01-02", Project: "proj", Group: "Queue", Input: 7, Output: 9, Dollars: 0.5}
	if err := st.Upsert(live); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runTicketsMigrate(dirs, root, false, &out); err != nil {
		t.Fatal(err)
	}
	if got := ledgerCmdDayTokens(t, state, "2026-01-02"); got != 16 {
		t.Errorf("live day tokens = %d, want 16 (untouched)", got)
	}
	if got := ledgerCmdDayTokens(t, state, "2026-01-01"); got != 500 {
		t.Errorf("Jan 1 tokens = %d, want 500", got)
	}
}

func TestMigrateLedger_DryRunWritesNothingAndPrintsSummary(t *testing.T) {
	dirs, root, state := ledgerCmdFixture(t)
	var out bytes.Buffer
	if err := runTicketsMigrate(dirs, root, true, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, tokenledger.ClaudeFileName)); !os.IsNotExist(err) {
		t.Errorf("dry run wrote the usage store: %v", err)
	}
	if !strings.Contains(out.String(), "2 Claude responses would be written") {
		t.Errorf("output lacks the summary:\n%s", out.String())
	}
}

func TestMigrateLedger_FailureReturnsError(t *testing.T) {
	dirs, root, _ := ledgerCmdFixture(t)
	home, _ := dirs.Home()
	// A file where the Codex home should be makes the transcript scan fail.
	if err := os.WriteFile(filepath.Join(home, ".codex"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runTicketsMigrate(dirs, root, false, &out); err == nil {
		t.Fatalf("want an error, got output:\n%s", out.String())
	}
}
