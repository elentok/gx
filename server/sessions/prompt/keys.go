package prompt

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	"github.com/elentok/gx/server/sessions/prompt/keyinput"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/runlog"
)

// keysSender holds the session keys methods, keeping Prompt's own method count down.
type keysSender struct{ *Prompt }

func (p keysSender) keysHandler(source string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.SessionKeysRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := p.keysSession(req, source)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// keysSession sends a person's key or text to a live session. It stops gx's
// own nudges, because the holder counts it as a person's input.
func (p keysSender) keysSession(req wire.SessionKeysRequest, source string) (wire.SessionResult, error) {
	if res, ok := livereads.QueueAgentRefusal(req.ID); ok {
		return res, nil
	}
	in, res, err := checkedKeys(p.sessions, req)
	if res.Refused || err != nil {
		return res, err
	}
	if req.Permission != "" {
		return p.answerSessionPermission(req, source)
	}
	sent, err := p.sendSessionKeys(in, source)
	if sent.res.Refused || err != nil {
		return sent.res, err
	}
	if req.OnlyBlocked {
		return p.waitLeftBlocked(req.ID, sent.dir)
	}
	if sent.settle != nil {
		// After MetaMu is released, so the wait never holds up status updates.
		sent.res.Rows = p.settleRows(sent.settle)
	}
	return sent.res, nil
}

// sentKeys is what a send leaves behind: the session dir, the result, and a
// screen read for a settle (nil unless the request asked for one).
type sentKeys struct {
	dir    string
	res    wire.SessionResult
	settle func() ([]string, error)
}

// liveSession is a session that takes input, held under MetaMu.
type liveSession struct {
	dir    string
	meta   sessions.Meta
	client *holder.HolderClient
	unlock func()
}

// lockLiveSession locks MetaMu and guards the session, so the guard and what the
// caller does next see one status. A refusal or error leaves nothing locked;
// otherwise the caller must unlock.
func lockLiveSession(mg *sessions.Manager, id string, need livereads.Need) (liveSession, wire.SessionResult, error) {
	mg.Watches.MetaMu.Lock()
	unlock := mg.Watches.MetaMu.Unlock
	dir, meta, res, err := mg.SessionDir(id)
	if res.Refused || err != nil {
		unlock()
		return liveSession{}, res, err
	}
	c, res := livereads.DialLive(id, dir, meta.Info().Status, need)
	if res.Refused {
		unlock()
		return liveSession{}, res, nil
	}
	return liveSession{dir: dir, meta: meta, client: c, unlock: unlock}, res, nil
}

// sendSessionKeys checks the session and sends it the keys, under metaMu.
func (p keysSender) sendSessionKeys(in keyinput.KeyInput, source string) (sentKeys, error) {
	req := in.SessionKeysRequest
	need := livereads.NeedLive
	if req.OnlyBlocked {
		need = livereads.NeedBlocked
	}
	live, res, err := lockLiveSession(p.sessions, req.ID, need)
	if res.Refused || err != nil {
		return sentKeys{res: res}, err
	}
	defer live.unlock()
	dir, meta, c := live.dir, live.meta, live.client
	if req.Key != "" && req.OnlyBlocked {
		// A guarded key (Close dialog) is no one typing into the session: a person's keys would wake
		// its stream and stop a design session's countdown.
		err = c.SendKeys(in.Seq)
	} else if req.Key != "" {
		err = c.SendPersonKeys(in.Seq)
	} else {
		err = c.TypePersonTextBy(in.Seq, false)
	}
	if err != nil {
		return sentKeys{dir: dir}, fmt.Errorf("send keys to session %s: %w", req.ID, err)
	}
	action := "text"
	if req.Key != "" {
		action = "key"
	}
	ev := runlog.Event{
		Time: time.Now(), Type: string(events.SessionKeyed),
		Session: req.ID, Source: source, Action: action, Bytes: in.N,
	}
	if err := runlog.AppendServerEvent(p.cfg.TicketStore, ev); err != nil {
		p.log.Warn("logging session keys", "session", req.ID, "err", err)
	}
	if meta.IsStepped() && !req.OnlyBlocked {
		if err := p.notePersonTyped(dir, meta, "Auto-advance stopped: you pressed a key"); err != nil {
			return sentKeys{dir: dir}, err
		}
	}
	info := meta.Info()
	sent := sentKeys{dir: dir, res: wire.SessionResult{Session: &info}}
	if req.Settle {
		sent.settle = func() ([]string, error) {
			rows, _, err := c.Screen(0)
			return rows, err
		}
	}
	return sent, nil
}

// answerSessionPermission answers the permission dialog of a Blocked session.
// It is guarded, so it leaves a Design session's countdown alone.
func (p keysSender) answerSessionPermission(req wire.SessionKeysRequest, source string) (wire.SessionResult, error) {
	live, res, err := lockLiveSession(p.sessions, req.ID, livereads.NeedPermission)
	if res.Refused || err != nil {
		return res, err
	}
	// The answer waits for the agent to move on; the status update that ends the
	// wait needs the lock.
	live.unlock()
	meta, c := live.meta, live.client
	grace := cmp.Or(p.cfg.PromptGrace, deliver.DefaultNudgeCaps.Grace)
	answer := agentrunner.Answer{Decision: agentrunner.Decision(req.Permission), RequestID: req.RequestID}
	if err := holder.AnswerSessionPermission(c, agentrunner.Kind(meta.Harness), answer, 20*time.Millisecond, grace); err != nil {
		return sessionAnswerRefusal(req.ID, err)
	}
	ev := runlog.Event{
		Time: time.Now(), Type: string(events.SessionKeyed),
		Session: req.ID, Source: source, Action: "permission", Bytes: 1,
	}
	if err := runlog.AppendServerEvent(p.cfg.TicketStore, ev); err != nil {
		p.log.Warn("logging session permission", "session", req.ID, "err", err)
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// sessionAnswerRefusal maps a permission answer's error to its refusal; others
// are errors.
func sessionAnswerRefusal(id string, err error) (wire.SessionResult, error) {
	switch {
	case errors.Is(err, agentrunner.ErrRequestMismatch):
		return sessions.Refusal(wire.ReasonRequestChanged, err.Error()), nil
	case errors.Is(err, holder.ErrNotApprovable), errors.Is(err, agentrunner.ErrInvalidDecision):
		return sessions.Refusal(wire.ReasonNotApprovable, err.Error()), nil
	case errors.Is(err, agentrunner.ErrNotDelivered):
		return sessions.Refusal(wire.ReasonKeysNotDelivered, err.Error()), nil
	case errors.Is(err, agentrunner.ErrNotReady):
		return sessions.Refusal(wire.ReasonNotBlocked, fmt.Sprintf("session %s is not blocked on a permission", id)), nil
	case errors.Is(err, agentrunner.ErrNotFound), errors.Is(err, agentrunner.ErrSessionDied):
		return sessions.Refusal(wire.ReasonSessionNotLive, err.Error()), nil
	}
	return wire.SessionResult{}, fmt.Errorf("answer permission of session %s: %w", id, err)
}

// waitLeftBlocked waits up to the prompt grace for a guarded send to move the
// session out of Blocked.
func (p keysSender) waitLeftBlocked(id, dir string) (wire.SessionResult, error) {
	grace := cmp.Or(p.cfg.PromptGrace, deliver.DefaultNudgeCaps.Grace)
	deadline := time.Now().Add(grace)
	for {
		p.sessions.Watches.MetaMu.Lock()
		meta, err := sessions.ReadMeta(dir)
		p.sessions.Watches.MetaMu.Unlock()
		if err != nil {
			return wire.SessionResult{}, err
		}
		if meta.Info().Status.State != wire.SessionBlocked {
			info := meta.Info()
			return wire.SessionResult{Session: &info}, nil
		}
		if time.Now().After(deadline) {
			return sessions.Refusal(wire.ReasonKeysNotDelivered, fmt.Sprintf("session %s is still blocked", id)), nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// checkedKeys is keyinput.ValidateSessionKeys for a request about to be sent: an id that
// names no session is refused as that, ahead of a bad shape.
func checkedKeys(mg *sessions.Manager, req wire.SessionKeysRequest) (keyinput.KeyInput, wire.SessionResult, error) {
	in, bad := keyinput.ValidateSessionKeys(req)
	if !bad.Refused {
		return in, bad, nil
	}
	if _, _, res, err := mg.SessionDir(req.ID); res.Refused || err != nil {
		return in, res, err
	}
	return in, bad, nil
}

// SettleScreen reads the screen every step until two consecutive reads match,
// or until cap. It returns the last rows read: a failing read or a screen that
// never settles still gives the last good read (none if no read succeeded).
func SettleScreen(read func() ([]string, error), step, cap time.Duration) []string {
	deadline := time.Now().Add(cap)
	var last []string
	have := false
	for {
		rows, err := read()
		if err != nil {
			return last
		}
		if have && slices.Equal(rows, last) {
			return rows
		}
		last, have = rows, true
		if !time.Now().Add(step).Before(deadline) {
			return last
		}
		time.Sleep(step)
	}
}

func (p keysSender) settleRows(read func() ([]string, error)) []string {
	return SettleScreen(read,
		cmp.Or(p.cfg.KeysSettleStep, DefaultKeysSettleStep),
		cmp.Or(p.cfg.KeysSettleCap, DefaultKeysSettleCap))
}
