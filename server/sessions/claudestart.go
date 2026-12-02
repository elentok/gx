package sessions

import (
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

// claudeLogin is the Claude login state the start refusal reads.
type claudeLogin interface{ Snapshot() claudeauth.Snapshot }

// claudeGate is embedded in the Manager. A nil login refuses nothing.
type claudeGate struct{ login claudeLogin }

// ClaudeStartRefusal is the one place that refuses a new Claude session while
// the login blocks. The message is the login state's title.
func (g claudeGate) ClaudeStartRefusal(harnessName string) (wire.SessionResult, bool) {
	if harnessName != string(harness.Claude) || g.login == nil {
		return wire.SessionResult{}, false
	}
	login := g.login.Snapshot()
	switch {
	case !login.Blocking:
		return wire.SessionResult{}, false
	case login.State == claudeauth.StateLocked:
		return Refusal(loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"), true
	}
	return Refusal(loginwire.ReasonClaudeLoggedOut, "Claude is logged out"), true
}
