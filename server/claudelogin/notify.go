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
	// save writes the state file, which holds sent.
	save func()

	mu   sync.Mutex
	sent *sentNotice // nil when no blocking notice is out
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

// onChange is an OnChange func, so its calls never overlap. An unclear state
// sends nothing and keeps the episode.
func (n *notices) onChange(_, next Status) {
	sent := n.last()
	switch next.State {
	case StateLoggedOut, StateLocked:
		if sent != nil && sent.Cause == next.State {
			return
		}
		notice := loggedOutNotice
		if next.State == StateLocked {
			notice = lockedNotice
		}
		n.send(notice, &sentNotice{Cause: next.State, At: n.now()})
	case StateLoggedIn:
		if sent != nil {
			n.send(restoredNotice, nil)
		}
	case StateNotApplicable:
		if sent != nil {
			n.record(nil)
		}
	}
}

func (n *notices) last() *sentNotice {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sent
}

// send sends notice and saves what is now sent.
func (n *notices) send(notice notify.ServerNotice, sent *sentNotice) {
	notice.Target = notify.Target{Page: settingsPage}
	if base := n.notifier.WebURL(); base != "" {
		notice.Link = base + "/#" + settingsPage
	}
	n.notifier.Notice(notice)
	n.record(sent)
}

func (n *notices) record(sent *sentNotice) {
	n.mu.Lock()
	n.sent = sent
	n.mu.Unlock()
	n.save()
}
