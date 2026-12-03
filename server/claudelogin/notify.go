package claudelogin

import (
	"sync"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
)

// Notifier sends the login's notices to the person.
type Notifier interface {
	Notice(notify.ServerNotice)
	// WebURL is the web UI's base URL, "" when there is none.
	WebURL() string
}

// sentNotice is the blocking notice last sent in the running episode. It is
// saved, so a restart sends nothing again.
type sentNotice struct {
	Cause State     `json:"cause"`
	At    time.Time `json:"at"`
}

// notices sends the login's notices and remembers what is out.
type notices struct {
	notifier Notifier
	now      func() time.Time
	// quiet reports a rest period, during which nothing is sent.
	quiet func() bool
	// save writes the state file, which holds sent and held.
	save func()
	// state is the login's current state.
	state func() State

	// sending serialises the sends: they come from a state change and from a
	// rest's end.
	sending sync.Mutex

	mu   sync.Mutex
	sent *sentNotice // nil when no blocking notice is out
	// held says a rest kept a notice back. It does not say which: the state at
	// the rest's end decides.
	held bool
}

const settingsPage = "/settings/claude"

var (
	loggedOutNotice = notify.ServerNotice{
		Kind: "claude-logged-out", Emoji: "🔑", Title: "Claude is logged out",
		Detail: "Claude tickets are paused until you log in.", HoldsWork: true,
	}
	lockedNotice = notify.ServerNotice{
		Kind: "claude-keychain-locked", Emoji: "🔒", Title: "The keychain on the gx Mac is locked",
		Detail: "gx starts no new Claude tickets. On the gx Mac, unlock “login” in Keychain Access.", HoldsWork: true,
	}
	restoredNotice = notify.ServerNotice{
		Kind: "claude-login-restored", Emoji: "✅", Title: "Claude login works again",
		Detail: "Claude tickets can run again.",
	}
)

// onChange is an OnChange func.
func (n *notices) onChange(_, next Status) {
	n.sending.Lock()
	defer n.sending.Unlock()
	n.update(next.State)
}

// sendHeld sends what a rest kept back, if its cause still holds. The state is
// read under sending, so it is never older than the last change acted on.
func (n *notices) sendHeld() {
	n.sending.Lock()
	defer n.sending.Unlock()
	if _, held := n.saved(); held && n.notifier != nil {
		n.update(n.state())
	}
}

// update sends what state calls for. An unclear state sends nothing and keeps
// the episode. The caller holds sending.
func (n *notices) update(state State) {
	sent, held := n.saved()
	switch state {
	case StateLoggedOut, StateLocked:
		if sent == nil || sent.Cause != state {
			notice := loggedOutNotice
			if state == StateLocked {
				notice = lockedNotice
			}
			n.send(notice, &sentNotice{Cause: state, At: n.now()})
			return
		}
	case StateLoggedIn:
		if sent != nil {
			n.send(restoredNotice, nil)
			return
		}
	case StateNotApplicable:
		if sent != nil || held {
			n.record(nil, false)
		}
		return
	default:
		return
	}
	// Nothing is due, so what was held no longer holds.
	if held {
		n.record(sent, false)
	}
}

// saved is what the state file keeps.
func (n *notices) saved() (sent *sentNotice, held bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sent, n.held
}

// send is the one way a notice leaves: it sends notice and saves sent as what is
// now out, or, during a rest, only saves that a notice is held. The caller holds
// sending.
func (n *notices) send(notice notify.ServerNotice, sent *sentNotice) {
	if n.quiet() {
		before, _ := n.saved()
		n.record(before, true)
		return
	}
	notice.Target = notify.Target{Page: settingsPage}
	if base := n.notifier.WebURL(); base != "" {
		notice.Link = base + "/#" + settingsPage
	}
	n.notifier.Notice(notice)
	n.record(sent, false)
}

func (n *notices) record(sent *sentNotice, held bool) {
	n.mu.Lock()
	n.sent, n.held = sent, held
	n.mu.Unlock()
	n.save()
}
