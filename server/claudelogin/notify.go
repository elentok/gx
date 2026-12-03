package claudelogin

import (
	"fmt"
	"sync"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
	wire "github.com/elentok/gx/server/wire/claudelogin"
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

// sentWarning is the last early warning sent, and the login end it was for.
type sentWarning struct {
	At        time.Time `json:"at"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// noticeMarks is what the state file keeps about the notices.
type noticeMarks struct {
	Sent *sentNotice `json:"sentNotice,omitempty"` // nil when no blocking notice is out
	// Held says a rest kept a notice back. It does not say which: the state at
	// the rest's end decides.
	Held   bool         `json:"noticeHeld,omitempty"`
	Warned *sentWarning `json:"sentWarning,omitempty"`
}

const warnEvery = day

// notices sends the login's notices and remembers what is out.
type notices struct {
	notifier Notifier
	now      func() time.Time
	// quiet reports a rest period, during which nothing is sent.
	quiet func() bool
	// save writes the state file, which holds marks.
	save func()
	// status is the login's current status, and warning the early warning for it.
	status  func() Status
	warning func(Status, time.Time) (Warning, bool)

	// sending serialises the sends: they come from a state change, a check and a
	// rest's end.
	sending sync.Mutex

	mu    sync.Mutex
	marks noticeMarks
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
	n.update(next)
}

// sendHeld sends what a rest kept back, if its cause still holds. The status is
// read under sending, so it is never older than the last change acted on.
func (n *notices) sendHeld() {
	if n.saved().Held {
		n.refresh()
	}
}

// refresh sends what is due now. It runs after each check too, because a warning
// comes due by time alone, with no state change.
func (n *notices) refresh() {
	if n.notifier == nil {
		return
	}
	n.sending.Lock()
	defer n.sending.Unlock()
	n.update(n.status())
}

// update sends what s calls for. The caller holds sending.
func (n *notices) update(s Status) {
	// An unknown login blocks nothing, so a notice saying it does would be false.
	if !s.Known {
		return
	}
	m := n.saved()
	switch s.State {
	case StateLoggedOut, StateLocked:
		m.Held = false
		if m.Sent == nil || m.Sent.Cause != s.State {
			notice := loggedOutNotice
			if s.State == StateLocked {
				notice = lockedNotice
			}
			if n.send(notice) {
				m.Sent = &sentNotice{Cause: s.State, At: n.now()}
			} else {
				m.Held = true
			}
		}
	case StateLoggedIn, StateUnclear:
		// An unclear state keeps the episode: no restore, and so no warning, which
		// must not come before it.
		if m.Sent != nil {
			if s.State == StateUnclear {
				return
			}
			if !n.send(restoredNotice) {
				m.Held = true
				break
			}
			m.Sent = nil
		}
		m.Held = false
		// One reading for the text and the 24 hours: the clock can jump between two.
		now := n.now()
		if w, due := n.dueWarning(s, m.Warned, now); due {
			if n.send(warningNotice(w)) {
				m.Warned = &sentWarning{At: now, ExpiresAt: s.ExpiresAt}
			} else {
				m.Held = true
			}
		}
	case StateNotApplicable:
		m.Sent, m.Held = nil, false
	default:
		return
	}
	n.record(m)
}

// dueWarning is the warning to send now, given the last one sent.
func (n *notices) dueWarning(s Status, last *sentWarning, now time.Time) (Warning, bool) {
	w, ok := n.warning(s, now)
	if ok && last != nil && last.ExpiresAt.Equal(s.ExpiresAt) {
		ok = now.Sub(last.At) >= warnEvery
	}
	return w, ok
}

func warningNotice(w Warning) notify.ServerNotice {
	notice := notify.ServerNotice{Kind: "claude-login-ending", Emoji: "⏳"}
	switch w.Phase {
	case wire.ClaudeWarningPhaseBefore:
		days := "days"
		if w.DaysLeft == 1 {
			days = "day"
		}
		notice.Title = fmt.Sprintf("Claude login may end in %d %s", w.DaysLeft, days)
		notice.Detail = "Log in again before " + w.ShownDateText + " so agents keep running."
	case wire.ClaudeWarningPhaseToday:
		notice.Title = "Claude login may end today"
		notice.Detail = "Log in again now so agents keep running."
	default:
		notice.Title = "Claude login may have ended"
		notice.Detail = "Log in again so agents keep running."
	}
	return notice
}

// saved is what the state file keeps.
func (n *notices) saved() noticeMarks {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.marks
}

// send is the one way a notice leaves. It reports false during a rest, which
// keeps the notice back. The caller holds sending.
func (n *notices) send(notice notify.ServerNotice) bool {
	if n.quiet() {
		return false
	}
	notice.Target = notify.Target{Page: settingsPage}
	if base := n.notifier.WebURL(); base != "" {
		notice.Link = base + "/#" + settingsPage
	}
	n.notifier.Notice(notice)
	return true
}

// record saves m when it differs: refresh runs after every check.
func (n *notices) record(m noticeMarks) {
	n.mu.Lock()
	same := m == n.marks
	n.marks = m
	n.mu.Unlock()
	if !same {
		n.save()
	}
}
