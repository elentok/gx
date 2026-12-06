package claudelogin

import (
	"bytes"
	"encoding/json"

	wire "github.com/elentok/gx/server/wire/claudelogin"
)

// wireStates has no entry for StateNotApplicable, which the snapshot omits.
var wireStates = map[State]wire.ClaudeLoginState{
	StateLoggedIn:  wire.ClaudeLoginStateLoggedIn,
	StateUnclear:   wire.ClaudeLoginStateUnclear,
	StateLoggedOut: wire.ClaudeLoginStateLoggedOut,
	StateLocked:    wire.ClaudeLoginStateKeychainLocked,
}

// Block is the snapshot's view of the login; nil while it is unknown or not
// applicable.
func (l *Login) Block() *wire.ClaudeLogin {
	s := l.Status()
	state, applies := wireStates[s.State]
	if !s.Known || !applies {
		return nil
	}
	b := &wire.ClaudeLogin{State: state, Email: s.Email, Plan: s.Plan, SignInOpen: l.signIn.IsOpen()}
	if !s.ExpiresAt.IsZero() {
		b.ExpiresAt = &s.ExpiresAt
	}
	if w, ok := warning(s, l.clock.Now(), l.opts.Location); ok {
		b.Warning = &w
	}
	return b
}

func (l *Login) encodeBlock() []byte {
	data, err := json.Marshal(l.Block())
	if err != nil {
		l.log.Warn("encoding the Claude login failed", "err", err)
	}
	return data
}

// publishChange calls Deps.Changed when Block differs from the last one it saw.
// It compares the whole block, not the status, because the warning also moves
// with time alone. The caller holds probing.
func (l *Login) publishChange() {
	block := l.encodeBlock()
	if bytes.Equal(block, l.published) {
		return
	}
	l.published = block
	if l.changedBlock != nil {
		l.changedBlock()
	}
}
