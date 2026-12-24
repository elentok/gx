// Package askhold keeps the AskUserQuestion calls Claude's hook holds.
package askhold

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// askKey identifies a held question: one AskUserQuestion call of one session.
type askKey struct{ session, toolUseID string }

// Holds are the AskUserQuestion calls a Claude hook is holding, each waiting
// for a result. The zero value is ready to use.
type Holds struct {
	mu   sync.Mutex
	held map[askKey]*heldAsk
	// released are the dialogs handed back to the terminal, with their question
	// texts; a hook that asks again for one gets a release at once, and the
	// screen fallback card skips a dialog showing one of those questions.
	released map[askKey][]string
	stopped  bool // StopHolding ran: every ask is released at once
	// Changed is told the session whose held questions changed, so the pages
	// read its cards again. It runs outside mu. Nil is a no-op. Set it before
	// the first call.
	Changed func(session string)
}

type heldAsk struct {
	req    ops.AskHookRequest
	result chan ops.AskHookResult // buffered: resolving never blocks
}

func (a *Holds) notify(session string) {
	if a.Changed != nil {
		a.Changed(session)
	}
}

// HoldAsk registers the question and waits for ResolveAsk. When ctx ends first
// (the hook went away) it returns a release, which leaves Claude's own dialog.
func (a *Holds) HoldAsk(ctx context.Context, req ops.AskHookRequest) ops.AskHookResult {
	return a.holdAsk(ctx, req, func() {})
}

// holdAsk is HoldAsk, calling registered once HeldAsks lists the question. A
// request released at once never calls it.
func (a *Holds) holdAsk(ctx context.Context, req ops.AskHookRequest, registered func()) ops.AskHookResult {
	key := askKey{req.Session, req.ToolUseID}
	h := &heldAsk{req: req, result: make(chan ops.AskHookResult, 1)}
	a.mu.Lock()
	if _, ok := a.released[key]; ok || a.stopped {
		a.mu.Unlock()
		return ops.AskHookResult{Decision: ops.AskHookRelease}
	}
	if a.held == nil {
		a.held = map[askKey]*heldAsk{}
	}
	if old, ok := a.held[key]; ok {
		old.result <- ops.AskHookResult{Decision: ops.AskHookRelease}
	}
	a.held[key] = h
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		// Still held means nothing resolved it: the hook went away.
		gone := a.held[key] == h
		if gone {
			delete(a.held, key)
		}
		a.mu.Unlock()
		if gone {
			a.notify(req.Session)
		}
	}()
	a.notify(req.Session)
	registered()
	select {
	case res := <-h.result:
		return res
	case <-ctx.Done():
		return ops.AskHookResult{Decision: ops.AskHookRelease}
	}
}

// StopHolding releases every held question to Claude's terminal dialog, and
// each later one at once. A server stop calls it, so no held request blocks it.
func (a *Holds) StopHolding() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopped = true
	for _, h := range a.held {
		select {
		case h.result <- ops.AskHookResult{Decision: ops.AskHookRelease}:
		default: // already has a result
		}
	}
	clear(a.held)
}

// HeldAsks lists a session's held questions.
func (a *Holds) HeldAsks(session string) []ops.AskHookRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []ops.AskHookRequest
	for k, h := range a.held {
		if k.session == session {
			out = append(out, h.req)
		}
	}
	slices.SortFunc(out, func(x, y ops.AskHookRequest) int { return strings.Compare(x.ToolUseID, y.ToolUseID) })
	return out
}

// ForgetReleasedAsks drops a session's released dialogs: the session ended or
// a new blocker started, so a later dialog with the same question is a new one.
func (a *Holds) ForgetReleasedAsks(session string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.released {
		if k.session == session {
			delete(a.released, k)
		}
	}
}

// ResolveAsk gives a held question its result and reports whether one was held.
func (a *Holds) ResolveAsk(session, toolUseID string, res ops.AskHookResult) bool {
	ok := a.resolve(askKey{session, toolUseID}, res)
	if ok {
		a.notify(session)
	}
	return ok
}

func (a *Holds) resolve(key askKey, res ops.AskHookResult) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, ok := a.held[key]
	if !ok {
		return false
	}
	select {
	case h.result <- res:
	default:
		return false
	}
	delete(a.held, key)
	return true
}

// ReleaseAsk releases a held question to Claude's terminal dialog and
// remembers its id.
func (a *Holds) ReleaseAsk(session, toolUseID string) bool {
	ok := a.release(session, toolUseID)
	if ok {
		a.notify(session)
	}
	return ok
}

func (a *Holds) release(session, toolUseID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := askKey{session, toolUseID}
	h, ok := a.held[key]
	if !ok {
		return false
	}
	select {
	case h.result <- ops.AskHookResult{Decision: ops.AskHookRelease}:
	default:
		return false
	}
	delete(a.held, key)
	var questions []string
	for _, q := range h.req.Questions {
		questions = append(questions, q.Question)
	}
	if a.released == nil {
		a.released = map[askKey][]string{}
	}
	a.released[key] = questions
	return true
}

// AskReleased reports whether the session handed a dialog showing question
// back to the terminal, so the screen fallback must not list it again. Both texts
// are normalized: a screen reading loses glyphs the hook's text keeps.
func (a *Holds) AskReleased(session, question string) bool {
	question = claudeui.Normalize(question)
	same := func(q string) bool { return claudeui.Normalize(q) == question }
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, qs := range a.released {
		if k.session == session && slices.ContainsFunc(qs, same) {
			return true
		}
	}
	return false
}

// ReleasedOnScreen reports whether rows show a dialog the session handed back
// to the terminal, which gx may not be able to parse. The release outlives the
// dialog after an answer on screen, so having one says nothing about this block.
func (a *Holds) ReleasedOnScreen(session string, rows []string) bool {
	text := claudeui.AskDialogText(rows)
	a.mu.Lock()
	defer a.mu.Unlock()
	shown := func(q string) bool { return claudeui.Matches(text, q) }
	for k, qs := range a.released {
		if k.session == session && text != "" && slices.ContainsFunc(qs, shown) {
			return true
		}
	}
	return false
}

// AskHoldWrite is POST /v1/sessions/ask-hold: the hook's call, which blocks
// until the question has a result. The response headers go out as soon as the
// question is registered: the hook marks the session Blocked only then, so no
// client sees Blocked before the card can list.
func (a *Holds) AskHoldWrite(w http.ResponseWriter, r *http.Request) {
	var req ops.AskHookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Session == "" || req.ToolUseID == "" {
		http.Error(w, "ask-hold needs a session and a tool_use_id", http.StatusBadRequest)
		return
	}
	wire.WriteJSON(w, a.holdAsk(r.Context(), req, func() {
		w.Header().Set("Content-Type", "application/json")
		// A flush that fails only costs the Blocked state while held.
		_ = http.NewResponseController(w).Flush()
	}))
}
