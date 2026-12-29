package nextflows_test

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f fx) webSend(t *testing.T, req wire.SessionPromptRequest) wire.SessionResult {
	t.Helper()
	return f.WebPost(t, "/v1/sessions/prompt", req)
}

func (f fx) goIdle(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
}

func TestNextPromptStore_WorkingStoresWaitingAndTypesNothing(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, _ := f.Upload(t, 2)
	f.GoWorking(t)
	res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "later", Images: ids, SendNext: true, LastMessage: "stale"})
	if res.Refused || res.Session == nil || res.Session.Next == nil {
		t.Fatalf("send next = %+v", res)
	}
	want := wire.NextPrompt{Text: "later", Images: ids}
	if got := *res.Session.Next; got.Text != want.Text || strings.Join(got.Images, ",") != strings.Join(ids, ",") || got.Held {
		t.Errorf("result next = %+v, want %+v waiting", got, want)
	}
	if next := f.StoredNext(t); next["text"] != "later" || next["held"] != nil {
		t.Errorf("stored meta next = %v", next)
	}
	info := servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Next != nil })
	if info.Next.Text != "later" {
		t.Errorf("session info next = %+v", info.Next)
	}
	if f.typed(t, "later") {
		t.Error("the text was typed")
	}
	f.HoldNext(t)
	if next := f.StoredNext(t); next["held"] != true {
		t.Errorf("held hook: %v", next)
	}
}

func TestNextPromptStore_BlockedStoresWaitingAndTypesNothing(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.BlockOn(t, []string{"Run ls?", "1. Yes", "2. No"})
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "after", SendNext: true}); res.Refused {
		t.Fatalf("send next while blocked = %+v", res)
	}
	if next := f.StoredNext(t); next["text"] != "after" || f.typed(t, "after") {
		t.Errorf("stored next = %v, typed = %v", next, f.typed(t, "after"))
	}
}

func TestNextPromptStore_PromptableSendsAtOnceWithoutStaleCheck(t *testing.T) {
	t.Parallel()
	f := start(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "plain", LastMessage: "stale"}); !res.Refused || res.Reason != wire.ReasonStale {
		t.Fatalf("plain send with stale message = %+v, want %s", res, wire.ReasonStale)
	}
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "now", SendNext: true, LastMessage: "stale"}); res.Refused {
		t.Fatalf("send next at Idle = %+v", res)
	}
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote("now")+"\n")
	if next := f.StoredNext(t); next != nil {
		t.Errorf("stored a Next prompt: %v", next)
	}
}

func TestNextPromptStore_BackgroundOnlySendsAtOnce(t *testing.T) {
	t.Parallel()
	f := fx{rigs.StartCodexPromptSessionWithGrace(t, longGrace)}
	if res := f.Prompt(t, "start it"); res.Refused {
		t.Fatalf("prompt at idle = %+v", res)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	for _, c := range []agentfake.Control{{Action: agentfake.ActionBackground, Running: true}, {Action: agentfake.ActionFinish}} {
		if err := agentfake.SendProgramControl(f.Conv, c); err != nil {
			t.Fatal(err)
		}
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Background })
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "bg", SendNext: true, LastMessage: "stale"}); res.Refused {
		t.Fatalf("send next with background work = %+v", res)
	}
	servertest.WaitUntil(t, "the bg line", func() bool { return f.typed(t, "bg") })
	if next := f.StoredNext(t); next != nil {
		t.Errorf("stored a Next prompt: %v", next)
	}
}

func TestNextPromptStore_RefusalsStoreNothing(t *testing.T) {
	t.Parallel()
	t.Run("exited", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		servertest.StopFakeSession(f.Ctx, t, f.H, f.Evs, f.ID)
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "x", SendNext: true}); !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("exited = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.StoredNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("plain send while working keeps the refusal", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.GoWorking(t)
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "x", LastMessage: "stale"}); !res.Refused || res.Reason != wire.ReasonStale {
			t.Errorf("stale plain send = %+v, want %s", res, wire.ReasonStale)
		}
		if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "x", LastMessage: ""}); res.Refused && res.Reason != wire.ReasonSessionNotIdle && res.Reason != wire.ReasonStale {
			t.Errorf("plain send = %+v", res)
		}
		if next := f.StoredNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("cli source while working", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.GoWorking(t)
		res := f.Prompt(t, "x")
		if !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("cli = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.StoredNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("queue agent", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		res := f.webSend(t, wire.SessionPromptRequest{ID: queue.AgentIDPrefix + "none", Text: "x", SendNext: true})
		if !res.Refused {
			t.Errorf("queue agent = %+v, want a refusal", res)
		}
	})
}

