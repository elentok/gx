package alerting

import (
	"strings"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// cardText is the first question of a card, as the push tells it.
func cardText(card wire.QuestionCard) string {
	if len(card.Questions) == 0 {
		return ""
	}
	q := card.Questions[0]
	if q.Title != "" {
		return q.Title
	}
	return q.Body
}

// designLink is the Design page of a Design session, without the token; empty
// when the web listener is off or the session is not a Design.
func designLink(base string, s Session) string {
	root := designRoot(s)
	if base == "" || root == "" {
		return ""
	}
	return base + "/#/d/" + root
}

// designRoot is the root of a Design session's ticket, as the Design page route
// names it; empty when the session is not a Design.
func designRoot(s Session) string {
	if !s.Info.Design || s.Chat.Ticket == "" {
		return ""
	}
	addr, err := tickets.ParseQueuedAddress(s.Chat.Ticket)
	if err != nil {
		return ""
	}
	return queue.RootOf(addr).String()
}

// pushTarget is the page a session's push opens.
func pushTarget(s Session) notify.Target {
	if root := designRoot(s); root != "" {
		return notify.Target{Design: root}
	}
	return notify.Target{Session: s.Info.ID}
}

func bannerTitle(info wire.SessionInfo) string { return info.Project + " · " + info.Name }

// sessionStatusWord is the Status word a state reads as; an unknown state
// reads as itself.
func sessionStatusWord(state string) string {
	labels := map[string]string{
		wire.SessionIdle:        "Done",
		wire.SessionBlocked:     "Blocked",
		wire.SessionRateLimited: "Rate-limited",
		wire.SessionExited:      "Exited",
	}
	if w := labels[state]; w != "" {
		return w
	}
	return state
}

// sessionStatusText reads like "Blocked: permission — Bash(rm -rf build)".
func sessionStatusText(info wire.SessionInfo) string {
	st := info.Status
	text := sessionStatusWord(st.State)
	kind := st.Kind
	if st.State == wire.SessionExited {
		kind = info.Exit
	}
	if kind != "" {
		text += ": " + kind
	}
	if st.Message != "" {
		text += " — " + st.Message
	}
	return text
}

// alertReason is the line under an AFK alert's headline: the raised reason when
// there is one, else a plain sentence for the state. A blocked session keeps its
// kind and message.
func alertReason(info wire.SessionInfo, reason string) string {
	if reason != "" {
		return reason
	}
	st := info.Status
	switch st.State {
	case wire.SessionIdle:
		return "The agent finished and waits for you."
	case wire.SessionRateLimited:
		return "Claude hit its usage limit."
	case wire.SessionExited:
		return "The session ended."
	}
	return strings.TrimPrefix(sessionStatusText(info), sessionStatusWord(st.State)+": ")
}
