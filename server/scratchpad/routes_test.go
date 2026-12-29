package scratchpad_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

type web struct {
	h    *servertest.Harness
	base string
}

func start(t *testing.T) web {
	t.Helper()
	h, url := servertest.StartWeb(t)
	return web{h: h, base: servertest.WebBase(url)}
}

func (w web) post(t *testing.T, verb string, body any) (int, ops.ScratchpadResult) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	status, out := servertest.WebPostJSON(t, w.base+"/v1/scratchpad/"+verb, string(raw),
		servertest.Login(t, w.h.StateDir, w.base), "", servertest.JSONPost(w.base))
	var res ops.ScratchpadResult
	if status == http.StatusOK {
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("%s body %q: %v", verb, out, err)
		}
	}
	return status, res
}

func (w web) read(t *testing.T) ops.Scratchpad {
	t.Helper()
	status, res := w.post(t, "read", struct{}{})
	if status != http.StatusOK || res.Pad == nil {
		t.Fatalf("read = %d %+v", status, res)
	}
	return *res.Pad
}

func (w web) save(t *testing.T, text string, revision int) ops.ScratchpadResult {
	t.Helper()
	status, res := w.post(t, "save", ops.ScratchpadSaveRequest{Text: text, Revision: revision})
	if status != http.StatusOK {
		t.Fatalf("save = %d %+v", status, res)
	}
	return res
}

func (w web) file() string {
	return filepath.Join(w.h.StateDir, "scratchpad", "scratchpad.json")
}

func (w web) fileBytes(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(w.file())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// padEvents runs act and counts the scratchpad-changed events it caused.
func (w web) padEvents(t *testing.T, act func()) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	snap, err := w.h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := w.h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	act()
	// The new workspace's event is published after any event act caused.
	if _, err := w.h.Client.Admin.CreateWorkspace(ctx, "after"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for {
		select {
		case ev := <-evs:
			switch ev.Type {
			case wire.EventScratchpadChanged:
				n++
			case wire.EventWorkspacesChanged:
				return n
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestRead_FirstReadIsEmptyAtRevisionZero(t *testing.T) {
	t.Parallel()
	w := start(t)
	if got := w.read(t); got != (ops.Scratchpad{}) {
		t.Errorf("read = %+v, want empty at revision 0", got)
	}
}

func TestSave_ReadGivesTheTextExactlyAsSent(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"blank lines and indent": "\n\n!not a command\n  indented\n\n\n",
		"one MiB":                "!" + strings.Repeat("a", 1<<20-1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			if res := w.save(t, text, 0); res.Refused || res.Pad == nil || res.Pad.Revision != 1 {
				t.Fatalf("save refused=%v reason=%q", res.Refused, res.Reason)
			}
			if got := w.read(t); got.Text != text || got.Revision != 1 {
				t.Errorf("read revision %d, %d bytes, want revision 1, %d bytes as sent", got.Revision, len(got.Text), len(text))
			}
		})
	}
}

func TestSave_PublishesScratchpadChanged(t *testing.T) {
	t.Parallel()
	w := start(t)
	n := w.padEvents(t, func() { w.save(t, "one", 0) })
	if n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}

func TestSave_StaleRevisionIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.save(t, "kept", 0)
	before := w.fileBytes(t)
	var res ops.ScratchpadResult
	n := w.padEvents(t, func() { res = w.save(t, "late", 0) })
	if !res.Refused || res.Reason != ops.ReasonDraftRevisionConflict {
		t.Errorf("save = %+v, want a revision conflict", res)
	}
	if res.Pad == nil || *res.Pad != (ops.Scratchpad{Text: "kept", Revision: 1}) {
		t.Errorf("refusal pad = %+v, want the stored one", res.Pad)
	}
	if after := w.fileBytes(t); after != before {
		t.Errorf("file = %q, want %q", after, before)
	}
	if n != 0 {
		t.Errorf("events = %d, want 0", n)
	}
}

func TestDamagedFile_ReadAndSaveFailAndLeaveItUnchanged(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{"damaged": `{"text":"half`, "empty": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			if err := os.MkdirAll(filepath.Dir(w.file()), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(w.file(), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			n := w.padEvents(t, func() {
				if status, _ := w.post(t, "read", struct{}{}); status != http.StatusInternalServerError {
					t.Errorf("read = %d, want 500", status)
				}
				if status, _ := w.post(t, "save", ops.ScratchpadSaveRequest{Text: "new"}); status != http.StatusInternalServerError {
					t.Errorf("save = %d, want 500", status)
				}
			})
			if got := w.fileBytes(t); got != content {
				t.Errorf("file = %q, want %q", got, content)
			}
			if n != 0 {
				t.Errorf("events = %d, want 0", n)
			}
			log, err := os.ReadFile(server.LogPath(w.h.StateDir))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(log), "scratchpad") {
				t.Errorf("server log does not name the scratchpad:\n%s", log)
			}
		})
	}
}