func TestNextPromptStore_PendingFirstPromptIsRefused(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	servertest.EditMeta(t, f.H, f.ID, func(meta map[string]any) { meta["first_prompt"] = "held first" })
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "x", SendNext: true}); !res.Refused || res.Reason != wire.ReasonSessionFirstPromptPending {
		t.Errorf("pending first prompt = %+v, want %s", res, wire.ReasonSessionFirstPromptPending)
	}
	if next := f.StoredNext(t); next != nil {
		t.Errorf("stored %v", next)
	}
}

func TestNextPromptStore_SlashTextIsStoredAsIs(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "/compact now", SendNext: true}); res.Refused {
		t.Fatalf("slash = %+v", res)
	}
	if next := f.StoredNext(t); next["text"] != "/compact now" {
		t.Errorf("stored %v", next)
	}
}

func TestNextPromptJoin_SecondSendJoinsAndReturnsToWaiting(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		t.Run(strconv.FormatBool(held), func(t *testing.T) {
			t.Parallel()
			f := start(t)
			f.GoWorking(t)
			f.SendNext(t, "first")
			if held {
				f.HoldNext(t)
			}
			if res := f.SendNext(t, "second"); res.Refused {
				t.Fatalf("join = %+v", res)
			}
			next := f.StoredNext(t)
			if next["text"] != "first\n\nsecond" || next["held"] != nil {
				t.Errorf("stored = %v, want joined and waiting", next)
			}
			if parts, _ := next["parts"].([]any); len(parts) != 2 || parts[0] != "first" || parts[1] != "second" {
				t.Errorf("parts = %v, want [first second]", next["parts"])
			}
			if f.typed(t, "first") {
				t.Error("something was typed")
			}
		})
	}
}

func TestNextPromptJoin_ImagesAddUpToTheLimit(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, _ := f.Upload(t, wire.MaxPromptImages+1)
	f.GoWorking(t)
	half := wire.MaxPromptImages / 2
	f.SendNext(t, "first", ids[:half]...)
	if res := f.SendNext(t, "second", ids[half:wire.MaxPromptImages]...); res.Refused {
		t.Fatalf("join at the limit = %+v", res)
	}
	if got := f.StoredNext(t)["images"].([]any); len(got) != wire.MaxPromptImages || got[half] != ids[half] {
		t.Errorf("images = %v, want the ids in order", got)
	}
	res := f.SendNext(t, "third", ids[wire.MaxPromptImages])
	if !res.Refused || res.Reason != wire.ReasonImageTooMany {
		t.Fatalf("join over the limit = %+v, want %s", res, wire.ReasonImageTooMany)
	}
	if next := f.StoredNext(t); next["text"] != "first\n\nsecond" || len(next["images"].([]any)) != wire.MaxPromptImages {
		t.Errorf("stored changed: %v", next)
	}
}

func TestNextPromptJoin_BoxSendAtIdleTypesOnePromptAndDropsTheNext(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, paths := f.Upload(t, 2)
	f.GoWorking(t)
	f.SendNext(t, "first", ids[0])
	f.HoldNext(t) // a waiting one would be sent at the edge
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "second", Images: ids[1:]}); res.Refused {
		t.Fatalf("box send = %+v", res)
	}
	servertest.WaitForSubmitted(t, f.Conv, rigs.PastedEntry("first\n\nsecond", paths...))
	if next := f.StoredNext(t); next != nil {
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
			f := start(t)
			f.GoWorking(t)
			f.SendNext(t, tc.next)
			if res := f.SendNext(t, tc.text); !res.Refused || res.Reason != wire.ReasonSessionNextSlash {
				t.Errorf("second send next = %+v, want %s", res, wire.ReasonSessionNextSlash)
			}
			f.HoldNext(t)
			servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
			servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
			res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: tc.text})
			if !res.Refused || res.Reason != wire.ReasonSessionNextSlash {
				t.Errorf("box send = %+v, want %s", res, wire.ReasonSessionNextSlash)
			}
			if next := f.StoredNext(t); next["text"] != tc.next {
				t.Errorf("Next prompt changed: %v", next)
			}
			if f.typed(t, tc.text) {
				t.Error("something was typed")
			}
		})
	}
}

