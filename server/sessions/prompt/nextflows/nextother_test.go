package nextflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f fx) typed(t *testing.T, text string) bool {
	t.Helper()
	return strings.Contains(servertest.Submitted(t, f.Conv), strconv.Quote(text))
}

// raiseAction writes an Actionable card into the meta of a Working session.
func (f fx) raiseAction(t *testing.T, steps ...string) {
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
	meta["actionable"] = wire.SessionActionable{Reason: "Do the action", Action: steps}
	if data, err = json.Marshal(meta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNextOthers_NextGoesBeforeTheActionAndTheCardStays(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.goWorking(t)
	f.sendNext(t, "later")
	f.raiseAction(t, "the-action")
	f.idle(t)
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote("later")+"\n")
	got := servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if len(got.Actionable.Action) != 1 || got.Actionable.Action[0] != "the-action" {
		t.Errorf("actionable = %+v, want the Action card kept", got.Actionable)
	}
	if f.typed(t, "the-action") {
		t.Errorf("submitted = %q, want nothing from the Action", servertest.Submitted(t, f.Conv))
	}
}

func TestNextOthers_TextToTypeSendsAtOnceAndTheNextPromptWaits(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.goWorking(t)
	f.sendNext(t, "later")
	for _, req := range []wire.SessionKeysRequest{{ID: f.ID, Text: "typed"}, {ID: f.ID, Key: "enter"}} {
		if res, err := f.H.Client.Sessions.Keys(f.Ctx, req); err != nil || res.Refused {
			t.Fatalf("keys %+v = %+v, %v", req, res, err)
		}
	}
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote("typed")+"\n")
	if next := f.storedNext(t); next == nil || next["text"] != "later" || f.typed(t, "later") {
		t.Errorf("next = %v, typed later %v, want it waiting and untyped", next, f.typed(t, "later"))
	}
}

// A plain chat takes a Next prompt too; its /rename types at once, and the two sends come out whole.
func TestNextOthers_RenameTypesAtOnceAndBothSendsComeOutWhole(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"working", "idle"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			f := start(t)
			res, err := f.H.Client.Sessions.Create(f.Ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: "old", Harness: string(agentfake.HarnessKind)})
			if err != nil || res.Session == nil {
				t.Fatalf("create = %+v, %v", res, err)
			}
			p := f
			p.ID = res.Session.ID
			p.Conv, _ = servertest.ReadMeta(t, f.H, p.ID)["conversation_id"].(string)
			servertest.WaitForHolder(t, filepath.Join(f.H.SessionsDir, p.ID))
			p.goWorking(t)
			p.sendNext(t, "/cost")
			if state == "idle" {
				p.idle(t)
			}
			if res, err := f.H.Client.Sessions.Rename(f.Ctx, wire.SessionRenameRequest{ID: p.ID, Name: "new name"}); err != nil || res.Refused {
				t.Fatalf("rename = %+v, %v", res, err)
			}
			if state == "working" {
				// At once: before the Idle edge sends the Next prompt.
				servertest.WaitForSubmitted(t, p.Conv, strconv.Quote("/rename new name")+"\n")
				p.idle(t)
			}
			want := []string{strconv.Quote("/cost"), strconv.Quote("/rename new name")}
			servertest.WaitUntil(t, "both texts submitted whole", func() bool {
				lines := strings.Split(strings.TrimSuffix(servertest.Submitted(t, p.Conv), "\n"), "\n")
				slices.Sort(lines)
				return slices.Equal(lines, want)
			})
		})
	}
}

// advancingWithNext is a Design session at the end of a run, Working, with a
// Next prompt stored (held when hold) through the web route.
func advancingWithNext(t *testing.T, hold bool) (fx, string) {
	t.Helper()
	h, ctx, evs, id, conv, path := rigs.StartGrillingSessionIn(t, "proj:map", rigs.StoreWithMapStep(t, "spec"),
		servertest.WithAutoAdvanceDelay(rigs.CountdownDelay), servertest.WithEnv(agentfake.ProgramInputEnv+"=1"),
		func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(ctx)
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	f := fx{rigs.PromptFixture{DesignsFixture: rigs.DesignsFixture{H: h, Ctx: ctx, Evs: evs, Base: hs.WebURL, Ck: servertest.Login(t, h.StateDir, hs.WebURL)}, ID: id, Conv: conv}}
	servertest.WaitForHolder(t, filepath.Join(h.SessionsDir, id))
	f.goWorking(t)
	f.sendNext(t, "later")
	if hold {
		f.holdNext(t)
	}
	rigs.WriteAssistantMessage(t, path, rigs.RunEndText)
	return f, path
}

func TestNextOthers_DesignIdleSendsTheNextPromptStartsNoCountdownThenAutoAdvanceResumes(t *testing.T) {
	t.Parallel()
	f, path := advancingWithNext(t, false)
	f.idle(t)
	servertest.WaitUntil(t, "the Next prompt typed", func() bool { return f.typed(t, "later") })
	time.Sleep(2 * rigs.CountdownDelay) // negative wait: a countdown would start and end within this window
	if got := rigs.SessionSnapshot(t, &rigs.GrillingFixture{H: f.H, Ctx: f.Ctx, ID: f.ID}); got.AutoAdvanceAt != nil || f.typed(t, "/clear") {
		t.Fatalf("session = %+v, want no Auto-advance with the Next prompt's turn", got)
	}
	// The Next prompt's turn ends with none left: Auto-advance works as today.
	rigs.WriteAssistantMessage(t, path, rigs.RunEndText)
	rigs.EndTurn(t, &rigs.GrillingFixture{H: f.H, Ctx: f.Ctx, Evs: f.Evs, ID: f.ID, Conv: f.Conv})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil || f.typed(t, "/clear") })
}

func TestNextOthers_DesignIdleWithAHeldNextSendsNothingAndStartsNoCountdown(t *testing.T) {
	t.Parallel()
	f, _ := advancingWithNext(t, true)
	f.idle(t)
	time.Sleep(2 * rigs.CountdownDelay) // negative wait: a countdown would start and end within this window
	if got := rigs.SessionSnapshot(t, &rigs.GrillingFixture{H: f.H, Ctx: f.Ctx, ID: f.ID}); got.AutoAdvanceAt != nil || f.typed(t, "later") || f.typed(t, "/clear") {
		t.Errorf("session = %+v, want nothing sent and no Auto-advance", got)
	}
}
