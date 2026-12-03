// Package claudegate refuses new Claude sessions while the Claude login blocks.
package claudegate

import (
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

// Login is the Claude login state the start refusal reads.
type Login interface{ Snapshot() claudeauth.Snapshot }

// Gate is embedded in the sessions Manager. A nil Login refuses nothing.
type Gate struct{ Login Login }

// ClaudeStartRefusal is the one place that refuses a new Claude session while
// the login blocks. The message is the login state's title.
func (g Gate) ClaudeStartRefusal(harnessName string) (wire.SessionResult, bool) {
	if harnessName != string(harness.Claude) || g.Login == nil {
		return wire.SessionResult{}, false
	}
	login := g.Login.Snapshot()
	switch {
	case !login.Blocking:
		return wire.SessionResult{}, false
	case login.State == claudeauth.StateLocked:
		return refusal(loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"), true
	}
	return refusal(loginwire.ReasonClaudeLoggedOut, "Claude is logged out"), true
}

func refusal(reason, msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: reason, Message: msg}
}
