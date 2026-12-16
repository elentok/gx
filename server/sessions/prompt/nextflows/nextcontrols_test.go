package nextflows_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
)

// fx is a design session on a fake program with an input box, Idle.
type fx struct{ rigs.PromptFixture }

// longGrace is longer than any test wait, so no resend fires.
const longGrace = 30 * time.Second

func start(t *testing.T) fx {
	t.Helper()
	return fx{rigs.StartPromptSession(t, longGrace)}
}

func (f fx) webPost(t *testing.T, route string, body any) wire.SessionResult {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	_, out := servertest.WebPostJSON(t, f.Base+route, string(b), f.Ck, "", servertest.JSONPost(f.Base))
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%s = %s: %v", route, out, err)
	}
	return res
}

func (f fx) nextOp(t *testing.T, op string) wire.SessionResult {
	t.Helper()
	return f.webPost(t, "/v1/sessions/next-prompt", ops.NextPromptRequest{ID: f.ID, Op: op})
}

func (f fx) sendNext(t *testing.T, text string, ids ...string) {
	t.Helper()
	f.webPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.ID, Text: text, Images: ids, SendNext: true})
}

func (f fx) goWorking(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "working"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionWorking && !s.Status.Background
	})
}

func (f fx) storedNext(t *testing.T) map[string]any {
	t.Helper()
	next, _ := servertest.ReadMeta(t, f.H, f.ID)["next_prompt"].(map[string]any)
	return next
}

// holdNext marks the stored Next prompt held.
func (f fx) holdNext(t *testing.T) {
	t.Helper()
	path := filepath.Join(f.H.SessionsDir, f.ID, "meta.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	next, ok := meta["next_prompt"].(map[string]any)
	if !ok {
		t.Fatal("no Next prompt to hold")
	}
	next["held"] = true
	if data, err = json.Marshal(meta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// upload saves n images to the session and returns their ids and paths.
func (f fx) upload(t *testing.T, n int) (ids, paths []string) {
	t.Helper()
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 8)...)
	for range n {
		res, err := f.H.Client.Sessions.AddImage(f.Ctx, f.ID, png)
		if err != nil || res.Refused {
			t.Fatalf("upload = %+v, %v", res, err)
		}
		ids = append(ids, res.ID)
		paths = append(paths, filepath.Join(f.H.SessionsDir, f.ID, "images", res.Name))
	}
	return ids, paths
}

func (f fx) sent(t *testing.T) []drafthistory.Item {
	t.Helper()
	items, err := drafthistory.New(f.H.StateDir).List(drafthistory.Sent)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func (f fx) waitSent(t *testing.T, want int) []drafthistory.Item {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, fmt.Sprintf("%d sent entries", want), func() bool { return len(f.sent(t)) == want })
	return f.sent(t)
}

// heldAtIdle stores a held Next prompt and lets the session reach Idle, where
// the edge leaves a held prompt alone.
func (f fx) heldAtIdle(t *testing.T, text string) {
	t.Helper()
	f.goWorking(t)
	f.sendNext(t, text)
	f.holdNext(t)
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
}

func TestNextControls_EditReturnsTheDraftAndKeepsTheImages(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		f := start(t)
		ids, paths := f.upload(t, 2)
		f.goWorking(t)
		f.sendNext(t, "later", ids...)
		if held {
			f.holdNext(t)
		}
		res := f.nextOp(t, ops.NextOpEdit)
		if res.Refused || res.Next == nil || res.Next.Text != "later" || strings.Join(res.Next.Images, ",") != strings.Join(ids, ",") {
			t.Fatalf("edit (held=%v) = %+v", held, res)
		}
		if res.Session == nil || res.Session.Next != nil || f.storedNext(t) != nil {
			t.Errorf("Next prompt left after edit: %+v", res.Session)
		}
		for _, p := range paths {
			if _, err := os.Stat(p); err != nil {
				t.Errorf("image gone after edit: %v", err)
			}
		}
		if got := f.sent(t); len(got) != 0 {
			t.Errorf("sent entries = %d", len(got))
		}
	}
}

func TestNextControls_CancelRemovesTheDraftAndItsImages(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, paths := f.upload(t, 2)
	f.goWorking(t)
	f.sendNext(t, "later", ids...)
	if res := f.nextOp(t, ops.NextOpCancel); res.Refused || res.Session == nil || res.Session.Next != nil {
		t.Fatalf("cancel = %+v", res)
	}
	if f.storedNext(t) != nil {
		t.Error("Next prompt stored after cancel")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("image %s still there: %v", p, err)
		}
	}
	if got := f.sent(t); len(got) != 0 {
		t.Errorf("sent entries = %d", len(got))
	}
}