func TestNextPromptJoin_TextOverTheCapIsRefused(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, strings.Repeat("a", prompttext.MaxSessionPromptBytes-5))
	if res := f.SendNext(t, "0123456789"); !res.Refused || res.Reason != wire.ReasonPromptTextTooLong {
		t.Fatalf("join over the cap = %+v", res)
	}
	if next := f.StoredNext(t); len(next["text"].(string)) != prompttext.MaxSessionPromptBytes-5 {
		t.Errorf("Next prompt changed: %v", next)
	}
}

// Whichever wins, no part is lost. Either the send joins the stored part before
// the Idle edge takes it, or the edge takes "first" alone and "second" follows:
// typed on its own, or stored when "first" already started a turn.
func TestNextPromptJoin_RaceWithTheIdleEdgeLosesNoPart(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, "first")
	var wg sync.WaitGroup
	var res wire.SessionResult
	wg.Add(2)
	go func() {
		defer wg.Done()
		res = f.SendNext(t, "second")
	}()
	go func() {
		defer wg.Done()
		servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	}()
	wg.Wait()
	if res.Refused {
		t.Fatalf("join = %+v", res)
	}
	line := func(text string) string { return strconv.Quote(text) + "\n" }
	var stored any
	var sent string
	if !servertest.Poll(10*time.Second, func() bool {
		stored, sent = f.StoredNext(t)["text"], servertest.Submitted(t, f.Conv)
		switch sent {
		case "":
			return stored == "first\n\nsecond"
		case line("first\n\nsecond"), line("first") + line("second"):
			return stored == nil
		case line("first"):
			return stored == "second"
		}
		return false
	}) {
		t.Fatalf("stored = %v, submitted = %q; want both parts, each once", stored, sent)
	}
}

func TestNextPromptIdle_WaitingSendsOnceWithHistoryAndImages(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, paths := f.Upload(t, 2)
	f.GoWorking(t)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Text: "later", Images: ids, SendNext: true}); res.Refused {
		t.Fatalf("send next = %+v", res)
	}
	f.goIdle(t)
	servertest.WaitForSubmitted(t, f.Conv, rigs.PastedEntry("later", paths...))
	if next := f.StoredNext(t); next != nil {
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
			f := start(t)
			f.GoWorking(t)
			for _, s := range tc.sends {
				f.SendNext(t, s)
			}
			f.goIdle(t)
			servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(tc.want)+"\n")
			if sent := f.waitSent(t, 1); sent[0].Text != tc.want {
				t.Errorf("history = %q", sent[0].Text)
			}
		})
	}
}

// Held and Exit keep the Next prompt and write no history; Blocked keeps it until Idle.
func TestNextPromptIdle_StaysWhenHeldBlockedOrExited(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(t *testing.T, f fx){
		"held":    func(t *testing.T, f fx) { f.HoldNext(t); f.goIdle(t) },
		"blocked": func(t *testing.T, f fx) { f.BlockOn(t, []string{"Yes", "No"}) },
		"exited": func(t *testing.T, f fx) {
			if res, err := f.H.Client.Sessions.Stop(f.Ctx, f.ID); err != nil || res.Refused {
				t.Fatalf("stop = %+v, %v", res, err)
			}
			servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t)
			f.GoWorking(t)
			f.SendNext(t, "later")
			leave(t, f)
			if next := f.StoredNext(t); next == nil || next["text"] != "later" || f.typed(t, "later") || len(f.sent(t)) != 0 {
				t.Errorf("next = %v, typed %v, history %d", next, f.typed(t, "later"), len(f.sent(t)))
			}
			if name == "blocked" {
				f.goIdle(t)
				servertest.WaitUntil(t, "the Next prompt typed", func() bool { return f.typed(t, "later") })
			}
		})
	}
}

// A Send next racing the Idle edge is typed once, never lost.
func TestNextPromptIdle_RaceTypesExactlyOnce(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); f.SendNext(t, "raced") }()
	go func() { defer wg.Done(); servertest.Report(t, f.Conv, agentfake.Control{State: "idle"}) }()
	wg.Wait()
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote("raced")+"\n")
	if got := strings.Count(servertest.Submitted(t, f.Conv), strconv.Quote("raced")); got != 1 || f.StoredNext(t) != nil {
		t.Errorf("typed %d times, meta next %v", got, f.StoredNext(t))
	}
}
