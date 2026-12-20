package promptflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
	"github.com/elentok/gx/testutil/agentfake"
)

// webPrompt posts to the web prompt route, the only source that may store a Next prompt.
func (f promptFixture) webSend(t *testing.T, req wire.SessionPromptRequest) wire.SessionResult {
	t.Helper()
	return f.webPost(t, "/v1/sessions/prompt", req)
}

func (f promptFixture) sentText(t *testing.T, text string) bool {
	t.Helper()
	return strings.Contains(submitted(t, f.conv), strconv.Quote(text))
}

func (f promptFixture) goWorking(t *testing.T) {
	t.Helper()
	report(t, f.conv, agentfake.Control{State: "working"})
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionWorking && !s.Status.Background
	})
}

func (f promptFixture) storedNext(t *testing.T) map[string]any {
	t.Helper()
	next, _ := servertest.ReadMeta(t, f.h, f.id)["next_prompt"].(map[string]any)
	return next
}

// holdNext marks the stored Next prompt held, for the join and idle-send tickets' tests.
func (f promptFixture) holdNext(t *testing.T) {
	t.Helper()
	path := filepath.Join(f.h.SessionsDir, f.id, "meta.json")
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
	data, err = json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNextPromptStore_WorkingStoresWaitingAndTypesNothing(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	ids, _ := f.upload(t, 2)
	f.goWorking(t)
	res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "later", Images: ids, SendNext: true, LastMessage: "stale"})
	if res.Refused || res.Session == nil || res.Session.Next == nil {
		t.Fatalf("send next = %+v", res)
	}
	want := wire.NextPrompt{Text: "later", Images: ids}
	if got := *res.Session.Next; got.Text != want.Text || strings.Join(got.Images, ",") != strings.Join(ids, ",") || got.Held {
		t.Errorf("result next = %+v, want %+v waiting", got, want)
	}
	if next := f.storedNext(t); next["text"] != "later" || next["held"] != nil {
		t.Errorf("stored meta next = %v", next)
	}
	info := waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Next != nil })
	if info.Next.Text != "later" {
		t.Errorf("session info next = %+v", info.Next)
	}
	if f.sentText(t, "later") {
		t.Error("the text was typed")
	}
	f.holdNext(t)
	if next := f.storedNext(t); next["held"] != true {
		t.Errorf("held hook: %v", next)
	}
}

func TestNextPromptStore_BlockedStoresWaitingAndTypesNothing(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.fixture().BlockOn(t, []string{"Run ls?", "1. Yes", "2. No"})
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "after", SendNext: true}); res.Refused {
		t.Fatalf("send next while blocked = %+v", res)
	}
	if next := f.storedNext(t); next["text"] != "after" || f.sentText(t, "after") {
		t.Errorf("stored next = %v, typed = %v", next, f.sentText(t, "after"))
	}
}

func TestNextPromptStore_PromptableSendsAtOnceWithoutStaleCheck(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "plain", LastMessage: "stale"}); !res.Refused || res.Reason != wire.ReasonStale {
		t.Fatalf("plain send with stale message = %+v, want %s", res, wire.ReasonStale)
	}
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "now", SendNext: true, LastMessage: "stale"}); res.Refused {
		t.Fatalf("send next at Idle = %+v", res)
	}
	waitForSubmitted(t, f.conv, strconv.Quote("now")+"\n")
	if next := f.storedNext(t); next != nil {
		t.Errorf("stored a Next prompt: %v", next)
	}
}

func TestNextPromptStore_BackgroundOnlySendsAtOnce(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t)
	if res := f.prompt(t, "start it"); res.Refused {
		t.Fatalf("prompt at idle = %+v", res)
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	for _, c := range []agentfake.Control{{Action: agentfake.ActionBackground, Running: true}, {Action: agentfake.ActionFinish}} {
		if err := agentfake.SendProgramControl(f.conv, c); err != nil {
			t.Fatal(err)
		}
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.Background })
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "bg", SendNext: true, LastMessage: "stale"}); res.Refused {
		t.Fatalf("send next with background work = %+v", res)
	}
	waitUntil(t, "the bg line", func() bool { return f.sentText(t, "bg") })
	if next := f.storedNext(t); next != nil {
		t.Errorf("stored a Next prompt: %v", next)
	}
}

func TestNextPromptStore_RefusalsStoreNothing(t *testing.T) {
	t.Parallel()
	t.Run("exited", func(t *testing.T) {
		t.Parallel()
		f := startPromptSession(t)
		servertest.StopFakeSession(f.ctx, t, f.h, f.evs, f.id)
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "x", SendNext: true}); !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("exited = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.storedNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("plain send while working keeps the refusal", func(t *testing.T) {
		t.Parallel()
		f := startPromptSession(t)
		f.goWorking(t)
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "x", LastMessage: "stale"}); !res.Refused || res.Reason != wire.ReasonStale {
			t.Errorf("stale plain send = %+v, want %s", res, wire.ReasonStale)
		}
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "x", LastMessage: ""}); res.Refused && res.Reason != wire.ReasonSessionNotIdle && res.Reason != wire.ReasonStale {
			t.Errorf("plain send = %+v", res)
		}
		if next := f.storedNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("cli source while working", func(t *testing.T) {
		t.Parallel()
		f := startPromptSession(t)
		f.goWorking(t)
		res := f.prompt(t, "x")
		if !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("cli = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.storedNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("queue agent", func(t *testing.T) {
		t.Parallel()
		f := startPromptSession(t)
		res := f.webSend(t, wire.SessionPromptRequest{ID: queue.AgentIDPrefix + "none", Text: "x", SendNext: true})
		if !res.Refused {
			t.Errorf("queue agent = %+v, want a refusal", res)
		}
	})
}