func TestNextControls_EditAndCancelAfterTheTakeAreRefused(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.goWorking(t)
	f.sendNext(t, "later")
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSubmitted(t, f.Conv, `"later"`+"\n")
	for _, op := range []string{ops.NextOpEdit, ops.NextOpCancel, ops.NextOpSendNow} {
		if res := f.nextOp(t, op); !res.Refused || res.Reason != ops.ReasonNextNone || res.Message == "" {
			t.Errorf("%s after the take = %+v, want %s", op, res, ops.ReasonNextNone)
		}
	}
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextControls_SendNowSendsOnceAndASecondIsRefused(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.heldAtIdle(t, "now please")
	if res := f.nextOp(t, ops.NextOpSendNow); res.Refused {
		t.Fatalf("send now = %+v", res)
	}
	servertest.WaitForSubmitted(t, f.Conv, `"now please"`+"\n")
	if f.storedNext(t) != nil {
		t.Error("Next prompt left after send now")
	}
	if res := f.nextOp(t, ops.NextOpSendNow); !res.Refused || res.Reason != ops.ReasonNextNone {
		t.Errorf("second send now = %+v, want %s", res, ops.ReasonNextNone)
	}
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextControls_AStoredRenameNextPromptRenamesTheSession(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		f := start(t)
		f.goWorking(t)
		f.sendNext(t, "/rename new")
		if held {
			f.holdNext(t)
			servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
			servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
			if res := f.nextOp(t, ops.NextOpSendNow); res.Refused {
				t.Fatalf("send now = %+v", res)
			}
		} else {
			servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
		}
		servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Name == "new" })
	}
}

func TestNextControls_ConcurrentSendNowSendsOnce(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.heldAtIdle(t, "once")
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for range 2 {
		wg.Go(func() {
			res := f.nextOp(t, ops.NextOpSendNow)
			mu.Lock()
			defer mu.Unlock()
			if !res.Refused {
				accepted++
			} else if res.Reason != ops.ReasonNextNone {
				t.Errorf("refused with %s", res.Reason)
			}
		})
	}
	wg.Wait()
	if accepted != 1 {
		t.Errorf("accepted = %d, want 1", accepted)
	}
	servertest.WaitForSubmitted(t, f.Conv, `"once"`+"\n")
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextControls_SendNowRefusals(t *testing.T) {
	t.Parallel()
	t.Run("working with a turn running", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.goWorking(t)
		f.sendNext(t, "later")
		f.holdNext(t)
		if res := f.nextOp(t, ops.NextOpSendNow); !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("send now = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.storedNext(t); next["text"] != "later" || next["held"] != true {
			t.Errorf("Next prompt changed: %v", next)
		}
	})
	t.Run("blocked", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.goWorking(t)
		f.sendNext(t, "later")
		f.holdNext(t)
		f.BlockOn(t, []string{"Run ls?", "1. Yes", "2. No"})
		if res := f.nextOp(t, ops.NextOpSendNow); !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("send now = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.storedNext(t); next["text"] != "later" || next["held"] != true {
			t.Errorf("Next prompt changed: %v", next)
		}
	})
	t.Run("no next prompt", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		if res := f.nextOp(t, ops.NextOpSendNow); !res.Refused || res.Reason != ops.ReasonNextNone {
			t.Errorf("send now = %+v, want %s", res, ops.ReasonNextNone)
		}
	})
	t.Run("waiting, not held", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.goWorking(t)
		f.sendNext(t, "later")
		if res := f.nextOp(t, ops.NextOpSendNow); !res.Refused || res.Reason != ops.ReasonNextNotHeld {
			t.Errorf("send now = %+v, want %s", res, ops.ReasonNextNotHeld)
		}
		if next := f.storedNext(t); next["text"] != "later" {
			t.Errorf("Next prompt changed: %v", next)
		}
	})
}

func TestNextControls_UnknownOpIsRefused(t *testing.T) {
	t.Parallel()
	f := start(t)
	if res := f.nextOp(t, "explode"); !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("unknown op = %+v, want %s", res, wire.ReasonSessionBadRequest)
	}
}
