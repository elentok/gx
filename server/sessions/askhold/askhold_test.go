package askhold

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
)

func holdAsync(a *Holds, session, id, question string) chan ops.AskHookResult {
	out := make(chan ops.AskHookResult, 1)
	req := ops.AskHookRequest{Session: session, ToolUseID: id, Questions: []ops.AskHookQuestion{{Question: question}}}
	go func() { out <- a.HoldAsk(context.Background(), req) }()
	return out
}

func waitHeld(t *testing.T, a *Holds, session string, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(a.HeldAsks(session)) != n {
		if time.Now().After(deadline) {
			t.Fatalf("held asks never reached %d", n)
		}
		runtime.Gosched()
	}
}

func TestAskHold_ReleasedIsForgottenOnSessionEndOrNewBlocker(t *testing.T) {
	a := &Holds{}
	res := holdAsync(a, "s1", "t1", "Which one?")
	waitHeld(t, a, "s1", 1)
	if !a.ReleaseAsk("s1", "t1") {
		t.Fatal("ReleaseAsk = false")
	}
	<-res
	if !a.AskReleased("s1", "Which one?") {
		t.Fatal("released ask not remembered")
	}
	a.ForgetReleasedAsks("s1")
	if a.AskReleased("s1", "Which one?") {
		t.Fatal("released ask still remembered after the session's entries were cleared")
	}
}

// The screen question comes normalized, without the │ glyphs the hook's text holds.
func TestAskHold_ReleasedMatchesAScreenQuestionThatLostItsBars(t *testing.T) {
	a := &Holds{}
	res := holdAsync(a, "s1", "t1", "Which │ or |?")
	waitHeld(t, a, "s1", 1)
	if !a.ReleaseAsk("s1", "t1") {
		t.Fatal("ReleaseAsk = false")
	}
	<-res
	if !a.AskReleased("s1", "Which or |?") {
		t.Error("released ask with a bar not matched")
	}
	if a.AskReleased("s1", "Which one?") {
		t.Error("a question that was never released matched")
	}
}

func TestAskHold_HeldAsksSortedByToolUseID(t *testing.T) {
	a := &Holds{}
	for _, id := range []string{"c", "a", "d", "b"} {
		holdAsync(a, "s1", id, "q")
	}
	waitHeld(t, a, "s1", 4)
	for range 20 {
		var got string
		for _, h := range a.HeldAsks("s1") {
			got += h.ToolUseID
		}
		if got != "abcd" {
			t.Fatalf("HeldAsks order = %q, want abcd", got)
		}
	}
}

func TestAskHold_ReAskAfterReleaseNeverRegistersAHold(t *testing.T) {
	for i := range 200 {
		a := &Holds{}
		res := holdAsync(a, "s1", "t1", "q")
		waitHeld(t, a, "s1", 1)
		go a.ReleaseAsk("s1", "t1")
		<-res
		// The hook re-asks the moment its release returns.
		again := make(chan ops.AskHookResult, 1)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		go func() { again <- a.HoldAsk(ctx, ops.AskHookRequest{Session: "s1", ToolUseID: "t1"}) }()
		select {
		case r := <-again:
			if r.Decision != ops.AskHookRelease {
				t.Fatalf("iteration %d: re-ask decision = %q", i, r.Decision)
			}
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatalf("iteration %d: re-ask registered a hold instead of releasing at once", i)
		}
		cancel()
	}
}

// The page refetches the moment its answer is accepted, so the held card must be gone by then,
// not whenever the hook goroutine wakes up.
func TestAskHold_ResolveAndReleaseDropTheHeldAskAtOnce(t *testing.T) {
	for name, finish := range map[string]func(a *Holds) bool{
		"resolve": func(a *Holds) bool {
			return a.ResolveAsk("s1", "t1", ops.AskHookResult{Decision: ops.AskHookDeny})
		},
		"release": func(a *Holds) bool { return a.ReleaseAsk("s1", "t1") },
	} {
		t.Run(name, func(t *testing.T) {
			a := &Holds{}
			holdAsync(a, "s1", "t1", "Which one?")
			waitHeld(t, a, "s1", 1)
			if !finish(a) {
				t.Fatal("finish = false")
			}
			if n := len(a.HeldAsks("s1")); n != 0 {
				t.Fatalf("held asks right after finish = %d, want 0", n)
			}
		})
	}
}