func TestNextPromptStore_PendingFirstPromptIsRefused(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.goWorking(t)
	path := filepath.Join(f.h.SessionsDir, f.id, "meta.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	meta["first_prompt"] = "held first"
	if data, err = json.Marshal(meta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "x", SendNext: true}); !res.Refused || res.Reason != wire.ReasonSessionFirstPromptPending {
		t.Errorf("pending first prompt = %+v, want %s", res, wire.ReasonSessionFirstPromptPending)
	}
	if next := f.storedNext(t); next != nil {
		t.Errorf("stored %v", next)
	}
}

func TestNextPromptStore_SlashTextIsStoredAsIs(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.goWorking(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "/compact now", SendNext: true}); res.Refused {
		t.Fatalf("slash = %+v", res)
	}
	if next := f.storedNext(t); next["text"] != "/compact now" {
		t.Errorf("stored %v", next)
	}
}

func (f promptFixture) sendNext(t *testing.T, text string, ids ...string) wire.SessionResult {
	t.Helper()
	return f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: text, Images: ids, SendNext: true})
}

func TestNextPromptJoin_SecondSendJoinsAndReturnsToWaiting(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		t.Run(strconv.FormatBool(held), func(t *testing.T) {
			t.Parallel()
			f := startPromptSession(t)
			f.goWorking(t)
			f.sendNext(t, "first")
			if held {
				f.holdNext(t)
			}
			if res := f.sendNext(t, "second"); res.Refused {
				t.Fatalf("join = %+v", res)
			}
			next := f.storedNext(t)
			if next["text"] != "first\n\nsecond" || next["held"] != nil {
				t.Errorf("stored = %v, want joined and waiting", next)
			}
			if parts, _ := next["parts"].([]any); len(parts) != 2 || parts[0] != "first" || parts[1] != "second" {
				t.Errorf("parts = %v, want [first second]", next["parts"])
			}
			if f.sentText(t, "first") {
				t.Error("something was typed")
			}
		})
	}
}

func TestNextPromptJoin_ImagesAddUpToTheLimit(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	ids, _ := f.upload(t, wire.MaxPromptImages+1)
	f.goWorking(t)
	half := wire.MaxPromptImages / 2
	f.sendNext(t, "first", ids[:half]...)
	if res := f.sendNext(t, "second", ids[half:wire.MaxPromptImages]...); res.Refused {
		t.Fatalf("join at the limit = %+v", res)
	}
	if got := f.storedNext(t)["images"].([]any); len(got) != wire.MaxPromptImages || got[half] != ids[half] {
		t.Errorf("images = %v, want the ids in order", got)
	}
	res := f.sendNext(t, "third", ids[wire.MaxPromptImages])
	if !res.Refused || res.Reason != wire.ReasonImageTooMany {
		t.Fatalf("join over the limit = %+v, want %s", res, wire.ReasonImageTooMany)
	}
	if next := f.storedNext(t); next["text"] != "first\n\nsecond" || len(next["images"].([]any)) != wire.MaxPromptImages {
		t.Errorf("stored changed: %v", next)
	}
}

func TestNextPromptJoin_BoxSendAtIdleTypesOnePromptAndDropsTheNext(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	ids, paths := f.upload(t, 2)
	f.goWorking(t)
	f.sendNext(t, "first", ids[0])
	f.holdNext(t) // a waiting one would be sent at the edge
	report(t, f.conv, agentfake.Control{State: "idle"})
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "second", Images: ids[1:]}); res.Refused {
		t.Fatalf("box send = %+v", res)
	}
	waitForSubmitted(t, f.conv, wantEntry("first\n\nsecond", paths...))
	if next := f.storedNext(t); next != nil {
		t.Errorf("Next prompt left: %v", next)
	}
}

func TestNextPromptJoin_SlashIsNeverJoined(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, next, text string }{
		{"next prompt is a slash", "/compact", "plain"},
		{"new text is a slash", "plain", "/compact"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := startPromptSession(t)
			f.goWorking(t)
			f.sendNext(t, tc.next)
			if res := f.sendNext(t, tc.text); !res.Refused || res.Reason != wire.ReasonSessionNextSlash {
				t.Errorf("second send next = %+v, want %s", res, wire.ReasonSessionNextSlash)
			}
			f.holdNext(t)
			report(t, f.conv, agentfake.Control{State: "idle"})
			waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
			res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: tc.text})
			if !res.Refused || res.Reason != wire.ReasonSessionNextSlash {
				t.Errorf("box send = %+v, want %s", res, wire.ReasonSessionNextSlash)
			}
			if next := f.storedNext(t); next["text"] != tc.next {
				t.Errorf("Next prompt changed: %v", next)
			}
			if f.sentText(t, tc.text) {
				t.Error("something was typed")
			}
		})
	}
}

