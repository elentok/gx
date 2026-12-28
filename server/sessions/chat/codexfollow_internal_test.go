package chat

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

func TestRead_CodexParsesEachAppendedLineOnce(t *testing.T) {
	t.Parallel()
	f := newCodexFixture(t)
	c := claudeChat(f.src, t.TempDir())
	var parsed atomic.Int32
	c.reads.chatLine = func() { parsed.Add(1) }
	dir := t.TempDir()
	read := func(wantParsed int32, wantText string, wantOpen int) {
		t.Helper()
		snap, err := c.ReadSnapshot(f.path, harness.Codex, f.src.meta.Flow, dir)
		if err != nil {
			t.Fatal(err)
		}
		var text string
		if n := len(snap.Msgs); n > 0 {
			text = snap.Msgs[n-1].Text
		}
		if got := parsed.Load(); got != wantParsed || text != wantText || len(snap.InFlight) != wantOpen {
			t.Fatalf("parsed = %d, last text = %q, open calls = %d; want %d, %q, %d",
				got, text, len(snap.InFlight), wantParsed, wantText, wantOpen)
		}
	}

	lines := []string{
		`{"ordinal":0,"type":"event_msg","payload":{"type":"task_started"}}`,
		`{"ordinal":1,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}`,
	}
	writeLines(t, f.path, lines...)
	read(2, "hello", 0)

	lines = append(lines,
		`{"ordinal":2,"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"a","arguments":"{\"cmd\":\"one\"}"}}`,
		`{"ordinal":3,"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hi"}]}}`)
	writeLines(t, f.path, lines...)
	read(4, "hi", 1)

	// A line still being written is not parsed.
	unfinished := strings.Join(lines, "\n") + "\n" + `{"ordinal":4`
	if err := os.WriteFile(f.path, []byte(unfinished), 0o644); err != nil {
		t.Fatal(err)
	}
	read(4, "hi", 1)
}

// The cache stats the rollout before the load, so only a rollout that goes
// away in between reaches the loader.
func TestLoader_AMissingCodexRolloutIsAnEmptyChat(t *testing.T) {
	t.Parallel()
	followers := newFollowers(transcript.Images{Dir: t.TempDir()}, nil)
	snap, err := Loader(harness.Codex, FlowRef{}, false, followers)(filepath.Join(t.TempDir(), "gone.jsonl"))
	if err != nil || len(snap.Msgs) != 0 || snap.InFlight == nil || len(snap.InFlight) != 0 {
		t.Fatalf("snap = %+v, err = %v; want an empty chat with empty open calls", snap, err)
	}
}