func TestNextPromptJoin_TextOverTheCapIsRefused(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.goWorking(t)
	f.sendNext(t, strings.Repeat("a", prompttext.MaxSessionPromptBytes-5))
	if res := f.sendNext(t, "0123456789"); !res.Refused || res.Reason != wire.ReasonPromptTextTooLong {
		t.Fatalf("join over the cap = %+v", res)
	}
	if next := f.storedNext(t); len(next["text"].(string)) != prompttext.MaxSessionPromptBytes-5 {
		t.Errorf("Next prompt changed: %v", next)
	}
}

// Whichever wins, no part is lost: the join is stored whole, or the status was
// already promptable and the join is sent at once.
func TestNextPromptJoin_RaceWithTheIdleEdgeLosesNoPart(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.goWorking(t)
	f.sendNext(t, "first")
	var wg sync.WaitGroup
	var res wire.SessionResult
	wg.Add(2)
	go func() {
		defer wg.Done()
		res = f.sendNext(t, "second")
	}()
	go func() {
		defer wg.Done()
		report(t, f.conv, agentfake.Control{State: "idle"})
	}()
	wg.Wait()
	if res.Refused {
		t.Fatalf("join = %+v", res)
	}
	if next := f.storedNext(t); next != nil {
		if next["text"] != "first\n\nsecond" {
			t.Errorf("stored = %v, want both parts", next)
		}
		return
	}
	waitForSubmitted(t, f.conv, strconv.Quote("first\n\nsecond")+"\n")
}

func (f promptFixture) goIdle(t *testing.T) {
	t.Helper()
	report(t, f.conv, agentfake.Control{State: "idle"})
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
}

func TestNextPromptIdle_WaitingSendsOnceWithHistoryAndImages(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	ids, paths := f.upload(t, 2)
	f.goWorking(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.id, Text: "later", Images: ids, SendNext: true}); res.Refused {
		t.Fatalf("send next = %+v", res)
	}
	f.goIdle(t)
	waitForSubmitted(t, f.conv, wantEntry("later", paths...))
	if next := f.storedNext(t); next != nil {
		t.Errorf("meta still holds %v", next)
	}
	sent := f.waitSent(t, 1)
	if sent[0].Text != "later" || sent[0].ImageCount != 2 {
		t.Errorf("history = %+v, want one entry with 2 images", sent[0])
	}
}

func TestNextPromptIdle_JoinedAndSlashTypeAsOnePromptAndOneEntry(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		sends []string
		want  string
	}{"joined": {[]string{"first", "second"}, "first\n\nsecond"}, "slash": {[]string{"/status"}, "/status"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startPromptSession(t)
			f.goWorking(t)
			for _, s := range tc.sends {
				f.sendNext(t, s)
			}
			f.goIdle(t)
			waitForSubmitted(t, f.conv, strconv.Quote(tc.want)+"\n")
			if sent := f.waitSent(t, 1); sent[0].Text != tc.want {
				t.Errorf("history = %q", sent[0].Text)
			}
		})
	}
}

// Held and Exit keep the Next prompt and write no history; Blocked keeps it until Idle.
func TestNextPromptIdle_StaysWhenHeldBlockedOrExited(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(t *testing.T, f promptFixture){
		"held":    func(t *testing.T, f promptFixture) { f.holdNext(t); f.goIdle(t) },
		"blocked": func(t *testing.T, f promptFixture) { f.fixture().BlockOn(t, []string{"Yes", "No"}) },
		"exited": func(t *testing.T, f promptFixture) {
			if res, err := f.h.Client.Sessions.Stop(f.ctx, f.id); err != nil || res.Refused {
				t.Fatalf("stop = %+v, %v", res, err)
			}
			waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startPromptSession(t)
			f.goWorking(t)
			f.sendNext(t, "later")
			leave(t, f)
			if next := f.storedNext(t); next == nil || next["text"] != "later" || f.sentText(t, "later") || len(f.sent(t)) != 0 {
				t.Errorf("next = %v, typed %v, history %d", next, f.sentText(t, "later"), len(f.sent(t)))
			}
			if name == "blocked" {
				f.goIdle(t)
				waitUntil(t, "the Next prompt typed", func() bool { return f.sentText(t, "later") })
			}
		})
	}
}

// A Send next racing the Idle edge is typed once, never lost.
func TestNextPromptIdle_RaceTypesExactlyOnce(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	f.goWorking(t)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); f.sendNext(t, "raced") }()
	go func() { defer wg.Done(); report(t, f.conv, agentfake.Control{State: "idle"}) }()
	wg.Wait()
	waitForSubmitted(t, f.conv, strconv.Quote("raced")+"\n")
	if got := strings.Count(submitted(t, f.conv), strconv.Quote("raced")); got != 1 || f.storedNext(t) != nil {
		t.Errorf("typed %d times, meta next %v", got, f.storedNext(t))
	}
}
